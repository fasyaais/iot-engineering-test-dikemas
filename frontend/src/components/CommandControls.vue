<script setup>
import { computed, onBeforeUnmount, ref, watch } from "vue";

import { api } from "../api/client.js";
import { commandIsPending, reasonLabel } from "../lib/labels.js";

const props = defineProps({
  machine: { type: Object, default: null },
  apiReachable: { type: Boolean, default: true },
  commands: { type: Array, default: () => [] },
});

const activeCommandId = ref(null);
const seedCommand = ref(null);
const timedOut = ref(false);
const feedback = ref({
  text: "Belum ada perintah yang dikirim dari sesi ini.",
  tone: "muted",
});

let timeoutTimer = null;

const snapshot = computed(() => {
  const value = props.machine && props.machine.lastSnapshot;
  return value && typeof value === "object" ? value : {};
});
const state = computed(() => snapshot.value.device_status || "BOOT");
const online = computed(() => Boolean(props.machine && props.machine.online));

const activeCommand = computed(() => {
  if (!activeCommandId.value) return null;
  const fromFeed = props.commands.find((item) => item.id === activeCommandId.value);
  if (fromFeed) return fromFeed;
  if (seedCommand.value && seedCommand.value.id === activeCommandId.value) {
    return seedCommand.value;
  }
  return null;
});

const busy = computed(() => !timedOut.value && commandIsPending(activeCommand.value));

function canSend(command) {
  if (!props.apiReachable || !props.machine || busy.value || !online.value) return false;
  if (command === "START") return state.value === "IDLE";
  if (command === "STOP") return state.value === "RUNNING";
  if (command === "RESET") return state.value === "FAULT";
  return false;
}

const controlHelp = computed(() => {
  if (!props.apiReachable) {
    return "Koneksi WebSocket terputus; kontrol jarak jauh dinonaktifkan sampai tersambung kembali.";
  }
  if (!props.machine) {
    return "Menunggu mesin ditemukan lewat telemetry.";
  }
  if (!online.value) {
    return "Kontrol jarak jauh nonaktif saat uplink offline. Operator tetap dapat memakai tombol lokal di mesin.";
  }
  if (busy.value) {
    return `Menunggu ACK perangkat untuk perintah ${activeCommand.value.command}…`;
  }
  if (state.value === "FAULT") {
    return "Reset hanya diterima setelah e-stop dilepas dan sensor berada di bawah ambang peringatan selama 5 sampel.";
  }
  return "Perintah hanya request. Perangkat tetap memvalidasi safety lokal dan dapat menolak perintah.";
});

function setFeedback(text, tone = "muted") {
  feedback.value = { text, tone };
}

function renderOutcome(command) {
  if (command.status === "executed") {
    setFeedback(
      `Perangkat menjalankan perintah ${command.command} (state ${command.state || "diperbarui"}).`,
      "ok"
    );
    return;
  }
  if (command.status === "rejected") {
    setFeedback(
      `Perangkat menolak ${command.command}: ${reasonLabel(command.reason) || "tanpa alasan"}.`,
      "crit"
    );
    return;
  }
  if (command.status === "expired") {
    setFeedback(`Perintah ${command.command} kedaluwarsa sebelum perangkat meng-ACK.`, "warn");
    return;
  }
  if (command.status === "failed") {
    setFeedback(`Perintah ${command.command} gagal dikirim ke broker.`, "crit");
  }
}

watch(
  () => {
    const command = activeCommand.value;
    if (!command) return "none";
    return [command.id, command.status, command.reason || "", command.state || "", command.ackedAt || ""].join("|");
  },
  () => {
    const command = activeCommand.value;
    if (!command || commandIsPending(command)) return;
    clearTimeout(timeoutTimer);
    timedOut.value = false;
    renderOutcome(command);
  }
);

function scheduleTimeout(command) {
  clearTimeout(timeoutTimer);
  const expiresAt = Date.parse(command.expiresAt);
  const remaining = Number.isFinite(expiresAt) ? expiresAt - Date.now() : 10000;
  const delay = Math.max(0, remaining) + 2500;

  timeoutTimer = setTimeout(() => {
    if (!activeCommandId.value) return;
    const current = activeCommand.value;
    if (commandIsPending(current)) {
      timedOut.value = true;
      setFeedback(
        `Perintah ${command.command} belum di-ACK dan sudah melewati batas waktu.`,
        "warn"
      );
    }
  }, delay);
}

async function sendCommand(type) {
  if (!canSend(type) || !props.machine) return;
  const confirmed = window.confirm(`Kirim perintah ${type} ke ${props.machine.id}?`);
  if (!confirmed) return;

  setFeedback(`Mengirim ${type}…`, "muted");
  try {
    const command = await api.createCommand(props.machine.id, {
      command: type,
      value: null,
      ttlSeconds: 10,
    });
    seedCommand.value = command;
    activeCommandId.value = command.id;
    timedOut.value = false;
    setFeedback(`${type} terkirim, menunggu ACK perangkat…`, "muted");
    scheduleTimeout(command);
  } catch (error) {
    if (error.status === 409) {
      setFeedback(`Perintah ${type} ditolak server: mesin sedang offline.`, "crit");
    } else if (error.status === 400) {
      setFeedback(`Perintah ${type} tidak valid.`, "crit");
    } else if (error.status === 502) {
      setFeedback("Gagal publish ke broker MQTT. Coba lagi setelah koneksi stabil.", "crit");
    } else {
      setFeedback(`Gagal mengirim perintah: ${error.message}`, "crit");
    }
  }
}

onBeforeUnmount(() => {
  clearTimeout(timeoutTimer);
});
</script>

<template>
  <section class="subsection controls-section" aria-labelledby="controlHeading">
    <h3 id="controlHeading">Kontrol jarak jauh</h3>
    <div class="controls" role="group" aria-label="Kirim perintah ke mesin">
      <button
        type="button"
        class="btn btn-start"
        :disabled="!canSend('START')"
        @click="sendCommand('START')"
      >
        START
      </button>
      <button
        type="button"
        class="btn btn-stop"
        :disabled="!canSend('STOP')"
        @click="sendCommand('STOP')"
      >
        STOP
      </button>
      <button
        type="button"
        class="btn btn-reset"
        :disabled="!canSend('RESET')"
        @click="sendCommand('RESET')"
      >
        RESET
      </button>
    </div>
    <p class="help">{{ controlHelp }}</p>
    <div class="feedback" :data-tone="feedback.tone" role="status" aria-live="polite">
      {{ feedback.text }}
    </div>
  </section>
</template>
