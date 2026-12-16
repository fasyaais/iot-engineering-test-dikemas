#include "CommunicationManager.h"

#include <ArduinoJson.h>
#include <cmath>
#include <cstdio>
#include <cstring>
#include <ctime>

#include "app_config.h"

CommunicationManager* CommunicationManager::instance_ = nullptr;

CommunicationManager::CommunicationManager() : mqttClient_(wifiClient_) {}

void CommunicationManager::begin(const ConfigurationManager& config) {
  config_ = const_cast<ConfigurationManager*>(&config);
  pinMode(Pins::SimNetLoss, INPUT_PULLUP);
  instance_ = this;

  rxQueue_ = xQueueCreate(kRxQueueLength, sizeof(InboundCommand));

  mqttClient_.setServer(config_->config().mqttHost, config_->config().mqttPort);
#if APP_MQTT_TLS
  if (strlen(APP_MQTT_ROOT_CA) > 0) {
    wifiClient_.setCACert(APP_MQTT_ROOT_CA);
  } else {
    wifiClient_.setInsecure();
  }
#endif
  mqttClient_.setCallback(mqttCallback);
  mqttClient_.setBufferSize(768);
  mqttClient_.setKeepAlive(15);
  mqttClient_.setSocketTimeout(3);

  xTaskCreatePinnedToCore(taskEntry, "network", 10240, this, 1, &taskHandle_, 0);
}

void CommunicationManager::update() {}

bool CommunicationManager::popInbound(InboundCommand& command) {
  if (rxQueue_ == nullptr) return false;
  return xQueueReceive(rxQueue_, &command, 0) == pdTRUE;
}

bool CommunicationManager::isOnline() const { return mqttConnected_ && !forcedOffline_; }

uint64_t CommunicationManager::nowEpochMs() const {
  time_t now = time(nullptr);
  if (now < 1700000000) return 0;
  return static_cast<uint64_t>(now) * 1000ULL + static_cast<uint64_t>(millis() % 1000);
}

static const char* stateNameOf(MachineState state) {
  switch (state) {
    case MachineState::Boot:
      return "BOOT";
    case MachineState::Idle:
      return "IDLE";
    case MachineState::Running:
      return "RUNNING";
    case MachineState::Fault:
      return "FAULT";
  }
  return "UNKNOWN";
}

static float round2(float value) { return roundf(value * 100.0f) / 100.0f; }

void CommunicationManager::publishTelemetry(const TelemetrySnapshot& snapshot) {
  JsonDocument doc;
  doc["device_id"] = config_->config().deviceId;
  doc["timestamp"] = snapshot.epochMs > 0 ? snapshot.epochMs / 1000ULL : 0ULL;
  doc["sequence"] = snapshot.seq;
  doc["vibration"] = round2(snapshot.vibrationG);
  doc["current"] = round2(snapshot.currentA);
  doc["motor_status"] = snapshot.state == MachineState::Running;
  doc["relay_status"] = snapshot.motorOn;
  doc["valve_percent"] = snapshot.valvePercent;
  doc["alarm_status"] = snapshot.alarmActive;
  doc["outputs_ok"] = snapshot.outputsOk;
  doc["device_status"] = stateNameOf(snapshot.state);

  char buffer[512];
  size_t needed = measureJson(doc);
  if (needed >= sizeof(buffer) || needed == 0) return;
  size_t length = serializeJson(doc, buffer, sizeof(buffer));
  buffer[length] = '\0';
  publishDirect("telemetry", buffer);
}

void CommunicationManager::publishEvent(const DeviceEvent& event, uint64_t epochMs) {
  JsonDocument doc;
  doc["schema"] = 1;
  doc["deviceId"] = config_->config().deviceId;
  doc["eventId"] = event.id;
  if (epochMs > 0) {
    doc["ts"] = epochMs;
  } else {
    doc["ts"] = nullptr;
  }
  doc["type"] = event.type;
  doc["cause"] = event.cause;
  doc["severity"] = event.severity;
  doc["value"] = round2(event.value);

  char buffer[512];
  size_t needed = measureJson(doc);
  if (needed >= sizeof(buffer) || needed == 0) return;
  size_t length = serializeJson(doc, buffer, sizeof(buffer));
  buffer[length] = '\0';
  publishDirect("event", buffer);
}

void CommunicationManager::sendAck(const char* commandId, bool accepted, const char* reason,
                                   MachineState state, uint64_t epochMs) {
  if (commandId == nullptr || commandId[0] == '\0') return;
  JsonDocument doc;
  doc["command_id"] = commandId;
  doc["device_id"] = config_->config().deviceId;
  doc["status"] = accepted ? "EXECUTED" : "REJECTED";
  doc["reason"] = reason != nullptr ? reason : "";
  doc["device_status"] = stateNameOf(state);
  doc["timestamp"] = epochMs > 0 ? epochMs / 1000ULL : 0ULL;

  char buffer[512];
  size_t needed = measureJson(doc);
  if (needed >= sizeof(buffer) || needed == 0) return;
  size_t length = serializeJson(doc, buffer, sizeof(buffer));
  buffer[length] = '\0';
  publishDirect("ack", buffer);
}

void CommunicationManager::taskEntry(void* arg) {
  static_cast<CommunicationManager*>(arg)->networkTask();
}

void CommunicationManager::mqttCallback(char* topic, uint8_t* payload, unsigned int length) {
  if (instance_ != nullptr) instance_->handleMqttMessage(topic, payload, length);
}

void CommunicationManager::handleMqttMessage(const char* topic, uint8_t* payload,
                                             unsigned int length) {
  (void)topic;
  JsonDocument doc;
  DeserializationError error = deserializeJson(doc, payload, length);
  if (error) return;

  const char* id = doc["command_id"] | "";
  if (id == nullptr || id[0] == '\0') return;

  InboundCommand command{};
  strncpy(command.id, id, sizeof(command.id) - 1);
  command.receivedAtMs = millis();
  command.protocolValid = false;
  snprintf(command.reason, sizeof(command.reason), "unknown_command");

  const char* deviceId = doc["device_id"] | "";
  const char* name = doc["command"] | "";
  if (strcmp(name, "START") == 0) {
    command.type = MachineCommandType::Start;
  } else if (strcmp(name, "STOP") == 0) {
    command.type = MachineCommandType::Stop;
  } else if (strcmp(name, "RESET") == 0) {
    command.type = MachineCommandType::Reset;
  } else {
    command.type = MachineCommandType::Invalid;
  }

  if (deviceId != nullptr && deviceId[0] != '\0' &&
      strcmp(deviceId, config_->config().deviceId) != 0) {
    command.protocolValid = false;
    snprintf(command.reason, sizeof(command.reason), "device_mismatch");
  } else if (command.type == MachineCommandType::Invalid) {
    command.protocolValid = false;
    snprintf(command.reason, sizeof(command.reason), "unknown_command");
  } else {
    command.ttlMs = kDefaultCommandTtlMs;
    command.protocolValid = true;
    snprintf(command.reason, sizeof(command.reason), "ok");
  }

  if (rxQueue_ != nullptr) {
    xQueueSend(rxQueue_, &command, 0);
  }
}

bool CommunicationManager::connectMqtt() {
  if (config_ == nullptr) return false;
  String clientId = config_->mqttClientId();
  String availabilityTopic = config_->topic("availability");
  const DeviceConfig& device = config_->config();
  const char* username =
      (device.mqttUsername != nullptr && device.mqttUsername[0] != '\0') ? device.mqttUsername
                                                                         : nullptr;
  const char* password =
      (username != nullptr && device.mqttPassword != nullptr && device.mqttPassword[0] != '\0')
          ? device.mqttPassword
          : nullptr;
  bool connected = mqttClient_.connect(clientId.c_str(), username, password,
                                       availabilityTopic.c_str(), 0, true, "offline");
  if (!connected) return false;

  String commandTopic = config_->topic("command");
  if (!mqttClient_.subscribe(commandTopic.c_str(), 0)) {
    mqttClient_.disconnect();
    return false;
  }
  return true;
}

bool CommunicationManager::publishDirect(const char* suffix, const char* payload) {
  if (config_ == nullptr || !mqttClient_.connected()) return false;
  String topic = config_->topic(suffix);
  return mqttClient_.publish(topic.c_str(), payload, false);
}

bool CommunicationManager::publishAvailability(const char* status) {
  if (config_ == nullptr || !mqttClient_.connected()) return false;
  String topic = config_->topic("availability");
  return mqttClient_.publish(topic.c_str(), status, true);
}

void CommunicationManager::networkTask() {
  WiFi.mode(WIFI_STA);
  WiFi.setSleep(false);
  WiFi.begin(config_->config().wifiSsid, config_->config().wifiPassword, 6);

  uint32_t lastWifiAttempt = millis();
  uint32_t lastNtpAttempt = 0;
  bool ntpRequested = false;
  bool wasForcedOffline = digitalRead(Pins::SimNetLoss) == LOW;

  for (;;) {
    uint32_t now = millis();
    bool forcedOffline = digitalRead(Pins::SimNetLoss) == LOW;

    if (forcedOffline != wasForcedOffline) {
      if (forcedOffline) {
        if (mqttClient_.connected()) {
          publishAvailability("offline");
          mqttClient_.disconnect();
        }
        mqttConnected_ = false;
      } else {
        nextReconnectMs_ = now;
        reconnectBackoffMs_ = 1000;
      }
      wasForcedOffline = forcedOffline;
    }
    forcedOffline_ = forcedOffline;

    if (WiFi.status() != WL_CONNECTED) {
      mqttConnected_ = false;
      if (now - lastWifiAttempt >= 3000) {
        WiFi.disconnect();
        WiFi.begin(config_->config().wifiSsid, config_->config().wifiPassword, 6);
        lastWifiAttempt = now;
      }
    } else {
      if (time(nullptr) < 1700000000) {
        if (!ntpRequested || now - lastNtpAttempt >= 10000) {
          configTime(0, 0, "pool.ntp.org", "time.google.com");
          ntpRequested = true;
          lastNtpAttempt = now;
        }
      }

      if (forcedOffline) {
        if (mqttClient_.connected()) {
          publishAvailability("offline");
          mqttClient_.disconnect();
        }
        mqttConnected_ = false;
      } else if (!mqttClient_.connected()) {
        mqttConnected_ = false;
        if (static_cast<int32_t>(now - nextReconnectMs_) >= 0) {
          if (connectMqtt()) {
            mqttConnected_ = true;
            reconnectBackoffMs_ = 1000;
            publishAvailability("online");
          } else {
            nextReconnectMs_ = now + reconnectBackoffMs_;
            uint32_t next = reconnectBackoffMs_ * 2;
            reconnectBackoffMs_ = next > 30000 ? 30000 : next;
          }
        }
      } else {
        mqttClient_.loop();
        mqttConnected_ = mqttClient_.connected();
      }
    }

    vTaskDelay(pdMS_TO_TICKS(20));
  }
}
