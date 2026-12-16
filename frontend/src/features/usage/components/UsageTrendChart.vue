<script setup lang="ts">
import type { ChartConfig } from '@/components/ui/chart'
import { VisArea, VisAxis, VisLine, VisStackedBar, VisXYContainer } from '@unovis/vue'
import { computed, ref } from 'vue'

import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
} from '@/components/ui/chart'
import { formatCompact } from '@/shared/utils/format'

interface TrendChartPoint {
  bucket: string
  records: number
  total_tokens?: number
  failed_records: number
}

interface ChartDatum {
  x: number
  bucketLabel: string
  requests: number
  success: number
  tokens: number
  tokenPlot: number
  failed: number
}

interface TrendAxisScale {
  max: number
  ticks: number[]
}

interface TrendAxisLayout {
  top: number
  height: number
}

const props = defineProps<{
  data: TrendChartPoint[]
  requestsVisible: boolean
  tokensVisible: boolean
  failedVisible: boolean
  requestsLabel: string
  failedLabel: string
  formatBucket: (value: string) => string
}>()

const requestsColor = 'var(--chart-2)'
const tokensColor = 'var(--chart-4)'
const failedColor = 'var(--destructive)'

function niceAxisScale(maximum: number, minimumStep: number): TrendAxisScale {
  const rawStep = Math.max(maximum, 1) / 4
  const magnitude = 10 ** Math.floor(Math.log10(rawStep))
  const fraction = rawStep / magnitude
  const factor = fraction <= 1 ? 1 : fraction <= 2 ? 2 : fraction <= 2.5 ? 2.5 : fraction <= 5 ? 5 : 10
  let step = factor * magnitude
  if (minimumStep > 0) {
    step = Math.max(minimumStep, Math.ceil(step / minimumStep) * minimumStep)
  }
  const axisMax = step * 4
  return { max: axisMax, ticks: [0, step, step * 2, step * 3, axisMax] }
}

const requestMaximum = computed(() => Math.max(
  1,
  ...props.data.map((item) => Math.max(item.records, item.failed_records)),
))
const tokenMaximum = computed(() => Math.max(0, ...props.data.map((item) => item.total_tokens ?? 0)))
const axisScale = computed(() => {
  const requests = niceAxisScale(requestMaximum.value, 1)
  const tokens = tokenMaximum.value > 0 ? niceAxisScale(tokenMaximum.value, 0) : { max: 0, ticks: [0] }
  return {
    requests,
    tokens,
    tokenScale: tokens.max > 0 ? requests.max / tokens.max : 1,
  }
})
const chartData = computed<ChartDatum[]>(() => props.data.map((item, index) => ({
  x: index + 1,
  bucketLabel: props.formatBucket(item.bucket),
  requests: item.records,
  success: Math.max(0, item.records - Math.max(0, item.failed_records)),
  tokens: item.total_tokens ?? 0,
  tokenPlot: (item.total_tokens ?? 0) * axisScale.value.tokenScale,
  failed: Math.min(Math.max(0, item.failed_records), Math.max(0, item.records)),
})))
const axisLayout = ref<TrendAxisLayout | null>(null)
const rightAxisLabels = computed(() => {
  const layout = axisLayout.value
  if (!layout || !props.tokensVisible) return []
  const { max, ticks } = axisScale.value.tokens
  return ticks.map((tick) => ({
    label: formatCompact(tick),
    top: layout.top + layout.height * (1 - (max > 0 ? tick / max : 0)),
  }))
})
const requestBarY = computed<Array<(datum: ChartDatum) => number>>(() => [
  ...(props.requestsVisible ? [(datum: ChartDatum) => datum.success] : []),
  ...(props.failedVisible ? [(datum: ChartDatum) => datum.failed] : []),
])
const requestBarColors = computed(() => [
  ...(props.requestsVisible ? [requestsColor] : []),
  ...(props.failedVisible ? [failedColor] : []),
])
const visibilityKey = computed(() => [
  props.requestsVisible ? 'requests' : '',
  props.tokensVisible ? 'tokens' : '',
  props.failedVisible ? 'failed' : '',
].filter(Boolean).join('-') || 'empty')
const chartMargin = computed(() => ({
  top: 12,
  right: props.tokensVisible ? 56 : 18,
  bottom: 4,
  left: 10,
}))

const chartConfig = computed<ChartConfig>(() => ({
  ...(props.requestsVisible ? {
    success: { label: props.requestsLabel, color: requestsColor },
  } : {}),
  ...(props.tokensVisible ? {
    tokens: { label: 'Token', color: tokensColor },
  } : {}),
  ...(props.failedVisible ? {
    failed: { label: props.failedLabel, color: failedColor },
  } : {}),
}))

const tooltipTemplate = computed(() => componentToString(
  chartConfig.value,
  ChartTooltipContent,
  { indicator: 'dot', labelKey: 'bucketLabel', valueFormatter: formatTooltipValue },
))

function formatTooltipValue(value: unknown, key: string): string {
  if (typeof value !== 'number') return String(value)
  return key === 'tokens' ? formatCompact(value) : value.toLocaleString()
}

function xLabel(value: number): string {
  const item = chartData.value[Math.max(0, Math.round(value) - 1)]
  return item?.bucketLabel ?? ''
}

function handleRenderComplete(
  _svg: SVGSVGElement,
  margin: TrendAxisLayout,
  _bleed: TrendAxisLayout,
  _containerWidth: number,
  _containerHeight: number,
  _width: number,
  height: number,
) {
  const current = axisLayout.value
  if (current && Math.abs(current.top - margin.top) < 0.5 && Math.abs(current.height - height) < 0.5) {
    return
  }
  axisLayout.value = { top: margin.top, height }
}
</script>

<template>
  <div class="usage-trend-chart-frame">
    <ChartContainer :config="chartConfig" cursor class="h-full min-h-0">
      <VisXYContainer
        :key="visibilityKey"
        :data="chartData"
        :margin="chartMargin"
        :y-domain="[0, axisScale.requests.max]"
        :on-render-complete="handleRenderComplete"
      >
        <VisStackedBar
          v-if="requestBarY.length"
          :x="(d: ChartDatum) => d.x"
          :y="requestBarY"
          :color="requestBarColors"
          :bar-max-width="18"
          :rounded-corners="4"
          :bar-padding="0.15"
        />
        <VisArea
          v-if="tokensVisible"
          :x="(d: ChartDatum) => d.x"
          :y="(d: ChartDatum) => d.tokenPlot"
          :color="tokensColor"
          :opacity="0.12"
          :exclude-from-domain-calculation="requestBarY.length > 0"
        />
        <VisLine
          v-if="tokensVisible"
          :x="(d: ChartDatum) => d.x"
          :y="(d: ChartDatum) => d.tokenPlot"
          :color="tokensColor"
          :line-width="2.5"
          :exclude-from-domain-calculation="requestBarY.length > 0"
        />
        <VisAxis
          type="x"
          :x="(d: ChartDatum) => d.x"
          :num-ticks="Math.min(chartData.length, 6)"
          :tick-format="xLabel"
          :tick-line="false"
          :domain-line="false"
          :grid-line="false"
          :tick-text-hide-overlapping="true"
          :tick-text-width="90"
        />
        <VisAxis
          type="y"
          position="left"
          :tick-values="axisScale.requests.ticks"
          :tick-format="formatCompact"
          :tick-line="false"
          :domain-line="false"
        />
        <ChartTooltip />
        <ChartCrosshair v-if="tooltipTemplate" :template="tooltipTemplate" color="transparent" />
      </VisXYContainer>
    </ChartContainer>
    <div v-if="rightAxisLabels.length" class="trend-right-axis" aria-hidden="true">
      <span
        v-for="label in rightAxisLabels"
        :key="`${label.label}-${label.top}`"
        class="trend-right-axis-label"
        :style="{ top: `${label.top}px` }"
      >
        {{ label.label }}
      </span>
    </div>
  </div>
</template>

<style scoped>
.usage-trend-chart-frame {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 0;
}

.trend-right-axis {
  position: absolute;
  inset: 0;
  pointer-events: none;
  color: var(--muted-foreground);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  line-height: 1;
}

.trend-right-axis-label {
  position: absolute;
  right: 8px;
  white-space: nowrap;
  transform: translateY(-50%);
}
</style>
