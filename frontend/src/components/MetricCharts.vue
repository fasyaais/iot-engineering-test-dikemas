<script setup>
import { computed } from "vue";

import { METRICS, formatNumber } from "../lib/labels.js";

const props = defineProps({
  samples: { type: Array, default: () => [] },
});

const orderedSamples = computed(() => {
  return props.samples
    .map((sample, index) => {
      const parsed = Date.parse(sample.timestamp || sample.receivedAt);
      return {
        ...sample,
        parsedTime: Number.isFinite(parsed) ? parsed : index,
        originalIndex: index,
      };
    })
    .sort((a, b) => {
      if (a.parsedTime === b.parsedTime) return a.originalIndex - b.originalIndex;
      return a.parsedTime - b.parsedTime;
    });
});

const charts = computed(() => {
  const width = 900;
  const height = 86;
  const padX = 6;
  const padY = 7;

  return METRICS.map((definition) => {
    const values = orderedSamples.value
      .map((sample) => ({ time: sample.parsedTime, value: Number(sample[definition.key]) }))
      .filter((item) => Number.isFinite(item.value));
    const latest = values.length ? values[values.length - 1].value : null;
    const thresholdText =
      definition.warn !== null && definition.crit !== null
        ? ` · peringatan ${definition.warn} · kritis ${definition.crit}`
        : "";
    const summary =
      latest === null
        ? "tidak ada data"
        : `${formatNumber(latest, definition.digits)} ${definition.unit}${thresholdText}`;

    if (values.length < 2) {
      return {
        definition,
        summary,
        hasEnough: false,
      };
    }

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
      const normalized = Math.min(Math.max(value / yMax, 0), 1);
      return height - padY - normalized * (height - padY * 2);
    };

    const points = values
      .map((item, index) => `${xFor(item.time, index).toFixed(1)},${yFor(item.value).toFixed(1)}`)
      .join(" ");

    const warnY = definition.warn !== null ? yFor(definition.warn) : null;
    const critY = definition.crit !== null ? yFor(definition.crit) : null;

    const ariaLabel = `${definition.label} dalam ${definition.unit}: nilai terakhir ${
      latest !== null ? formatNumber(latest, definition.digits) : "tidak tersedia"
    }${
      definition.warn !== null && definition.crit !== null
        ? `, ambang peringatan ${definition.warn}, ambang kritis ${definition.crit}`
        : ""
    }`;

    return {
      definition,
      summary,
      hasEnough: true,
      points,
      warnY,
      critY,
      warnVisible: warnY !== null && warnY >= padY && warnY <= height - padY,
      critVisible: critY !== null && critY >= padY && critY <= height - padY,
      ariaLabel,
    };
  });
});
</script>

<template>
  <div class="charts">
    <p v-if="samples.length === 0" class="empty">
      Belum ada telemetry untuk digambar. Grafik muncul setelah perangkat mengirim sampel pertama.
    </p>
    <template v-else>
      <div v-for="chart in charts" :key="chart.definition.id" class="chart-row">
        <div class="chart-head">
          <span class="chart-label">{{ chart.definition.label }}</span>
          <span class="chart-current">{{ chart.summary }}</span>
        </div>

        <p v-if="!chart.hasEnough" class="chart-note">
          Menunggu minimal dua sampel telemetry untuk menggambar tren.
        </p>
        <svg
          v-else
          class="chart-svg"
          viewBox="0 0 900 86"
          preserveAspectRatio="none"
          role="img"
          :aria-label="chart.ariaLabel"
        >
          <line x1="6" x2="894" y1="85" y2="85" class="line-base" />
          <line
            v-if="chart.warnVisible"
            x1="6"
            x2="894"
            :y1="chart.warnY"
            :y2="chart.warnY"
            class="line-warn"
          />
          <line
            v-if="chart.critVisible"
            x1="6"
            x2="894"
            :y1="chart.critY"
            :y2="chart.critY"
            class="line-crit"
          />
          <polyline :points="chart.points" class="line-value" />
        </svg>
      </div>
    </template>
  </div>
</template>
