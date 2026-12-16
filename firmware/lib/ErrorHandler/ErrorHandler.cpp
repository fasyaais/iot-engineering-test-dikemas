#include "ErrorHandler.h"

#include <cstdio>
#include <cstring>
#include <esp_random.h>

void ErrorHandler::begin() {
  memset(queue_, 0, sizeof(queue_));
  queueCount_ = 0;
  bootId_ = esp_random();
  eventSeq_ = 0;
  prevState_ = MachineState::Boot;
  initialized_ = false;
  prevWarning_ = false;
  strncpy(prevFaultName_, "NONE", sizeof(prevFaultName_) - 1);
  strncpy(prevWarningName_, "NONE", sizeof(prevWarningName_) - 1);
}

void ErrorHandler::pushEvent(const char* type, const char* cause, const char* severity, float value,
                             uint32_t nowMs) {
  if (queueCount_ >= kQueueCapacity) return;
  DeviceEvent& event = queue_[queueCount_++];
  eventSeq_++;
  snprintf(event.id, sizeof(event.id), "evt-%08lX-%lu", static_cast<unsigned long>(bootId_),
           static_cast<unsigned long>(eventSeq_));
  snprintf(event.type, sizeof(event.type), "%s", type);
  snprintf(event.cause, sizeof(event.cause), "%s", cause);
  snprintf(event.severity, sizeof(event.severity), "%s", severity);
  event.value = value;
  (void)nowMs;
}

static float faultValueFor(const char* cause, const SensorReadings& readings) {
  if (strcmp(cause, "VIBRATION") == 0) return readings.vibrationG;
  if (strcmp(cause, "OVERCURRENT") == 0) return readings.currentA;
  return 0.0f;
}

static float warningValueFor(const char* cause, const SensorReadings& readings) {
  if (strcmp(cause, "HIGH_VIBRATION") == 0) return readings.vibrationG;
  if (strcmp(cause, "HIGH_CURRENT") == 0) return readings.currentA;
  return 0.0f;
}

void ErrorHandler::update(const DeviceStateManager& state, const SensorReadings& readings,
                          uint32_t nowMs) {
  MachineState current = state.state();
  if (!initialized_) {
    initialized_ = true;
  }

  if (current == MachineState::Fault && prevState_ != MachineState::Fault) {
    const char* cause = state.primaryFaultName();
    strncpy(prevFaultName_, cause, sizeof(prevFaultName_) - 1);
    prevFaultName_[sizeof(prevFaultName_) - 1] = '\0';
    pushEvent("FAULT_TRIGGERED", cause, "critical", faultValueFor(cause, readings), nowMs);
  } else if (current != MachineState::Fault && prevState_ == MachineState::Fault) {
    pushEvent("FAULT_CLEARED", prevFaultName_, "info", 0.0f, nowMs);
  }

  bool warning = current != MachineState::Fault && current != MachineState::Boot &&
                 state.warningActive(readings);
  if (warning && !prevWarning_) {
    const char* cause = state.primaryWarningName(readings);
    strncpy(prevWarningName_, cause, sizeof(prevWarningName_) - 1);
    prevWarningName_[sizeof(prevWarningName_) - 1] = '\0';
    pushEvent("WARNING_RAISED", cause, "warning", warningValueFor(cause, readings), nowMs);
  } else if (!warning && prevWarning_) {
    pushEvent("WARNING_CLEARED", prevWarningName_, "info", 0.0f, nowMs);
  }

  prevState_ = current;
  prevWarning_ = warning;
}

bool ErrorHandler::popEvent(DeviceEvent& event) {
  if (queueCount_ == 0) return false;
  event = queue_[0];
  for (uint8_t i = 1; i < queueCount_; i++) {
    queue_[i - 1] = queue_[i];
  }
  queueCount_--;
  return true;
}
