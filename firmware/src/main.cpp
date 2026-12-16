#include <Adafruit_GFX.h>
#include <Adafruit_SSD1306.h>
#include <Arduino.h>
#include <Wire.h>

#include <cstdio>
#include <cstring>

#include "ActuatorManager.h"
#include "CommunicationManager.h"
#include "ConfigurationManager.h"
#include "DeviceStateManager.h"
#include "ErrorHandler.h"
#include "SensorManager.h"
#include "app_config.h"

namespace {

ConfigurationManager configManager;
SensorManager sensorManager;
DeviceStateManager stateManager;
ActuatorManager actuatorManager;
ErrorHandler errorHandler;
CommunicationManager communicationManager;
Adafruit_SSD1306 display(128, 64, &Wire, -1);

bool displayReady = false;
uint32_t nextTelemetryMs = 0;
uint32_t nextDisplayMs = 0;
uint32_t telemetrySeq = 0;

struct Button {
  uint8_t pin;
  bool lastRaw = false;
  bool stable = false;
  uint32_t changedAt = 0;
};

Button startButton{Pins::BtnStart};
Button stopButton{Pins::BtnStop};
Button resetButton{Pins::BtnReset};

bool readButtonEdge(Button& button, uint32_t nowMs) {
  bool raw = digitalRead(button.pin) == LOW;
  if (raw != button.lastRaw) {
    button.lastRaw = raw;
    button.changedAt = nowMs;
  }
  if (raw != button.stable && nowMs - button.changedAt >= kButtonDebounceMs) {
    button.stable = raw;
    if (button.stable) return true;
  }
  return false;
}

const char* commandName(MachineCommandType type) {
  switch (type) {
    case MachineCommandType::Start:
      return "START";
    case MachineCommandType::Stop:
      return "STOP";
    case MachineCommandType::Reset:
      return "RESET";
    case MachineCommandType::Invalid:
      return "INVALID";
  }
  return "INVALID";
}

void renderDisplay(uint32_t nowMs) {
  const SensorReadings& readings = sensorManager.readings();
  char line[32];

  display.clearDisplay();
  display.setCursor(0, 0);

  snprintf(line, sizeof(line), "PRESS-01 %s", stateManager.stateName());
  display.println(line);

  snprintf(line, sizeof(line), "V:%.2fg I:%.2fA %s", readings.vibrationG, readings.currentA,
           stateManager.warningActive(readings) ? "W" : "OK");
  display.println(line);

  snprintf(line, sizeof(line), "OUT:M%d V%d A%d", actuatorManager.motorOn() ? 1 : 0,
           actuatorManager.valvePercent(), actuatorManager.alarmActive() ? 1 : 0);
  display.println(line);

  snprintf(line, sizeof(line), "NET:%s", communicationManager.isOnline() ? "ON" : "OFF");
  display.println(line);

  snprintf(line, sizeof(line), "FLT:%s", stateManager.primaryFaultName());
  display.println(line);

  snprintf(line, sizeof(line), "SEQ:%lu UP:%lus", static_cast<unsigned long>(telemetrySeq),
           static_cast<unsigned long>(nowMs / 1000));
  display.println(line);

  display.display();
}

void publishTelemetry() {
  const SensorReadings& readings = sensorManager.readings();
  TelemetrySnapshot snapshot{};
  snapshot.seq = telemetrySeq++;
  snapshot.epochMs = communicationManager.nowEpochMs();
  snapshot.state = stateManager.state();
  snapshot.vibrationG = readings.vibrationG;
  snapshot.currentA = readings.currentA;
  snapshot.motorOn = actuatorManager.motorOn();
  snapshot.valvePercent = actuatorManager.valvePercent();
  snapshot.alarmActive = actuatorManager.alarmActive();
  snapshot.outputsOk = actuatorManager.outputsOk();
  communicationManager.publishTelemetry(snapshot);
}

void handleLocalAction(MachineCommandType type, const SensorReadings& readings, bool estopActive,
                       uint32_t nowMs) {
  CommandResult result =
      stateManager.handleAction(type, readings, estopActive, nowMs);
  Serial.printf("[LOCAL] %s -> %s (%s)\n", commandName(type),
                result.accepted ? "EXECUTED" : "REJECTED", result.reason);
}

void handleInboundCommands(bool estopActive, uint32_t nowMs) {
  InboundCommand inbound{};
  while (communicationManager.popInbound(inbound)) {
    CommandResult result{false, "unknown_command"};
    if (!inbound.protocolValid) {
      result = {false, inbound.reason};
    } else {
      RemoteCommand command{};
      strncpy(command.id, inbound.id, sizeof(command.id) - 1);
      command.type = inbound.type;
      command.receivedAtMs = inbound.receivedAtMs;
      command.ttlMs = inbound.ttlMs;
      result = stateManager.handleRemoteCommand(command, sensorManager.readings(), estopActive,
                                                nowMs);
    }
    communicationManager.sendAck(inbound.id, result.accepted, result.reason, stateManager.state(),
                                 communicationManager.nowEpochMs());
    Serial.printf("[REMOTE] %s %s -> %s (%s)\n", commandName(inbound.type), inbound.id,
                  result.accepted ? "EXECUTED" : "REJECTED", result.reason);
  }
}

}  // namespace

void setup() {
  Serial.begin(115200);

  pinMode(Pins::BtnStart, INPUT_PULLUP);
  pinMode(Pins::BtnStop, INPUT_PULLUP);
  pinMode(Pins::BtnReset, INPUT_PULLUP);
  pinMode(Pins::EStop, INPUT_PULLUP);

  configManager.begin();
  actuatorManager.begin();
  Wire.begin(Pins::OledSda, Pins::OledScl);
  sensorManager.begin();
  stateManager.begin();
  errorHandler.begin();

  displayReady = display.begin(SSD1306_SWITCHCAPVCC, Pins::OledAddress);
  if (displayReady) {
    display.setTextSize(1);
    display.setTextColor(SSD1306_WHITE);
    display.clearDisplay();
    display.display();
  }

  communicationManager.begin(configManager);

  Serial.printf("press-01 booted, topic=%s\n",
                configManager.topic("telemetry").c_str());
}

void loop() {
  uint32_t nowMs = millis();
  bool estopActive = digitalRead(Pins::EStop) == LOW;

  sensorManager.update(nowMs);
  stateManager.update(sensorManager.readings(), estopActive, nowMs);

  bool startEdge = readButtonEdge(startButton, nowMs);
  bool stopEdge = readButtonEdge(stopButton, nowMs);
  bool resetEdge = readButtonEdge(resetButton, nowMs);

  if (startEdge) handleLocalAction(MachineCommandType::Start, sensorManager.readings(), estopActive, nowMs);
  if (stopEdge) handleLocalAction(MachineCommandType::Stop, sensorManager.readings(), estopActive, nowMs);
  if (resetEdge) handleLocalAction(MachineCommandType::Reset, sensorManager.readings(), estopActive, nowMs);

  handleInboundCommands(estopActive, nowMs);

  errorHandler.update(stateManager, sensorManager.readings(), nowMs);
  DeviceEvent event{};
  while (errorHandler.popEvent(event)) {
    communicationManager.publishEvent(event, communicationManager.nowEpochMs());
    Serial.printf("[EVENT] %s cause=%s value=%.2f\n", event.type, event.cause, event.value);
  }

  actuatorManager.update(stateManager.state(), sensorManager.readings(), nowMs);

  if (static_cast<int32_t>(nowMs - nextTelemetryMs) >= 0) {
    publishTelemetry();
    nextTelemetryMs = nowMs + kTelemetryIntervalMs;
  }

  if (displayReady && static_cast<int32_t>(nowMs - nextDisplayMs) >= 0) {
    renderDisplay(nowMs);
    nextDisplayMs = nowMs + kDisplayIntervalMs;
  }

  communicationManager.update();
  delay(5);
}
