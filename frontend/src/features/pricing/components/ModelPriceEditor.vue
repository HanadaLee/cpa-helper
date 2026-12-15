<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { toast } from 'vue-sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'
import { Separator } from '@/components/ui/separator'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { createModelPrice, updateModelPrice } from '@/features/pricing/api/pricingApi'
import { billingUnitForModel, type RatePrefix } from '@/features/pricing/rates'
import { useI18n } from '@/shared/i18n'
import type { ModelPrice, ModelPricePayload } from '@/shared/types/api'
import { formatApproxCny } from '@/shared/utils/format'

const { initial } = defineProps<{ initial: Partial<ModelPrice> }>()
const emit = defineEmits<{ saved: []; cancel: [] }>()
const { t, errorText } = useI18n()
const saving = ref(false)
const quotaMultiplier = ref<number | string>(initial.quota_multiplier ?? 1)
// A fresh draft per opening. Only editable fields are submitted, never catalog metadata.
const form = reactive<Omit<ModelPricePayload, 'quota_multiplier'>>({
  provider: initial.provider ?? '',
  model: initial.model ?? '',
  input_usd_per_million: initial.input_usd_per_million ?? 0,
  output_usd_per_million: initial.output_usd_per_million ?? 0,
  cache_read_usd_per_million: initial.cache_read_usd_per_million ?? 0,
  cache_creation_usd_per_million: initial.cache_creation_usd_per_million ?? 0,
  request_usd: initial.request_usd ?? null,
  fast_enabled: initial.fast_enabled ?? false,
  ultrafast_enabled: initial.ultrafast_enabled ?? false,
  fast_multiplier: initial.fast_multiplier ?? 1,
  ultrafast_multiplier: initial.ultrafast_multiplier ?? 1,
  long_context_enabled: initial.long_context_enabled ?? false,
  long_context_threshold_tokens: initial.long_context_threshold_tokens ?? 0,
  long_context_input_usd_per_million: initial.long_context_input_usd_per_million ?? 0,
  long_context_output_usd_per_million: initial.long_context_output_usd_per_million ?? 0,
  long_context_cache_read_usd_per_million: initial.long_context_cache_read_usd_per_million ?? 0,
  long_context_cache_creation_usd_per_million: initial.long_context_cache_creation_usd_per_million ?? 0,
  long_context_fast_unsupported: initial.long_context_fast_unsupported ?? false,
  long_context_ultrafast_unsupported: initial.long_context_ultrafast_unsupported ?? false,
  off_peak_enabled: initial.off_peak_enabled ?? false,
  peak_input_usd_per_million: initial.peak_input_usd_per_million ?? 0,
  peak_output_usd_per_million: initial.peak_output_usd_per_million ?? 0,
  peak_cache_read_usd_per_million: initial.peak_cache_read_usd_per_million ?? 0,
  peak_cache_creation_usd_per_million: initial.peak_cache_creation_usd_per_million ?? 0,
  peak_request_usd: initial.peak_request_usd ?? null,
  long_context_peak_input_usd_per_million: initial.long_context_peak_input_usd_per_million ?? 0,
  long_context_peak_output_usd_per_million: initial.long_context_peak_output_usd_per_million ?? 0,
  long_context_peak_cache_read_usd_per_million: initial.long_context_peak_cache_read_usd_per_million ?? 0,
  long_context_peak_cache_creation_usd_per_million: initial.long_context_peak_cache_creation_usd_per_million ?? 0,
})
const perCall = computed(() => billingUnitForModel(form.model) === 'request')
const requestCny = computed(() => form.request_usd == null ? '' : formatApproxCny(form.request_usd))
const peakRequestCny = computed(() => form.peak_request_usd == null ? '' : formatApproxCny(form.peak_request_usd))
const longContext = computed(() => !perCall.value && form.long_context_enabled)
const modes = ['fast', 'ultrafast'] as const
const columns = computed(() => [
  { key: 'input', id: 'input', label: t('输入', 'Input') },
  { key: 'output', id: 'output', label: t('输出', 'Output') },
  { key: 'cache_read', id: 'cache-read', label: t('缓存读', 'Cache read') },
  { key: 'cache_creation', id: 'cache-write', label: t('缓存写', 'Cache write') },
] as const)

// Number('') is zero in the USD draft, but a cleared input is not a quoted zero rate.
type RateKey = Extract<keyof ModelPricePayload, `${string}_usd_per_million`>
const emptyRates = reactive(new Set<RateKey>())
function updateRate(key: RateKey, value: string | number) {
  if (value === '') emptyRates.add(key)
  else emptyRates.delete(key)
  form[key] = Number(value)
}

const rows = computed(() => {
  const result: { prefix: RatePrefix; label: string }[] = [
    { prefix: '', label: form.off_peak_enabled ? t('常规 · 空闲', 'Standard · off-peak') : t('常规', 'Standard') },
  ]
  if (form.off_peak_enabled) result.push({ prefix: 'peak_', label: t('常规 · 高峰', 'Standard · peak') })
  if (longContext.value) {
    result.push({ prefix: 'long_context_', label: form.off_peak_enabled ? t('长上下文 · 空闲', 'Long · off-peak') : t('长上下文', 'Long context') })
    if (form.off_peak_enabled) result.push({ prefix: 'long_context_peak_', label: t('长上下文 · 高峰', 'Long · peak') })
  }
  return result.map(row => ({
    ...row,
    cells: columns.value.map(column => {
      const key = `${row.prefix}${column.key}_usd_per_million` as const
      const value = emptyRates.has(key) ? '' : form[key]
      return {
        key, value, label: column.label,
        id: row.prefix.includes('peak_') ? `price-${key}` : `price-${row.prefix ? 'long-context-' : ''}${column.id}`,
        cny: value === '' ? '' : formatApproxCny(value),
      }
    }),
  }))
})

// Initialize a new tier once, regardless of switch order. A zero entered by the
// operator must survive disabling and re-enabling a tier in this draft.
const initialized = new Set<RatePrefix>(rows.value.map(row => row.prefix))
function seedRates(target: RatePrefix, source: RatePrefix) {
  if (initialized.has(target)) return
  initialized.add(target)
  if (columns.value.some(({ key }) => form[`${target}${key}_usd_per_million`] !== 0)) return
  for (const { key } of columns.value) {
    form[`${target}${key}_usd_per_million`] = form[`${source}${key}_usd_per_million`]
  }
}

function toggleLongContext(enabled: boolean) {
  form.long_context_enabled = enabled
  if (!enabled) return
  seedRates('long_context_', '')
  if (form.off_peak_enabled) seedRates('long_context_peak_', 'peak_')
}

function togglePeak(enabled: boolean) {
  form.off_peak_enabled = enabled
  if (!enabled) return
  if (perCall.value) {
    form.peak_request_usd ??= form.request_usd
  } else {
    seedRates('peak_', '')
    if (longContext.value) seedRates('long_context_peak_', 'long_context_')
  }
}

async function save() {
  if (saving.value) return
  const multiplier = Number(quotaMultiplier.value)
  if (quotaMultiplier.value === '' || !Number.isFinite(multiplier) || multiplier < 0) {
    toast.error(t('用户配额倍率必须为非负数', 'Enter a non-negative user quota multiplier'))
    return
  }
  const payload: ModelPricePayload = {
    ...form, provider: form.provider.trim(), model: form.model.trim(),
    quota_multiplier: multiplier,
    request_usd: perCall.value ? form.request_usd : null,
    peak_request_usd: perCall.value ? form.peak_request_usd : null,
    long_context_enabled: longContext.value,
    long_context_threshold_tokens: perCall.value ? 0 : form.long_context_threshold_tokens,
  }
  if (!payload.provider || !payload.model) {
    toast.error(t('服务商和模型不能为空', 'Provider and model are required'))
    return
  }
  for (const mode of modes) {
    if (!form[`${mode}_enabled`]) payload[`${mode}_multiplier`] = 1
    if (!form[`${mode}_enabled`] || !longContext.value) payload[`long_context_${mode}_unsupported`] = false
  }
  if (perCall.value) {
    for (const { key } of columns.value) {
      payload[`long_context_${key}_usd_per_million`] = 0
      payload[`long_context_peak_${key}_usd_per_million`] = 0
    }
  }
  saving.value = true
  try {
    if (initial.id == null) {
      await createModelPrice(payload)
      toast.success(t('模型价格已创建', 'Model price created'))
    } else {
      await updateModelPrice(initial.id, payload)
      toast.success(t('模型价格已更新', 'Model price updated'))
    }
    emit('saved')
  } catch (cause) {
    toast.error(errorText(cause, '保存模型价格失败', 'Failed to save model price'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <form class="flex max-h-[calc(100dvh-2rem)] min-w-0 flex-col" @submit.prevent="save">
    <DialogHeader class="shrink-0 px-5 pt-5 pb-4 pr-12 sm:pl-6">
      <div class="flex items-center gap-3">
        <DialogTitle>{{ initial.id == null ? t('新增价格', 'Add price') : t('编辑价格', 'Edit price') }}</DialogTitle>
        <Badge variant="secondary">{{ perCall ? t('按次', 'Per call') : t('按 Token', 'Per token') }}</Badge>
      </div>
      <DialogDescription :class="{ 'sr-only': !initial.auto_synced }">
        {{ initial.auto_synced
          ? t('修改模型、服务商或常规单价会停止自动同步。', 'Changing the model, provider or base rates stops automatic sync.')
          : t('设置模型单价、计费档位和加速倍率。', 'Set model rates, tiers and speed multipliers.') }}
      </DialogDescription>
    </DialogHeader>
    <Separator />
    <div class="flex min-h-0 flex-col gap-4 overflow-y-auto overscroll-contain px-5 py-4 sm:px-6" data-editor-body>
      <FieldGroup class="grid shrink-0 gap-3 sm:grid-cols-[1fr_2fr]">
        <Field>
          <FieldLabel for="price-provider">{{ t('服务商', 'Provider') }}</FieldLabel>
          <Input id="price-provider" v-model="form.provider" placeholder="openai" required />
        </Field>
        <Field>
          <FieldLabel for="price-model">{{ t('模型 ID', 'Model ID') }}</FieldLabel>
          <Input id="price-model" v-model="form.model" :placeholder="t('填写完整模型 ID', 'Enter the full model ID')" required />
        </Field>
      </FieldGroup>
      <Separator />
      <FieldGroup class="shrink-0 gap-1.5">
        <Field orientation="horizontal">
          <FieldLabel for="price-quota-multiplier">{{ t('用户配额倍率', 'User quota multiplier') }}</FieldLabel>
          <InputGroup class="ml-auto w-32">
            <InputGroupInput
              id="price-quota-multiplier" v-model="quotaMultiplier" type="number" min="0" step="any" required
              aria-describedby="quota-multiplier-hint"
            />
            <InputGroupAddon align="inline-end">×</InputGroupAddon>
          </InputGroup>
        </Field>
        <FieldDescription id="quota-multiplier-hint">
          {{ t('用户费用 = 档位费用 × 倍率。1 为原价，0 为免费。凭证成本和历史账单不随保存改变。', 'User cost = tier cost × multiplier. Use 1 for standard pricing or 0 for free usage. Saving does not change credential costs or past bills.') }}
        </FieldDescription>
      </FieldGroup>
      <Separator />
      <FieldSet class="min-w-0 shrink-0 gap-3">
        <FieldLegend class="mb-3 w-full">
          <span class="flex items-center justify-between gap-2">
            {{ t('计费单价', 'Rates') }}
            <span class="text-xs font-normal text-muted-foreground">{{ perCall ? t('美元 / 次', 'USD / call') : t('美元 / 百万 Token', 'USD / million tokens') }}</span>
          </span>
        </FieldLegend>
        <div class="flex min-w-0 flex-col gap-3">
          <FieldGroup class="flex-row flex-wrap items-center gap-x-6 gap-y-3">
            <Field v-if="!perCall" orientation="horizontal" class="w-auto gap-3">
              <Switch id="price-long-context-enabled" :model-value="form.long_context_enabled" :aria-label="t('启用长上下文费率', 'Enable long-context rates')" @update:model-value="toggleLongContext" />
              <FieldLabel for="price-long-context-enabled">{{ t('长上下文', 'Long context') }}</FieldLabel>
            </Field>
            <Field orientation="horizontal" class="w-auto gap-3">
              <Switch id="price-off-peak-enabled" :model-value="form.off_peak_enabled" :aria-label="t('启用峰谷分段计费', 'Enable peak/off-peak pricing')" @update:model-value="togglePeak" />
              <FieldLabel for="price-off-peak-enabled">{{ t('峰谷计费', 'Peak/off-peak pricing') }}</FieldLabel>
            </Field>
            <Field v-if="longContext" orientation="horizontal" class="w-full sm:ml-auto sm:w-auto">
              <FieldLabel for="price-long-context-threshold">{{ t('输入阈值', 'Input threshold') }}</FieldLabel>
              <InputGroup class="w-40">
                <InputGroupInput
                  id="price-long-context-threshold" type="number" min="1" step="1" required
                  :model-value="form.long_context_threshold_tokens || ''" placeholder="272000" aria-describedby="threshold-hint"
                  @update:model-value="form.long_context_threshold_tokens = Number($event)"
                />
                <InputGroupAddon align="inline-end">Token</InputGroupAddon>
              </InputGroup>
            </Field>
          </FieldGroup>
          <FieldGroup v-if="perCall" class="grid grid-cols-2 gap-3">
            <Field>
              <FieldLabel for="price-per-request">{{ form.off_peak_enabled ? t('空闲价', 'Off-peak') : t('每次成功调用', 'Per successful call') }}</FieldLabel>
              <Input
                id="price-per-request" type="number" min="0" step="any" required :model-value="form.request_usd ?? ''" placeholder="0.04"
                :aria-describedby="requestCny ? 'price-per-request-cny' : undefined"
                @update:model-value="form.request_usd = $event === '' ? null : Number($event)"
              />
              <FieldDescription v-if="requestCny" id="price-per-request-cny" class="text-xs tabular-nums wrap-anywhere">{{ requestCny }}</FieldDescription>
            </Field>
            <Field v-if="form.off_peak_enabled">
              <FieldLabel for="price-peak-request">{{ t('高峰价', 'Peak') }}</FieldLabel>
              <Input
                id="price-peak-request" type="number" min="0" step="any" required :model-value="form.peak_request_usd ?? ''"
                :aria-describedby="peakRequestCny ? 'price-peak-request-cny' : undefined"
                @update:model-value="form.peak_request_usd = $event === '' ? null : Number($event)"
              />
              <FieldDescription v-if="peakRequestCny" id="price-peak-request-cny" class="text-xs tabular-nums wrap-anywhere">{{ peakRequestCny }}</FieldDescription>
            </Field>
          </FieldGroup>
          <FieldGroup v-else class="gap-3 sm:gap-2">
            <div class="hidden grid-cols-[1.4fr_repeat(4,minmax(0,1fr))] gap-3 text-xs text-muted-foreground sm:grid" aria-hidden="true">
              <span>{{ t('费率档位', 'Rate tier') }}</span>
              <span v-for="column in columns" :key="column.key">{{ column.label }}</span>
            </div>
            <FieldGroup v-for="row in rows" :key="row.prefix" class="rate-row grid grid-cols-2 items-start gap-3 sm:grid-cols-[1.4fr_repeat(4,minmax(0,1fr))]">
              <span class="col-span-2 font-medium sm:col-span-1 sm:pt-1.5">{{ row.label }}</span>
              <Field v-for="cell in row.cells" :key="cell.key" class="gap-1">
                <FieldLabel :for="cell.id" class="sm:sr-only"><span class="sr-only">{{ row.label }} </span>{{ cell.label }}</FieldLabel>
                <Input
                  :id="cell.id" type="number" min="0" step="any" required :model-value="cell.value"
                  :aria-describedby="cell.cny ? `${cell.id}-cny` : undefined"
                  @update:model-value="updateRate(cell.key, $event)"
                />
                <FieldDescription v-if="cell.cny" :id="`${cell.id}-cny`" class="text-xs tabular-nums wrap-anywhere">{{ cell.cny }}</FieldDescription>
              </Field>
            </FieldGroup>
          </FieldGroup>
          <div v-if="longContext || form.off_peak_enabled" class="flex flex-col gap-1 text-xs text-muted-foreground">
            <p v-if="longContext" id="threshold-hint">{{ t('输入（含缓存）超过阈值时，整条请求按长上下文计费。', 'When input including cache exceeds the threshold, long rates apply to the whole request.') }}</p>
            <p v-if="form.off_peak_enabled">{{ t('空闲价为常规单价，高峰时段按节假日日历设置。', 'Off-peak is the base rate. The holiday calendar defines peak hours.') }}</p>
          </div>
        </div>
      </FieldSet>
      <Separator />
      <FieldSet class="min-w-0 shrink-0 gap-2">
        <FieldLegend class="mb-3">{{ t('加速模式', 'Speed modes') }}</FieldLegend>
        <div class="flex min-w-0 flex-col gap-2">
          <FieldGroup v-for="mode in modes" :key="mode" class="grid min-h-8 grid-cols-2 items-center gap-3 sm:grid-cols-3">
            <Field orientation="horizontal" class="gap-3">
              <Switch :id="`price-${mode}-enabled`" v-model="form[`${mode}_enabled`]" :aria-label="t(`支持 ${mode.toUpperCase()} 模式`, `Supports ${mode.toUpperCase()} mode`)" />
              <FieldLabel :for="`price-${mode}-enabled`">{{ mode.toUpperCase() }}</FieldLabel>
            </Field>
            <template v-if="form[`${mode}_enabled`]">
              <Field orientation="horizontal" class="gap-2">
                <FieldLabel :for="`price-${mode}-multiplier`" class="sr-only">{{ t(`${mode.toUpperCase()} 倍率`, `${mode.toUpperCase()} multiplier`) }}</FieldLabel>
                <InputGroup class="max-w-40">
                  <InputGroupAddon>{{ t('倍率', 'Rate') }}</InputGroupAddon>
                  <InputGroupInput
                    :id="`price-${mode}-multiplier`" required type="number" min="0.01" step="0.01"
                    :model-value="form[`${mode}_multiplier`]" @update:model-value="form[`${mode}_multiplier`] = Number($event)"
                  />
                  <InputGroupAddon align="inline-end">×</InputGroupAddon>
                </InputGroup>
              </Field>
              <Field v-if="longContext" orientation="horizontal" class="col-span-2 gap-3 sm:col-span-1 sm:justify-self-end sm:w-auto">
                <FieldLabel :for="`price-long-context-${mode}-unsupported`">{{ t('长上下文可用', 'Allow long context') }}</FieldLabel>
                <Switch
                  :id="`price-long-context-${mode}-unsupported`" :aria-label="t(`长上下文支持 ${mode.toUpperCase()} 模式`, `${mode.toUpperCase()} mode available for long context`)"
                  :model-value="!form[`long_context_${mode}_unsupported`]" @update:model-value="form[`long_context_${mode}_unsupported`] = !$event"
                />
              </Field>
            </template>
          </FieldGroup>
        </div>
      </FieldSet>
    </div>
    <Separator />
    <DialogFooter class="shrink-0 flex-row justify-end px-5 py-4 sm:px-6">
      <Button type="button" variant="outline" :disabled="saving" @click="emit('cancel')">{{ t('取消', 'Cancel') }}</Button>
      <Button type="submit" :disabled="saving">
        <Spinner v-if="saving" data-icon="inline-start" />{{ t('保存', 'Save') }}
      </Button>
    </DialogFooter>
  </form>
</template>
