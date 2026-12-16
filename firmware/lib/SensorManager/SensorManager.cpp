#include "SensorManager.h"

#include <cmath>

namespace {

bool isDue(uint32_t nowMs, uint32_t nextMs) {
  return static_cast<int32_t>(nowMs - nextMs) >= 0;
}

bool inRange(float value, float minValue, float maxValue) {
  return std::isfinite(value) && value >= minValue && value <= maxValue;
}

}  // namespace

void SensorManager::begin() {
  pinMode(Pins::PotVibration, INPUT);
  pinMode(Pins::PotCurrent, INPUT);
  analogReadResolution(12);

  readings_ = SensorReadings{};
  readings_.vibrationValid = false;
  readings_.currentValid = false;

  nextSampleMs_ = 0;
  filterInitialized_ = false;
  vibrationFilter_ = 0.0f;
  currentFilter_ = 0.0f;
}

void SensorManager::update(uint32_t nowMs) {
  if (!isDue(nowMs, nextSampleMs_)) return;
  nextSampleMs_ = nowMs + kSensorIntervalMs;

  int rawVibration = analogRead(Pins::PotVibration);
  int rawCurrent = analogRead(Pins::PotCurrent);
  if (rawVibration < 0 || rawVibration > 4095 || rawCurrent < 0 || rawCurrent > 4095) {
    readings_.vibrationValid = false;
    readings_.currentValid = false;
  } else {
    float vibration = (static_cast<float>(rawVibration) / 4095.0f) * 1.0f;
    float current = (static_cast<float>(rawCurrent) / 4095.0f) * 5.0f;
    if (!filterInitialized_) {
      vibrationFilter_ = vibration;
      currentFilter_ = current;
      filterInitialized_ = true;
    } else {
      vibrationFilter_ = 0.5f * vibrationFilter_ + 0.5f * vibration;
      currentFilter_ = 0.5f * currentFilter_ + 0.5f * current;
    }
    readings_.vibrationG = vibrationFilter_;
    readings_.currentA = currentFilter_;
    readings_.vibrationValid = inRange(vibrationFilter_, 0.0f, 1.0f);
    readings_.currentValid = inRange(currentFilter_, 0.0f, 5.0f);
  }

  readings_.sampleSeq++;
}

const SensorReadings& SensorManager::readings() const { return readings_; }
