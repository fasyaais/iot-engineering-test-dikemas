#include "ActuatorManager.h"

void ActuatorManager::begin() {
  pinMode(Pins::RelayMotor, OUTPUT);
  pinMode(Pins::Buzzer, OUTPUT);
  pinMode(Pins::LedGreen, OUTPUT);
  pinMode(Pins::LedYellow, OUTPUT);
  pinMode(Pins::LedRed, OUTPUT);

  digitalWrite(Pins::RelayMotor, LOW);
  digitalWrite(Pins::Buzzer, LOW);
  digitalWrite(Pins::LedGreen, LOW);
  digitalWrite(Pins::LedYellow, LOW);
  digitalWrite(Pins::LedRed, LOW);

  valveServo_.setPeriodHertz(50);
  valveServo_.attach(Pins::ServoValve, 500, 2400);
  valveServo_.write(0);

  currentState_ = MachineState::Boot;
  motorOn_ = false;
  valvePercent_ = 0;
  alarmActive_ = false;
  autoCooling_ = false;
  relayVerified_ = false;
  valveVerified_ = false;
  outputsOk_ = false;
  outputFaultLogged_ = false;
  lastBeepMs_ = 0;
}

void ActuatorManager::update(MachineState state, const SensorReadings& readings,
                             uint32_t nowMs) {
  currentState_ = state;

  if (state == MachineState::Boot || state == MachineState::Fault) {
    autoCooling_ = false;
  } else {
    bool aboveWarning =
        (readings.vibrationValid && readings.vibrationG >= kVibrationWarningG) ||
        (readings.currentValid && readings.currentA >= kCurrentWarningA);
    bool belowWarning =
        (!readings.vibrationValid || readings.vibrationG <= kVibrationWarningG * 0.9f) &&
        (!readings.currentValid || readings.currentA <= kCurrentWarningA * 0.9f);
    if (aboveWarning) {
      autoCooling_ = true;
    } else if (belowWarning) {
      autoCooling_ = false;
    }
  }

  bool motor = state == MachineState::Running;
  if (motor != motorOn_) {
    motorOn_ = motor;
    digitalWrite(Pins::RelayMotor, motorOn_ ? HIGH : LOW);
  }

  uint8_t valve = 0;
  if (state == MachineState::Running) {
    valve = 90;
  } else if (state == MachineState::Idle && autoCooling_) {
    valve = 90;
  }
  if (valve != valvePercent_) {
    valvePercent_ = valve;
    valveServo_.write(valvePercent_);
  }

  digitalWrite(Pins::LedGreen, state == MachineState::Idle ? HIGH : LOW);
  digitalWrite(Pins::LedYellow, state == MachineState::Running ? HIGH : LOW);
  digitalWrite(Pins::LedRed, state == MachineState::Fault ? HIGH : LOW);

  if (state == MachineState::Fault) {
    if (!alarmActive_) {
      alarmActive_ = true;
      lastBeepMs_ = 0;
    }
    if (nowMs - lastBeepMs_ >= 700) {
      lastBeepMs_ = nowMs;
      tone(Pins::Buzzer, 2000, 150);
    }
  } else if (alarmActive_) {
    alarmActive_ = false;
    noTone(Pins::Buzzer);
    digitalWrite(Pins::Buzzer, LOW);
  }

  bool relayLevelHigh = digitalRead(Pins::RelayMotor) == HIGH;
  relayVerified_ = relayLevelHigh == motorOn_;
  valveVerified_ = valveServo_.attached();
  outputsOk_ = relayVerified_ && valveVerified_;

  if (!outputsOk_) {
    motorOn_ = false;
    digitalWrite(Pins::RelayMotor, LOW);
    valvePercent_ = 0;
    valveServo_.write(0);
    if (!outputFaultLogged_) {
      Serial.printf("[ACTUATOR] verification failed relay=%d servo=%d\n", relayVerified_,
                    valveVerified_);
      outputFaultLogged_ = true;
    }
  } else {
    outputFaultLogged_ = false;
  }
}

bool ActuatorManager::motorOn() const { return motorOn_; }

uint8_t ActuatorManager::valvePercent() const { return valvePercent_; }

bool ActuatorManager::alarmActive() const { return alarmActive_; }

bool ActuatorManager::autoCooling() const { return autoCooling_; }

bool ActuatorManager::outputsOk() const { return outputsOk_; }
