# Monitoring & Kontrol Mesin Produksi Terpusat

Sistem monitoring dan kontrol mesin produksi berbasis IoT untuk skenario manufaktur: perangkat ESP32-S3 (PlatformIO + Wokwi), backend Go Fiber + PostgreSQL + MQTT, serta dashboard operator (Vue 3 dan dashboard static). Fokus utamanya adalah **safety loop berjalan lokal di perangkat dan tidak bergantung pada jaringan**.

---

## 1. Diagram Arsitektur Sistem dan Diagram Wiring

### 1.1 Arsitektur Sistem

```mermaid
flowchart LR
    subgraph DEVICE["ESP32-S3 / Wokwi — press-01"]
        VIB["Potensiometer getaran<br/>ADC GPIO1"]
        CUR["Potensiometer arus<br/>ADC GPIO2"]
        BTN["Tombol START / STOP / RESET"]
        ESTOP["E-stop"]
        SM["DeviceStateManager<br/>BOOT / IDLE / RUNNING / FAULT"]
        ACT["ActuatorManager<br/>auto valve + verifikasi output"]
        RELAY["Relay motor<br/>GPIO15"]
        SERVO["Servo valve<br/>GPIO7"]
        ALARM["Buzzer + LED"]
        OLED["OLED SSD1306<br/>I2C display"]
        COMM["CommunicationManager<br/>WiFi + MQTT"]

        VIB --> SM
        CUR --> SM
        BTN --> SM
        ESTOP --> SM
        SM --> ACT
        ACT --> RELAY
        ACT --> SERVO
        ACT --> ALARM
        SM --> COMM
        SM --> OLED
    end

    BROKER["MQTT Broker<br/>TLS :8883"]

    subgraph BACKEND["Backend Go Fiber"]
        MQTT["mqtt.Client<br/>paho"]
        API["Fiber HTTP API"]
        SVC["Feature services<br/>machines · telemetry · events · commands"]
        SWEEP["Offline sweeper"]
        DB[("PostgreSQL")]

        MQTT --> SVC
        SWEEP --> SVC
        SVC --> DB
        API --> SVC
    end

    STATIC["Dashboard static<br/>dashboard/"]
    VUE["Dashboard Vue 3<br/>frontend/"]

    COMM <-->|"telemetry, event, ack<br/>availability retained + LWT<br/>command (sub)"| BROKER
    BROKER <-->|"subscribe telemetry/event/ack/availability<br/>publish command (QoS1)"| MQTT
    STATIC -->|"GET /api"| API
    VUE -->|"GET/POST /api"| API
```

| Komponen | Teknologi | Tanggung jawab |
|---|---|---|
| Firmware perangkat | C++ / PlatformIO / Arduino framework (ESP32-S3) | Akuisisi sensor, state machine safety, aktuator, UI lokal (OLED, tombol), MQTT publish langsung |
| Broker MQTT | MQTT 3.1.1/5 (publik, EMQX, atau Mosquitto lokal) | Transport telemetry, event, availability, command, ACK |
| Backend | Go 1.24, Fiber v2, pgx v5, paho.mqtt.golang | Ingest MQTT, validasi & persistensi, API REST, orkestrasi command, sweeper |
| Database | PostgreSQL 16 | `machines`, `telemetry`, `events`, `commands`, `schema_migrations` |
| Dashboard | Vue 3 + Vite (`frontend/`); versi statis di `dashboard/` | Monitoring real-time via WebSocket `/api/ws`, kontrol START/STOP/RESET, riwayat dan grafik |

Prinsip yang diterapkan:

- Perintah jarak jauh hanya **request**; validasi akhir (safety, e-stop, kondisi sensor, expiry, duplikasi) tetap di perangkat.
- Offline hanya memutus komunikasi, bukan mengubah state mesin. Tombol lokal tetap bekerja dan safety tetap aktif.
- Fault adalah **latch**: masuk `FAULT` harus lewat `RESET` setelah e-stop dilepas dan sensor normal.
- Telemetry/event memiliki ID/sequence untuk idempotensi di server; command memiliki `command_id` untuk dedupe di perangkat.

### 1.2 Diagram Wiring

Board: **ESP32-S3 DevKitC-1** (diagram: `firmware/diagram.json`, konstanta pin: `firmware/include/app_config.h`).

```mermaid
flowchart LR
    subgraph ESP["ESP32-S3 DevKitC-1"]
        G1["GPIO1 (ADC1)"]
        G2["GPIO2 (ADC1)"]
        G7["GPIO7 (PWM)"]
        G8["GPIO8 (I2C SDA)"]
        G9["GPIO9 (I2C SCL)"]
        G10["GPIO10 (START)"]
        G11["GPIO11 (STOP)"]
        G12["GPIO12 (RESET)"]
        G13["GPIO13 (E-STOP)"]
        G14["GPIO14 (SIM UPLINK)"]
        G15["GPIO15 (Relay)"]
        G16["GPIO16 (Buzzer)"]
        G17["GPIO17 (LED IDLE)"]
        G18["GPIO18 (LED RUNNING)"]
        G21["GPIO21 (LED FAULT)"]
    end

    POTV["Potensiometer getaran 0..1 g"] --> G1
    POTC["Potensiometer arus 0..5 A"] --> G2
    SERVO["Servo valve pendingin"] --> G7
    OLED["OLED SSD1306 0x3C"] <--> G8
    OLED <--> G9
    BTN1["Pushbutton START"] --> G10
    BTN2["Pushbutton STOP"] --> G11
    BTN3["Pushbutton RESET"] --> G12
    ESTOP["Slide switch E-STOP"] --> G13
    UPL["Slide switch SIM UPLINK LOSS"] --> G14
    RELAY["Relay motor (pnp)"] --> G15
    BUZ["Buzzer piezo"] --> G16
    L1["LED hijau IDLE"] --> G17
    L2["LED kuning RUNNING"] --> G18
    L3["LED merah FAULT"] --> G21
```

| Fungsi | GPIO | Mode / Konfigurasi | Catatan |
|---|---|---|---|
| Potensiometer getaran `SIG` | 1 | ADC1 12-bit | Skala 0..1 g (raw 0..4095) |
| Potensiometer arus `SIG` | 2 | ADC1 12-bit | Skala 0..5 A (raw 0..4095) |
| Tombol START | 10 | `INPUT_PULLUP`, active-low | Debounce 35 ms, hotkey Wokwi `s` |
| Tombol STOP | 11 | `INPUT_PULLUP`, active-low | Debounce 35 ms, hotkey Wokwi `t` |
| Tombol RESET | 12 | `INPUT_PULLUP`, active-low | Debounce 35 ms, hotkey Wokwi `r` |
| Saklar E-STOP | 13 | `INPUT_PULLUP`, active-low | Kiri = terhubung GND = e-stop aktif; kanan = aman |
| Saklar SIM UPLINK LOSS | 14 | `INPUT_PULLUP`, active-low | Kiri = simulasi uplink putus; kanan = normal |
| Relay motor `IN` | 15 | Digital output | Modul relay `pnp`: HIGH = COM–NO = motor ON |
| Buzzer | 16 | Digital output / `tone()` | Piezo, beep 2000 Hz 150 ms tiap 700 ms saat `FAULT` |
| LED IDLE (hijau) | 17 | Digital output | HIGH saat state `IDLE` |
| LED RUNNING (kuning) | 18 | Digital output | HIGH saat state `RUNNING` |
| LED FAULT (merah) | 21 | Digital output | HIGH saat state `FAULT` |
| Servo valve pendingin | 7 | PWM (50 Hz, 500–2400 µs) | 0° tertutup, 90° terbuka |
| OLED SSD1306 `SDA` | 8 | I2C | Alamat `0x3C` |
| OLED SSD1306 `SCL` | 9 | I2C | — |

Catatan wiring detail:

- **OLED**: VCC ke `3V3.1`, GND ke `GND.1`, SDA GPIO 8, SCL GPIO 9; inisialisasi `Wire.begin(Pins::OledSda, Pins::OledScl)`.
- **Potensiometer**: VCC ke `3V3.1`, GND ke `GND.1`, SIG ke GPIO 1/2. Dibaca filter EMA 0,5 setiap 500 ms.
- **Tombol/saklar**: terminal 1 ke GPIO, terminal 2 ke GND; idle = HIGH karena `INPUT_PULLUP`.
- **Relay**: VCC `3V3.2`, GND `GND.3`, IN GPIO 15, COM `3V3.2`, NO → resistor 220 Ω (`rMotor`) → LED MOTOR anode, katode ke `GND.4`. Modul diset `transistor: "pnp"`.
- **Servo**: `V+` ke `5V`, GND ke `GND.3`, PWM GPIO 7. Terbuka saat `RUNNING`, atau saat `IDLE` dengan getaran ≥ 0.40 g / arus ≥ 3.2 A (auto-cooling); tertutup pada `FAULT`/`BOOT` atau nilai ≤ 90% ambang warning.
- **Buzzer**: pin 2 → GPIO 16, pin 1 → `GND.2`.
- **LED**: anode ke GPIO 17/18/21, katode → 220 Ω → `GND.3`/`GND.4`.

Catatan simulasi Wokwi:

- `firmware/wokwi.toml` menunjuk ke `.pio/build/esp32-s3-devkitm-1/firmware.bin` dan `.elf`; build dulu sebelum menjalankan simulator.
- Semua tegangan logika memakai 3V3 kecuali servo `V+` (5V).
- Pin GND berbeda (`GND.1`..`GND.4`) tetap satu net melalui board.

---

## 2. Flowchart Firmware dan Struktur Folder Proyek

### 2.1 Flowchart Firmware

```mermaid
flowchart TD
    A[setup: begin] --> B[ActuatorManager::begin<br/>paksa output aman]
    B --> C[Inisialisasi sensor, OLED,<br/>CommunicationManager task]
    C --> D[loop kooperatif delay 5 ms]
    D --> E[Baca sensor ADC non-blocking<br/>filter EMA 500 ms]
    E --> F[DeviceStateManager::update<br/>safety + transisi state]
    F --> G[Scan tombol lokal<br/>START / STOP / RESET debounce 35 ms]
    G --> H{Ada command<br/>dari queue RX?}
    H -->|Ya| I[handleRemoteCommand<br/>cek device_id, dupe command_id, TTL 10 s,<br/>validasi safety]
    H -->|Tidak| J
    I --> J[AktuatorManager::apply<br/>relay motor, servo valve, buzzer, LED]
    J --> K[Verifikasi output<br/>relay level + attach servo<br/>outputs_ok]
    K --> L{Telemetry<br/>interval 2000 ms?}
    L -->|Ya| M[Publish telemetry / event / ACK<br/>jika MQTT aktif; jika putus dibuang]
    L -->|Tidak| N{OLED<br/>interval 300 ms?}
    M --> N
    N -->|Ya| O[Render OLED: state, metrik,<br/>safety, NET status]
    N -->|Tidak| D
    O --> D
```

State machine `DeviceStateManager`:

```mermaid
stateDiagram-v2
    [*] --> BOOT
    BOOT --> IDLE: semua sensor valid
    BOOT --> FAULT: grace 5 detik, sensor invalid

    IDLE --> RUNNING: START (e-stop aman, sensor valid, tanpa warning)
    RUNNING --> IDLE: STOP

    IDLE --> FAULT: e-stop / nilai kritis 3 sampel / sensor invalid
    RUNNING --> FAULT: e-stop / nilai kritis 3 sampel / sensor invalid
    FAULT --> IDLE: RESET + e-stop dilepas + nilai normal 5 sampel
```

| Transisi | Syarat |
|---|---|
| `BOOT -> IDLE` | Semua sensor safety valid; grace boot 5 detik bila sensor belum siap |
| `BOOT/IDLE/RUNNING -> FAULT` | E-stop aktif (langsung), nilai kritis 3 sampel berturut-turut, atau sensor invalid setelah debounce |
| `IDLE -> RUNNING` | START lokal/remote, e-stop tidak aktif, sensor valid, tidak ada warning |
| `RUNNING -> IDLE` | STOP lokal/remote |
| `FAULT -> IDLE` | RESET hanya setelah e-stop dilepas dan nilai normal (< warning) selama 5 sampel berturut-turut |

Ambang tetap (compile-time di `DeviceStateManager.h`):

| Metrik | Warning | Kritis |
|---|---|---|
| Getaran | ≥ 0.40 g | ≥ 0.60 g |
| Arus | ≥ 3.2 A | ≥ 4.0 A |

Model eksekusi firmware:

- **Loop utama (`loop`)**: kooperatif, `delay(5)`; menjalankan sensor, state machine, tombol, command queue, event, aktuator, telemetry 2 detik, dan OLED 300 ms.
- **Task jaringan (FreeRTOS)**: terpisah di core 0, menangani WiFi, NTP, koneksi/reconnect MQTT dengan backoff hingga 30 detik, subscribe command, dan publish langsung. Loop safety tidak pernah menunggu jaringan.
- **Komunikasi antarkonteks**: queue RX (8 command) dan flag `volatile` untuk status koneksi.

### 2.2 Struktur Folder Proyek

```text
.
├── backend/
│   ├── cmd/
│   │   ├── server/                 entrypoint Fiber: wiring, middleware, static dashboard
│   │   └── mqtt/                   entrypoint MQTT (jika dijalankan terpisah)
│   ├── config/config.go            pemuatan env
│   ├── database/
│   │   ├── db.go                   pgx pool + runner migration embedded
│   │   ├── integration_test.go     test integrasi PostgreSQL
│   │   └── migrations/
│   │       ├── 001_init.sql
│   │       ├── 002_flat_payload.sql
│   │       ├── 003_actuator_status.sql
│   │       └── 004_remove_environment.sql
│   ├── features/                   layout feature-first
│   │   ├── health/                 struct, service, handler, route
│   │   ├── machines/               struct, repository, service, handler, route, sweeper
│   │   ├── telemetry/              struct, repository, service, handler, route, mqtt
│   │   ├── events/                 struct, repository, service, handler, route, mqtt
│   │   ├── commands/               struct, repository, service, handler, route, mqtt, sweeper
│   │   ├── sensor/                 fitur sensor
│   │   ├── actuator/               fitur aktuator
│   │   ├── command/                fitur command
│   │   ├── device/                 fitur device
│   │   ├── auth/                   fitur auth
│   │   └── realtime/               fitur realtime
│   ├── mqtt/client.go              paho client, subscribe wildcard, publish, parse topic
│   ├── middleware/requestid.go     X-Request-ID propagation
│   ├── docker/                     Dockerfile, mosquitto.conf, aset docker
│   └── go.mod / go.sum
├── dashboard/                      dashboard static (index.html, style.css, app.js)
├── frontend/                       Vue 3 + Vite
│   ├── src/
│   │   ├── api/client.js           fetch wrapper + timeout/error handling
│   │   ├── components/             CommandControls, CommandList, EventList,
│   │   │                           MetricCard, MetricCharts, UplinkBadge
│   │   ├── composables/useMonitor.js
│   │   ├── lib/labels.js
│   │   ├── App.vue, main.js, style.css
│   ├── Dockerfile, nginx.conf, vite.config.js
│   └── package.json
├── firmware/
│   ├── platformio.ini              env ESP32-S3 + env native untuk unit test
│   ├── wokwi.toml, diagram.json    konfigurasi dan rangkaian Wokwi
│   ├── include/app_config.h        pin, topic, interval, default broker
│   ├── lib/
│   │   ├── ConfigurationManager/   konfigurasi runtime + topic helper
│   │   ├── SensorManager/          ADC getaran/arus, filter EMA, validasi
│   │   ├── DeviceStateManager/     state machine murni C++ (dapat diuji di host)
│   │   ├── ActuatorManager/        relay motor, servo valve, buzzer, LED
│   │   ├── ErrorHandler/           event fault/warning
│   │   └── CommunicationManager/   WiFi/MQTT task FreeRTOS, command/ACK, publish
│   ├── src/main.cpp                loop kooperatif + OLED + tombol + command
│   └── test/test_state_manager/    unit test Unity
├── docs/
│   ├── architecture.md
│   ├── wiring.md
│   ├── api.md
│   └── testing-report.md
├── screenshots/                    bukti demo
├── docker-compose.yml
└── .env.example
```

Setiap fitur backend berada di `backend/features/<nama>/` dengan pemisahan peran yang konsisten: `struct.go`, `repository.go`, `service.go`, `handler.go`, `route.go`, serta `mqtt.go`/`sweeper.go` bila diperlukan. Alur dependency: `handler -> service -> repository -> pgxpool`.

---

## 3. Penjelasan Protokol Komunikasi dan Dokumentasi API

### 3.1 Kontrak MQTT

Root topic default: `factory/fasyaais-demo9a3f` (backend `MQTT_TOPIC_ROOT`, firmware `APP_TOPIC_ROOT`). Pola lengkap:

```text
<root>/<site>/<machine>/telemetry
<root>/<site>/<machine>/event
<root>/<site>/<machine>/availability
<root>/<site>/<machine>/command
<root>/<site>/<machine>/ack
```

Backend men-subscribe wildcard `<root>/+/+/telemetry`, `event`, `ack`, `availability` dengan QoS 1. Topic di luar root atau dengan jumlah segmen selain 3 diabaikan.

#### Telemetry (device → server)

```json
{
  "device_id": "press-01",
  "timestamp": 1797420000,
  "sequence": 12,
  "vibration": 0.21,
  "current": 2.31,
  "motor_status": true,
  "relay_status": true,
  "valve_percent": 90,
  "alarm_status": false,
  "outputs_ok": true,
  "device_status": "RUNNING"
}
```

- `device_id` dan `device_status` wajib; `device_id` harus cocok dengan segmen machine pada topic.
- `sequence` unik per mesin untuk idempotensi (`UNIQUE(machine_id, sequence)`).
- `timestamp` epoch detik; `0` berarti NTP belum sinkron (server memakai `received_at`).
- `device_status`: `BOOT`, `IDLE`, `RUNNING`, `FAULT`.

#### Event (device → server)

```json
{
  "schema": 1,
  "deviceId": "press-01",
  "eventId": "evt-1A2B3C4D-7",
  "ts": 1797420000000,
  "type": "FAULT_TRIGGERED",
  "cause": "VIBRATION",
  "severity": "critical",
  "value": 0.72
}
```

- `eventId` dan `type` wajib; `eventId` unik per mesin.
- `ts` epoch milidetik (opsional/null); `severity` default `info`.
- Tipe event perangkat: `FAULT_TRIGGERED`, `FAULT_CLEARED`, `WARNING_RAISED`, `WARNING_CLEARED`.
- Cause umum: `VIBRATION`, `OVERCURRENT`, `SENSOR_FAULT`, `EMERGENCY_STOP`, `HIGH_VIBRATION`, `HIGH_CURRENT`.

#### Availability (device → server)

Payload teks polos `online` atau `offline`; dipublish retained, dengan LWT `offline`. Transisi status menghasilkan event server `MACHINE_ONLINE` / `MACHINE_OFFLINE`.

#### Command (server → device)

```json
{
  "command_id": "9e1c7b58-1d2a-4f79-9c54-1a2b3c4d5e6f",
  "device_id": "press-01",
  "command": "START",
  "value": null,
  "timestamp": 1797420000
}
```

- Dikirim QoS 1, tidak retained.
- Firmware menolak bila `device_id` tidak cocok (`device_mismatch`), command tidak dikenal (`unknown_command`), `command_id` duplikat (`duplicate_command`), atau melewati TTL lokal 10 detik (`command_expired`).
- Alasan penolakan safety dari state machine: `fault_latched`, `not_ready`, `already_running`, `not_running`, `not_in_fault`, `emergency_stop_active`, `conditions_not_normal`, `unsafe_conditions`.

#### ACK (device → server)

```json
{
  "command_id": "9e1c7b58-1d2a-4f79-9c54-1a2b3c4d5e6f",
  "device_id": "press-01",
  "status": "EXECUTED",
  "reason": "started",
  "device_status": "RUNNING",
  "timestamp": 1797420001
}
```

- `status`: `EXECUTED` atau `REJECTED` (case-insensitive di backend).
- Hanya mengubah command berstatus `pending`/`sent`; ACK berikutnya diabaikan (idempotent).
- `reason` saat sukses: `started`, `stopped`, `reset_completed`.

#### Perilaku offline dan reconnect

- Jika uplink putus (saklar simulasi, WiFi hilang, atau broker tidak terjangkau), `CommunicationManager` tidak mengubah state mesin atau aktuator. Telemetry, event, dan ACK yang tidak terkirim dibuang.
- Saat reconnect: perangkat mem-publish `availability=online` (retained) lalu kembali ke mode live.
- Command tidak di-retry oleh backend; command yang gagal terkirim harus dikirim ulang dari dashboard.
- Reconnect tidak pernah memicu START implisit.
- Catatan transport: `PubSubClient` di device hanya mendukung publish QoS 0. Command tetap memakai `command_id` untuk dedupe dan ACK.

### 3.2 Dokumentasi API HTTP

Base URL default: `http://localhost:8080`. API mengembalikan JSON. Setiap response menyertakan header `X-Request-ID` (diteruskan dari klien atau dibuat UUID baru).

| Method | Path | Status sukses | Keterangan |
|---|---|---|---|
| GET | `/api/health` | 200 (503 bila DB gagal) | Status database dan koneksi MQTT |
| GET | `/api/machines` | 200 | Daftar mesin + snapshot telemetry terakhir |
| GET | `/api/machines/:id` | 200 | Detail satu mesin |
| GET | `/api/machines/:id/telemetry` | 200 | Riwayat telemetry (ascending) |
| GET | `/api/machines/:id/events` | 200 | Event terbaru (descending) |
| GET | `/api/machines/:id/commands` | 200 | Riwayat command terbaru (descending) |
| POST | `/api/machines/:id/commands` | 202 | Buat dan publish perintah |
| GET | `/api/commands/:id` | 200 | Status dan ACK command |
| GET | `/api/ws?machine=:id` | 101 | Upgrade WebSocket: snapshot + push real-time (machine, telemetry, event, command) |
| GET | `/` | 200 | Dashboard static |

#### GET `/api/health`

```json
{
  "status": "ok",
  "database": true,
  "mqttConnected": true
}
```

Jika ping database gagal, response 503 dengan `"status": "degraded"` dan `"database": false`.

#### GET `/api/machines`

Array `Machine` diurutkan berdasarkan `id`; `[]` bila belum ada mesin.

```json
[
  {
    "id": "press-01",
    "site": "plant-a",
    "name": "press-01",
    "online": true,
    "lastSeenAt": "2026-12-16T11:46:05.792202Z",
    "lastSnapshot": {
      "device_id": "press-01",
      "timestamp": 1797421391,
      "sequence": 27,
      "vibration": 0.14,
      "current": 1.19,
      "motor_status": false,
      "relay_status": false,
      "valve_percent": 0,
      "alarm_status": true,
      "outputs_ok": true,
      "device_status": "FAULT"
    }
  }
]
```

#### GET `/api/machines/:id`

Mengembalikan satu objek `Machine`. Error: `404 machine_not_found`, `500 get_machine_failed`.

#### GET `/api/machines/:id/telemetry`

Query parameter:

| Parameter | Default | Validasi | Keterangan |
|---|---|---|---|
| `limit` | 150 | integer > 0; di-clamp maksimum 1000 | Jumlah sampel |
| `from` | — | RFC3339 | Filter `received_at >= from` |
| `to` | — | RFC3339 | Filter `received_at <= to` |

Response: array `Sample` terurut **ascending** berdasarkan `received_at`.

```json
[
  {
    "sequence": 27,
    "timestamp": "2026-12-16T11:43:11Z",
    "receivedAt": "2026-12-16T11:43:12.101Z",
    "vibration": 0.14,
    "current": 1.19,
    "motorStatus": false,
    "relayStatus": false,
    "valvePercent": 0,
    "alarmStatus": true,
    "outputsOk": true,
    "deviceStatus": "FAULT"
  }
]
```

Error: `400 invalid_limit|invalid_from|invalid_to`, `404 machine_not_found`.

#### GET `/api/machines/:id/events`

Query parameter `limit` (default 50, maksimum 500). Response: array `Event` terurut **descending** berdasarkan `received_at`.

```json
[
  {
    "eventId": "evt-1A2B3C4D-7",
    "ts": "2026-12-16T11:43:12Z",
    "receivedAt": "2026-12-16T11:43:12.101Z",
    "type": "FAULT_TRIGGERED",
    "cause": "VIBRATION",
    "severity": "critical",
    "value": 0.72
  }
]
```

Error: `400 invalid_limit`, `404 machine_not_found`.

#### GET `/api/machines/:id/commands`

Query parameter `limit` (default 20, maksimum 100). Response: array `Command` terurut **descending** berdasarkan `created_at`.

#### POST `/api/machines/:id/commands`

Body JSON:

```json
{
  "command": "START",
  "value": null,
  "ttlSeconds": 10
}
```

| Field | Wajib | Validasi |
|---|---|---|
| `command` | ya | Case-insensitive, trim; hanya `START`, `STOP`, `RESET` |
| `value` | tidak | Disimpan sebagai JSON mentah; default `null` |
| `ttlSeconds` | tidak | Integer 1..60; default dari `COMMAND_TTL_SECONDS` (10 detik) |

Response **202 Accepted**:

```json
{
  "id": "9e1c7b58-1d2a-4f79-9c54-1a2b3c4d5e6f",
  "machineId": "press-01",
  "command": "START",
  "value": null,
  "status": "sent",
  "reason": "",
  "issuedAt": "2026-12-16T11:47:00.123Z",
  "expiresAt": "2026-12-16T11:47:10.123Z",
  "sentAt": "2026-12-16T11:47:00.123Z"
}
```

Error:

| HTTP | Body `error` | Penyebab |
|---|---|---|
| 400 | `invalid_body` | JSON tidak bisa di-parse |
| 400 | `invalid_command` | Command di luar allowlist atau TTL di luar 1..60 |
| 404 | `machine_not_found` | Mesin tidak ada |
| 409 | `machine_offline` | `machines.online = false` |
| 502 | `publish_failed` | Publish ke broker gagal; command ditandai `failed` |
| 500 | `create_command_failed` | Error internal/database |

#### GET `/api/commands/:id`

`:id` harus UUID valid; UUID tidak valid dikembalikan sebagai `404 command_not_found`.

```json
{
  "id": "9e1c7b58-1d2a-4f79-9c54-1a2b3c4d5e6f",
  "machineId": "press-01",
  "command": "START",
  "value": null,
  "status": "executed",
  "reason": "started",
  "issuedAt": "2026-12-16T11:47:00.123Z",
  "expiresAt": "2026-12-16T11:47:10.123Z",
  "sentAt": "2026-12-16T11:47:00.123Z",
  "ackedAt": "2026-12-16T11:47:00.456Z",
  "state": "RUNNING"
}
```

Status command: `pending`, `sent`, `executed`, `rejected`, `failed`.

#### Contoh penggunaan

```bash
# Health check
curl -s http://localhost:8080/api/health

# Daftar mesin
curl -s http://localhost:8080/api/machines

# Riwayat telemetry dengan filter waktu
curl -s -G http://localhost:8080/api/machines/press-01/telemetry \
  --data-urlencode 'limit=50' \
  --data-urlencode 'from=2026-12-16T11:00:00Z'

# Kirim perintah START
curl -s -X POST http://localhost:8080/api/machines/press-01/commands \
  -H 'Content-Type: application/json' \
  -d '{"command":"START","value":null,"ttlSeconds":10}'

# Cek status command
curl -s http://localhost:8080/api/commands/9e1c7b58-1d2a-4f79-9c54-1a2b3c4d5e6f
```

---

## 4. Skema Basis Data

Migration dijalankan otomatis (embedded) oleh backend dari `backend/database/migrations/` secara berurutan nama file.

```mermaid
erDiagram
    machines ||--o{ telemetry : "machine_id"
    machines ||--o{ events : "machine_id"
    machines ||--o{ commands : "machine_id"

    machines {
        TEXT id PK
        TEXT site
        TEXT name
        BOOLEAN online
        TIMESTAMPTZ last_seen_at
        JSONB last_snapshot
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    telemetry {
        BIGSERIAL id PK
        TEXT machine_id FK
        BIGINT sequence
        TIMESTAMPTZ device_ts
        TIMESTAMPTZ received_at
        TEXT device_status
        DOUBLE vibration
        DOUBLE current
        BOOLEAN motor_status
        BOOLEAN relay_status
        INTEGER valve_percent
        BOOLEAN alarm_status
        BOOLEAN outputs_ok
        JSONB payload
    }

    events {
        BIGSERIAL id PK
        TEXT machine_id FK
        TEXT event_id
        TIMESTAMPTZ ts
        TIMESTAMPTZ received_at
        TEXT type
        TEXT cause
        TEXT severity
        DOUBLE value
        JSONB payload
    }

    commands {
        UUID id PK
        TEXT machine_id FK
        TEXT command
        JSONB value
        JSONB payload
        TEXT status
        TEXT reason
        TIMESTAMPTZ issued_at
        TIMESTAMPTZ expires_at
        TIMESTAMPTZ sent_at
        TIMESTAMPTZ acked_at
        TEXT reported_state
        TIMESTAMPTZ created_at
    }
```

| Tabel | Kolom kunci | Constraint & index | Catatan |
|---|---|---|---|
| `machines` | `id` PK, `site`, `name`, `online`, `last_seen_at`, `last_snapshot` JSONB | PK `id` | `id` adalah ID mesin (mis. `press-01`); `last_snapshot` menyimpan payload telemetry terakhir untuk tampilan cepat |
| `telemetry` | `id` BIGSERIAL PK, `machine_id` FK, `sequence`, `device_ts`, `received_at`, `device_status`, `vibration`, `current`, `motor_status`, `relay_status`, `valve_percent`, `alarm_status`, `outputs_ok`, `payload` JSONB | `UNIQUE(machine_id, sequence)`; index `idx_telemetry_machine_time (machine_id, received_at DESC)`; FK `ON DELETE CASCADE` | Ingest idempotent; `device_ts` dari perangkat, fallback `received_at` |
| `events` | `id` BIGSERIAL PK, `machine_id` FK, `event_id`, `ts`, `received_at`, `type`, `cause`, `severity`, `value`, `payload` JSONB | `UNIQUE(machine_id, event_id)`; index `idx_events_machine_time (machine_id, received_at DESC)`; FK `ON DELETE CASCADE` | Event perangkat dan event server (`MACHINE_ONLINE`/`MACHINE_OFFLINE`) |
| `commands` | `id` UUID PK, `machine_id` FK, `command`, `value` JSONB, `payload` JSONB, `status`, `reason`, `issued_at`, `expires_at`, `sent_at`, `acked_at`, `reported_state`, `created_at` | index `idx_commands_machine_created (machine_id, created_at DESC)`; index `idx_commands_status_expiry (status, expires_at)`; FK `ON DELETE CASCADE` | Status: `pending`, `sent`, `executed`, `rejected`, `failed` |
| `schema_migrations` | `name` PK, `applied_at` | PK `name` | Runner migration embedded, urut nama file |

Urutan migrasi:

1. `001_init.sql` — membuat `machines`, `telemetry`, `events`, `commands`, `schema_migrations`, beserta index dan unique constraint.
2. `002_flat_payload.sql` — meratakan kolom telemetry/command (`seq` → `sequence`, `state` → `device_status`, `vibration_g` → `vibration`, `current_a` → `current`, `type` → `command`, `params` → `value`; menambah `motor_status`, `relay_status`; menghapus kolom lama `warning`, `net`, `buffered`, `dropped`).
3. `003_actuator_status.sql` — menambahkan `valve_percent`, `alarm_status`, `outputs_ok` pada `telemetry`.
4. `004_remove_environment.sql` — menghapus kolom `temperature` dan `humidity` yang tidak lagi dipakai.

---

## 5. Panduan Instalasi dan Deployment

### Prasyarat

- Podman + `podman-compose` (atau Docker + Docker Compose).
- PlatformIO CLI, VS Code + ekstensi Wokwi.
- Akses internet untuk broker MQTT (default demo: `ssl://broker.hivemq.com:8883` via env, atau EMQX pada `firmware/platformio.ini`).
- Node.js + npm hanya diperlukan bila menjalankan frontend Vue di luar container.

### 5.1 Backend + Database

```bash
cp .env.example .env
podman-compose up --build -d
curl -s http://localhost:8080/api/health
```

- Buka dashboard static di `http://localhost:8080`.
- Frontend Vue tersedia di `http://localhost:5173` (service `frontend`).
- Jika memakai Docker, ganti `podman-compose` dengan `docker compose`.
- Untuk pengembangan lokal murni, aktifkan profile `local-mqtt` dan set `MQTT_URL=tcp://mosquitto:1883`. Wokwi membutuhkan akses jaringan ke broker; gunakan broker publik untuk demo standar.
- Jika broker MQTT memakai autentikasi, isi `MQTT_USERNAME` dan `MQTT_PASSWORD` di `.env` (diteruskan ke container backend oleh `docker-compose.yml`).

Variabel environment penting (`.env.example`):

| Variabel | Default | Keterangan |
|---|---|---|
| `PORT` | `8080` | Port HTTP backend |
| `DATABASE_URL` | `postgres://iot:iot@localhost:5432/iot?sslmode=disable` | Koneksi PostgreSQL |
| `MQTT_URL` | `ssl://broker.hivemq.com:8883` | URL broker MQTT |
| `MQTT_USERNAME` / `MQTT_PASSWORD` | kosong | Kredensial broker (opsional) |
| `MQTT_CLIENT_ID` | `factory-backend` | Client ID backend |
| `MQTT_TOPIC_ROOT` | `factory/fasyaais-demo9a3f` | Namespace topic |
| `OFFLINE_AFTER_SECONDS` | `15` | Ambang heartbeat sebelum mesin ditandai offline |
| `COMMAND_TTL_SECONDS` | `10` | TTL default command |
| `DASHBOARD_DIR` | `../dashboard` | Folder dashboard static yang di-serve backend |

### 5.2 Frontend Vue.js

Development di host:

```bash
cd frontend
npm install --include=dev
npm run dev
```

Buka `http://localhost:5173`; Vite mem-proxy `/api` (termasuk WebSocket `/api/ws`) ke `http://localhost:8080`. Frontend tidak memakai polling: data real-time diterima lewat WebSocket `/api/ws`, sedangkan REST hanya dipakai untuk `POST /api/machines/:id/commands`. Untuk mengubah target backend, salin `.env.example` menjadi `.env.local` dan ubah `VITE_BACKEND_URL`.

Tanpa Node di host, gunakan container:

```bash
podman-compose up --build -d frontend
```

Untuk build produksi:

```bash
cd frontend
npm run build
```

Hasil build ada di `frontend/dist`. Dua cara memakainya:

1. **Dilayani backend Go** (satu origin): set `DASHBOARD_DIR=../frontend/dist` saat menjalankan backend, atau ganti volume `./dashboard:/dashboard:ro` menjadi `./frontend/dist:/dashboard:ro` di compose.
2. **Host terpisah**: set `VITE_API_BASE_URL=http://localhost:8080` sebelum build; backend perlu mengizinkan CORS.

### 5.3 Firmware

```bash
cd firmware
pio run -e esp32-s3-devkitm-1
```

Lalu di VS Code buka folder `firmware/` dan jalankan **Wokwi: Start Simulator**. Wokwi membaca `wokwi.toml` (firmware `.pio/build/esp32-s3-devkitm-1/firmware.bin`) dan `diagram.json`.

Konfigurasi build flags di `firmware/platformio.ini`:

- `APP_TOPIC_ROOT`, `APP_SITE`, `APP_MACHINE` — harus selaras dengan `MQTT_TOPIC_ROOT` di `.env`, misalnya `factory/<nama-unik>`.
- `APP_MQTT_HOST`, `APP_MQTT_PORT`, `APP_MQTT_TLS` — default `j1ff1e5a.ala.asia-southeast1.emqxsl.com:8883` dengan TLS aktif.
- `APP_MQTT_USERNAME`, `APP_MQTT_PASSWORD` — isi jika broker memakai auth; kosongkan untuk broker tanpa auth.
- Untuk MQTT over TLS: gunakan `ssl://host:8883` di backend, firmware memakai `WiFiClientSecure`; demo memakai `setInsecure()` bila `APP_MQTT_ROOT_CA` kosong, untuk produksi isi root CA broker via build flag.
- Untuk Mosquitto lokal plaintext: backend `MQTT_URL=tcp://mosquitto:1883`, firmware `-DAPP_MQTT_TLS=0 -DAPP_MQTT_PORT=1883`.

Catatan Wokwi: pastikan simulator terhubung ke WiFi `Wokwi-GUEST` (default firmware) dan memiliki akses internet ke broker. Jika jaringan Wokwi tidak mengizinkan akses keluar, gunakan Wokwi Private IoT Gateway menuju Mosquitto lokal dan override `APP_MQTT_HOST`.

### 5.4 Deployment Produksi (ringkas)

- Build frontend (`npm run build`) dan sajikan lewat backend (`DASHBOARD_DIR`) atau nginx/container terpisah.
- Gunakan broker MQTT dengan TLS/mTLS, kredensial per perangkat, dan ACL per topic.
- Set `APP_MQTT_ROOT_CA` di firmware; jangan pakai `setInsecure()`.
- Jalankan PostgreSQL dengan kredensial kuat dan backup teratur; sesuaikan `DATABASE_URL`.
- Tambahkan autentikasi/RBAC di depan API serta reverse proxy HTTPS.

---

## 6. Laporan Pengujian

Tanggal eksekusi: **2026-12-16**. Lingkungan: Linux, Go 1.24, PlatformIO native test environment, PostgreSQL 16 (container lokal), backend berjalan di `:8080`.

### Ringkasan Hasil

| Suite | Perintah | Hasil |
|---|---|---|
| Backend unit test | `go test ./... -count=1` | Lulus (integration test di-skip tanpa env DB) |
| Backend unit + integration | `TEST_DATABASE_URL=... go test ./... -count=1 -v` | **Lulus semua** |
| Firmware state machine | `pio test -e native` | **12/12 lulus** dalam 2,81 detik |
| Frontend build | `cd frontend && npm run build` | **Lulus** (Vite 6.4.6, 19 modul) |
| Smoke test API | `GET /api/health`, `GET /api/machines` | Sehat, data mesin tersedia |

### Backend

```bash
cd backend
TEST_DATABASE_URL='postgres://iot:iot@localhost:5432/iot?sslmode=disable' go test ./... -count=1 -v
```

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

Cakupan test:

- **Commands**: normalisasi allowlist `START/STOP/RESET` (case-insensitive, trim, menolak command tidak dikenal/injeksi).
- **Telemetry**: decoding payload valid dan penolakan payload malformed, `device_id` hilang, `device_status` hilang, konversi timestamp (`nil`, `0`, epoch detik ke UTC).
- **MQTT**: parsing topic `(site, machine, kind)` untuk topic valid, root dengan trailing slash, root salah, segmen kurang/lebih, segmen machine kosong.
- **Integration (`TestServicesWithDatabase`)** terhadap PostgreSQL nyata: ingest telemetry idempotent; upsert `machines` (`online`, `site`, `last_seen_at`, `last_snapshot`); riwayat telemetry lengkap termasuk field aktuator; ingest event idempotent + event server; create command + normalisasi + publish; ACK `EXECUTED` memperbarui status/`reported_state`/`acked_at`; ACK duplikat tidak mengubah status terminal; command invalid ditolak `ErrInvalidCommand`; offline timeout (`MarkStaleOffline`) dan penolakan command offline (`ErrMachineOffline`); transisi availability online/offline dan deteksi `changed`.

### Firmware

```bash
cd firmware
~/.platformio/penv/bin/pio test -e native
```

```text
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

Cakupan test: boot ke `IDLE`/`FAULT` (grace 5 detik), START/STOP dan penolakan saat warning, fault kritis butuh 3 sampel, e-stop langsung dan syarat reset, recovery di bawah warning, dedupe `command_id`, penolakan command setelah TTL, RESET di luar fault, serta latch sensor fault setelah debounce.

### Smoke Test API

```bash
curl -s http://localhost:8080/api/health
# {"status":"ok","database":true,"mqttConnected":true}

curl -s http://localhost:8080/api/machines
# [{"id":"press-01","site":"plant-a","name":"press-01","online":false,
#   "lastSeenAt":"2026-12-16T11:46:05.792202Z",
#   "lastSnapshot":{...,"device_status":"FAULT","vibration":0.72,...}}]
```

---

## 7. Daftar Keterbatasan dan Rencana Pengembangan

### Keterbatasan saat ini

- QoS publish masih menggunakan QoS 0
- pesan yang tidak terkirim tidak di-simpan di NVS/flash.
- **Threshold compile-time**: ambang safety ditetapkan di `DeviceStateManager.h`; perubahan memerlukan build ulang firmware (sengaja mencegah perubahan dari jarak jauh).
- **Tanpa autentikasi dashboard/API**: belum ada login/RBAC.
- **Cakupan test belum lengkap**: belum ada test otomatis untuk `SensorManager`, `ActuatorManager`, `CommunicationManager`, `ErrorHandler`, handler HTTP Fiber, dashboard, dan skenario end-to-end Wokwi + broker MQTT. Verifikasi skenario tersebut masih manual.

### Rencana pengembangan

- Belum menerepkan OTA untuk pembaruan kode device.
- Untuk handling masih tidak mengimplementasikan watchdog
- Tidak ada sensor i2c
- 
