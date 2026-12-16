<script setup lang="ts">
import type { ChartConfig } from '@/components/ui/chart'
import type { UsageLatencyHistogram, UsageTimingSummaries } from '@/shared/types/api'
import { VisAxis, VisStackedBar, VisXYContainer } from '@unovis/vue'
import { computed } from 'vue'

import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
} from '@/components/ui/chart'
import ChartPanel from '@/features/usage/components/ChartPanel.vue'
import { formatDurationMs } from '@/features/usage/utils/observability'
import { useI18n } from '@/shared/i18n'

interface ChartDatum {
  x: number
  label: string
  count: number
}

const histogramLabels = ['0–100ms', '100–250ms', '250–500ms', '0.5–1s', '1–2.5s', '2.5–5s', '5–10s', '≥10s']

const props = defineProps<{
  histogram: UsageLatencyHistogram
  timings: UsageTimingSummaries
  loading?: boolean
}>()

const { t } = useI18n()
const barColor = 'var(--chart-1)'
const chartData = computed<ChartDatum[]>(() => props.histogram.counts.map((count, index) => ({
  x: index + 1,
  label: histogramLabels[index] ?? String(props.histogram.edges_ms[index] ?? index),
  count,
})))
const empty = computed(() => props.histogram.sample_count === 0)
const chartConfig = computed<ChartConfig>(() => ({
  count: { label: t('请求数', 'Requests'), color: barColor },
}))
const tooltipTemplate = computed(() => componentToString(
  chartConfig.value,
  ChartTooltipContent,
  {
    indicator: 'dot',
    labelKey: 'label',
    valueFormatter: (value: unknown) => {
      if (typeof value !== 'number') return String(value)
      const share = props.histogram.sample_count > 0 ? value / props.histogram.sample_count : null
      const percent = share === null ? '' : ` (${(share * 100).toFixed(1)}%)`
      return `${value.toLocaleString()}${percent}`
    },
  },
))
const summaryGroups = computed(() => [
  { key: 'latency', label: t('整体延迟', 'Total latency'), summary: props.timings.latency },
  { key: 'first-content', label: t('首内容', 'First content'), summary: props.timings.first_content },
  { key: 'ttft', label: 'TTFT', summary: props.timings.ttft },
  { key: 'ttfa', label: 'TTFA', summary: props.timings.ttfa },
])

function xLabel(value: number): string {
  return chartData.value[Math.max(0, Math.round(value) - 1)]?.label ?? ''
}
</script>

<template>
  <ChartPanel
    class="observability-chart-panel observability-distribution-panel"
    :title="t('延迟分布', 'Latency distribution')"
    :empty="empty"
    :loading="loading"
  >
    <template #chart>
      <ChartContainer :config="chartConfig" cursor class="h-full min-h-0">
        <VisXYContainer
          :data="chartData"
          :margin="{ top: 12, right: 16, bottom: 4, left: 12 }"
          :y-domain="[0, undefined]"
        >
          <VisStackedBar
            :x="(item: ChartDatum) => item.x"
            :y="[(item: ChartDatum) => item.count]"
            :color="[barColor]"
            :bar-max-width="34"
            :rounded-corners="4"
            :bar-padding="0.18"
          />
          <VisAxis
            type="x"
            :x="(item: ChartDatum) => item.x"
            :num-ticks="chartData.length"
            :tick-format="xLabel"
            :tick-line="false"
            :domain-line="false"
            :grid-line="false"
            :tick-text-hide-overlapping="true"
            :tick-text-width="78"
          />
          <VisAxis
            type="y"
            position="left"
            :num-ticks="4"
            :tick-format="(value: number) => Math.round(value).toLocaleString()"
            :tick-line="false"
            :domain-line="false"
          />
          <ChartTooltip />
          <ChartCrosshair v-if="tooltipTemplate" :template="tooltipTemplate" color="transparent" />
        </VisXYContainer>
      </ChartContainer>
    </template>
    <div class="percentile-stack">
      <div v-for="group in summaryGroups" :key="group.key" class="percentile-group">
        <div class="percentile-heading">
          <span>{{ group.label }}</span>
          <em>n={{ group.summary.sample_count.toLocaleString() }}</em>
        </div>
        <div class="percentile-chips">
          <span v-for="rank in (['p50', 'p90', 'p95', 'p99'] as const)" :key="rank">
            <i>{{ rank.toUpperCase() }}</i>
            <strong>{{ formatDurationMs(group.summary[rank]) }}</strong>
          </span>
        </div>
      </div>
    </div>
  </ChartPanel>
</template>

<style scoped>
.observability-distribution-panel.chart-panel.has-chart-footer :deep(.chart-body),
.observability-distribution-panel.chart-panel.has-chart-footer :deep(.chart-surface),
.observability-distribution-panel.chart-panel.has-chart-footer :deep(.chart-empty) {
  height: 190px;
}

.percentile-stack {
  display: grid;
  gap: 8px;
}

.percentile-group {
  display: grid;
  gap: 6px;
}

.percentile-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--muted-foreground);
  font-size: 11px;
}

.percentile-heading em {
  font-style: normal;
  font-variant-numeric: tabular-nums;
}

.percentile-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.percentile-chips span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 7px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--cpa-surface-muted);
  color: var(--foreground);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.percentile-chips i {
  color: var(--muted-foreground);
  font-style: normal;
}
</style>
