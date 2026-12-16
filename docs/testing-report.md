# Laporan Pengujian

Tanggal eksekusi: **2026-12-16**. Lingkungan: Linux, Go 1.24, PlatformIO native test environment, PostgreSQL 16 (container lokal), backend berjalan di `:8080`.

## Ringkasan Hasil

| Suite | Perintah | Hasil |
|---|---|---|
| Backend unit test | `go test ./... -count=1` | Lulus (integration test di-skip tanpa env DB) |
| Backend unit + integration | `TEST_DATABASE_URL=... go test ./... -count=1 -v` | **Lulus semua** |
| Firmware state machine | `pio test -e native` | **12/12 lulus** dalam 2,81 detik |
| Frontend build | `cd frontend && npm run build` | **Lulus** (Vite 6.4.6, 19 modul) |
| Smoke test API | `GET /api/health`, `GET /api/machines` | Sehat, data mesin tersedia |

## Backend

### Perintah

```bash
cd backend
TEST_DATABASE_URL='postgres://iot:iot@localhost:5432/iot?sslmode=disable' go test ./... -count=1 -v
```

### Hasil per Paket

| Paket | Test | Status | Durasi |
|---|---|---|---|
| `iotbackend/database` | `TestServicesWithDatabase` | PASS | 0.35s |
| `iotbackend/features/commands` | `TestNormalizeCommand` | PASS | 0.00s |
| `iotbackend/features/telemetry` | `TestDecodePayload` | PASS | 0.00s |
| `iotbackend/features/telemetry` | `TestDecodePayloadRejectsMalformedPayload` | PASS | 0.00s |
| `iotbackend/features/telemetry` | `TestDeviceTime` | PASS | 0.00s |
| `iotbackend/mqtt` | `TestParseTopic` (6 subtest) | PASS | 0.00s |

Paket `cmd/server`, `config`, `events`, `health`, `machines`, dan `middleware` tidak memiliki file test.

Catatan: menjalankan `go test ./...` tanpa `TEST_DATABASE_URL` membuat `TestServicesWithDatabase` di-skip dengan pesan `TEST_DATABASE_URL not set; skipping database integration test`; test unit lainnya tetap lulus.

### Cakupan Test

- **Commands**: normalisasi allowlist `START/STOP/RESET` (case-insensitive, trim, menolak command tidak dikenal/injeksi).
- **Telemetry**: decoding payload valid dan penolakan payload malformed, `device_id` hilang, `device_status` hilang, serta konversi timestamp (`nil`, `0`, epoch detik ke UTC).
- **MQTT**: parsing topic `(site, machine, kind)` untuk topic valid, root dengan trailing slash, root salah, segmen kurang/lebih, dan segmen machine kosong.
- **Integration (`TestServicesWithDatabase`)** terhadap PostgreSQL nyata:
  - ingest telemetry idempotent (duplikat dengan sequence sama tetap 1 baris),
  - `machines` ter-upsert dengan `online`, `site`, `last_seen_at`, `last_snapshot`,
  - riwayat telemetry lengkap (termasuk field aktuator `valve_percent`, `alarm_status`, `outputs_ok`),
  - ingest event idempotent + event server,
  - create command (normalisasi `" start "` → `START`, publish ke topic benar),
  - ACK `EXECUTED` memperbarui status, `reported_state`, `acked_at`; ACK duplikat tidak mengubah status terminal,
  - command invalid ditolak `ErrInvalidCommand`,
  - offline timeout (`MarkStaleOffline`) dan penolakan command saat offline (`ErrMachineOffline`),
  - transisi availability online/offline dan deteksi `changed`.

## Firmware

### Perintah

```bash
cd firmware
~/.platformio/penv/bin/pio test -e native
```

### Hasil

```text
Processing test_state_manager in native environment
test/test_state_manager/test_main.cpp:228: test_boot_transitions_to_idle_with_valid_sensors   [PASSED]
test/test_state_manager/test_main.cpp:229: test_boot_waits_for_grace_then_faults_on_invalid_sensor [PASSED]
test/test_state_manager/test_main.cpp:230: test_start_and_stop_transitions [PASSED]
test/test_state_manager/test_main.cpp:231: test_start_rejected_when_warning_active [PASSED]
test/test_state_manager/test_main.cpp:232: test_critical_vibration_fault_requires_three_samples [PASSED]
test/test_state_manager/test_main.cpp:233: test_single_critical_sample_does_not_fault [PASSED]
test/test_state_manager/test_main.cpp:234: test_estop_is_immediate_and_reset_requires_release_and_recovery [PASSED]
test/test_state_manager/test_main.cpp:235: test_recovery_requires_values_below_warning [PASSED]
test/test_state_manager/test_main.cpp:236: test_remote_command_deduplicates_same_id [PASSED]
test/test_state_manager/test_main.cpp:237: test_remote_command_rejected_after_expiry [PASSED]
test/test_state_manager/test_main.cpp:238: test_reset_outside_fault_rejected [PASSED]
test/test_state_manager/test_main.cpp:239: test_sensor_fault_latches_after_debounce [PASSED]
================= 12 test cases: 12 succeeded in 00:00:02.812 =================
```

### Cakupan Test

- Boot ke `IDLE` saat sensor valid; grace boot 5 detik lalu `FAULT` cause `SENSOR_FAULT` bila sensor invalid.
- Transisi START/STOP; START ditolak saat warning aktif (`unsafe_conditions`).
- Fault getaran/arus memerlukan 3 sampel kritis berturut-turut; satu sampel kritis tidak memicu fault.
- E-stop langsung memicu `FAULT`; RESET ditolak saat e-stop aktif dan sebelum 5 sampel recovery normal.
- Recovery mensyaratkan nilai di bawah warning; berbeda dari nilai sekadar "tidak kritis".
- Remote command: dedupe `command_id` (`duplicate_command`) dan penolakan setelah TTL (`command_expired`).
- RESET di luar fault ditolak (`not_in_fault`).
- Fault sensor latch setelah debounce 3 sampel.

## Smoke Test API

Dijalankan terhadap backend dan PostgreSQL yang berjalan:

```bash
curl -s http://localhost:8080/api/health
# {"status":"ok","database":true,"mqttConnected":true}

curl -s http://localhost:8080/api/machines
# [{"id":"press-01","site":"plant-a","name":"press-01","online":false,
#   "lastSeenAt":"2026-12-16T11:46:05.792202Z",
#   "lastSnapshot":{...,"device_status":"FAULT","vibration":0.72,...}}]
```

## Keterbatasan dan Langkah Lanjut

- **Belum ada test otomatis** untuk `SensorManager`, `ActuatorManager`, `CommunicationManager`, `ErrorHandler`, handler HTTP Fiber, dashboard, dan skenario end-to-end Wokwi + broker MQTT. Verifikasi skenario tersebut masih manual mengikuti daftar demo di README.
- **Bukti screenshot E2E** belum tersedia: direktori `screenshots/` masih kosong.
- **Test hardware** tidak dapat dijalankan di environment native; `ActuatorManager`/`CommunicationManager`/`SensorManager` di-ignore pada env `native`.
- Rekomendasi: tambahkan test HTTP handler dengan `fiber/app.Test`, test unit untuk `ErrorHandler`, serta test integrasi dashboard/browser atau perekaman skenario Wokwi untuk demo.
