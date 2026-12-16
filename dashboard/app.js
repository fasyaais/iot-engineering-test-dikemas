const MACHINE_ID = "press-01";
const TREEMAP_LIMIT = 150;
const EVENT_LIMIT = 12;
const COMMAND_LIMIT = 6;
const RECONNECT_BASE_MS = 1000;
const RECONNECT_MAX_MS = 10000;

const LIMITS = {
  vibration: {
    id: "vibration",
    key: "vibration",
    label: "Getaran",
    unit: "g",
    warn: 0.4,
    crit: 0.6,
    digits: 2,
    valueId: "vibValue",
  },
  current: {
    id: "current",
    key: "current",
    label: "Arus",
    unit: "A",
    warn: 3.2,
    crit: 4.0,
    digits: 2,
    valueId: "currentValue",
  },
};

const elements = {
  uplinkBadge: document.getElementById("uplinkBadge"),
  uplinkText: document.getElementById("uplinkText"),
  updatedAt: document.getElementById("updatedAt"),
  apiError: document.getElementById("apiError"),
  stateBlock: document.getElementById("stateBlock"),
  stateText: document.getElementById("stateText"),
  stateNote: document.getElementById("stateNote"),
  offlineNotice: document.getElementById("offlineNotice"),
  lastSeen: document.getElementById("lastSeen"),
  heartbeat: document.getElementById("heartbeat"),
  motorState: document.getElementById("motorState"),
  relayState: document.getElementById("relayState"),
  valveState: document.getElementById("valveState"),
  alarmState: document.getElementById("alarmState"),
  outputsState: document.getElementById("outputsState"),
  controlHelp: document.getElementById("controlHelp"),
  commandFeedback: document.getElementById("commandFeedback"),
  commandsList: document.getElementById("commandsList"),
  eventsList: document.getElementById("eventsList"),
  charts: document.getElementById("charts"),
  chartCount: document.getElementById("chartCount"),
  controlButtons: Array.from(document.querySelectorAll("button[data-command]")),
};

let lastMachine = null;
let samplesCache = [];
let eventsCache = [];
let commandsCache = [];
let apiReachable = true;
let socket = null;
let reconnectTimer = null;
let reconnectDelay = RECONNECT_BASE_MS;
let commandTimeoutTimer = null;
let activeCommand = null;

const REASON_LABELS = {
  fault_latched: "FAULT masih terkunci, reset diperlukan",
  conditions_not_normal: "nilai sensor belum normal selama 5 sampel berturut-turut",
  emergency_stop_active: "e-stop masih aktif",
  command_expired: "perintah melewati batas waktu",
  device_mismatch: "perintah ditujukan ke perangkat lain",
  duplicate_command: "perintah duplikat sudah pernah diproses",
  unsafe_conditions: "kondisi sensor tidak aman untuk START",
  not_in_fault: "mesin tidak sedang dalam FAULT",
  not_running: "mesin tidak sedang RUNNING",
  already_running: "mesin sudah RUNNING",
  not_ready: "mesin belum siap",
  unknown_command: "tipe perintah tidak dikenal",
  missing_command_id: "commandId tidak ada",
};

const CAUSE_LABELS = {
  VIBRATION: "getaran melewati ambang kritis",
  OVERCURRENT: "arus melewati ambang kritis",
  SENSOR_FAULT: "pembacaan sensor tidak valid",
  EMERGENCY_STOP: "e-stop aktif",
  HIGH_VIBRATION: "getaran tinggi",
  HIGH_CURRENT: "arus tinggi",
  AVAILABILITY: "perubahan koneksi",
  HEARTBEAT_TIMEOUT: "heartbeat berhenti",
};

const EVENT_LABELS = {
  FAULT_TRIGGERED: "FAULT aktif",
  FAULT_CLEARED: "FAULT dibersihkan",
  WARNING_RAISED: "Peringatan sensor",
  WARNING_CLEARED: "Peringatan selesai",
  MACHINE_OFFLINE: "Mesin offline",
  MACHINE_ONLINE: "Mesin online",
};

const COMMAND_STATUS_LABELS = {
  pending: "MENUNGGU",
  sent: "TERKIRIM",
  executed: "DIEKSEKUSI",
  rejected: "DITOLAK",
  expired: "KEDALUWARSA",
  failed: "GAGAL",
};

function commandIsPending(command) {
  return command && (command.status === "pending" || command.status === "sent");
}

function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max);
}

function formatClock(iso) {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleTimeString("id-ID", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

function formatRelative(iso) {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  const diff = Math.max(0, Date.now() - date.getTime());
  if (diff < 5000) return "baru saja";
  if (diff < 60000) return `${Math.floor(diff / 1000)} dtk lalu`;
  if (diff < 3600000) return `${Math.floor(diff / 60000)} mnt lalu`;
  return `${Math.floor(diff / 3600000)} jam lalu`;
}

function formatAbsolute(iso) {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("id-ID", { hour12: false });
}

function reasonLabel(reason) {
  if (!reason) return "";
  return REASON_LABELS[reason] || reason;
}

function causeLabel(cause) {
  if (!cause) return "tanpa cause";
  return CAUSE_LABELS[cause] || cause;
}

function eventLabel(type) {
  return EVENT_LABELS[type] || type || "Event";
}

function setUplink(tone, text) {
  elements.uplinkBadge.dataset.tone = tone;
  elements.uplinkText.textContent = text;
}

function showBanner(message) {
  elements.apiError.textContent = message;
  elements.apiError.hidden = false;
}

function hideBanner() {
  elements.apiError.hidden = true;
}

function setFeedback(text, tone) {
  elements.commandFeedback.textContent = text;
  elements.commandFeedback.dataset.tone = tone || "muted";
}

function updateTimestamp() {
  elements.updatedAt.textContent = new Date().toLocaleTimeString("id-ID", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

async function fetchJSON(url, options = {}) {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 5000);
  try {
    const response = await fetch(url, {
      ...options,
      signal: controller.signal,
      headers: { Accept: "application/json", ...(options.headers || {}) },
    });
    let body = null;
    try {
      body = await response.json();
    } catch {
      body = null;
    }
    if (!response.ok) {
      const message = (body && (body.error || body.message)) || `HTTP ${response.status}`;
      const error = new Error(message);
      error.status = response.status;
      error.body = body;
      throw error;
    }
    return body;
  } finally {
    clearTimeout(timeout);
  }
}

function renderAll() {
  updateTimestamp();
  if (!lastMachine) {
    renderNoMachine();
    setUplink("muted", "Menunggu telemetry");
    return;
  }
  renderMachine(lastMachine, eventsCache);
  renderCommands(commandsCache);
  renderEvents(eventsCache);
  renderCharts(samplesCache);
  updateControls();
}

function applySnapshot(data) {
  const machines = Array.isArray(data.machines) ? data.machines : [];
  lastMachine =
    data.machine || machines.find((item) => item.id === MACHINE_ID) || machines[0] || null;
  samplesCache = Array.isArray(data.telemetry) ? data.telemetry.slice(-TREEMAP_LIMIT) : [];
  eventsCache = Array.isArray(data.events) ? data.events.slice(0, EVENT_LIMIT) : [];
  commandsCache = Array.isArray(data.commands) ? data.commands.slice(0, COMMAND_LIMIT) : [];
  apiReachable = true;
  hideBanner();
}

function applyMachine(data) {
  if (!data || typeof data !== "object") return;
  if (!lastMachine) {
    if (data.id === MACHINE_ID) lastMachine = data;
    return;
  }
  if (lastMachine.id === data.id) lastMachine = data;
}

function applyTelemetry(sample) {
  if (!sample || typeof sample !== "object") return;
  const index = samplesCache.findIndex((item) => item.sequence === sample.sequence);
  if (index >= 0) {
    samplesCache = samplesCache.slice();
    samplesCache[index] = sample;
    return;
  }
  samplesCache = [...samplesCache, sample].slice(-TREEMAP_LIMIT);
}

function applyEvent(event) {
  if (!event || !event.eventId) return;
  if (eventsCache.some((item) => item.eventId === event.eventId)) return;
  eventsCache = [event, ...eventsCache].slice(0, EVENT_LIMIT);
}

function applyCommand(command) {
  if (!command || !command.id) return;
  const index = commandsCache.findIndex((item) => item.id === command.id);
  if (index >= 0) {
    commandsCache = commandsCache.slice();
    commandsCache[index] = { ...commandsCache[index], ...command };
  } else {
    commandsCache = [command, ...commandsCache].slice(0, COMMAND_LIMIT);
  }

  if (activeCommand && activeCommand.id === command.id) {
    activeCommand = commandsCache.find((item) => item.id === command.id) || command;
    if (!commandIsPending(activeCommand)) {
      clearTimeout(commandTimeoutTimer);
      renderCommandOutcome(activeCommand);
    }
  }
}

function handleWsMessage(event) {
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
      break;
    case "machine":
      applyMachine(message.data);
      break;
    case "telemetry":
      applyTelemetry(message.data);
      break;
    case "event":
      applyEvent(message.data);
      break;
    case "command":
      applyCommand(message.data);
      break;
    case "error":
      showBanner("Server gagal mengirim snapshot data mesin.");
      break;
    case "ping":
      return;
    default:
      return;
  }
  renderAll();
}

function websocketUrl() {
  const protocol = location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${location.host}/api/ws?machine=${encodeURIComponent(MACHINE_ID)}`;
}

function connectWebSocket() {
  clearTimeout(reconnectTimer);
  const ws = new WebSocket(websocketUrl());
  socket = ws;

  ws.onopen = () => {
    if (socket !== ws) return;
    apiReachable = true;
    reconnectDelay = RECONNECT_BASE_MS;
    hideBanner();
  };

  ws.onmessage = (event) => {
    if (socket !== ws) return;
    handleWsMessage(event);
  };

  ws.onclose = () => {
    if (socket !== ws) return;
    socket = null;
    apiReachable = false;
    showBanner("Koneksi WebSocket ke backend terputus. Mencoba menyambung ulang...");
    setUplink("muted", "Server tidak terjangkau");
    updateControls();
    reconnectTimer = setTimeout(() => {
      connectWebSocket();
      reconnectDelay = Math.min(reconnectDelay * 2, RECONNECT_MAX_MS);
    }, reconnectDelay);
  };

  ws.onerror = () => {};
}

function renderNoMachine() {
  elements.stateBlock.dataset.state = "BOOT";
  elements.stateText.textContent = "MENUNGGU PERANGKAT";
  elements.stateNote.textContent =
    "Belum ada telemetry dari press-01. Jalankan simulasi Wokwi dan pastikan topic root firmware sama dengan backend.";
  elements.offlineNotice.hidden = true;
  elements.lastSeen.textContent = "—";
  elements.heartbeat.textContent = "—";

  for (const metric of Object.values(LIMITS)) {
    renderMetricCard(metric, null);
  }

  elements.motorState.textContent = "—";
  elements.relayState.textContent = "—";
  elements.valveState.textContent = "—";
  elements.alarmState.textContent = "—";
  elements.outputsState.textContent = "—";

  renderEmpty(
    elements.commandsList,
    "Belum ada mesin terdaftar. Perintah jarak jauh akan tampil di sini setelah telemetry pertama masuk."
  );
  renderEmpty(
    elements.eventsList,
    "Belum ada event. Fault, peringatan, dan perubahan konektivitas akan muncul di sini."
  );
  elements.charts.replaceChildren();
  renderEmpty(
    elements.charts,
    "Belum ada telemetry untuk digambar. Grafik muncul setelah perangkat mengirim sampel pertama."
  );
  elements.chartCount.textContent = "—";
  updateControls();
}

function stateDescription(state, online, events) {
  if (!online) {
    return "Menampilkan state terakhir; perangkat belum mengirim heartbeat baru.";
  }
  if (state === "FAULT") {
    const faultEvent = (events || []).find((item) => item.type === "FAULT_TRIGGERED");
    if (faultEvent) {
      return `Safe state aktif karena ${causeLabel(faultEvent.cause)}. Reset hanya berlaku setelah e-stop dilepas dan sensor normal.`;
    }
    return "Safe state aktif. Reset hanya berlaku setelah e-stop dilepas dan sensor normal.";
  }
  if (state === "RUNNING") {
    return "Motor aktif dan relay menyala. Safety lokal tetap memantau ambang kritis.";
  }
  if (state === "IDLE") {
    return "Siap menerima START. Perangkat memvalidasi ulang sensor dan e-stop sebelum menjalankan motor.";
  }
  return "Menunggu pembacaan sensor yang valid sebelum mesin siap.";
}

function renderMachine(machine, events) {
  const snapshot = machine.lastSnapshot && typeof machine.lastSnapshot === "object" ? machine.lastSnapshot : {};
  const state = snapshot.device_status || "BOOT";
  const online = Boolean(machine.online);

  elements.stateBlock.dataset.state = state;
  elements.stateText.textContent = state;
  elements.stateNote.textContent = stateDescription(state, online, events);

  elements.offlineNotice.hidden = online;
  elements.lastSeen.textContent = formatRelative(machine.lastSeenAt);
  elements.lastSeen.title = formatAbsolute(machine.lastSeenAt);
  elements.heartbeat.textContent = online ? "Aktif" : "Tidak ada sinyal";

  setUplink(online ? "online" : "offline", online ? "Uplink online" : "Uplink offline");

  for (const definition of Object.values(LIMITS)) {
    renderMetricCard(definition, snapshot[definition.key]);
  }

  elements.motorState.textContent = snapshot.motor_status ? "ON" : "OFF";
  elements.relayState.textContent = snapshot.relay_status ? "ON" : "OFF";

  const valvePercent = Number(snapshot.valve_percent);
  elements.valveState.textContent = Number.isFinite(valvePercent)
    ? `${valvePercent}% — ${valvePercent > 0 ? "terbuka" : "tertutup"}`
    : "—";
  elements.alarmState.textContent = snapshot.alarm_status ? "AKTIF" : "Mati";
  elements.outputsState.textContent =
    typeof snapshot.outputs_ok === "boolean" ? (snapshot.outputs_ok ? "OK" : "GAGAL") : "—";
}

function renderMetricCard(definition, value) {
  const card = document.querySelector(`.metric[data-metric="${definition.id}"]`);
  if (!card) return;
  const valueElement = document.getElementById(definition.valueId);
  const numeric = Number(value);
  const finite = value !== null && value !== undefined && Number.isFinite(numeric);

  valueElement.textContent = finite ? numeric.toFixed(definition.digits) : "—";

  let tone = "ok";
  if (finite && definition.warn !== null && definition.crit !== null) {
    if (numeric >= definition.crit) tone = "crit";
    else if (numeric >= definition.warn) tone = "warn";
  }
  card.dataset.tone = tone;

  const scale =
    definition.crit !== null
      ? definition.crit * 1.25
      : Math.max(100, finite ? numeric * 1.1 : 100);
  const fill = finite ? clamp((numeric / scale) * 100, 0, 100) : 0;
  card.style.setProperty("--fill", `${fill}%`);
  card.style.setProperty(
    "--warn-pct",
    definition.warn !== null ? `${(definition.warn / scale) * 100}%` : "0%"
  );
  card.style.setProperty(
    "--crit-pct",
    definition.crit !== null ? `${(definition.crit / scale) * 100}%` : "0%"
  );
}

function renderEmpty(container, message) {
  const empty = document.createElement("p");
  empty.className = "empty";
  empty.textContent = message;
  container.replaceChildren(empty);
}

function renderCommands(commands) {
  if (!commands || commands.length === 0) {
    renderEmpty(
      elements.commandsList,
      "Belum ada perintah jarak jauh. Perintah dari panel kontrol akan tampil di sini beserta hasil ACK perangkat."
    );
    return;
  }

  const fragment = document.createDocumentFragment();
  for (const command of commands) {
    const row = document.createElement("div");
    row.className = "compact-row";

    const time = document.createElement("span");
    time.className = "row-time";
    time.textContent = formatClock(command.issuedAt);

    const main = document.createElement("div");
    main.className = "row-main";
    const title = document.createElement("span");
    title.className = "row-title";
    title.textContent = command.command;
    const detail = document.createElement("span");
    detail.className = "row-detail";
    detail.textContent = command.reason
      ? reasonLabel(command.reason)
      : commandStatusDescription(command);
    main.append(title, detail);

    const status = document.createElement("span");
    status.className = "row-status";
    status.dataset.tone = commandTone(command.status);
    status.textContent = COMMAND_STATUS_LABELS[command.status] || command.status;

    row.append(time, main, status);
    fragment.append(row);
  }
  elements.commandsList.replaceChildren(fragment);
}

function commandStatusDescription(command) {
  switch (command.status) {
    case "pending":
    case "sent":
      return "Menunggu ACK dari perangkat.";
    case "executed":
      return `Perangkat melaporkan state ${command.state || "setelah perintah"}.`;
    case "rejected":
      return "Perangkat menolak perintah.";
    case "expired":
      return "Batas waktu habis sebelum perangkat meng-ACK.";
    case "failed":
      return "Gagal dikirim ke broker MQTT.";
    default:
      return "";
  }
}

function commandTone(status) {
  if (status === "executed") return "ok";
  if (status === "rejected" || status === "failed") return "crit";
  if (status === "expired") return "warn";
  return "muted";
}

function renderEvents(events) {
  if (!events || events.length === 0) {
    renderEmpty(
      elements.eventsList,
      "Belum ada event. Fault, peringatan, dan perubahan konektivitas akan muncul di sini."
    );
    return;
  }

  const fragment = document.createDocumentFragment();
  for (const event of events) {
    const row = document.createElement("article");
    row.className = "event-row";

    const top = document.createElement("div");
    top.className = "event-top";
    const title = document.createElement("span");
    title.className = "event-type";
    title.dataset.severity = event.severity || "info";
    title.textContent = eventLabel(event.type);
    const time = document.createElement("span");
    time.className = "row-time";
    time.textContent = formatClock(event.ts);
    time.title = formatAbsolute(event.ts);
    top.append(title, time);

    const meta = document.createElement("p");
    meta.className = "event-meta";
    const parts = [causeLabel(event.cause)];
    if (Number(event.value)) parts.push(`nilai ${Number(event.value).toFixed(2)}`);
    meta.textContent = parts.join(" · ");

    row.append(top, meta);
    fragment.append(row);
  }
  elements.eventsList.replaceChildren(fragment);
}

function updateControls() {
  const machine = lastMachine;
  const snapshot = machine && machine.lastSnapshot && typeof machine.lastSnapshot === "object" ? machine.lastSnapshot : {};
  const state = snapshot.device_status || "BOOT";
  const online = Boolean(machine && machine.online);
  const reachable = apiReachable && Boolean(machine);
  const busy = commandIsPending(activeCommand);

  for (const button of elements.controlButtons) {
    const command = button.dataset.command;
    let enabled = false;
    if (reachable && online && !busy) {
      if (command === "START") enabled = state === "IDLE";
      if (command === "STOP") enabled = state === "RUNNING";
      if (command === "RESET") enabled = state === "FAULT";
    }
    button.disabled = !enabled;
  }

  if (!apiReachable) {
    elements.controlHelp.textContent = "Backend tidak terjangkau; kontrol jarak jauh dinonaktifkan sampai API kembali.";
  } else if (!machine) {
    elements.controlHelp.textContent = "Menunggu mesin ditemukan lewat telemetry.";
  } else if (!online) {
    elements.controlHelp.textContent =
      "Kontrol jarak jauh nonaktif saat uplink offline. Operator tetap dapat memakai tombol lokal di mesin.";
  } else if (busy) {
    elements.controlHelp.textContent = `Menunggu ACK perangkat untuk perintah ${activeCommand.command}…`;
  } else if (state === "FAULT") {
    elements.controlHelp.textContent =
      "Reset hanya diterima setelah e-stop dilepas dan sensor berada di bawah ambang peringatan selama 5 sampel.";
  } else {
    elements.controlHelp.textContent =
      "Perintah hanya request. Perangkat tetap memvalidasi safety lokal dan dapat menolak perintah.";
  }
}

function renderCharts(samples) {
  const data = Array.isArray(samples) ? samples.slice() : [];
  elements.charts.replaceChildren();
  elements.chartCount.textContent = data.length ? `${data.length} sampel` : "Belum ada sampel";

  if (data.length === 0) {
    renderEmpty(
      elements.charts,
      "Belum ada telemetry. Grafik muncul setelah perangkat mengirim sampel pertama."
    );
    return;
  }

  const ordered = orderSamples(data);
  for (const definition of Object.values(LIMITS)) {
    const values = ordered
      .map((sample) => ({ time: sample.parsedTime, value: Number(sample[definition.key]) }))
      .filter((item) => Number.isFinite(item.value));

    const row = document.createElement("div");
    row.className = "chart-row";

    const head = document.createElement("div");
    head.className = "chart-head";
    const label = document.createElement("span");
    label.className = "chart-label";
    label.textContent = definition.label;
    const current = document.createElement("span");
    current.className = "chart-current";
    const latest = values.length ? values[values.length - 1].value : null;
    const thresholdText =
      definition.warn !== null && definition.crit !== null
        ? ` · peringatan ${definition.warn} · kritis ${definition.crit}`
        : "";
    current.textContent =
      latest === null
        ? "tidak ada data"
        : `${latest.toFixed(definition.digits)} ${definition.unit}${thresholdText}`;
    head.append(label, current);
    row.append(head);

    if (values.length < 2) {
      const note = document.createElement("p");
      note.className = "chart-note";
      note.textContent = "Menunggu minimal dua sampel telemetry untuk menggambar tren.";
      row.append(note);
      elements.charts.append(row);
      continue;
    }

    const width = 900;
    const height = 86;
    const padX = 6;
    const padY = 7;
    const maxObserved = Math.max(...values.map((item) => item.value));
    const maxValue =
      (definition.crit !== null
        ? Math.max(definition.crit * 1.2, maxObserved)
        : maxObserved) * 1.05;
    const yMax = maxValue > 0 ? maxValue : 1;
    const xValues = values.map((item) => item.time);
    const xMin = Math.min(...xValues);
    const xMax = Math.max(...xValues);
    const useTime = Number.isFinite(xMin) && Number.isFinite(xMax) && xMax > xMin;

    const xFor = (time, index) => {
      if (useTime) return padX + ((time - xMin) / (xMax - xMin)) * (width - padX * 2);
      return padX + (index / (values.length - 1)) * (width - padX * 2);
    };
    const yFor = (value) => {
      const normalized = clamp(value / yMax, 0, 1);
      return height - padY - normalized * (height - padY * 2);
    };

    const svg = createSvg("svg", {
      class: "chart-svg",
      viewBox: `0 0 ${width} ${height}`,
      preserveAspectRatio: "none",
      role: "img",
      "aria-label": `${definition.label} dalam ${definition.unit}: nilai terakhir ${
        latest !== null ? latest.toFixed(definition.digits) : "tidak tersedia"
      }${
        definition.warn !== null && definition.crit !== null
          ? `, ambang peringatan ${definition.warn}, ambang kritis ${definition.crit}`
          : ""
      }`,
    });

    const points = values.map((item, index) => `${xFor(item.time, index).toFixed(1)},${yFor(item.value).toFixed(1)}`);

    const base = createSvg("line", {
      x1: padX,
      x2: width - padX,
      y1: height - 1,
      y2: height - 1,
      class: "line-base",
    });
    svg.append(base);

    if (definition.warn !== null) {
      const warnY = yFor(definition.warn);
      if (warnY >= padY && warnY <= height - padY) {
        svg.append(createSvg("line", { x1: padX, x2: width - padX, y1: warnY, y2: warnY, class: "line-warn" }));
      }
    }
    if (definition.crit !== null) {
      const critY = yFor(definition.crit);
      if (critY >= padY && critY <= height - padY) {
        svg.append(createSvg("line", { x1: padX, x2: width - padX, y1: critY, y2: critY, class: "line-crit" }));
      }
    }

    svg.append(createSvg("polyline", { points: points.join(" "), class: "line-value" }));
    row.append(svg);
    elements.charts.append(row);
  }
}

function orderSamples(samples) {
  const withTime = samples.map((sample, index) => {
    const parsed = Date.parse(sample.timestamp || sample.receivedAt);
    return { ...sample, parsedTime: Number.isFinite(parsed) ? parsed : index, originalIndex: index };
  });
  return withTime.sort((a, b) => {
    if (a.parsedTime === b.parsedTime) return a.originalIndex - b.originalIndex;
    return a.parsedTime - b.parsedTime;
  });
}

function createSvg(tag, attributes) {
  const element = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [name, value] of Object.entries(attributes)) {
    element.setAttribute(name, String(value));
  }
  return element;
}

async function sendCommand(type) {
  const button = elements.controlButtons.find((item) => item.dataset.command === type);
  if (!button || button.disabled) return;
  const machine = lastMachine;
  if (!machine) return;

  const confirmed = window.confirm(`Kirim perintah ${type} ke ${machine.id}?`);
  if (!confirmed) return;

  setFeedback(`Mengirim ${type}…`, "muted");
  try {
    const command = await fetchJSON(`/api/machines/${encodeURIComponent(machine.id)}/commands`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ command: type, value: null, ttlSeconds: 10 }),
    });
    activeCommand = command;
    setFeedback(`${type} terkirim — menunggu ACK perangkat…`, "muted");
    updateControls();
    scheduleCommandTimeout(command);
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
    updateControls();
  }
}

function scheduleCommandTimeout(command) {
  clearTimeout(commandTimeoutTimer);
  const expiresAt = Date.parse(command.expiresAt);
  const remaining = Number.isFinite(expiresAt) ? expiresAt - Date.now() : 10000;

  commandTimeoutTimer = setTimeout(() => {
    if (!activeCommand || activeCommand.id !== command.id) return;
    if (!commandIsPending(activeCommand)) return;
    setFeedback(
      `Perintah ${command.command} belum di-ACK dan sudah melewati batas waktu.`,
      "warn"
    );
    activeCommand = { ...activeCommand, status: "expired" };
    updateControls();
  }, Math.max(0, remaining) + 2500);
}

function renderCommandOutcome(command) {
  if (command.status === "executed") {
    setFeedback(`Perangkat menjalankan perintah ${command.command} (state ${command.state || "diperbarui"}).`, "ok");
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

function init() {
  for (const button of elements.controlButtons) {
    button.addEventListener("click", () => sendCommand(button.dataset.command));
  }
  setFeedback("Belum ada perintah yang dikirim dari sesi ini.", "muted");
  updateControls();
  connectWebSocket();
}

init();
