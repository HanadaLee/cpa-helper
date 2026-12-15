<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { confirmUsageRepricing, previewUsageRepricing, type RepricingPreview } from '@/features/usage/api/usageApi'
import { useI18n } from '@/shared/i18n'
import type { UsageFilters } from '@/shared/types/api'
import DateTimeRangePicker from '@/shared/ui/DateTimeRangePicker.vue'
import ExchangeRateNote from '@/shared/ui/ExchangeRateNote.vue'
import MoneyAmount from '@/shared/ui/MoneyAmount.vue'
import { formatLocalDateTimeParam, formatUsd } from '@/shared/utils/format'

const props = defineProps<{ filters: UsageFilters }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t, errorText } = useI18n()
const end = props.filters.end ? Date.parse(props.filters.end) : Date.now()
const range = ref<[number, number]>([props.filters.start ? Date.parse(props.filters.start) : end - 30 * 86_400_000, end])
const scope = computed<UsageFilters>(() => ({
  ...props.filters, start: formatLocalDateTimeParam(range.value[0]), end: formatLocalDateTimeParam(range.value[1]),
}))
const preview = ref<RepricingPreview | null>(null)
const selected = ref(new Set<string>())
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const totals = computed(() => {
  let records = 0, cost = 0, deducted = 0
  for (const item of preview.value?.items ?? []) {
    if (!selected.value.has(item.revision)) continue
    records += item.records
    cost += Math.round(item.cost_usd * 1e8)
    deducted += Math.round(item.deducted_usd * 1e8)
  }
  return { records, cost: cost / 1e8, deducted: deducted / 1e8 }
})

// Preview and settlement amounts are recorded in hundred-millionths of a dollar.
function exactUsd(value: number): string {
  return `$${value.toFixed(8)}`
}

function selectionText(format: (value: number) => string): string {
  const { records, cost, deducted } = totals.value
  return t(`已选 ${records} 条 · 补计 ${format(cost)} · 扣减 ${format(deducted)}`, `${records} requests · cost ${format(cost)} · debit ${format(deducted)}`)
}

async function load(next?: [number, number] | null) {
  if (loading.value || saving.value) return
  if (next) range.value = next
  selected.value.clear()
  preview.value = null
  error.value = ''
  loading.value = true
  try {
    preview.value = await previewUsageRepricing(scope.value)
  } catch (cause) {
    error.value = errorText(cause, '无法加载补计预览', 'Unable to load the preview')
  } finally {
    loading.value = false
  }
}

async function confirm() {
  if (!selected.value.size || saving.value) return
  saving.value = true
  try {
    await confirmUsageRepricing(scope.value, [...selected.value])
    const deducted = formatUsd(totals.value.deducted)
    toast.success(t(`已补计 ${totals.value.records} 条，实际扣减 ${deducted}`, `Settled ${totals.value.records} requests, deducted ${deducted}`))
    emit('saved')
    emit('close')
  } catch (cause) {
    error.value = errorText(cause, '请刷新后核对补计结果', 'Refresh to verify the settlement result')
    selected.value.clear()
    preview.value = null
  } finally {
    saving.value = false
  }
}

onMounted(() => load())
</script>

<template>
  <Dialog :open="true" @update:open="!$event && !saving && emit('close')">
    <DialogContent class="flex max-h-[calc(100dvh-2rem)] flex-col gap-4 sm:max-w-3xl" :show-close-button="!saving">
      <DialogHeader class="pr-6">
        <DialogTitle>{{ t('补计费用', 'Settle usage') }}</DialogTitle>
        <DialogDescription>
          {{ t('按当前价格和请求发生时的计费档位核算。仅处理仍有明细的未定价成功请求，不改动已定价的免费请求。', 'Uses current prices and the original request tiers. Only retained, successful unpriced requests qualify. Free requests stay free.') }}
        </DialogDescription>
      </DialogHeader>
      <div class="flex min-h-0 flex-col gap-3 overflow-y-auto overscroll-contain *:shrink-0">
        <div class="flex flex-wrap items-center gap-3">
          <span v-if="filters.model" class="min-w-0 truncate font-medium">{{ filters.model }}</span>
          <DateTimeRangePicker :model-value="range" :disabled="saving || loading" @update:model-value="load" />
          <Button variant="outline" size="sm" :disabled="saving || loading" @click="load()">
            <Spinner v-if="loading" data-icon="inline-start" />{{ t('刷新预览', 'Refresh preview') }}
          </Button>
        </div>
        <Alert v-if="error" variant="destructive">
          <AlertTitle>{{ t('请重新核对', 'Review required') }}</AlertTitle>
          <AlertDescription>{{ error }}</AlertDescription>
        </Alert>
        <template v-if="preview">
          <ExchangeRateNote />
          <Table v-if="preview.items.length">
            <TableHeader>
              <TableRow>
                <TableHead class="w-10">
                  <Checkbox
                    :aria-label="t('选择全部分组', 'Select all groups')" :disabled="saving" :model-value="selected.size === preview.items.length"
                    @update:model-value="selected = new Set($event ? preview.items.map(item => item.revision) : [])"
                  />
                </TableHead>
                <TableHead>{{ t('用户', 'User') }}</TableHead><TableHead>{{ t('模型', 'Model') }}</TableHead>
                <TableHead class="text-right">{{ t('请求数', 'Requests') }}</TableHead>
                <TableHead class="text-right">{{ t('补计费用', 'Cost') }}</TableHead>
                <TableHead class="text-right">{{ t('扣减配额', 'Debit') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="item in preview.items" :key="item.revision">
                <TableCell>
                  <Checkbox
                    :disabled="saving" :aria-label="`${item.username || t('未关联用户', 'Unassigned')} / ${item.model}`" :model-value="selected.has(item.revision)"
                    @update:model-value="$event ? selected.add(item.revision) : selected.delete(item.revision)"
                  />
                </TableCell>
                <TableCell>{{ item.username || t('未关联用户', 'Unassigned') }}</TableCell>
                <TableCell class="whitespace-normal break-all">{{ item.model }}</TableCell>
                <TableCell class="text-right tabular-nums">{{ item.records }}</TableCell>
                <TableCell class="text-right" :title="exactUsd(item.cost_usd)"><MoneyAmount :value="item.cost_usd" /></TableCell>
                <TableCell class="text-right" :title="exactUsd(item.deducted_usd)"><MoneyAmount :value="item.deducted_usd" /></TableCell>
              </TableRow>
            </TableBody>
          </Table>
          <Empty v-else><EmptyHeader><EmptyTitle>{{ t('暂无可补计的请求', 'No eligible requests') }}</EmptyTitle></EmptyHeader></Empty>
          <p v-if="preview.skipped" class="text-xs text-muted-foreground">{{ t(`跳过 ${preview.skipped} 条：尚未定价、金额为零或计费信息不完整。`, `Skipped ${preview.skipped} requests with missing prices, zero cost or incomplete data.`) }}</p>
          <p v-if="preview.more" class="text-sm">{{ t('本批为最早的 500 条。处理后请重新预览其余记录。', 'Showing the first 500 eligible requests. Preview again for the next batch.') }}</p>
        </template>
      </div>
      <p v-if="preview?.items.length" class="text-xs text-muted-foreground">
        {{ t('确认后按到期顺序扣减当前配额和额度卡。未关联用户或配额不限时只补记费用。配额不足时整批取消。', 'Debits current quota and credits by expiry. Unlimited accounts and unassigned requests are cost-only. Insufficient quota cancels the batch.') }}
      </p>
      <DialogFooter class="items-center">
        <span v-if="selected.size" class="mr-auto min-w-0 text-sm tabular-nums" :title="selectionText(exactUsd)">{{ selectionText(formatUsd) }}</span>
        <Button variant="outline" :disabled="saving" @click="emit('close')">{{ t('取消', 'Cancel') }}</Button>
        <Button :disabled="!selected.size || saving" @click="confirm"><Spinner v-if="saving" data-icon="inline-start" />{{ t('确认补计', 'Confirm settlement') }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
