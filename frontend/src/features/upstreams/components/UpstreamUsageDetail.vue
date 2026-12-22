<script setup lang="ts">
import { computed } from 'vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import type { UpstreamUsageRow } from '@/features/upstreams/api/upstreamApi'
import UsageTrendChart from '@/features/usage/components/UsageTrendChart.vue'
import { formatPercent } from '@/features/usage/utils/observability'
import { useI18n } from '@/shared/i18n'
import MoneyAmount from '@/shared/ui/MoneyAmount.vue'
import { formatCompact, formatDateTime, formatInteger } from '@/shared/utils/format'

const props = defineProps<{
  usage: UpstreamUsageRow | null
  loading: boolean
  error: string
  rangeLabel: string
  partial: boolean
}>()

const { t } = useI18n()

const models = computed(() => [...(props.usage?.models ?? [])].sort((left, right) => (
  right.base_cost_usd - left.base_cost_usd
  || right.total_tokens - left.total_tokens
  || left.model.localeCompare(right.model)
)))

function boundedRate(value: number | undefined, numerator: number, denominator: number): number {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return Math.min(1, Math.max(0, value))
  }
  if (denominator <= 0) return 0
  return Math.min(1, Math.max(0, numerator / denominator))
}

const uncachedInputTokens = computed(() => {
  const usage = props.usage
  if (!usage) return 0
  if (typeof usage.uncached_input_tokens === 'number' && Number.isFinite(usage.uncached_input_tokens)) {
    return Math.max(0, usage.uncached_input_tokens)
  }
  return Math.max(0, usage.input_tokens - usage.cached_tokens)
})

const cacheHitRate = computed(() => {
  const usage = props.usage
  if (!usage) return 0
  return boundedRate(usage.cache_hit_rate, usage.cached_tokens, usage.input_tokens)
})

const successRate = computed(() => {
  const usage = props.usage
  if (!usage) return 0
  return boundedRate(usage.success_rate, usage.records - usage.failed_records, usage.records)
})

const averageTokensPerRequest = computed(() => {
  const usage = props.usage
  if (!usage) return 0
  if (typeof usage.average_tokens_per_request === 'number' && Number.isFinite(usage.average_tokens_per_request)) {
    return Math.max(0, usage.average_tokens_per_request)
  }
  return usage.records > 0 ? usage.total_tokens / usage.records : 0
})

function formatUsageBucket(value: string): string {
  const formatted = formatDateTime(value)
  if (formatted === '-') return value
  return value.length <= 10 ? formatted.slice(0, 10) : formatted.slice(5, 16)
}
</script>

<template>
  <section class="usage-detail" data-upstream-usage-detail>
    <div class="usage-detail__header">
      <h3 class="usage-detail__title">{{ t('用量核算', 'Usage accounting') }}</h3>
      <span class="usage-detail__range">{{ rangeLabel }}</span>
    </div>
    <Alert v-if="partial">
      <AlertTitle>{{ t('部分时间范围超出明细保留期', 'Part of this range is outside detail retention') }}</AlertTitle>
      <AlertDescription>
        {{ t('当前仅统计仍保留明细的时间段，未保留部分未计入。', 'Only usage with retained details is included; older usage is excluded.') }}
      </AlertDescription>
    </Alert>
    <Alert v-if="usage?.ambiguous">
      <AlertTitle>{{ t('归属不唯一', 'Ambiguous attribution') }}</AlertTitle>
      <AlertDescription>
        {{ t('该上游无法唯一匹配到当前用量记录，请避免在多个配置中复用同一个 API Key。', 'This upstream could not be uniquely matched to usage records. Avoid reusing the same API key across configurations.') }}
      </AlertDescription>
    </Alert>
    <div v-if="loading && !usage" class="usage-detail__loading" aria-hidden="true">
      <Skeleton class="h-5 w-full" />
      <Skeleton class="h-5 w-4/5" />
      <Skeleton class="h-24 w-full" />
    </div>
    <Alert v-else-if="error && !usage" variant="destructive">
      <AlertTitle>{{ t('上游用量暂不可用', 'Upstream usage unavailable') }}</AlertTitle>
      <AlertDescription>{{ error }}</AlertDescription>
    </Alert>
    <Empty v-else-if="!usage">
      <EmptyHeader><EmptyTitle>{{ t('暂无用量数据', 'No usage data') }}</EmptyTitle></EmptyHeader>
    </Empty>
    <Empty v-else-if="usage.ambiguous">
      <EmptyHeader><EmptyTitle>{{ t('无法唯一归属用量', 'Usage cannot be uniquely attributed') }}</EmptyTitle></EmptyHeader>
    </Empty>
    <Empty v-else-if="usage.records === 0">
      <EmptyHeader><EmptyTitle>{{ t('该时间范围内暂无上游用量', 'No upstream usage in this range') }}</EmptyTitle></EmptyHeader>
    </Empty>
    <template v-else-if="usage">
      <dl class="detail-list usage-detail__list">
        <div class="detail-row">
          <dt>{{ t('请求 / 失败', 'Requests / failed') }}</dt>
          <dd class="tabular-nums">
            <strong>{{ formatInteger(usage.records) }}</strong>
            <span v-if="usage.failed_records > 0" class="text-destructive">
              · {{ t(`失败 ${formatInteger(usage.failed_records)}`, `${formatInteger(usage.failed_records)} failed`) }}
            </span>
          </dd>
        </div>
        <div class="detail-row">
          <dt>{{ t('估算费用', 'Estimated cost') }}</dt>
          <dd class="flex flex-col gap-1">
            <MoneyAmount :value="usage.base_cost_usd" :digits="2" />
            <span v-if="usage.unpriced_records > 0" class="text-xs text-muted-foreground">
              {{ t(`${usage.unpriced_records} 条请求未定价，费用合计未包含。`, `${usage.unpriced_records} requests are unpriced and excluded from the cost total.`) }}
            </span>
          </dd>
        </div>
        <div class="detail-row">
          <dt>{{ t('总 Token', 'Total tokens') }}</dt>
          <dd class="tabular-nums">
            {{ formatInteger(usage.total_tokens) }}
            <span class="text-muted-foreground">({{ formatCompact(usage.total_tokens) }})</span>
          </dd>
        </div>
        <div class="detail-row">
          <dt>{{ t('Token 明细', 'Token breakdown') }}</dt>
          <dd class="usage-token-grid">
            <div class="usage-token-item" data-token="uncached-input">
              <span>{{ t('输入（不含缓存）', 'Input (uncached)') }}</span>
              <strong>{{ formatCompact(uncachedInputTokens) }}</strong>
            </div>
            <div class="usage-token-item" data-token="output">
              <span>{{ t('输出', 'Output') }}</span>
              <strong>{{ formatCompact(usage.output_tokens) }}</strong>
            </div>
            <div class="usage-token-item" data-token="cached">
              <span>{{ t('缓存', 'Cached') }}</span>
              <strong>{{ formatCompact(usage.cached_tokens) }}</strong>
            </div>
            <div class="usage-token-item" data-token="reasoning">
              <span>{{ t('推理', 'Reasoning') }}</span>
              <strong>{{ formatCompact(usage.reasoning_tokens) }}</strong>
            </div>
          </dd>
        </div>
        <div class="detail-row">
          <dt>{{ t('关键指标', 'Key metrics') }}</dt>
          <dd class="usage-metric-grid">
            <div class="usage-token-item" data-metric="cache-hit-rate">
              <span>{{ t('缓存命中率', 'Cache hit rate') }}</span>
              <strong>{{ formatPercent(cacheHitRate) }}</strong>
            </div>
            <div class="usage-token-item" data-metric="success-rate">
              <span>{{ t('请求成功率', 'Success rate') }}</span>
              <strong>{{ formatPercent(successRate) }}</strong>
            </div>
            <div class="usage-token-item" data-metric="average-tokens-per-request">
              <span>{{ t('平均 Token / 请求', 'Avg tokens / request') }}</span>
              <strong>{{ formatInteger(Math.round(averageTokensPerRequest)) }}</strong>
            </div>
          </dd>
        </div>
      </dl>

      <div v-if="usage.trends.length > 0" class="usage-detail__section">
        <h4 class="usage-detail__section-title">{{ t('用量趋势', 'Usage trend') }}</h4>
        <div class="usage-trend-chart">
          <UsageTrendChart
            :data="usage.trends"
            :requests-visible="true"
            :tokens-visible="true"
            :failed-visible="true"
            :requests-label="t('成功请求', 'Successful requests')"
            :failed-label="t('失败请求', 'Failed requests')"
            :format-bucket="formatUsageBucket"
          />
        </div>
      </div>

      <div v-if="models.length > 0" class="usage-detail__section">
        <h4 class="usage-detail__section-title">{{ t('模型费用', 'Cost by model') }}</h4>
        <div class="usage-model-table">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{{ t('模型', 'Model') }}</TableHead>
                <TableHead class="text-right">{{ t('请求', 'Requests') }}</TableHead>
                <TableHead class="text-right">Token</TableHead>
                <TableHead class="text-right">{{ t('估算费用', 'Estimated cost') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="model in models" :key="model.model">
                <TableCell class="max-w-[170px] truncate" :title="model.model">{{ model.model }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ formatInteger(model.records) }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ formatCompact(model.total_tokens) }}</TableCell>
                <TableCell class="text-right tabular-nums">
                  <MoneyAmount :value="model.base_cost_usd" :digits="2" />
                  <span v-if="model.unpriced_records > 0" class="mt-1 block text-[11px] text-muted-foreground">
                    {{ t(`未定价 ${model.unpriced_records}`, `${model.unpriced_records} unpriced`) }}
                  </span>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.usage-detail {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  margin-bottom: 1rem;
}

.usage-detail__header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 1rem;
}

.usage-detail__title {
  margin: 0;
  font-size: .875rem;
  font-weight: 600;
}

.usage-detail__range {
  color: var(--muted-foreground);
  font-size: .75rem;
  white-space: nowrap;
}

.detail-list {
  display: grid;
  gap: 0;
  margin: 0;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
}

.detail-row {
  display: grid;
  grid-template-columns: 8rem minmax(0, 1fr);
  gap: 1rem;
  padding: .75rem 1rem;
  border-bottom: 1px solid var(--border);
}

.detail-row:last-child {
  border-bottom: 0;
}

.detail-row dt {
  color: var(--muted-foreground);
  font-size: .75rem;
}

.detail-row dd {
  min-width: 0;
  overflow-wrap: anywhere;
}

.usage-detail__loading {
  display: flex;
  flex-direction: column;
  gap: .5rem;
}

.usage-token-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: .5rem .75rem;
}

.usage-metric-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: .5rem .75rem;
}

.usage-token-item {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: .125rem;
}

.usage-token-item span {
  color: var(--muted-foreground);
  font-size: .6875rem;
}

.usage-token-item strong {
  font-size: .8125rem;
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}

.usage-detail__section {
  display: flex;
  flex-direction: column;
  gap: .5rem;
}

.usage-detail__section-title {
  margin: 0;
  font-size: .8125rem;
  font-weight: 600;
}

.usage-trend-chart {
  height: 190px;
  min-width: 0;
}

.usage-model-table {
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
}

@media (max-width: 700px) {
  .usage-detail__header {
    align-items: flex-start;
    flex-direction: column;
    gap: .25rem;
  }

  .detail-row {
    grid-template-columns: 1fr;
    gap: .25rem;
  }

  .usage-metric-grid {
    grid-template-columns: 1fr;
  }
}
</style>
