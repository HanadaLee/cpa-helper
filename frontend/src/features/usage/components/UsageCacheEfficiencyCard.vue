<script setup lang="ts">
import type { ChartConfig } from '@/components/ui/chart'
import type { UsageCacheSummary, UsageCacheTrendPoint } from '@/shared/types/api'
import { VisAxis, VisLine, VisXYContainer } from '@unovis/vue'
import { computed } from 'vue'

import { Button } from '@/components/ui/button'
import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
} from '@/components/ui/chart'
import ChartPanel from '@/features/usage/components/ChartPanel.vue'
import {
  formatObservabilityBucket,
  formatPercent,
  type ObservabilityGrain,
} from '@/features/usage/utils/observability'
import { useI18n } from '@/shared/i18n'
import { formatCompact, formatInteger } from '@/shared/utils/format'

interface ChartDatum {
  x: number
  bucketLabel: string
  rate?: number
}

const props = defineProps<{
  summary: UsageCacheSummary
  points: UsageCacheTrendPoint[]
  grain: ObservabilityGrain
  loading?: boolean
}>()

const emit = defineEmits<{
  'update:grain': [grain: ObservabilityGrain]
}>()

const { t } = useI18n()
const rateColor = 'var(--cpa-success)'
const chartData = computed<ChartDatum[]>(() => props.points.map((point, index) => ({
  x: index + 1,
  bucketLabel: formatObservabilityBucket(point.timestamp_ms, props.grain),
  rate: point.cache_rate ?? undefined,
})))
const empty = computed(() => props.summary.requests === 0 || props.points.every(point => point.requests === 0))
const chartConfig = computed<ChartConfig>(() => ({
  rate: { label: t('缓存读取率', 'Cache read rate'), color: rateColor },
}))
const tooltipTemplate = computed(() => componentToString(
  chartConfig.value,
  ChartTooltipContent,
  {
    indicator: 'line',
    labelKey: 'bucketLabel',
    valueFormatter: (value: unknown) => formatPercent(typeof value === 'number' ? value : null),
  },
))
const summaryStats = computed(() => [
  {
    key: 'read-rate',
    label: t('缓存读取率', 'Cache read rate'),
    value: formatPercent(props.summary.cache_read_rate),
    hint: t(
      `${formatCompact(props.summary.cache_read_tokens)} / ${formatCompact(props.summary.input_tokens)} 输入 Token`,
      `${formatCompact(props.summary.cache_read_tokens)} / ${formatCompact(props.summary.input_tokens)} input tokens`,
    ),
  },
  {
    key: 'hit-ratio',
    label: t('命中请求占比', 'Cached request ratio'),
    value: formatPercent(props.summary.cache_hit_request_ratio),
    hint: t(
      `${formatInteger(props.summary.cached_requests)} / ${formatInteger(props.summary.requests)} 次请求`,
      `${formatInteger(props.summary.cached_requests)} / ${formatInteger(props.summary.requests)} requests`,
    ),
  },
  {
    key: 'write-tokens',
    label: t('缓存写入 Token', 'Cache write tokens'),
    value: formatCompact(props.summary.cache_write_tokens),
    hint: '',
  },
])

function xLabel(value: number): string {
  return chartData.value[Math.max(0, Math.round(value) - 1)]?.bucketLabel ?? ''
}
</script>

<template>
  <ChartPanel
    class="observability-chart-panel observability-trend-panel"
    :title="t('缓存效率', 'Cache efficiency')"
    :empty="empty"
    :loading="loading"
  >
    <template #actions>
      <div class="period-buttons">
        <Button
          size="xs"
          :variant="grain === 'hour' ? 'default' : 'outline'"
          :aria-pressed="grain === 'hour'"
          @click="emit('update:grain', 'hour')"
        >
          {{ t('按小时', 'Hourly') }}
        </Button>
        <Button
          size="xs"
          :variant="grain === 'day' ? 'default' : 'outline'"
          :aria-pressed="grain === 'day'"
          @click="emit('update:grain', 'day')"
        >
          {{ t('按天', 'Daily') }}
        </Button>
      </div>
    </template>
    <template #chart>
      <ChartContainer :config="chartConfig" cursor class="h-full min-h-0">
        <VisXYContainer
          :data="chartData"
          :margin="{ top: 12, right: 18, bottom: 4, left: 12 }"
          :y-domain="[0, undefined]"
        >
          <VisLine
            :x="(item: ChartDatum) => item.x"
            :y="(item: ChartDatum) => item.rate"
            :color="rateColor"
            :line-width="2.5"
          />
          <VisAxis
            type="x"
            :x="(item: ChartDatum) => item.x"
            :num-ticks="Math.min(Math.max(chartData.length, 1), 6)"
            :tick-format="xLabel"
            :tick-line="false"
            :domain-line="false"
            :grid-line="false"
            :tick-text-hide-overlapping="true"
            :tick-text-width="104"
          />
          <VisAxis
            type="y"
            position="left"
            :num-ticks="4"
            :tick-format="(value: number) => formatPercent(value, 0)"
            :tick-line="false"
            :domain-line="false"
          />
          <ChartTooltip />
          <ChartCrosshair v-if="tooltipTemplate" :template="tooltipTemplate" color="transparent" />
        </VisXYContainer>
      </ChartContainer>
    </template>
    <div class="cache-summary-grid">
      <div v-for="item in summaryStats" :key="item.key" class="cache-summary-item">
        <span>{{ item.label }}</span>
        <strong>{{ item.value }}</strong>
        <small v-if="item.hint">{{ item.hint }}</small>
      </div>
    </div>
  </ChartPanel>
</template>

<style scoped>
.observability-trend-panel.chart-panel.has-chart-footer :deep(.chart-body),
.observability-trend-panel.chart-panel.has-chart-footer :deep(.chart-surface),
.observability-trend-panel.chart-panel.has-chart-footer :deep(.chart-empty) {
  height: 176px;
}

.cache-summary-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.cache-summary-item {
  display: grid;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--cpa-surface-muted);
}

.cache-summary-item span,
.cache-summary-item small {
  color: var(--muted-foreground);
  font-size: 11px;
}

.cache-summary-item strong {
  color: var(--foreground);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}

.period-buttons {
  display: inline-flex;
  gap: 4px;
}

@media (max-width: 640px) {
  .cache-summary-grid {
    grid-template-columns: 1fr;
  }
}
</style>
