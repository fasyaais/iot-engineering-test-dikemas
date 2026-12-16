#pragma once

#include <Arduino.h>
#include <PubSubClient.h>
#include <WiFi.h>
#include <freertos/FreeRTOS.h>
#include <freertos/queue.h>
#include <freertos/task.h>

#include "app_config.h"

#if APP_MQTT_TLS
#include <WiFiClientSecure.h>
using MqttTransportClient = WiFiClientSecure;
#else
using MqttTransportClient = WiFiClient;
#endif

#include "ConfigurationManager.h"
#include "DeviceStateManager.h"
#include "ErrorHandler.h"

struct InboundCommand {
  char id[40]{};
  MachineCommandType type = MachineCommandType::Invalid;
  uint32_t receivedAtMs = 0;
  uint32_t ttlMs = 0;
  bool protocolValid = false;
  char reason[32]{};
};

struct TelemetrySnapshot {
  uint32_t seq = 0;
  uint64_t epochMs = 0;
  MachineState state = MachineState::Boot;
  float vibrationG = 0.0f;
  float currentA = 0.0f;
  bool motorOn = false;
  uint8_t valvePercent = 0;
  bool alarmActive = false;
  bool outputsOk = false;
};

class CommunicationManager {
 public:
  CommunicationManager();

  void begin(const ConfigurationManager& config);
  void update();

  bool popInbound(InboundCommand& command);
  void publishTelemetry(const TelemetrySnapshot& snapshot);
  void publishEvent(const DeviceEvent& event, uint64_t epochMs);
  void sendAck(const char* commandId, bool accepted, const char* reason, MachineState state,
               uint64_t epochMs);

  bool isOnline() const;
  uint64_t nowEpochMs() const;

 private:
  static constexpr size_t kRxQueueLength = 8;
  static constexpr uint32_t kDefaultCommandTtlMs = 10000;

  ConfigurationManager* config_ = nullptr;
  MqttTransportClient wifiClient_;
  PubSubClient mqttClient_;
  QueueHandle_t rxQueue_ = nullptr;
  TaskHandle_t taskHandle_ = nullptr;
  uint32_t reconnectBackoffMs_ = 1000;
  uint32_t nextReconnectMs_ = 0;

  volatile bool mqttConnected_ = false;
  volatile bool forcedOffline_ = false;

  static CommunicationManager* instance_;
  static void taskEntry(void* arg);
  static void mqttCallback(char* topic, uint8_t* payload, unsigned int length);

  void networkTask();
  void handleMqttMessage(const char* topic, uint8_t* payload, unsigned int length);
  bool connectMqtt();
  bool publishDirect(const char* suffix, const char* payload);
  bool publishAvailability(const char* status);
};
