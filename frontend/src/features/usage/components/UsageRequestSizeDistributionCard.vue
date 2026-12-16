<script setup lang="ts">
import type { UsageRequestSizeDistribution } from '@/shared/types/api'
import { computed } from 'vue'

import { Empty, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Spinner } from '@/components/ui/spinner'
import {
  formatFileSize,
  formatPercent,
} from '@/features/usage/utils/observability'
import { useI18n } from '@/shared/i18n'
import { formatCompact, formatInteger } from '@/shared/utils/format'

const LARGE_REQUEST_BYTES = 1024 * 1024

const props = defineProps<{
  distribution?: UsageRequestSizeDistribution | null
  loading?: boolean
}>()

const { t } = useI18n()
const rows = computed(() => {
  const distribution = props.distribution
  if (!distribution) return []
  return distribution.edges
    .map((edge, index) => {
      const next = distribution.edges[index + 1]
      const requests = distribution.requests[index] ?? 0
      const failures = distribution.failures[index] ?? 0
      const websocketRequests = distribution.websocket_requests[index] ?? 0
      const websocketFailures = distribution.websocket_failures[index] ?? 0
      return {
        key: edge,
        large: edge >= LARGE_REQUEST_BYTES,
        label: next === undefined
          ? t(`≥ ${formatFileSize(edge)}`, `≥ ${formatFileSize(edge)}`)
          : `${formatFileSize(edge)} – ${formatFileSize(next)}`,
        requests,
        share: distribution.sample_count > 0 ? requests / distribution.sample_count : null,
        failures,
        failureRate: requests > 0 ? failures / requests : null,
        websocketRequests,
        websocketShare: requests > 0 ? websocketRequests / requests : null,
        websocketFailures,
      }
    })
    .filter(row => row.requests > 0)
})
const largeRequests = computed(() => rows.value.filter(row => row.large).reduce((sum, row) => sum + row.requests, 0))
const largeFailures = computed(() => rows.value.filter(row => row.large).reduce((sum, row) => sum + row.failures, 0))
const empty = computed(() => !props.distribution || props.distribution.sample_count === 0 || rows.value.length === 0)
</script>

<template>
  <section class="panel request-size-panel">
    <div class="chart-heading">
      <h2>{{ t('请求体积分布', 'Request size distribution') }}</h2>
      <span class="size-note">{{ t('按最终上游请求体积统计', 'Final upstream request payload size') }}</span>
    </div>
    <div class="request-size-body">
      <div v-if="loading" class="request-size-loading" role="status" :aria-label="t('加载中', 'Loading')">
        <Spinner class="size-5" />
      </div>
      <div v-else-if="empty" class="request-size-empty">
        <Empty class="border-0 p-0">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <span aria-hidden="true">∅</span>
            </EmptyMedia>
            <EmptyTitle>{{ t('当前范围没有请求体积测量数据', 'No request size measurements in this range') }}</EmptyTitle>
          </EmptyHeader>
        </Empty>
      </div>
      <template v-else>
        <div class="summary-chips">
          <span class="summary-chip">
            <i>{{ t('已测量', 'Measured') }}</i>
            <strong>{{ formatCompact(distribution?.sample_count ?? 0) }}</strong>
          </span>
          <span class="summary-chip" :title="t('大于等于 1 MiB 的上游请求', 'Upstream requests of at least 1 MiB')">
            <i>{{ t('大请求（≥1 MiB）', 'Large (≥1 MiB)') }}</i>
            <strong>
              {{ formatInteger(largeRequests) }}
              <em v-if="largeRequests > 0"> · {{ formatPercent(largeFailures / largeRequests) }}</em>
            </strong>
          </span>
          <span v-if="(distribution?.unmeasured ?? 0) > 0" class="summary-chip">
            <i>{{ t('未测量', 'Unmeasured') }}</i>
            <strong>{{ formatCompact(distribution?.unmeasured ?? 0) }}</strong>
          </span>
        </div>
        <div class="table-wrapper">
          <table class="size-table">
            <thead>
              <tr>
                <th>{{ t('体积档位', 'Bucket') }}</th>
                <th>{{ t('请求数', 'Requests') }}</th>
                <th>{{ t('占比', 'Share') }}</th>
                <th>{{ t('失败数', 'Failures') }}</th>
                <th>{{ t('失败率', 'Failure rate') }}</th>
                <th>{{ t('WebSocket 占比', 'WebSocket share') }}</th>
                <th>{{ t('WebSocket 失败数', 'WebSocket failures') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.key">
                <td>{{ row.label }}</td>
                <td>{{ formatCompact(row.requests) }}</td>
                <td>{{ formatPercent(row.share) }}</td>
                <td>{{ formatCompact(row.failures) }}</td>
                <td>{{ formatPercent(row.failureRate) }}</td>
                <td>{{ formatPercent(row.websocketShare) }}</td>
                <td>{{ formatCompact(row.websocketFailures) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>
  </section>
</template>

<style scoped>
.request-size-panel {
  min-width: 0;
  overflow: hidden;
}

.chart-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 56px;
  padding: 14px 18px;
  border-bottom: 1px solid var(--cpa-border);
}

.chart-heading h2 {
  margin: 0;
  color: var(--cpa-text-strong);
  font-size: 15px;
  font-weight: 760;
  letter-spacing: -0.01em;
}

.size-note {
  color: var(--muted-foreground);
  font-size: 12px;
}

.request-size-body {
  position: relative;
  display: grid;
  gap: 12px;
  padding: 16px 18px 18px;
}

.request-size-loading,
.request-size-empty {
  display: grid;
  min-height: 130px;
  place-items: center;
}

.request-size-loading {
  position: absolute;
  inset: 0;
  background: color-mix(in oklch, var(--background) 68%, transparent);
  backdrop-filter: blur(1px);
}

.summary-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.summary-chip {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  padding: 5px 9px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--cpa-surface-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.summary-chip i {
  color: var(--muted-foreground);
  font-style: normal;
}

.summary-chip strong {
  color: var(--foreground);
}

.summary-chip em {
  color: var(--muted-foreground);
  font-style: normal;
}

.table-wrapper {
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
}

.size-table {
  width: 100%;
  min-width: 740px;
  border-collapse: collapse;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.size-table th,
.size-table td {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
  text-align: right;
  white-space: nowrap;
}

.size-table th:first-child,
.size-table td:first-child {
  text-align: left;
}

.size-table th {
  color: var(--muted-foreground);
  font-weight: 600;
  background: var(--cpa-surface-muted);
}

.size-table tbody tr:last-child td {
  border-bottom: 0;
}

@media (max-width: 640px) {
  .chart-heading {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
