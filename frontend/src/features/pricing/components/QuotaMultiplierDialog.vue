<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Spinner } from '@/components/ui/spinner'
import { applyQuotaMultiplier, previewQuotaMultiplier, type QuotaMultiplierPreview } from '@/features/pricing/api/pricingApi'
import { useI18n } from '@/shared/i18n'
import type { ModelPrice } from '@/shared/types/api'
import MoneyAmount from '@/shared/ui/MoneyAmount.vue'

const props = defineProps<{ price: ModelPrice }>()
const emit = defineEmits<{ close: [] }>()
const { t, errorText } = useI18n()
const preview = ref<QuotaMultiplierPreview | null>(null)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const amounts = computed(() => {
  const data = preview.value
  return data ? [
    { label: t('原用户费用', 'Previous user cost'), value: data.old_cost_usd },
    { label: t('新用户费用', 'New user cost'), value: data.new_cost_usd },
    { label: t('补扣配额', 'Quota debit'), value: data.debit_usd },
    { label: t('退回配额', 'Quota refund'), value: data.refund_usd },
  ] : []
})

async function load() {
  if (loading.value || saving.value) return
  loading.value = true
  preview.value = null
  error.value = ''
  try {
    preview.value = await previewQuotaMultiplier(props.price.id)
  } catch (cause) {
    error.value = errorText(cause, '无法加载倍率预览', 'Unable to preview the multiplier')
  } finally {
    loading.value = false
  }
}

async function confirm() {
  if (!preview.value?.records || !preview.value.revision || saving.value) return
  saving.value = true
  try {
    const { records } = await applyQuotaMultiplier(props.price.id, preview.value.revision)
    toast.success(t(`已更新 ${records} 条请求的倍率`, `Updated the multiplier for ${records} requests`))
    emit('close')
  } catch (cause) {
    preview.value = null
    error.value = errorText(cause, '请重新预览，核对倍率覆盖结果', 'Refresh the preview to verify the result')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <Dialog :open="true" @update:open="!$event && !saving && emit('close')">
    <DialogContent class="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-md" :show-close-button="!saving">
      <DialogHeader class="pr-6">
        <DialogTitle>{{ t('覆盖历史倍率', 'Apply to history') }}</DialogTitle>
        <DialogDescription>
          {{ t('仅调整仍有明细的已定价请求。按原始费用乘以已保存的倍率，不叠加历史倍率，不改变凭证成本。', 'Only retained, priced requests qualify. The saved multiplier applies to the original cost, not the previous multiplier. Credential costs stay unchanged.') }}
        </DialogDescription>
      </DialogHeader>
      <div class="flex min-w-0 items-center justify-between gap-3 font-medium">
        <span class="break-all">{{ preview?.model ?? price.model }}</span>
        <span class="shrink-0 tabular-nums">×{{ preview?.multiplier ?? price.quota_multiplier ?? 1 }}</span>
      </div>
      <Alert v-if="error" variant="destructive">
        <AlertTitle>{{ t('请重新核对', 'Review required') }}</AlertTitle>
        <AlertDescription>{{ error }}</AlertDescription>
      </Alert>
      <template v-else-if="preview">
        <p class="text-sm text-muted-foreground">{{ preview.records ? t(`将更新 ${preview.records} 条请求`, `${preview.records} requests will be updated`) : t('暂无需要更新的请求', 'No requests need updating') }}</p>
        <dl v-if="preview.records" class="divide-y text-sm">
          <div v-for="item in amounts" :key="item.label" class="flex flex-wrap items-center justify-between gap-2 py-2">
            <dt>{{ item.label }}</dt>
            <dd class="text-right font-medium" :title="`$${item.value.toFixed(8)}`"><MoneyAmount :value="item.value" /></dd>
          </div>
        </dl>
      </template>
      <DialogFooter>
        <Button variant="ghost" :disabled="loading || saving" @click="load"><Spinner v-if="loading" />{{ t('刷新预览', 'Refresh preview') }}</Button>
        <Button variant="outline" :disabled="saving" @click="emit('close')">{{ t('取消', 'Cancel') }}</Button>
        <Button :disabled="!preview?.records || !preview.revision || saving" @click="confirm"><Spinner v-if="saving" />{{ t('确认覆盖', 'Confirm update') }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
