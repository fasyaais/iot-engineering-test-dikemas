# API dan Kontrak MQTT

Base URL default: `http://localhost:8080`. API mengembalikan JSON. Setiap response menyertakan header `X-Request-ID` (diteruskan bila dikirim klien, atau dibuat UUID baru).

## Ringkasan Endpoint HTTP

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
| GET | `/` | 200 | Dashboard static |

## Detail Endpoint

### GET `/api/health`

Response 200:

```json
{
  "status": "ok",
  "database": true,
  "mqttConnected": true
}
```

Jika ping database gagal, response 503 dengan `"status": "degraded"` dan `"database": false`.

### GET `/api/machines`

Response: array `Machine` diurutkan berdasarkan `id`. Mengembalikan `[]` bila belum ada mesin.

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

`lastSnapshot` berisi payload telemetry mentah terakhir dari perangkat dan bersifat `omitempty`.

### GET `/api/machines/:id`

Mengembalikan satu objek `Machine`. Error:

- `404 {"error":"machine_not_found"}`
- `500 {"error":"get_machine_failed"}`

### GET `/api/machines/:id/telemetry`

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

`timestamp` berasal dari `device_ts` (bila ada) atau fallback `received_at`; field `timestamp` di JSON dapat `null`/hilang bila tidak berlaku. Error: `400 invalid_limit|invalid_from|invalid_to`, `404 machine_not_found`.

### GET `/api/machines/:id/events`

Query parameter `limit` (default 50, integer > 0, di-clamp maksimum 500).

Response: array `Event` terurut **descending** berdasarkan `received_at`.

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

Tipe event perangkat: `FAULT_TRIGGERED`, `FAULT_CLEARED`, `WARNING_RAISED`, `WARNING_CLEARED`. Tipe event server: `MACHINE_ONLINE`, `MACHINE_OFFLINE`. Error: `400 invalid_limit`, `404 machine_not_found`.

### GET `/api/machines/:id/commands`

Query parameter `limit` (default 20, integer > 0, di-clamp maksimum 100). Response: array `Command` terurut **descending** berdasarkan `created_at`.

### POST `/api/machines/:id/commands`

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

Response **202 Accepted** (status awal `sent` setelah publish berhasil):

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

### GET `/api/commands/:id`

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

### GET `/api/ws?machine=press-01`

Upgrade WebSocket untuk menerima data real-time dari backend. Frontend tidak melakukan polling; koneksi menerima `snapshot` saat tersambung lalu menerima push setiap ada perubahan.

```text
ws://localhost:8080/api/ws?machine=press-01
```

Format pesan: `{"type":"<tipe>","data":{...}}`.

| Type | Keterangan |
|---|---|
| `snapshot` | Dikirim sekali setelah connect. `data` berisi `machines`, `machine`, `telemetry`, `events`, `commands`. |
| `machine` | Update objek `Machine` (telemetry masuk, availability, offline timeout). |
| `telemetry` | Sampel `Sample` baru (sequence unik). |
| `event` | Event baru (`eventId` unik). |
| `command` | Command baru atau update status/ACK. |
| `ping` | Keepalive dari server tiap 25 detik; boleh diabaikan klien. |
| `error` | Gagal membuat snapshot saat connect. |

Contoh `snapshot`:

```json
{
  "type": "snapshot",
  "data": {
    "machines": [{ "id": "press-01", "site": "plant-a", "online": true }],
    "machine": { "id": "press-01", "site": "plant-a", "online": true, "lastSnapshot": {} },
    "telemetry": [],
    "events": [],
    "commands": []
  }
}
```

Klien harus menyambung ulang dengan backoff saat koneksi putus. Di reverse proxy (Nginx), aktifkan header `Upgrade`/`Connection` dan `proxy_read_timeout` yang cukup panjang.

## Kontrak MQTT

Root topic default: `factory/fasyaais-demo9a3f` (backend `MQTT_TOPIC_ROOT`, firmware `APP_TOPIC_ROOT`). Pola lengkap:

```text
<root>/<site>/<machine>/telemetry
<root>/<site>/<machine>/event
<root>/<site>/<machine>/availability
<root>/<site>/<machine>/command
<root>/<site>/<machine>/ack
```

Backend men-subscribe wildcard `<root>/+/+/telemetry`, `event`, `ack`, `availability` dengan QoS 1. Topic di luar root atau dengan jumlah segmen selain 3 diabaikan.

### Telemetry (device → server)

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

### Event (device → server)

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
- Cause umum: `VIBRATION`, `OVERCURRENT`, `SENSOR_FAULT`, `EMERGENCY_STOP`, `HIGH_VIBRATION`, `HIGH_CURRENT`.

### Availability (device → server)

Payload teks polos `online` atau `offline`; dipublish retained, dengan LWT `offline`. Transisi status menghasilkan event server `MACHINE_ONLINE` / `MACHINE_OFFLINE`.

### Command (server → device)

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

### ACK (device → server)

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
- Hanya mengubah command berstatus `pending`/`sent`; ACK berikutnya diabaikan.
- `reason` saat sukses: `started`, `stopped`, `reset_completed`; saat gagal sesuai alasan penolakan di atas.

## Contoh Penggunaan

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
