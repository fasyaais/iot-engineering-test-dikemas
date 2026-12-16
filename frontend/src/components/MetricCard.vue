<script setup>
import { computed } from "vue";

import { clamp, formatNumber } from "../lib/labels.js";

const props = defineProps({
  definition: { type: Object, required: true },
  value: { type: [Number, String, null], default: null },
});

const numeric = computed(() => Number(props.value));
const hasValue = computed(
  () => props.value !== null && props.value !== undefined && Number.isFinite(numeric.value)
);

const tone = computed(() => {
  if (!hasValue.value || props.definition.warn === null || props.definition.crit === null) {
    return "ok";
  }
  if (numeric.value >= props.definition.crit) return "crit";
  if (numeric.value >= props.definition.warn) return "warn";
  return "ok";
});

const scale = computed(() => {
  if (props.definition.crit !== null) return props.definition.crit * 1.25;
  return Math.max(100, hasValue.value ? numeric.value * 1.1 : 100);
});

const fillPct = computed(() =>
  hasValue.value ? clamp((numeric.value / scale.value) * 100, 0, 100) : 0
);
const warnPct = computed(() =>
  props.definition.warn !== null ? (props.definition.warn / scale.value) * 100 : 0
);
const critPct = computed(() =>
  props.definition.crit !== null ? (props.definition.crit / scale.value) * 100 : 0
);
const display = computed(() => formatNumber(props.value, props.definition.digits));
const limitsText = computed(() => {
  if (props.definition.warn === null) return "Tanpa ambang safety";
  const { warn, crit, unit } = props.definition;
  return `Peringatan ≥ ${warn} · Kritis ≥ ${crit} ${unit}`;
});
</script>

<template>
  <article class="metric" :data-metric="definition.id" :data-tone="tone">
    <div class="metric-head">
      <h3>{{ definition.label }}</h3>
      <p class="metric-value">
        <span>{{ display }}</span>
        <span class="unit">{{ definition.unit }}</span>
      </p>
    </div>
    <div class="metric-track" aria-hidden="true">
      <span class="metric-fill" :style="{ '--fill': `${fillPct}%` }"></span>
      <span
        v-if="definition.warn !== null"
        class="metric-tick warn"
        :style="{ left: `${warnPct}%` }"
      ></span>
      <span
        v-if="definition.crit !== null"
        class="metric-tick crit"
        :style="{ left: `${critPct}%` }"
      ></span>
    </div>
    <p class="metric-limits">{{ limitsText }}</p>
  </article>
</template>
