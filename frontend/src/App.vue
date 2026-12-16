<script setup>
import { computed } from "vue";

import CommandControls from "./components/CommandControls.vue";
import CommandList from "./components/CommandList.vue";
import EventList from "./components/EventList.vue";
import MetricCard from "./components/MetricCard.vue";
import MetricCharts from "./components/MetricCharts.vue";
import UplinkBadge from "./components/UplinkBadge.vue";
import { useMonitor } from "./composables/useMonitor.js";
import { METRICS, formatAbsolute, formatRelative, stateDescription } from "./lib/labels.js";

const {
  machine,
  samples,
  events,
  commands,
  loading,
  apiReachable,
  lastUpdated,
  apiError,
} = useMonitor();

const snapshot = computed(() => {
  const value = machine.value && machine.value.lastSnapshot;
  return value && typeof value === "object" ? value : {};
});
const state = computed(() => snapshot.value.device_status || "BOOT");
const online = computed(() => Boolean(machine.value && machine.value.online));

const uplinkTone = computed(() => {
  if (!apiReachable.value || !machine.value) return "muted";
  return online.value ? "online" : "offline";
});

const uplinkText = computed(() => {
  if (!apiReachable.value) return "Server tidak terjangkau";
  if (!machine.value) return "Menunggu telemetry";
  return online.value ? "Uplink online" : "Uplink offline";
});

const updatedText = computed(() => {
  if (!lastUpdated.value) return "—";
  return lastUpdated.value.toLocaleTimeString("id-ID", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
});

const stateText = computed(() => {
  if (loading.value && !machine.value) return "Memuat data…";
  if (!machine.value) return "MENUNGGU PERANGKAT";
  return state.value;
});

const stateNote = computed(() => {
  if (loading.value && !machine.value) {
    return "Menghubungkan ke backend dan menunggu telemetry press-01.";
  }
  if (!machine.value) {
    return "Belum ada telemetry dari press-01. Jalankan simulasi Wokwi dan pastikan topic root firmware sama dengan backend.";
  }
  return stateDescription(state.value, online.value, events.value);
});

const lastSeenText = computed(() =>
  machine.value ? formatRelative(machine.value.lastSeenAt) : "—"
);
const lastSeenTitle = computed(() =>
  machine.value ? formatAbsolute(machine.value.lastSeenAt) : "—"
);
const heartbeatText = computed(() => {
  if (!machine.value) return "—";
  return online.value ? "Aktif" : "Tidak ada sinyal";
});

const outputs = computed(() => {
  if (!machine.value) {
    return { motor: "—", relay: "—", valve: "—", alarm: "—", outputs: "—" };
  }

  const data = snapshot.value;
  const valvePercent = Number(data.valve_percent);
  return {
    motor: data.motor_status ? "ON" : "OFF",
    relay: data.relay_status ? "ON" : "OFF",
    valve: Number.isFinite(valvePercent)
      ? `${valvePercent}% — ${valvePercent > 0 ? "terbuka" : "tertutup"}`
      : "—",
    alarm: data.alarm_status ? "AKTIF" : "Mati",
    outputs: typeof data.outputs_ok === "boolean" ? (data.outputs_ok ? "OK" : "GAGAL") : "—",
  };
});

const chartCount = computed(() =>
  samples.value.length ? `${samples.value.length} sampel` : "Belum ada sampel"
);
</script>

<template>
  <div class="app">
    <header class="topbar">
      <div class="identity">
        <p class="kicker">Plant A / Lini 1</p>
        <h1>Press 01</h1>
        <p class="subtitle">Monitoring kondisi mesin dan kontrol jarak jauh</p>
      </div>
      <div class="connection">
        <UplinkBadge :tone="uplinkTone" :text="uplinkText" />
        <p class="updated">Diperbarui <time>{{ updatedText }}</time></p>
      </div>
    </header>

    <div v-if="apiError" class="banner" role="alert">{{ apiError }}</div>

    <main class="layout" :aria-busy="loading">
      <section class="panel machine-panel" aria-labelledby="conditionHeading">
        <div class="panel-head">
          <h2 id="conditionHeading" class="section-title">Kondisi mesin</h2>
          <dl class="meta-list">
            <div>
              <dt>Terakhir terlihat</dt>
              <dd :title="lastSeenTitle">{{ lastSeenText }}</dd>
            </div>
            <div>
              <dt>Heartbeat</dt>
              <dd>{{ heartbeatText }}</dd>
            </div>
          </dl>
        </div>

        <div class="state-block" :data-state="machine ? state : 'BOOT'">
          <strong>{{ stateText }}</strong>
          <span>{{ stateNote }}</span>
        </div>

        <div v-if="machine && !online" class="notice">
          <strong>Uplink terputus.</strong>
          <span>
            Safety loop tetap berjalan lokal di mesin. Perintah jarak jauh dinonaktifkan sampai
            koneksi kembali.
          </span>
        </div>

        <div class="metrics" aria-label="Metrik sensor">
          <MetricCard
            v-for="definition in METRICS"
            :key="definition.id"
            :definition="definition"
            :value="snapshot[definition.key]"
          />
        </div>

        <div class="machine-detail">
          <section class="subsection" aria-labelledby="outputHeading">
            <h3 id="outputHeading">Output saat ini</h3>
            <dl class="kv">
              <div><dt>Motor</dt><dd>{{ outputs.motor }}</dd></div>
              <div><dt>Relay</dt><dd>{{ outputs.relay }}</dd></div>
              <div><dt>Katup pendingin</dt><dd>{{ outputs.valve }}</dd></div>
              <div><dt>Alarm</dt><dd>{{ outputs.alarm }}</dd></div>
              <div><dt>Verifikasi output</dt><dd>{{ outputs.outputs }}</dd></div>
            </dl>
          </section>

          <CommandControls
            :machine="machine"
            :api-reachable="apiReachable"
            :commands="commands"
          />
        </div>
      </section>

      <div class="side-column">
        <section class="panel" aria-labelledby="commandsHeading">
          <div class="panel-head">
            <h2 id="commandsHeading" class="section-title">Aktivitas perintah</h2>
            <span class="hint">Terbaru di atas</span>
          </div>
          <CommandList :commands="commands" />
        </section>

        <section class="panel" aria-labelledby="eventsHeading">
          <div class="panel-head">
            <h2 id="eventsHeading" class="section-title">Event terakhir</h2>
            <span class="hint">Fault, peringatan, konektivitas</span>
          </div>
          <EventList :events="events" />
        </section>
      </div>

      <section class="panel chart-panel" aria-labelledby="trendHeading">
        <div class="panel-head">
          <div>
            <h2 id="trendHeading" class="section-title">
              Jarak ke ambang batas — 5 menit terakhir
            </h2>
            <p class="panel-sub">
              Garis gelap adalah nilai terukur. Garis putus-putus menandai ambang peringatan dan
              kritis.
            </p>
          </div>
          <span class="hint">{{ chartCount }}</span>
        </div>
        <MetricCharts :samples="samples" />
      </section>
    </main>

    <footer class="footer">
      <p>
        Data berasal langsung dari telemetry perangkat dan server. Saat offline, telemetry tidak
        terkirim, tetapi safety loop dan aktuator tetap berjalan lokal.
      </p>
    </footer>
  </div>
</template>
