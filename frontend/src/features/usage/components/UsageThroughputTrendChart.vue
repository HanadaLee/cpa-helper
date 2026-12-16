<script setup lang="ts">
import type { ChartConfig } from '@/components/ui/chart'
import type { UsageThroughputPoint } from '@/shared/types/api'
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
  formatThroughput,
  throughputRate,
  type ObservabilityGrain,
} from '@/features/usage/utils/observability'
import { useI18n } from '@/shared/i18n'

interface ChartDatum {
  x: number
  bucketLabel: string
  output?: number
  average?: number
  visible?: number
}

const props = defineProps<{
  points: UsageThroughputPoint[]
  grain: ObservabilityGrain
  loading?: boolean
}>()

const emit = defineEmits<{
  'update:grain': [grain: ObservabilityGrain]
}>()

const { t } = useI18n()
const colors = {
  output: 'var(--chart-1)',
  average: 'var(--muted-foreground)',
  visible: 'var(--cpa-success)',
}

const chartData = computed<ChartDatum[]>(() => props.points.map((point, index) => ({
  x: index + 1,
  bucketLabel: formatObservabilityBucket(point.timestamp_ms, props.grain),
  output: throughputRate(point.output_tokens, point.decode_duration_ms) ?? undefined,
  average: throughputRate(point.average_tokens, point.average_duration_ms) ?? undefined,
  visible: throughputRate(point.visible_tokens, point.visible_duration_ms) ?? undefined,
})))
const empty = computed(() => !props.points.some(point => point.average_samples > 0))
const chartConfig = computed<ChartConfig>(() => ({
  output: { label: t('输出 TPS', 'Output TPS'), color: colors.output },
  average: { label: t('平均 TPS', 'Average TPS'), color: colors.average },
  visible: { label: t('可见输出 TPS', 'Visible output TPS'), color: colors.visible },
}))
const tooltipTemplate = computed(() => componentToString(
  chartConfig.value,
  ChartTooltipContent,
  {
    indicator: 'line',
    labelKey: 'bucketLabel',
    valueFormatter: (value: unknown) => formatThroughput(typeof value === 'number' ? value : null),
  },
))

function xLabel(value: number): string {
  return chartData.value[Math.max(0, Math.round(value) - 1)]?.bucketLabel ?? ''
}
</script>

<template>
  <ChartPanel
    class="observability-chart-panel observability-trend-panel"
    :title="t('吞吐趋势', 'Throughput trend')"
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
            :y="(item: ChartDatum) => item.output"
            :color="colors.output"
            :line-width="2"
          />
          <VisLine
            :x="(item: ChartDatum) => item.x"
            :y="(item: ChartDatum) => item.average"
            :color="colors.average"
            :line-width="2"
            :line-dash-array="[6, 4]"
          />
          <VisLine
            :x="(item: ChartDatum) => item.x"
            :y="(item: ChartDatum) => item.visible"
            :color="colors.visible"
            :line-width="2"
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
            :tick-format="(value: number) => formatThroughput(value)"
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
          { label: t('输出 TPS', 'Output TPS'), color: colors.output },
          { label: t('平均 TPS', 'Average TPS'), color: colors.average },
          { label: t('可见输出 TPS', 'Visible output TPS'), color: colors.visible },
        ]" :key="item.label"
      >
        <i :style="{ background: item.color }" />{{ item.label }}
      </span>
      <em>{{ t('按桶内累计 Token 与耗时计算', 'Aggregated tokens divided by elapsed time per bucket') }}</em>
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
