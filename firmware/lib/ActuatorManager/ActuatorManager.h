#pragma once

#include <Arduino.h>
#include <ESP32Servo.h>

#include "DeviceStateManager.h"
#include "app_config.h"

class ActuatorManager {
 public:
  void begin();
  void update(MachineState state, const SensorReadings& readings, uint32_t nowMs);
  bool motorOn() const;
  uint8_t valvePercent() const;
  bool alarmActive() const;
  bool autoCooling() const;
  bool outputsOk() const;

 private:
  Servo valveServo_;
  MachineState currentState_ = MachineState::Boot;
  bool motorOn_ = false;
  uint8_t valvePercent_ = 0;
  bool alarmActive_ = false;
  bool autoCooling_ = false;
  bool relayVerified_ = false;
  bool valveVerified_ = false;
  bool outputsOk_ = false;
  bool outputFaultLogged_ = false;
  uint32_t lastBeepMs_ = 0;
};
