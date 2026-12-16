#pragma once

#include <Arduino.h>

#include "DeviceStateManager.h"
#include "app_config.h"

class SensorManager {
 public:
  void begin();
  void update(uint32_t nowMs);
  const SensorReadings& readings() const;

 private:
  SensorReadings readings_{};
  uint32_t nextSampleMs_ = 0;
  bool filterInitialized_ = false;
  float vibrationFilter_ = 0.0f;
  float currentFilter_ = 0.0f;
};
