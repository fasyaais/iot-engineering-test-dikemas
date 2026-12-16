<script setup>
import {
  COMMAND_STATUS_LABELS,
  commandStatusDescription,
  commandTone,
  formatClock,
  reasonLabel,
} from "../lib/labels.js";

defineProps({
  commands: { type: Array, default: () => [] },
});
</script>

<template>
  <div class="compact-list">
    <p v-if="commands.length === 0" class="empty">
      Belum ada perintah jarak jauh. Perintah dari panel kontrol akan tampil di sini beserta hasil
      ACK perangkat.
    </p>
    <template v-else>
      <div v-for="command in commands" :key="command.id" class="compact-row">
        <span class="row-time">{{ formatClock(command.issuedAt) }}</span>
        <div class="row-main">
          <span class="row-title">{{ command.command }}</span>
          <span class="row-detail">
            {{ command.reason ? reasonLabel(command.reason) : commandStatusDescription(command) }}
          </span>
        </div>
        <span class="row-status" :data-tone="commandTone(command.status)">
          {{ COMMAND_STATUS_LABELS[command.status] || command.status }}
        </span>
      </div>
    </template>
  </div>
</template>
