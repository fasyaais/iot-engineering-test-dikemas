<script setup>
defineProps({
  tone: { type: String, default: "muted" },
  text: { type: String, required: true },
});
</script>

<template>
  <div class="status-tag" :data-tone="tone">
    <span class="status-mark" aria-hidden="true"></span>
    <span>{{ text }}</span>
  </div>
</template>
