<script setup lang="ts">
import type { UsageObservabilityResponse } from '@/shared/types/api'
import { ref } from 'vue'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import UsageCacheEfficiencyCard from '@/features/usage/components/UsageCacheEfficiencyCard.vue'
import UsageLatencyDistributionCard from '@/features/usage/components/UsageLatencyDistributionCard.vue'
import UsageLatencyTrendChart from '@/features/usage/components/UsageLatencyTrendChart.vue'
import UsageRequestSizeDistributionCard from '@/features/usage/components/UsageRequestSizeDistributionCard.vue'
import UsageThroughputTrendChart from '@/features/usage/components/UsageThroughputTrendChart.vue'
import type { ObservabilityGrain } from '@/features/usage/utils/observability'
import { useI18n } from '@/shared/i18n'

const props = defineProps<{
  data: UsageObservabilityResponse | null
  loading?: boolean
  error?: string
}>()

const emit = defineEmits<{
  retry: []
}>()

const { t } = useI18n()
const grain = ref<ObservabilityGrain>('hour')
</script>

<template>
  <section class="observability-section" data-testid="usage-observability">
    <div class="observability-section-heading">
      <div>
        <h2>{{ t('可观测性', 'Observability') }}</h2>
        <p>{{ t('按当前筛选范围分析延迟、吞吐、缓存效率与请求体积。', 'Analyze latency, throughput, cache efficiency, and request payload size for the current filter range.') }}</p>
      </div>
      <Button v-if="props.error" variant="outline" size="sm" @click="emit('retry')">
        {{ t('重试', 'Retry') }}
      </Button>
    </div>

    <Alert v-if="props.error" variant="destructive">
      <AlertTitle>{{ t('可观测性数据加载失败', 'Failed to load observability data') }}</AlertTitle>
      <AlertDescription>{{ props.error }}</AlertDescription>
    </Alert>

    <div v-if="!props.data && props.loading" class="observability-grid" aria-hidden="true">
      <Skeleton v-for="index in 4" :key="index" class="observability-skeleton" />
      <Skeleton class="observability-skeleton is-wide" />
    </div>

    <div v-else-if="props.data" class="observability-grid">
      <UsageLatencyTrendChart
        :series="props.data[grain].latency"
        :grain="grain"
        :loading="props.loading"
        @update:grain="grain = $event"
      />
      <UsageThroughputTrendChart
        :points="props.data[grain].throughput"
        :grain="grain"
        :loading="props.loading"
        @update:grain="grain = $event"
      />
      <UsageCacheEfficiencyCard
        :summary="props.data.cache"
        :points="props.data[grain].cache"
        :grain="grain"
        :loading="props.loading"
        @update:grain="grain = $event"
      />
      <UsageLatencyDistributionCard
        :histogram="props.data.histogram"
        :timings="props.data.timings"
        :loading="props.loading"
      />
      <UsageRequestSizeDistributionCard
        class="is-wide"
        :distribution="props.data.request_size"
        :loading="props.loading"
      />
    </div>

    <div v-else class="observability-empty">
      {{ t('暂无可观测性数据', 'No observability data') }}
    </div>
  </section>
</template>

<style scoped>
.observability-section {
  display: grid;
  gap: 14px;
  min-width: 0;
}

.observability-section-heading {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
}

.observability-section-heading h2 {
  margin: 0;
  color: var(--cpa-text-strong);
  font-size: 17px;
  font-weight: 760;
  letter-spacing: -0.015em;
}

.observability-section-heading p {
  margin: 4px 0 0;
  color: var(--muted-foreground);
  font-size: 12px;
}

.observability-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  align-items: stretch;
  min-width: 0;
}

.observability-grid > :deep(.is-wide),
.observability-grid > .is-wide {
  grid-column: 1 / -1;
}

.observability-skeleton {
  height: 330px;
  border-radius: var(--radius-lg);
}

.observability-skeleton.is-wide {
  height: 220px;
}

.observability-empty {
  display: grid;
  min-height: 160px;
  place-items: center;
  color: var(--muted-foreground);
  font-size: 13px;
}

@media (max-width: 980px) {
  .observability-grid {
    grid-template-columns: 1fr;
  }

  .observability-grid > .is-wide {
    grid-column: auto;
  }
}
</style>
