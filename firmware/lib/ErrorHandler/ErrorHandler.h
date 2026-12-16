#pragma once

#include <cstdint>

#include "DeviceStateManager.h"

struct DeviceEvent {
  char id[48]{};
  char type[24]{};
  char cause[24]{};
  char severity[12]{};
  float value = 0.0f;
};

class ErrorHandler {
 public:
  void begin();
  void update(const DeviceStateManager& state, const SensorReadings& readings, uint32_t nowMs);
  bool popEvent(DeviceEvent& event);

 private:
  static constexpr uint8_t kQueueCapacity = 8;
  DeviceEvent queue_[kQueueCapacity]{};
  uint8_t queueCount_ = 0;
  uint32_t bootId_ = 0;
  uint32_t eventSeq_ = 0;
  MachineState prevState_ = MachineState::Boot;
  bool initialized_ = false;
  bool prevWarning_ = false;
  char prevFaultName_[24]{};
  char prevWarningName_[24]{};

  void pushEvent(const char* type, const char* cause, const char* severity, float value,
                 uint32_t nowMs);
};
