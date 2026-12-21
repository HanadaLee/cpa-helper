<script setup lang="ts">
import { computed } from 'vue'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useI18n } from '@/shared/i18n'
import type { HealthStatusBucket } from '@/shared/types/api'

const BUCKET_COUNT = 20

const props = withDefaults(defineProps<{
  buckets?: HealthStatusBucket[] | null
}>(), {
  buckets: null,
})

const { t } = useI18n()

function count(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) ? Math.max(0, value) : 0
}

const normalizedBuckets = computed(() => {
  const source = Array.isArray(props.buckets) ? props.buckets.slice(-BUCKET_COUNT) : []
  const padding = Array.from({ length: BUCKET_COUNT - source.length }, () => null)
  return [...padding, ...source.map(bucket => ({
    time: typeof bucket?.time === 'string' ? bucket.time : '',
    success: count(bucket?.success),
    failed: count(bucket?.failed),
  }))]
})

const summary = computed(() => {
  return normalizedBuckets.value.reduce((result, bucket) => {
    if (!bucket) return result
    result.success += bucket.success
    result.failed += bucket.failed
    return result
  }, { success: 0, failed: 0 })
})

const successRate = computed(() => {
  const total = summary.value.success + summary.value.failed
  return total > 0 ? (summary.value.success / total) * 100 : null
})

const successRateLabel = computed(() => {
  if (successRate.value === null) return '--'
  const rounded = Math.round(successRate.value * 10) / 10
  return `${Number.isInteger(rounded) ? rounded.toFixed(0) : rounded.toFixed(1)}%`
})

const successRateTone = computed(() => {
  if (successRate.value === null) return 'is-empty'
  if (successRate.value >= 90) return 'is-high'
  if (successRate.value >= 50) return 'is-medium'
  return 'is-low'
})

function bucketTone(bucket: { success: number; failed: number } | null): string {
  if (!bucket || (bucket.success === 0 && bucket.failed === 0)) return 'is-idle'
  if (bucket.failed === 0) return 'is-success'
  if (bucket.success === 0) return 'is-failure'
  return 'is-mixed'
}

function bucketRateValue(bucket: { success: number; failed: number } | null): number | null {
  if (!bucket) return null
  const total = bucket.success + bucket.failed
  return total > 0 ? bucket.success / total : null
}

function bucketStyle(bucket: { success: number; failed: number } | null): Record<string, string> | undefined {
  const rate = bucketRateValue(bucket)
  if (rate === null) return undefined
  const stops = [
    [239, 68, 68],
    [250, 204, 21],
    [34, 197, 94],
  ] as const
  const clamped = Math.max(0, Math.min(1, rate))
  const segment = clamped < 0.5 ? 0 : 1
  const local = segment === 0 ? clamped * 2 : (clamped - 0.5) * 2
  const from = stops[segment]!
  const to = stops[segment + 1]!
  const color = from.map((channel, index) => Math.round(channel + (to[index]! - channel) * local))
  return { backgroundColor: `rgb(${color[0]}, ${color[1]}, ${color[2]})` }
}

function bucketRate(bucket: { success: number; failed: number } | null): string {
  if (!bucket) return '--'
  const total = bucket.success + bucket.failed
  return total > 0 ? `${Math.round((bucket.success / total) * 100)}%` : '--'
}

function bucketLabel(bucket: { time: string; success: number; failed: number } | null): string {
  if (!bucket) return t('暂无请求记录', 'No requests recorded')
  return [
    bucket.time || t('最近请求', 'Recent requests'),
    `${t('成功', 'Success')} ${bucket.success}`,
    `${t('失败', 'Failed')} ${bucket.failed}`,
    `${t('成功率', 'Success rate')} ${bucketRate(bucket)}`,
  ].join(' · ')
}
</script>

<template>
  <div class="health-status-bar" :aria-label="t('最近请求健康状态', 'Recent request health')">
    <TooltipProvider :delay-duration="100">
      <div class="health-status-track" role="list">
        <Tooltip v-for="(bucket, index) in normalizedBuckets" :key="index">
          <TooltipTrigger as-child>
            <span
              class="health-status-segment"
              :class="bucketTone(bucket)"
              :style="bucketStyle(bucket)"
              :aria-label="bucketLabel(bucket)"
              tabindex="0"
              role="listitem"
            />
          </TooltipTrigger>
          <TooltipContent side="top" :side-offset="8" class="flex-col items-start gap-0.5">
            <span>{{ bucket?.time || t('暂无请求记录', 'No requests recorded') }}</span>
            <span v-if="bucket" class="text-background/80">
              {{ t('成功', 'Success') }} {{ bucket.success }} · {{ t('失败', 'Failed') }} {{ bucket.failed }} · {{ bucketRate(bucket) }}
            </span>
          </TooltipContent>
        </Tooltip>
      </div>
    </TooltipProvider>
    <span class="health-status-rate" :class="successRateTone">{{ successRateLabel }}</span>
  </div>
</template>

<style scoped>
.health-status-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.health-status-track {
  display: grid;
  flex: 1 1 auto;
  grid-template-columns: repeat(20, minmax(3px, 1fr));
  gap: 2px;
  min-width: 104px;
}

.health-status-segment {
  display: block;
  height: 6px;
  border: 0;
  border-radius: 999px;
  background: color-mix(in srgb, var(--cpa-text-muted) 24%, transparent);
  cursor: default;
  transition: transform 120ms ease, opacity 120ms ease;
}

.health-status-segment:hover,
.health-status-segment:focus-visible {
  transform: scaleY(1.5);
  outline: none;
}

.health-status-segment.is-success {
  background: var(--cpa-success);
}

.health-status-segment.is-failure {
  background: var(--cpa-danger);
}

.health-status-segment.is-mixed {
  background: var(--cpa-warning);
}

.health-status-rate {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  min-width: 44px;
  border: 1px solid var(--cpa-border);
  border-radius: 999px;
  padding: 2px 7px;
  color: var(--cpa-text-muted);
  background: var(--cpa-surface-muted);
  font-size: 11px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1.4;
}

.health-status-rate.is-empty {
  color: var(--cpa-text-muted);
  background: var(--cpa-surface-muted);
  border-color: var(--cpa-border);
}

.health-status-rate.is-high {
  border-color: color-mix(in srgb, var(--cpa-success) 24%, var(--cpa-border));
  color: var(--cpa-success);
  background: color-mix(in srgb, var(--cpa-success) 10%, var(--cpa-surface-muted));
}

.health-status-rate.is-medium {
  border-color: color-mix(in srgb, var(--cpa-warning) 24%, var(--cpa-border));
  color: var(--cpa-warning);
  background: color-mix(in srgb, var(--cpa-warning) 10%, var(--cpa-surface-muted));
}

.health-status-rate.is-low {
  border-color: color-mix(in srgb, var(--cpa-danger) 24%, var(--cpa-border));
  color: var(--cpa-danger);
  background: color-mix(in srgb, var(--cpa-danger) 10%, var(--cpa-surface-muted));
}
</style>
