<script setup lang="ts">
import { computed } from 'vue'
import { Progress } from '@/components/ui/progress'
import { cn } from '@/lib/utils'
import { useI18n } from '@/shared/i18n'
import { formatUsdParts } from '@/shared/utils/format'

const props = withDefaults(defineProps<{
  label: string
  remaining: number | null
  total: number | null
  unlimited?: boolean
  inactive?: boolean
  compact?: boolean
}>(), { unlimited: false, inactive: false, compact: false })
const { t } = useI18n()
const percent = computed(() => props.unlimited ? 100 : Math.max(0, Math.min(100,
  props.total && props.total > 0 ? (props.remaining ?? 0) / props.total * 100 : 0,
)))
const amountLines = computed(() => {
  if (props.unlimited) {
    return { usd: t('无限制', 'Unlimited'), cny: '' }
  }
  const remaining = formatUsdParts(props.remaining ?? 0)
  const total = formatUsdParts(props.total ?? 0)
  return {
    usd: `${remaining[0]} / ${total[0]}`,
    cny: remaining[1] && total[1] ? `${remaining[1]} / ${total[1]}` : '',
  }
})
const amountText = computed(() => [amountLines.value.usd, amountLines.value.cny].filter(Boolean).join('; '))
const color = computed(() => props.inactive ? 'var(--muted-foreground)' :
  percent.value > 30 ? 'var(--cpa-success)' : percent.value > 10 ? 'var(--cpa-warning)' : 'var(--cpa-danger)')
</script>

<template>
  <div class="quota-progress flex min-w-0 flex-col gap-1.5" :style="{ '--quota-progress-color': color }">
    <div :class="cn('flex flex-wrap items-center justify-between gap-y-1', compact ? 'gap-x-2 text-xs' : 'gap-x-3 text-sm')">
      <span class="shrink-0">{{ label }}</span>
      <span v-if="compact" class="quota-amount min-w-0 text-muted-foreground tabular-nums wrap-anywhere" :title="`${t('剩余', 'Remaining')} ${amountText}`">
        <span class="quota-amount-line">{{ amountLines.usd }}</span>
        <span v-if="amountLines.cny" class="quota-amount-line quota-amount-cny">{{ amountLines.cny }}</span>
      </span>
      <span v-else class="tabular-nums">{{ unlimited ? t('无限制', 'Unlimited') : `${Math.round(percent)}%` }}</span>
    </div>
    <Progress :model-value="percent" :aria-label="label" :aria-valuetext="`${t('剩余', 'Remaining')} ${amountText}`" />
    <div v-if="!compact" class="flex flex-wrap justify-between gap-x-3 gap-y-1 text-xs text-muted-foreground">
      <span class="flex min-w-0 items-start gap-1 whitespace-normal tabular-nums wrap-anywhere">
        <span class="shrink-0">{{ t('剩余', 'Remaining') }}</span>
        <span class="quota-amount min-w-0">
          <span class="quota-amount-line">{{ amountLines.usd }}</span>
          <span v-if="amountLines.cny" class="quota-amount-line quota-amount-cny">{{ amountLines.cny }}</span>
        </span>
      </span>
      <slot />
    </div>
  </div>
</template>

<style scoped>
.quota-amount {
  display: inline-flex;
  flex: 1 1 auto;
  min-width: 0;
  flex-direction: column;
  align-items: flex-end;
  text-align: right;
}

.quota-amount-line {
  max-width: 100%;
  overflow-wrap: anywhere;
}

.quota-amount-cny {
  font-size: .9em;
}

.quota-progress :deep([data-slot='progress-indicator']) {
  background: var(--quota-progress-color);
}
</style>
