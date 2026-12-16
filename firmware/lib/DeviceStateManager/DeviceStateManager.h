#pragma once

#include <cstddef>
#include <cstdint>

enum class MachineState : uint8_t { Boot, Idle, Running, Fault };

enum class MachineCommandType : uint8_t { Start, Stop, Reset, Invalid };

enum FaultFlag : uint8_t {
  FaultNone = 0,
  FaultVibration = 1 << 0,
  FaultOvercurrent = 1 << 1,
  FaultSensor = 1 << 2,
  FaultEStop = 1 << 3,
};

constexpr float kVibrationWarningG = 0.40f;
constexpr float kVibrationCriticalG = 0.60f;
constexpr float kCurrentWarningA = 3.2f;
constexpr float kCurrentCriticalA = 4.0f;

constexpr uint32_t kBootGraceMs = 5000;
constexpr uint8_t kFaultDebounceSamples = 3;
constexpr uint8_t kRecoverySamples = 5;

struct SensorReadings {
  uint32_t sampleSeq = 0;
  float vibrationG = 0.0f;
  float currentA = 0.0f;
  bool vibrationValid = true;
  bool currentValid = true;
};

struct RemoteCommand {
  char id[40]{};
  MachineCommandType type = MachineCommandType::Invalid;
  uint32_t receivedAtMs = 0;
  uint32_t ttlMs = 0;
};

struct CommandResult {
  bool accepted;
  const char* reason;
};

class DeviceStateManager {
 public:
  void begin();
  void update(const SensorReadings& readings, bool estopActive, uint32_t nowMs);
  CommandResult handleAction(MachineCommandType type, const SensorReadings& readings,
                             bool estopActive, uint32_t nowMs);
  CommandResult handleRemoteCommand(const RemoteCommand& command, const SensorReadings& readings,
                                    bool estopActive, uint32_t nowMs);

  MachineState state() const;
  uint8_t faultMask() const;
  const char* stateName() const;
  const char* primaryFaultName() const;
  bool warningActive(const SensorReadings& readings) const;
  const char* primaryWarningName(const SensorReadings& readings) const;
  uint8_t recoveryProgress() const;
  uint8_t recoveryRequired() const;

 private:
  MachineState state_ = MachineState::Boot;
  uint8_t faultMask_ = FaultNone;
  uint32_t lastSampleSeq_ = 0;
  bool hasSample_ = false;
  uint8_t criticalStreak_ = 0;
  uint8_t recoveryStreak_ = 0;
  char recentCommandIds_[20][40]{};
  uint8_t recentCommandCount_ = 0;

  static bool sensorsValid(const SensorReadings& readings);
  static bool hasWarning(const SensorReadings& readings);
  static bool isNormal(const SensorReadings& readings);
  static uint8_t criticalBits(const SensorReadings& readings);

  bool isDuplicateCommand(const char* id) const;
  void rememberCommand(const char* id);
  CommandResult applyAction(MachineCommandType type, const SensorReadings& readings,
                            bool estopActive);
};
