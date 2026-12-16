<script setup lang="ts">
import type { ChartConfig } from '@/components/ui/chart'
import type { UsageLatencySeries } from '@/shared/types/api'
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
  formatDurationMs,
  formatObservabilityBucket,
  type ObservabilityGrain,
} from '@/features/usage/utils/observability'
import { useI18n } from '@/shared/i18n'

interface ChartDatum {
  x: number
  bucketLabel: string
  p50?: number
  p95?: number
  p99?: number
  average?: number
}

const props = defineProps<{
  series: UsageLatencySeries
  grain: ObservabilityGrain
  loading?: boolean
}>()

const emit = defineEmits<{
  'update:grain': [grain: ObservabilityGrain]
}>()

const { t } = useI18n()
const colors = {
  p50: 'var(--cpa-success)',
  p95: 'var(--cpa-warning)',
  p99: 'var(--cpa-danger)',
  average: 'var(--muted-foreground)',
}

const chartData = computed<ChartDatum[]>(() => props.series.times.map((time, index) => ({
  x: index + 1,
  bucketLabel: formatObservabilityBucket(time, props.grain),
  p50: props.series.p50[index] ?? undefined,
  p95: props.series.p95[index] ?? undefined,
  p99: props.series.p99[index] ?? undefined,
  average: props.series.average[index] ?? undefined,
})))
const empty = computed(() => !props.series.sample_counts.some(count => count > 0))
const chartConfig = computed<ChartConfig>(() => ({
  p50: { label: 'P50', color: colors.p50 },
  p95: { label: 'P95', color: colors.p95 },
  p99: { label: 'P99', color: colors.p99 },
  average: { label: t('平均', 'Average'), color: colors.average },
}))
const tooltipTemplate = computed(() => componentToString(
  chartConfig.value,
  ChartTooltipContent,
  {
    indicator: 'line',
    labelKey: 'bucketLabel',
    valueFormatter: (value: unknown) => formatDurationMs(typeof value === 'number' ? value : null),
  },
))

function xLabel(value: number): string {
  return chartData.value[Math.max(0, Math.round(value) - 1)]?.bucketLabel ?? ''
}
</script>

<template>
  <ChartPanel
    class="observability-chart-panel observability-trend-panel"
    :title="t('延迟趋势', 'Latency trend')"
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
            :y="(item: ChartDatum) => item.p50"
            :color="colors.p50"
            :line-width="2"
          />
          <VisLine
            :x="(item: ChartDatum) => item.x"
            :y="(item: ChartDatum) => item.p95"
            :color="colors.p95"
            :line-width="2"
          />
          <VisLine
            :x="(item: ChartDatum) => item.x"
            :y="(item: ChartDatum) => item.p99"
            :color="colors.p99"
            :line-width="2"
          />
          <VisLine
            :x="(item: ChartDatum) => item.x"
            :y="(item: ChartDatum) => item.average"
            :color="colors.average"
            :line-width="2"
            :line-dash-array="[6, 4]"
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
            :tick-format="(value: number) => formatDurationMs(value)"
            :tick-line="false"
            :domain-line="false"
          />
          <ChartTooltip />
          <ChartCrosshair v-if="tooltipTemplate" :template="tooltipTemplate" color="transparent" />
        </VisXYContainer>
      </ChartContainer>
    </template>
    <div class="observability-legend">
      <span
        v-for="item in [
          { label: 'P50', color: colors.p50 },
          { label: 'P95', color: colors.p95 },
          { label: 'P99', color: colors.p99 },
          { label: t('平均', 'Average'), color: colors.average },
        ]" :key="item.label"
      >
        <i :style="{ background: item.color }" />{{ item.label }}
      </span>
      <em>{{ t('仅统计成功请求', 'Successful requests only') }}</em>
    </div>
  </ChartPanel>
</template>

<style scoped>
.observability-trend-panel.chart-panel.has-chart-footer :deep(.chart-body),
.observability-trend-panel.chart-panel.has-chart-footer :deep(.chart-surface),
.observability-trend-panel.chart-panel.has-chart-footer :deep(.chart-empty) {
  height: 208px;
}

.observability-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  color: var(--muted-foreground);
  font-size: 12px;
}

.observability-legend span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.observability-legend i {
  width: 8px;
  height: 8px;
  border-radius: 999px;
}

.observability-legend em {
  margin-left: auto;
  font-style: normal;
  white-space: nowrap;
}

.period-buttons {
  display: inline-flex;
  gap: 4px;
}
</style>
