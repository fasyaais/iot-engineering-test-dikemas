<script setup>
import { causeLabel, eventLabel, formatAbsolute, formatClock } from "../lib/labels.js";

defineProps({
  events: { type: Array, default: () => [] },
});

function eventMeta(event) {
  const parts = [causeLabel(event.cause)];
  if (Number(event.value)) parts.push(`nilai ${Number(event.value).toFixed(2)}`);
  return parts.join(" · ");
}
</script>

<template>
  <div class="event-list">
    <p v-if="events.length === 0" class="empty">
      Belum ada event. Fault, peringatan, dan perubahan konektivitas akan muncul di sini.
    </p>
    <template v-else>
      <article v-for="event in events" :key="event.eventId" class="event-row">
        <div class="event-top">
          <span class="event-type" :data-severity="event.severity || 'info'">
            {{ eventLabel(event.type) }}
          </span>
          <span class="row-time" :title="formatAbsolute(event.ts)">
            {{ formatClock(event.ts) }}
          </span>
        </div>
        <p class="event-meta">{{ eventMeta(event) }}</p>
      </article>
    </template>
  </div>
</template>
