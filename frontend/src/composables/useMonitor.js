import { onBeforeUnmount, onMounted, ref } from "vue";

import { MACHINE_ID } from "../lib/labels.js";

const TELEMETRY_LIMIT = 150;
const EVENT_LIMIT = 12;
const COMMAND_LIMIT = 6;
const RECONNECT_BASE_MS = 1000;
const RECONNECT_MAX_MS = 10000;

function resolveWebSocketUrl() {
  if (import.meta.env.VITE_WS_URL) {
    return import.meta.env.VITE_WS_URL;
  }

  const apiBase = (import.meta.env.VITE_API_BASE_URL || "").replace(/\/$/, "");
  if (apiBase) {
    const parsed = new URL(apiBase, window.location.href);
    const protocol = parsed.protocol === "https:" ? "wss:" : "ws:";
    return `${protocol}//${parsed.host}/api/ws?machine=${encodeURIComponent(MACHINE_ID)}`;
  }

  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}/api/ws?machine=${encodeURIComponent(MACHINE_ID)}`;
}

export function useMonitor() {
  const machine = ref(null);
  const samples = ref([]);
  const events = ref([]);
  const commands = ref([]);
  const loading = ref(true);
  const apiReachable = ref(true);
  const lastUpdated = ref(null);
  const apiError = ref("");

  let socket = null;
  let reconnectTimer = null;
  let reconnectDelay = RECONNECT_BASE_MS;
  let disposed = false;

  function applySnapshot(data) {
    const machineList = Array.isArray(data.machines) ? data.machines : [];
    const selected =
      data.machine ||
      machineList.find((item) => item.id === MACHINE_ID) ||
      machineList[0] ||
      null;

    machine.value = selected;
    samples.value = Array.isArray(data.telemetry) ? data.telemetry.slice(-TELEMETRY_LIMIT) : [];
    events.value = Array.isArray(data.events) ? data.events.slice(0, EVENT_LIMIT) : [];
    commands.value = Array.isArray(data.commands) ? data.commands.slice(0, COMMAND_LIMIT) : [];
    loading.value = false;
    apiError.value = "";
  }

  function applyMachine(data) {
    if (!data || typeof data !== "object") return;
    if (!machine.value) {
      if (data.id === MACHINE_ID) machine.value = data;
      return;
    }
    if (machine.value.id === data.id) {
      machine.value = data;
    }
  }

  function applyTelemetry(sample) {
    if (!sample || typeof sample !== "object") return;
    const index = samples.value.findIndex((item) => item.sequence === sample.sequence);
    if (index >= 0) {
      const next = samples.value.slice();
      next[index] = sample;
      samples.value = next;
      return;
    }
    samples.value = [...samples.value, sample].slice(-TELEMETRY_LIMIT);
  }

  function applyEvent(event) {
    if (!event || !event.eventId) return;
    if (events.value.some((item) => item.eventId === event.eventId)) return;
    events.value = [event, ...events.value].slice(0, EVENT_LIMIT);
  }

  function applyCommand(command) {
    if (!command || !command.id) return;
    const index = commands.value.findIndex((item) => item.id === command.id);
    if (index >= 0) {
      const next = commands.value.slice();
      next[index] = { ...next[index], ...command };
      commands.value = next;
      return;
    }
    commands.value = [command, ...commands.value].slice(0, COMMAND_LIMIT);
  }

  function handleMessage(event) {
    let message;
    try {
      message = JSON.parse(event.data);
    } catch {
      return;
    }
    if (!message || typeof message !== "object") return;

    switch (message.type) {
      case "snapshot":
        applySnapshot(message.data || {});
        lastUpdated.value = new Date();
        break;
      case "machine":
        applyMachine(message.data);
        lastUpdated.value = new Date();
        break;
      case "telemetry":
        applyTelemetry(message.data);
        lastUpdated.value = new Date();
        break;
      case "event":
        applyEvent(message.data);
        lastUpdated.value = new Date();
        break;
      case "command":
        applyCommand(message.data);
        lastUpdated.value = new Date();
        break;
      case "error":
        apiError.value = "Server gagal mengirim snapshot data mesin.";
        break;
      case "ping":
        break;
      default:
        break;
    }
  }

  function connect() {
    if (disposed) return;
    clearTimeout(reconnectTimer);

    const ws = new WebSocket(resolveWebSocketUrl());
    socket = ws;

    ws.onopen = () => {
      if (socket !== ws) return;
      apiReachable.value = true;
      apiError.value = "";
      reconnectDelay = RECONNECT_BASE_MS;
    };

    ws.onmessage = (event) => {
      if (socket !== ws) return;
      handleMessage(event);
    };

    ws.onclose = () => {
      if (socket !== ws) return;
      socket = null;
      apiReachable.value = false;
      loading.value = false;
      if (disposed) return;

      apiError.value =
        "Koneksi WebSocket ke backend terputus. Mencoba menyambung ulang...";
      reconnectTimer = setTimeout(() => {
        connect();
        reconnectDelay = Math.min(reconnectDelay * 2, RECONNECT_MAX_MS);
      }, reconnectDelay);
    };

    ws.onerror = () => {
      // Penanganan dilakukan di onclose.
    };
  }

  onMounted(connect);
  onBeforeUnmount(() => {
    disposed = true;
    clearTimeout(reconnectTimer);
    if (socket) {
      const current = socket;
      socket = null;
      current.close();
    }
  });

  return {
    machine,
    samples,
    events,
    commands,
    loading,
    apiReachable,
    lastUpdated,
    apiError,
  };
}
