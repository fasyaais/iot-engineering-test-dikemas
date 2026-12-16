#include "DeviceStateManager.h"

#include <cstring>

void DeviceStateManager::begin() {
  state_ = MachineState::Boot;
  faultMask_ = FaultNone;
  lastSampleSeq_ = 0;
  hasSample_ = false;
  criticalStreak_ = 0;
  recoveryStreak_ = 0;
  recentCommandCount_ = 0;
  memset(recentCommandIds_, 0, sizeof(recentCommandIds_));
}

bool DeviceStateManager::sensorsValid(const SensorReadings& readings) {
  return readings.vibrationValid && readings.currentValid;
}

bool DeviceStateManager::hasWarning(const SensorReadings& readings) {
  if (!sensorsValid(readings)) return false;
  return readings.vibrationG >= kVibrationWarningG || readings.currentA >= kCurrentWarningA;
}

bool DeviceStateManager::isNormal(const SensorReadings& readings) {
  if (!sensorsValid(readings)) return false;
  return readings.vibrationG < kVibrationWarningG && readings.currentA < kCurrentWarningA;
}

uint8_t DeviceStateManager::criticalBits(const SensorReadings& readings) {
  uint8_t bits = FaultNone;
  if (!readings.vibrationValid) {
    bits |= FaultSensor;
  } else if (readings.vibrationG >= kVibrationCriticalG) {
    bits |= FaultVibration;
  }
  if (!readings.currentValid) {
    bits |= FaultSensor;
  } else if (readings.currentA >= kCurrentCriticalA) {
    bits |= FaultOvercurrent;
  }
  return bits;
}

void DeviceStateManager::update(const SensorReadings& readings, bool estopActive, uint32_t nowMs) {
  bool newSample = !hasSample_ || readings.sampleSeq != lastSampleSeq_;
  if (newSample) {
    lastSampleSeq_ = readings.sampleSeq;
    hasSample_ = true;
  }

  if (estopActive) {
    faultMask_ |= FaultEStop;
    state_ = MachineState::Fault;
    criticalStreak_ = 0;
    recoveryStreak_ = 0;
    return;
  }

  if (state_ == MachineState::Boot) {
    if (sensorsValid(readings)) {
      state_ = MachineState::Idle;
      criticalStreak_ = 0;
      recoveryStreak_ = 0;
    } else if (nowMs >= kBootGraceMs) {
      faultMask_ |= FaultSensor;
      state_ = MachineState::Fault;
      criticalStreak_ = 0;
      recoveryStreak_ = 0;
    }
    return;
  }

  if (state_ == MachineState::Fault) {
    if (newSample) {
      if (isNormal(readings)) {
        if (recoveryStreak_ < 255) recoveryStreak_++;
      } else {
        recoveryStreak_ = 0;
      }
    }
    return;
  }

  if (newSample) {
    uint8_t bits = criticalBits(readings);
    if (bits != FaultNone) {
      if (criticalStreak_ < 255) criticalStreak_++;
      if (criticalStreak_ >= kFaultDebounceSamples) {
        faultMask_ |= bits;
        state_ = MachineState::Fault;
        criticalStreak_ = 0;
        recoveryStreak_ = 0;
        return;
      }
    } else {
      criticalStreak_ = 0;
    }
  }
}

CommandResult DeviceStateManager::handleAction(MachineCommandType type,
                                               const SensorReadings& readings, bool estopActive,
                                               uint32_t nowMs) {
  (void)nowMs;
  if (type == MachineCommandType::Invalid) return {false, "unknown_command"};

  if (type == MachineCommandType::Start) {
    if (state_ == MachineState::Fault) return {false, "fault_latched"};
    if (state_ == MachineState::Boot) return {false, "not_ready"};
    if (state_ == MachineState::Running) return {false, "already_running"};
    if (estopActive) return {false, "emergency_stop_active"};
    if (!sensorsValid(readings) || hasWarning(readings)) return {false, "unsafe_conditions"};
    state_ = MachineState::Running;
    criticalStreak_ = 0;
    return {true, "started"};
  }

  if (type == MachineCommandType::Stop) {
    if (state_ == MachineState::Fault) return {false, "fault_latched"};
    if (state_ == MachineState::Boot) return {false, "not_ready"};
    if (state_ != MachineState::Running) return {false, "not_running"};
    state_ = MachineState::Idle;
    return {true, "stopped"};
  }

  if (type == MachineCommandType::Reset) {
    if (state_ != MachineState::Fault) return {false, "not_in_fault"};
    if (estopActive) return {false, "emergency_stop_active"};
    if (!isNormal(readings)) return {false, "conditions_not_normal"};
    if (recoveryStreak_ < kRecoverySamples) return {false, "conditions_not_normal"};
    state_ = MachineState::Idle;
    faultMask_ = FaultNone;
    criticalStreak_ = 0;
    recoveryStreak_ = 0;
    return {true, "reset_completed"};
  }

  return {false, "unknown_command"};
}

CommandResult DeviceStateManager::handleRemoteCommand(const RemoteCommand& command,
                                                      const SensorReadings& readings,
                                                      bool estopActive, uint32_t nowMs) {
  if (command.type == MachineCommandType::Invalid) return {false, "unknown_command"};
  if (command.id[0] == '\0') return {false, "missing_command_id"};
  if (isDuplicateCommand(command.id)) return {false, "duplicate_command"};

  uint32_t age = nowMs - command.receivedAtMs;
  if (age > command.ttlMs) {
    rememberCommand(command.id);
    return {false, "command_expired"};
  }

  CommandResult result = handleAction(command.type, readings, estopActive, nowMs);
  rememberCommand(command.id);
  return result;
}

bool DeviceStateManager::isDuplicateCommand(const char* id) const {
  for (uint8_t i = 0; i < recentCommandCount_; i++) {
    if (strncmp(recentCommandIds_[i], id, sizeof(recentCommandIds_[i])) == 0) return true;
  }
  return false;
}

void DeviceStateManager::rememberCommand(const char* id) {
  if (recentCommandCount_ < 20) {
    strncpy(recentCommandIds_[recentCommandCount_], id, 39);
    recentCommandIds_[recentCommandCount_][39] = '\0';
    recentCommandCount_++;
    return;
  }
  memmove(recentCommandIds_[0], recentCommandIds_[1], sizeof(recentCommandIds_[0]) * 19);
  strncpy(recentCommandIds_[19], id, 39);
  recentCommandIds_[19][39] = '\0';
}

MachineState DeviceStateManager::state() const { return state_; }

uint8_t DeviceStateManager::faultMask() const { return faultMask_; }

const char* DeviceStateManager::stateName() const {
  switch (state_) {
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

const char* DeviceStateManager::primaryFaultName() const {
  if (faultMask_ & FaultEStop) return "EMERGENCY_STOP";
  if (faultMask_ & FaultSensor) return "SENSOR_FAULT";
  if (faultMask_ & FaultVibration) return "VIBRATION";
  if (faultMask_ & FaultOvercurrent) return "OVERCURRENT";
  return "NONE";
}

bool DeviceStateManager::warningActive(const SensorReadings& readings) const {
  return hasWarning(readings);
}

const char* DeviceStateManager::primaryWarningName(const SensorReadings& readings) const {
  if (!sensorsValid(readings)) return "NONE";
  if (readings.vibrationG >= kVibrationWarningG) return "HIGH_VIBRATION";
  if (readings.currentA >= kCurrentWarningA) return "HIGH_CURRENT";
  return "NONE";
}

uint8_t DeviceStateManager::recoveryProgress() const { return recoveryStreak_; }

uint8_t DeviceStateManager::recoveryRequired() const { return kRecoverySamples; }
