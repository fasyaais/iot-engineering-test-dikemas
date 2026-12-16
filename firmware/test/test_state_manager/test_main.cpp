#include <unity.h>

#include <cstdio>

#include "DeviceStateManager.h"

namespace {

DeviceStateManager manager;

void resetManager() { manager.begin(); }

#define RUN_STATE_TEST(fn) \
  do {                     \
    resetManager();        \
    RUN_TEST(fn);          \
  } while (0)

SensorReadings normalReadings(uint32_t seq, float vibration = 0.2f, float current = 2.0f) {
  SensorReadings readings{};
  readings.sampleSeq = seq;
  readings.vibrationG = vibration;
  readings.currentA = current;
  readings.vibrationValid = true;
  readings.currentValid = true;
  return readings;
}

void bootToIdle() {
  manager.update(normalReadings(1), false, 100);
  TEST_ASSERT_EQUAL(MachineState::Idle, manager.state());
}

void test_boot_transitions_to_idle_with_valid_sensors() {
  manager.update(normalReadings(1), false, 100);
  TEST_ASSERT_EQUAL(MachineState::Idle, manager.state());
  TEST_ASSERT_EQUAL_STRING("IDLE", manager.stateName());
}

void test_boot_waits_for_grace_then_faults_on_invalid_sensor() {
  SensorReadings invalid = normalReadings(1);
  invalid.vibrationValid = false;
  manager.update(invalid, false, 0);
  TEST_ASSERT_EQUAL(MachineState::Boot, manager.state());

  invalid.sampleSeq = 2;
  manager.update(invalid, false, 1000);
  TEST_ASSERT_EQUAL(MachineState::Boot, manager.state());

  invalid.sampleSeq = 3;
  manager.update(invalid, false, kBootGraceMs);
  TEST_ASSERT_EQUAL(MachineState::Fault, manager.state());
  TEST_ASSERT_EQUAL_STRING("SENSOR_FAULT", manager.primaryFaultName());
}

void test_start_and_stop_transitions() {
  bootToIdle();

  CommandResult result = manager.handleAction(MachineCommandType::Start, normalReadings(2), false, 200);
  TEST_ASSERT_TRUE(result.accepted);
  TEST_ASSERT_EQUAL(MachineState::Running, manager.state());

  result = manager.handleAction(MachineCommandType::Stop, normalReadings(3), false, 300);
  TEST_ASSERT_TRUE(result.accepted);
  TEST_ASSERT_EQUAL(MachineState::Idle, manager.state());
}

void test_start_rejected_when_warning_active() {
  bootToIdle();
  SensorReadings warm = normalReadings(2, 0.45f);
  CommandResult result = manager.handleAction(MachineCommandType::Start, warm, false, 200);
  TEST_ASSERT_FALSE(result.accepted);
  TEST_ASSERT_EQUAL_STRING("unsafe_conditions", result.reason);
  TEST_ASSERT_EQUAL(MachineState::Idle, manager.state());
}

void test_critical_vibration_fault_requires_three_samples() {
  bootToIdle();
  manager.handleAction(MachineCommandType::Start, normalReadings(2), false, 200);

  manager.update(normalReadings(3, 0.9f), false, 500);
  TEST_ASSERT_EQUAL(MachineState::Running, manager.state());
  manager.update(normalReadings(4, 0.9f), false, 600);
  TEST_ASSERT_EQUAL(MachineState::Running, manager.state());

  manager.update(normalReadings(5, 0.9f), false, 700);
  TEST_ASSERT_EQUAL(MachineState::Fault, manager.state());
  TEST_ASSERT_EQUAL_STRING("VIBRATION", manager.primaryFaultName());
  TEST_ASSERT_TRUE((manager.faultMask() & FaultVibration) != 0);

  CommandResult result =
      manager.handleAction(MachineCommandType::Start, normalReadings(6), false, 800);
  TEST_ASSERT_FALSE(result.accepted);
  TEST_ASSERT_EQUAL_STRING("fault_latched", result.reason);
}

void test_single_critical_sample_does_not_fault() {
  bootToIdle();
  manager.handleAction(MachineCommandType::Start, normalReadings(2), false, 200);
  manager.update(normalReadings(3, 0.9f), false, 500);
  manager.update(normalReadings(4), false, 600);
  TEST_ASSERT_EQUAL(MachineState::Running, manager.state());
}

void test_estop_is_immediate_and_reset_requires_release_and_recovery() {
  bootToIdle();
  manager.handleAction(MachineCommandType::Start, normalReadings(2), false, 200);

  manager.update(normalReadings(2), true, 250);
  TEST_ASSERT_EQUAL(MachineState::Fault, manager.state());
  TEST_ASSERT_EQUAL_STRING("EMERGENCY_STOP", manager.primaryFaultName());

  CommandResult reset =
      manager.handleAction(MachineCommandType::Reset, normalReadings(2), true, 300);
  TEST_ASSERT_FALSE(reset.accepted);
  TEST_ASSERT_EQUAL_STRING("emergency_stop_active", reset.reason);

  SensorReadings readings = normalReadings(3);
  for (uint32_t i = 0; i < kRecoverySamples - 1; i++) {
    readings.sampleSeq = 3 + i;
    manager.update(readings, false, 400 + i * 100);
  }
  reset = manager.handleAction(MachineCommandType::Reset, readings, false, 900);
  TEST_ASSERT_FALSE(reset.accepted);
  TEST_ASSERT_EQUAL_STRING("conditions_not_normal", reset.reason);

  readings.sampleSeq++;
  manager.update(readings, false, 1000);
  reset = manager.handleAction(MachineCommandType::Reset, readings, false, 1100);
  TEST_ASSERT_TRUE(reset.accepted);
  TEST_ASSERT_EQUAL(MachineState::Idle, manager.state());
  TEST_ASSERT_EQUAL(FaultNone, manager.faultMask());
}

void test_recovery_requires_values_below_warning() {
  bootToIdle();
  manager.handleAction(MachineCommandType::Start, normalReadings(2), false, 200);
  for (uint32_t i = 0; i < kFaultDebounceSamples; i++) {
    manager.update(normalReadings(3 + i, 0.9f), false, 500 + i * 100);
  }
  TEST_ASSERT_EQUAL(MachineState::Fault, manager.state());

  SensorReadings warm = normalReadings(10, 0.45f);
  for (uint32_t i = 0; i < kRecoverySamples + 2; i++) {
    warm.sampleSeq = 10 + i;
    manager.update(warm, false, 1000 + i * 100);
  }
  CommandResult reset = manager.handleAction(MachineCommandType::Reset, warm, false, 2000);
  TEST_ASSERT_FALSE(reset.accepted);
  TEST_ASSERT_EQUAL_STRING("conditions_not_normal", reset.reason);

  SensorReadings cool = normalReadings(30, 0.2f);
  for (uint32_t i = 0; i < kRecoverySamples; i++) {
    cool.sampleSeq = 30 + i;
    manager.update(cool, false, 3000 + i * 100);
  }
  reset = manager.handleAction(MachineCommandType::Reset, cool, false, 4000);
  TEST_ASSERT_TRUE(reset.accepted);
  TEST_ASSERT_EQUAL(MachineState::Idle, manager.state());
}

void test_remote_command_deduplicates_same_id() {
  bootToIdle();

  RemoteCommand command{};
  snprintf(command.id, sizeof(command.id), "cmd-1");
  command.type = MachineCommandType::Start;
  command.receivedAtMs = 100;
  command.ttlMs = 5000;

  CommandResult result =
      manager.handleRemoteCommand(command, normalReadings(2), false, 200);
  TEST_ASSERT_TRUE(result.accepted);
  TEST_ASSERT_EQUAL(MachineState::Running, manager.state());

  result = manager.handleRemoteCommand(command, normalReadings(3), false, 300);
  TEST_ASSERT_FALSE(result.accepted);
  TEST_ASSERT_EQUAL_STRING("duplicate_command", result.reason);
  TEST_ASSERT_EQUAL(MachineState::Running, manager.state());
}

void test_remote_command_rejected_after_expiry() {
  bootToIdle();
  manager.handleAction(MachineCommandType::Start, normalReadings(2), false, 200);

  RemoteCommand command{};
  snprintf(command.id, sizeof(command.id), "cmd-expired");
  command.type = MachineCommandType::Stop;
  command.receivedAtMs = 1000;
  command.ttlMs = 1000;

  CommandResult result =
      manager.handleRemoteCommand(command, normalReadings(3), false, 2500);
  TEST_ASSERT_FALSE(result.accepted);
  TEST_ASSERT_EQUAL_STRING("command_expired", result.reason);
  TEST_ASSERT_EQUAL(MachineState::Running, manager.state());
}

void test_reset_outside_fault_rejected() {
  bootToIdle();
  CommandResult result =
      manager.handleAction(MachineCommandType::Reset, normalReadings(2), false, 200);
  TEST_ASSERT_FALSE(result.accepted);
  TEST_ASSERT_EQUAL_STRING("not_in_fault", result.reason);
}

void test_sensor_fault_latches_after_debounce() {
  bootToIdle();
  SensorReadings invalid = normalReadings(2);
  invalid.vibrationValid = false;
  manager.update(invalid, false, 500);
  invalid.sampleSeq = 3;
  manager.update(invalid, false, 600);
  TEST_ASSERT_EQUAL(MachineState::Idle, manager.state());
  invalid.sampleSeq = 4;
  manager.update(invalid, false, 700);
  TEST_ASSERT_EQUAL(MachineState::Fault, manager.state());
  TEST_ASSERT_TRUE((manager.faultMask() & FaultSensor) != 0);
}

}  // namespace

int main(int, char**) {
  UNITY_BEGIN();
  RUN_STATE_TEST(test_boot_transitions_to_idle_with_valid_sensors);
  RUN_STATE_TEST(test_boot_waits_for_grace_then_faults_on_invalid_sensor);
  RUN_STATE_TEST(test_start_and_stop_transitions);
  RUN_STATE_TEST(test_start_rejected_when_warning_active);
  RUN_STATE_TEST(test_critical_vibration_fault_requires_three_samples);
  RUN_STATE_TEST(test_single_critical_sample_does_not_fault);
  RUN_STATE_TEST(test_estop_is_immediate_and_reset_requires_release_and_recovery);
  RUN_STATE_TEST(test_recovery_requires_values_below_warning);
  RUN_STATE_TEST(test_remote_command_deduplicates_same_id);
  RUN_STATE_TEST(test_remote_command_rejected_after_expiry);
  RUN_STATE_TEST(test_reset_outside_fault_rejected);
  RUN_STATE_TEST(test_sensor_fault_latches_after_debounce);
  UNITY_END();
}
