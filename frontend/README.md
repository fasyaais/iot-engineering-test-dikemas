# Frontend Vue.js — Press 01

Frontend monitoring dan kontrol mesin menggunakan Vue 3 + Vite. Data real-time diterima lewat WebSocket backend Go (`/api/ws`); REST `POST /api/machines/:id/commands` hanya dipakai untuk mengirim perintah.

## Menjalankan dengan Podman (container)

Dari root repo:

```bash
podman-compose up --build -d
```

Frontend Vue tersedia di `http://localhost:5173`; nginx di dalam container frontend mem-proxy `/api/*` ke service `backend:8080`. Untuk build ulang frontend saja:

```bash
podman-compose up --build -d frontend
```

## Menjalankan (development)

```bash
cd frontend
npm install
npm run dev
```

Buka `http://localhost:5173`. Vite mem-proxy request `/api` (termasuk upgrade WebSocket `/api/ws`) ke `http://localhost:8080` (backend). Untuk mengubah target backend, salin `.env.example` menjadi `.env.local` dan ubah `VITE_BACKEND_URL`.

## Build produksi

```bash
npm run build
```

Hasil build ada di `frontend/dist`. Ada dua cara memakainya:

1. **Dilayani backend Go** (satu origin, tanpa konfigurasi CORS): jalankan backend dengan `DASHBOARD_DIR` menunjuk ke folder hasil build, misalnya dari direktori `backend/`:
   ```bash
   DASHBOARD_DIR=../frontend/dist go run ./cmd/server
   ```
   Pada Docker Compose, ganti volume `./dashboard:/dashboard:ro` menjadi `./frontend/dist:/dashboard:ro` setelah build.
2. **Host terpisah**: set `VITE_API_BASE_URL=http://localhost:8080` sebelum build. Backend perlu mengizinkan CORS dari origin frontend.

## Struktur

```text
src/
  api/client.js            fetch wrapper dengan timeout dan error handling
  components/
    CommandControls.vue    tombol START/STOP/RESET, konfirmasi, ACK dari WebSocket
    CommandList.vue        riwayat command
    EventList.vue          event fault/warning/konektivitas
    MetricCard.vue         kartu metrik dengan ambang warning/kritis
    MetricCharts.vue       grafik SVG metrik getaran/arus dari riwayat telemetry
    UplinkBadge.vue        indikator status uplink
  composables/useMonitor.js WebSocket client + reconnect + state dari snapshot/push
  lib/labels.js            label, format, ambang, helper tampilan
  App.vue                  komposisi halaman
  style.css                token dan styling
```
