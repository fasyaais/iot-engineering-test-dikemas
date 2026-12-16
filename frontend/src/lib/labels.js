export const MACHINE_ID = "press-01";

export const LIMITS = {
  vibration: {
    id: "vibration",
    key: "vibration",
    label: "Getaran",
    unit: "g",
    warn: 0.4,
    crit: 0.6,
    digits: 2,
  },
  current: {
    id: "current",
    key: "current",
    label: "Arus",
    unit: "A",
    warn: 3.2,
    crit: 4,
    digits: 2,
  },
};

export const METRICS = Object.values(LIMITS);

export const REASON_LABELS = {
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
  publish_failed: "gagal publish ke broker MQTT",
};

export const CAUSE_LABELS = {
  VIBRATION: "getaran melewati ambang kritis",
  OVERCURRENT: "arus melewati ambang kritis",
  SENSOR_FAULT: "pembacaan sensor tidak valid",
  EMERGENCY_STOP: "e-stop aktif",
  HIGH_VIBRATION: "getaran tinggi",
  HIGH_CURRENT: "arus tinggi",
  AVAILABILITY: "perubahan koneksi",
  HEARTBEAT_TIMEOUT: "heartbeat berhenti",
};

export const EVENT_LABELS = {
  FAULT_TRIGGERED: "FAULT aktif",
  FAULT_CLEARED: "FAULT dibersihkan",
  WARNING_RAISED: "Peringatan sensor",
  WARNING_CLEARED: "Peringatan selesai",
  MACHINE_OFFLINE: "Mesin offline",
  MACHINE_ONLINE: "Mesin online",
};

export const COMMAND_STATUS_LABELS = {
  pending: "MENUNGGU",
  sent: "TERKIRIM",
  executed: "DIEKSEKUSI",
  rejected: "DITOLAK",
  expired: "KEDALUWARSA",
  failed: "GAGAL",
};

export function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max);
}

export function formatNumber(value, digits) {
  if (value === null || value === undefined) return "—";
  const numeric = Number(value);
  if (!Number.isFinite(numeric)) return "—";
  return numeric.toFixed(digits);
}

export function formatClock(iso) {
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

export function formatRelative(iso) {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  const diff = Math.max(0, Date.now() - date.getTime());
  if (diff < 5000) return "baru saja";
  if (diff < 60000) return `${Math.floor(diff / 1000)} dtk lalu`;
  if (diff < 3600000) return `${Math.floor(diff / 60000)} mnt lalu`;
  return `${Math.floor(diff / 3600000)} jam lalu`;
}

export function formatAbsolute(iso) {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("id-ID", { hour12: false });
}

export function reasonLabel(reason) {
  if (!reason) return "";
  return REASON_LABELS[reason] || reason;
}

export function causeLabel(cause) {
  if (!cause) return "tanpa cause";
  return CAUSE_LABELS[cause] || cause;
}

export function eventLabel(type) {
  return EVENT_LABELS[type] || type || "Event";
}

export function commandIsPending(command) {
  return Boolean(command && (command.status === "pending" || command.status === "sent"));
}

export function commandTone(status) {
  if (status === "executed") return "ok";
  if (status === "rejected" || status === "failed") return "crit";
  if (status === "expired") return "warn";
  return "muted";
}

export function commandStatusDescription(command) {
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

export function stateDescription(state, online, events) {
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
