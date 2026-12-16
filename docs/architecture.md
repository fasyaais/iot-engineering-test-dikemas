# Arsitektur Sistem

Dokumen ini menjelaskan komponen, alur data, dan keputusan desain sistem monitoring & kontrol mesin produksi terpusat. Prinsip utamanya: **safety loop berjalan lokal di perangkat dan tidak bergantung pada jaringan**.

## Gambaran Komponen

### Diagram Komponen & Alur Data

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
        COMM["CommunicationManager<br/>WiFi + MQTT TLS"]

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

    BROKER["MQTT Broker<br/>EMQX TLS :8883"]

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

    COMM <-->|"telemetry, event, ack (QoS0)<br/>availability retained + LWT<br/>command (sub)"| BROKER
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
| Dashboard | Vue 3 + Vite (`frontend/`); versi statis lama di `dashboard/` | Monitoring real-time via WebSocket `/api/ws`, kontrol START/STOP/RESET, riwayat dan grafik |

## Alur Data

### 1. Telemetry (device → server → dashboard)

1. Firmware membaca sensor secara non-blocking berdasarkan `millis()` dan memperbarui `SensorReadings`.
2. `DeviceStateManager::update` mengevaluasi safety dan transisi state.
3. Setiap `kTelemetryIntervalMs` (2000 ms), `main.cpp` memanggil `CommunicationManager::publishTelemetry`.
4. `CommunicationManager` langsung mem-publish ke `<root>/<site>/<machine>/telemetry` jika MQTT terhubung; jika tidak, pesan dibuang.
5. Backend `mqtt.Client` men-subscribe wildcard `<root>/+/+/telemetry`, mem-parse topic menjadi `(site, machine, kind)`, lalu memanggil `telemetry.Service.Ingest`.
6. Ingest:
   - validasi payload (`device_id`, `device_status`, kecocokan `device_id` dengan topic),
   - `machines.Touch` meng-upsert mesin dan menyimpan `last_snapshot`,
   - `telemetry.Repository.Insert` menyimpan sampel dengan `ON CONFLICT (machine_id, sequence) DO NOTHING` (idempotent).
7. Backend mem-broadcast perubahan ke dashboard lewat WebSocket `/api/ws`: event `telemetry`, `machine`, `event`, dan `command`. Saat klien terhubung, server mengirim `snapshot` berisi mesin, riwayat telemetry, event, dan command terbaru.

### 2. Command (dashboard → server → device → ACK)

1. Operator menekan START/STOP/RESET di dashboard; dashboard memanggil `POST /api/machines/:id/commands`.
2. `commands.Service.Create`:
   - menormalisasi command ke allowlist `START|STOP|RESET`,
   - memvalidasi TTL (`1..60` detik; default dari `COMMAND_TTL_SECONDS`),
   - menolak mesin offline dengan `ErrMachineOffline` (HTTP 409),
   - membuat UUID `command_id`, menyimpan baris `pending`, lalu publish payload ke `<root>/<site>/<machine>/command` dengan QoS 1,
   - menandai baris `sent` (atau `failed` bila publish gagal).
3. Firmware menerima command di task jaringan, memvalidasi `device_id` dan tipe command, lalu memasukkan `InboundCommand` ke queue RX.
4. Loop utama mengambil command, memanggil `DeviceStateManager::handleRemoteCommand`:
   - menolak `command_id` duplikat (20 ID terakhir disimpan),
   - menolak command yang melewati TTL lokal 10 detik sejak diterima,
   - mengeksekusi aksi hanya jika lolos validasi safety lokal (state, e-stop, sensor).
5. Firmware mengirim ACK (`EXECUTED`/`REJECTED` + alasan + `device_status`) ke topic `ack`.
6. Backend `commands.Service.HandleAck` memvalidasi payload lalu memperbarui baris hanya jika status masih `pending`/`sent`, sehingga ACK duplikat tidak mengubah status terminal.

### 3. Event dan availability

- Perangkat membuat event `FAULT_TRIGGERED`, `FAULT_CLEARED`, `WARNING_RAISED`, `WARNING_CLEARED` lewat `ErrorHandler`, lalu mem-publish ke topic `event`. Ingest idempotent memakai `UNIQUE(machine_id, event_id)`.
- Topic `availability` bersifat retained dengan LWT `"offline"`. Perubahan status memicu event server `MACHINE_ONLINE` / `MACHINE_OFFLINE` (cause `AVAILABILITY`).
- `machines.RunOfflineSweeper` berjalan tiap 2 detik dan menandai mesin offline bila `last_seen_at` lebih lama dari `OFFLINE_AFTER_SECONDS` (default 15 detik), sekaligus mencatat event `MACHINE_OFFLINE` cause `HEARTBEAT_TIMEOUT`.

### 4. Offline dan reconnect

- Jika uplink putus (saklar simulasi, WiFi hilang, atau broker tidak terjangkau), `CommunicationManager` tidak mengubah state mesin atau aktuator. Telemetry, event, dan ACK yang tidak terkirim dibuang.
- Saat reconnect: perangkat mem-publish `availability=online` (retained) lalu kembali ke mode live.
- Command tidak di-retry oleh backend; command yang gagal terkirim harus dikirim ulang dari dashboard. Perangkat menolak ID duplikat/kedaluwarsa. Reconnect tidak pernah memicu START implisit.

```mermaid
sequenceDiagram
    participant D as Device
    participant B as MQTT Broker
    participant BE as Backend
    participant UI as Dashboard

    D->>B: CONNECT + LWT("offline") + availability retained
    D->>B: telemetry / event / ack
    B->>BE: forward message
    BE->>UI: WebSocket /api/ws push (snapshot, telemetry, machine, event, command)

    Note over D,B: Koneksi putus mendadak
    B-->>BE: LWT "offline"
    BE->>BE: machines.online=false + event MACHINE_OFFLINE
    BE-->>UI: machine.online=false

    Note over D: Telemetry/event/ack selama offline dibuang.<br/>Aktuator dan safety loop tetap lokal.

    D->>B: reconnect + availability "online" retained
    B-->>BE: availability "online"
    BE->>BE: machines.online=true + event MACHINE_ONLINE
```

## State Machine dan Safety

State: `BOOT -> IDLE -> RUNNING -> FAULT`.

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

Output aman: motor OFF, valve tertutup (servo 0°), buzzer alarm aktif, LED merah. `ActuatorManager::begin()` memaksa output aman sebelum jaringan dimulai. Setiap loop, level relay dibaca ulang dan status attach servo diverifikasi; kegagalan memaksa output aman dan melaporkan `outputs_ok=false`.

## Struktur Backend (Feature-First)

Setiap fitur berada di `backend/features/<nama>/` dengan pemisahan peran yang konsisten: `struct.go`, `repository.go`, `service.go`, `handler.go`, `route.go`, serta `mqtt.go`/`sweeper.go` bila diperlukan.

```text
backend/
  cmd/server/main.go        wiring dependency, middleware, static dashboard, graceful shutdown
  config/config.go          pemuatan env
  database/db.go            pgx pool + runner migration embedded
  database/migrations/      001_init, 002_flat_payload, 003_actuator_status, 004_remove_environment
  features/
    health/                 status DB + koneksi MQTT
    machines/               upsert/touch, availability, offline sweeper
    telemetry/              ingest MQTT + riwayat
    events/                 ingest event/availability + event server
    commands/               create/publish, ACK
  mqtt/client.go            koneksi, subscribe wildcard, publish, parse topic
  middleware/requestid.go   X-Request-ID propagation
```

Alur dependency: `handler -> service -> repository -> pgxpool`. `main.go` merakit semua service dan menjalankan:

- `mqttClient.Start(runCtx)` — koneksi dengan retry dan dispatch loop berbuffer 512 pesan,
- `machines.RunOfflineSweeper` tiap 2 detik,
- Fiber HTTP server dengan recover, request ID, dan logger; static dashboard di `/` bila `DASHBOARD_DIR` ada.

Shutdown menangani `SIGINT`/`SIGTERM`, menutup HTTP server dengan timeout 10 detik, lalu memutus MQTT.

## Model Data

| Tabel | Kolom kunci | Catatan |
|---|---|---|
| `machines` | `id` PK, `site`, `name`, `online`, `last_seen_at`, `last_snapshot` JSONB | `id` adalah ID mesin (mis. `press-01`) |
| `telemetry` | `id`, `machine_id`, `sequence`, `device_ts`, `received_at`, metrik & status output, `payload` JSONB | `UNIQUE(machine_id, sequence)`; index `(machine_id, received_at DESC)` |
| `events` | `id`, `machine_id`, `event_id`, `ts`, `received_at`, `type`, `cause`, `severity`, `value`, `payload` | `UNIQUE(machine_id, event_id)` |
| `commands` | `id` UUID, `machine_id`, `command`, `value`, `payload`, `status`, `reason`, `issued_at`, `expires_at`, `sent_at`, `acked_at`, `reported_state` | status: `pending`, `sent`, `executed`, `rejected`, `failed` |
| `schema_migrations` | `name`, `applied_at` | runner migration embedded, urut nama file |

`device_ts` berasal dari timestamp perangkat (detik) bila ada; jika `0`/null, `received_at` server yang dipakai. `received_at` selalu tersedia untuk ordering dan filter riwayat.

## Model Eksekusi Firmware

- **Loop utama (`loop`)**: kooperatif, `delay(5)`; menjalankan sensor, state machine, tombol (debounce 35 ms), command dari queue, event, aktuator, telemetry 2 detik, dan OLED 300 ms.
- **Task jaringan (FreeRTOS)**: terpisah di core 0, menangani WiFi, NTP, koneksi/reconnect MQTT dengan backoff hingga 30 detik, subscribe command, dan publish langsung. Loop safety tidak pernah menunggu jaringan.
- **Komunikasi antarkonteks**: queue RX (8 command) dan flag `volatile` untuk status koneksi.

## Keputusan Desain dan Trade-off

- **Safety lokal otoritatif**: perintah remote hanya request; validasi akhir selalu di perangkat. Server menolak lebih awal untuk offline/format invalid, tetapi tidak bisa memaksa aksi.
- **Telemetry saat offline**: pesan yang tidak terkirim dibuang agar firmware sederhana; aktuator dan safety lokal tetap aman. Produksi bisa menambahkan buffer NVS/flash bila riwayat offline diperlukan.
- **Reliabilitas MQTT**: firmware memakai PubSubClient (publish QoS 0); command memakai ACK dan dedupe `command_id`, tanpa retry backend. Produksi perlu QoS 1/2 + TLS/mTLS dan ACL per device.
- **Threshold compile-time**: mencegah perubahan batas safety dari jarak jauh; perubahan butuh build ulang firmware.
- **Idempotensi di server**: `sequence` telemetry dan `event_id` event mencegah duplikasi; `status IN ('pending','sent')` pada update ACK menjaga status terminal.
- **Satu mesin per demo**: `machines.id` menjadi primary key; untuk multi-site penuh sebaiknya composite key `(site, machine)` atau UUID device.
- **Tanpa auth dashboard**: di luar scope demo; produksi perlu login/RBAC dan audit log perintah.
