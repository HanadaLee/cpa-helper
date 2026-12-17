<script setup lang="ts">
import { computed } from 'vue'
import { Plus, Trash2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useI18n } from '@/shared/i18n'
import type { CPAFlowControlRule, CPAFlowControlStatus, CPAFlowControlWindow } from '../api/settingsApi'
import FlowControlSelectionField, { type FlowSelectionOption } from './FlowControlSelectionField.vue'
import {
  flowRuleAllowedDimensions,
  flowRuleDimensions,
  flowRuleSelection,
  withFlowRuleDimension,
  withFlowRuleSelection,
  withFlowRuleStage,
} from './flowControlModel'

const props = withDefaults(defineProps<{
  rule: CPAFlowControlRule
  index: number
  status: CPAFlowControlStatus | null
  disabled?: boolean
}>(), { disabled: false })
const emit = defineEmits<{
  change: [rule: CPAFlowControlRule]
  remove: []
}>()
const { t } = useI18n()

const dimensions = computed(() => flowRuleDimensions(props.rule))
const allowedDimensions = computed(() => flowRuleAllowedDimensions(props.rule.stage))
const windows = computed(() => Array.isArray(props.rule.windows) ? props.rule.windows : [])
const resolvedModels = computed(() => props.status?.features?.includes('resolved-model-options') === true)
const keyOptions = computed<FlowSelectionOption[]>(() => [
  { value: 'anonymous', label: t('匿名调用', 'Anonymous caller') },
  ...(props.status?.keys ?? []).map(item => ({ value: item.ref, label: item.label })),
])
const modelOptions = computed<FlowSelectionOption[]>(() => {
  if (props.rule.stage === 'request') {
    return [...(props.status?.models ?? [])]
      .sort((left, right) => left.localeCompare(right))
      .map(model => ({ value: model, label: model }))
  }
  if (!resolvedModels.value) return []
  return [...(props.status?.['model-options'] ?? [])]
    .map(option => ({ value: option.ref, label: `${option.provider} · ${option.model}` }))
    .sort((left, right) => left.label.localeCompare(right.label))
})
const accountOptions = computed<FlowSelectionOption[]>(() => (props.status?.accounts ?? [])
  .map(item => ({ value: item.ref, label: `${item.provider || t('未知提供商', 'Unknown provider')} · ${item.label}` }))
  .sort((left, right) => left.label.localeCompare(right.label)))

function patch(values: Partial<CPAFlowControlRule>) {
  emit('change', { ...props.rule, ...values })
}

function numberValue(value: string | number): number {
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? Math.trunc(parsed) : 0
}

function eventText(value: unknown): string {
  return typeof value === 'string' || typeof value === 'number' ? String(value) : ''
}

function updateWindow(index: number, field: 'requests' | 'period-ms', value: string | number) {
  const next = windows.value.map((window, position): CPAFlowControlWindow => position === index
    ? { ...window, [field]: numberValue(value) }
    : window)
  patch({ windows: next })
}

function addWindow() {
  patch({ windows: [...windows.value, { requests: 1, 'period-ms': 60000 }] })
}

function removeWindow(index: number) {
  patch({ windows: windows.value.filter((_, position) => position !== index) })
}

function toggleDimension(dimension: string, checked: boolean | 'indeterminate') {
  emit('change', withFlowRuleDimension(props.rule, dimension, checked === true))
}
</script>

<template>
  <fieldset class="flow-rule" :disabled="disabled">
    <div class="flow-rule-head">
      <legend>{{ rule.label || t(`规则 #${index + 1}`, `Rule #${index + 1}`) }}</legend>
      <Button type="button" size="xs" variant="ghost" class="text-destructive" :disabled="disabled" @click="emit('remove')">
        <Trash2 data-icon="inline-start" />{{ t('删除', 'Delete') }}
      </Button>
    </div>
    <FieldGroup class="flow-rule-grid">
      <Field>
        <FieldLabel :for="`flow-rule-id-${index}`">{{ t('规则 ID', 'Rule ID') }}</FieldLabel>
        <Input
          :id="`flow-rule-id-${index}`"
          :model-value="rule.id"
          maxlength="64"
          :disabled="disabled"
          @update:model-value="patch({ id: eventText($event) })"
        />
      </Field>
      <Field>
        <FieldLabel :for="`flow-rule-label-${index}`">{{ t('名称', 'Label') }}</FieldLabel>
        <Input
          :id="`flow-rule-label-${index}`"
          :model-value="rule.label ?? ''"
          maxlength="256"
          :disabled="disabled"
          @update:model-value="patch({ label: eventText($event) })"
        />
      </Field>
      <Field>
        <FieldLabel>{{ t('阶段', 'Stage') }}</FieldLabel>
        <Select :model-value="rule.stage" :disabled="disabled" @update:model-value="emit('change', withFlowRuleStage(rule, eventText($event)))">
          <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectGroup>
              <SelectItem value="request">{{ t('请求（公开模型名）', 'Request (public model)') }}</SelectItem>
              <SelectItem value="attempt">{{ t('执行（实际上游目标）', 'Attempt (resolved target)') }}</SelectItem>
            </SelectGroup>
          </SelectContent>
        </Select>
      </Field>
      <Field>
        <FieldLabel :for="`flow-rule-concurrency-${index}`">{{ t('最大并发', 'Max concurrent') }}</FieldLabel>
        <Input
          :id="`flow-rule-concurrency-${index}`"
          type="number"
          min="0"
          max="100000"
          :model-value="rule['max-concurrent'] ?? 0"
          :disabled="disabled"
          @update:model-value="patch({ 'max-concurrent': numberValue($event) })"
        />
        <FieldDescription>{{ t('0 表示本规则只使用滑动窗口限流。', '0 uses only the rolling windows.') }}</FieldDescription>
      </Field>
    </FieldGroup>

    <section class="flow-rule-section">
      <div>
        <h4>{{ t('计数分组', 'Counting groups') }}</h4>
        <p>{{ t('勾选表示按该维度分别计数；全部不勾选时，命中的请求共享同一个计数器。', 'Checked dimensions count separately; with none checked, matching traffic shares one bucket.') }}</p>
      </div>
      <div class="flow-dimension-list">
        <label v-for="dimension in allowedDimensions" :key="dimension" class="flow-dimension-item">
          <Checkbox
            :model-value="dimensions.includes(dimension)"
            :disabled="disabled"
            :aria-label="dimension"
            @update:model-value="toggleDimension(dimension, $event)"
          />
          <span>{{ dimension === 'key' ? t('调用方 Key', 'Caller key') : dimension === 'model' ? t('模型', 'Model') : dimension === 'account' ? t('上游账号', 'Account') : dimension === 'provider' ? t('提供商', 'Provider') : t('认证类型', 'Auth kind') }}</span>
        </label>
      </div>
    </section>

    <section class="flow-rule-section">
      <div>
        <h4>{{ t('流量范围', 'Traffic selection') }}</h4>
        <p>{{ t('省略或选择“全部（动态）”表示当前及未来对象；指定集合时至少选择一项。', '“All (dynamic)” includes current and future objects; a fixed set must contain at least one item.') }}</p>
      </div>
      <div class="flow-selection-grid">
        <FlowControlSelectionField
          :label="t('调用方 Key', 'Caller key')"
          :model-value="flowRuleSelection(rule, 'keys')"
          :options="keyOptions"
          :disabled="disabled"
          @update:model-value="emit('change', withFlowRuleSelection(rule, 'keys', $event))"
        />
        <FlowControlSelectionField
          :label="rule.stage === 'attempt' ? t('执行模型', 'Resolved model') : t('请求模型', 'Requested model')"
          :model-value="flowRuleSelection(rule, 'models')"
          :options="modelOptions"
          :disabled="disabled"
          allow-custom
          @update:model-value="emit('change', withFlowRuleSelection(rule, 'models', $event))"
        />
        <FlowControlSelectionField
          v-if="rule.stage === 'attempt'"
          :label="t('上游账号', 'Upstream account')"
          :model-value="flowRuleSelection(rule, 'accounts')"
          :options="accountOptions"
          :disabled="disabled"
          @update:model-value="emit('change', withFlowRuleSelection(rule, 'accounts', $event))"
        />
      </div>
      <p v-if="rule.stage === 'attempt' && !resolvedModels" class="flow-rule-notice">
        {{ t('当前 CPA 未提供已解析模型目录，执行模型可按“provider::model”手动填写。', 'This CPA did not provide resolved model options; enter attempt models as “provider::model”.') }}
      </p>
      <details v-if="rule.stage === 'attempt'" class="flow-rule-advanced">
        <summary>{{ t('提供商与认证类型（可选）', 'Provider and auth kind (optional)') }}</summary>
        <div class="flow-rule-grid">
          <Field>
            <FieldLabel :for="`flow-rule-provider-${index}`">{{ t('提供商', 'Provider') }}</FieldLabel>
            <Input :id="`flow-rule-provider-${index}`" :model-value="rule.provider ?? ''" placeholder="*" maxlength="64" :disabled="disabled" @update:model-value="patch({ provider: eventText($event) })" />
          </Field>
          <Field>
            <FieldLabel>{{ t('认证类型', 'Auth kind') }}</FieldLabel>
            <Select :model-value="rule['auth-kind'] || '*'" :disabled="disabled" @update:model-value="patch({ 'auth-kind': eventText($event) === '*' ? undefined : eventText($event) })">
              <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="*">{{ t('全部', 'All') }}</SelectItem>
                  <SelectItem value="oauth">OAuth</SelectItem>
                  <SelectItem value="apikey">API Key</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
        </div>
      </details>
    </section>

    <section class="flow-rule-section">
      <div class="flow-rule-section-head">
        <div>
          <h4>{{ t('滑动窗口', 'Rolling windows') }}</h4>
          <p>{{ t('可添加多个窗口，所有窗口必须同时满足。', 'Multiple windows may be combined; all must pass together.') }}</p>
        </div>
        <Button type="button" size="xs" variant="outline" :disabled="disabled || windows.length >= 8" @click="addWindow">
          <Plus data-icon="inline-start" />{{ t('添加窗口', 'Add window') }}
        </Button>
      </div>
      <div v-if="windows.length" class="flow-window-list">
        <div v-for="(window, windowIndex) in windows" :key="windowIndex" class="flow-window-row">
          <Field>
            <FieldLabel :for="`flow-window-requests-${index}-${windowIndex}`">{{ t('请求数', 'Requests') }}</FieldLabel>
            <Input :id="`flow-window-requests-${index}-${windowIndex}`" type="number" min="1" :model-value="window.requests" :disabled="disabled" @update:model-value="updateWindow(windowIndex, 'requests', $event)" />
          </Field>
          <Field>
            <FieldLabel :for="`flow-window-period-${index}-${windowIndex}`">{{ t('周期（毫秒）', 'Period (ms)') }}</FieldLabel>
            <Input :id="`flow-window-period-${index}-${windowIndex}`" type="number" min="1" :model-value="window['period-ms']" :disabled="disabled" @update:model-value="updateWindow(windowIndex, 'period-ms', $event)" />
          </Field>
          <Button type="button" size="icon-sm" variant="ghost" :disabled="disabled" :aria-label="t('删除窗口', 'Remove window')" @click="removeWindow(windowIndex)">
            <Trash2 />
          </Button>
        </div>
      </div>
      <p v-else class="flow-rule-notice">{{ t('未配置窗口；需要至少填写一个窗口，或将最大并发设为大于 0。', 'No windows configured; add one or set max concurrency above 0.') }}</p>
    </section>
  </fieldset>
</template>

<style scoped>
.flow-rule { display: grid; gap: 14px; min-width: 0; margin: 0; padding: 16px; border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--card); }
.flow-rule-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.flow-rule-head legend { padding: 0; font-size: .9375rem; font-weight: 600; }
.flow-rule-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.flow-rule-section { display: grid; gap: 10px; padding-top: 12px; border-top: 1px solid var(--border); }
.flow-rule-section h4 { margin: 0; font-size: .875rem; font-weight: 600; }
.flow-rule-section p { margin: 3px 0 0; color: var(--muted-foreground); font-size: .75rem; }
.flow-rule-section-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.flow-dimension-list { display: flex; flex-wrap: wrap; gap: 8px; }
.flow-dimension-item { display: inline-flex; align-items: center; gap: 6px; min-height: 32px; padding: 4px 10px; border: 1px solid var(--border); border-radius: var(--radius-md); font-size: .8125rem; }
.flow-selection-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
.flow-selection-grid > :nth-child(2):last-child { grid-column: span 2; }
.flow-rule-notice { padding: 8px 10px; border-radius: var(--radius-md); background: var(--muted); color: var(--muted-foreground); font-size: .75rem; }
.flow-rule-advanced { padding: 8px 10px; border: 1px solid var(--border); border-radius: var(--radius-md); }
.flow-rule-advanced summary { cursor: pointer; color: var(--muted-foreground); font-size: .8125rem; }
.flow-rule-advanced .flow-rule-grid { margin-top: 10px; }
.flow-window-list { display: grid; gap: 8px; }
.flow-window-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto; align-items: end; gap: 8px; }
@media (max-width: 900px) {
  .flow-rule-grid, .flow-selection-grid { grid-template-columns: minmax(0, 1fr); }
  .flow-selection-grid > :nth-child(2):last-child { grid-column: auto; }
}
</style>
