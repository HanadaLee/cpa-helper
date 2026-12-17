<script setup lang="ts">
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { useI18n } from '@/shared/i18n'

export interface FlowSelectionOption {
  value: string
  label: string
}

const props = withDefaults(defineProps<{
  label: string
  modelValue: string[] | undefined
  options: FlowSelectionOption[]
  disabled?: boolean
  allowCustom?: boolean
}>(), {
  disabled: false,
  allowCustom: false,
})
const emit = defineEmits<{
  'update:modelValue': [value: string[] | undefined]
}>()
const { t } = useI18n()
const search = ref('')
const custom = ref('')
const expanded = ref(props.modelValue !== undefined)

const items = computed<FlowSelectionOption[]>(() => {
  const map = new Map(props.options.map(option => [option.value, option]))
  for (const saved of props.modelValue ?? []) {
    if (!map.has(saved)) {
      map.set(saved, { value: saved, label: `${saved} (${t('已保存', 'saved')})` })
    }
  }
  return [...map.values()].sort((left, right) => left.label.localeCompare(right.label))
})

const filtered = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return items.value.slice(0, 200)
  return items.value
    .filter(option => `${option.label} ${option.value}`.toLowerCase().includes(query))
    .slice(0, 200)
})

function update(value: string[] | undefined) {
  emit('update:modelValue', value)
}

function selectAll() {
  update(undefined)
  expanded.value = false
  search.value = ''
}

function selectSpecified() {
  expanded.value = true
  if (props.modelValue === undefined) update([])
}

function toggle(value: string, checked: boolean | 'indeterminate') {
  const current = props.modelValue ?? []
  const next = checked === true
    ? [...new Set([...current, value])].slice(0, 256)
    : current.filter(item => item !== value)
  update(next)
}

function selectFiltered() {
  const current = props.modelValue ?? []
  update([...new Set([...current, ...filtered.value.map(option => option.value)])].slice(0, 256))
}

function addCustom() {
  const value = custom.value.trim()
  if (!value || value === '*') return
  toggle(value, true)
  custom.value = ''
}
</script>

<template>
  <fieldset class="flow-selection" :disabled="disabled">
    <legend>{{ label }}</legend>
    <div class="flow-selection-modes">
      <Button
        type="button"
        size="xs"
        :variant="modelValue === undefined ? 'secondary' : 'ghost'"
        :disabled="disabled"
        @click="selectAll"
      >
        {{ t('全部（动态）', 'All (dynamic)') }}
      </Button>
      <Button
        type="button"
        size="xs"
        :variant="modelValue !== undefined ? 'secondary' : 'ghost'"
        :disabled="disabled"
        @click="selectSpecified"
      >
        {{ t('指定对象', 'Specific') }}
      </Button>
      <span class="flow-selection-summary">
        {{ modelValue === undefined ? t('不限制为固定集合', 'No fixed subset') : t(`已选 ${modelValue.length} 项`, `${modelValue.length} selected`) }}
      </span>
    </div>
    <div v-if="modelValue !== undefined && expanded" class="flow-selection-body">
      <div class="flow-selection-tools">
        <Input v-model="search" :placeholder="t('搜索选项', 'Search options')" :disabled="disabled" />
        <Button type="button" size="xs" variant="outline" :disabled="disabled || !filtered.length" @click="selectFiltered">
          {{ t('全选结果', 'Select results') }}
        </Button>
        <Button type="button" size="xs" variant="ghost" :disabled="disabled" @click="update([])">
          {{ t('清空', 'Clear') }}
        </Button>
      </div>
      <div class="flow-selection-list" role="listbox" aria-multiselectable="true" :aria-label="label">
        <div v-for="option in filtered" :key="option.value" class="flow-selection-option">
          <Checkbox
            :model-value="modelValue.includes(option.value)"
            :disabled="disabled"
            :aria-label="option.label"
            @update:model-value="toggle(option.value, $event)"
          />
          <span class="flow-selection-option-label">{{ option.label }}</span>
          <code v-if="option.value !== option.label">{{ option.value }}</code>
        </div>
        <p v-if="!filtered.length" class="flow-selection-empty">{{ t('没有匹配的选项', 'No matching options') }}</p>
      </div>
      <p v-if="!modelValue.length" class="flow-selection-warning">
        {{ t('空集合不会匹配任何对象；选择“全部（动态）”才表示不限制。', 'An empty selection matches nothing; use “All (dynamic)” for no restriction.') }}
      </p>
      <div v-if="allowCustom" class="flow-selection-tools">
        <Input
          v-model="custom"
          :placeholder="t('可手动添加模型 ID 或通配符', 'Add a model ID or wildcard')"
          :disabled="disabled"
          @keydown.enter.prevent="addCustom"
        />
        <Button type="button" size="xs" variant="outline" :disabled="disabled || !custom.trim() || custom.trim() === '*'" @click="addCustom">
          {{ t('添加', 'Add') }}
        </Button>
      </div>
    </div>
  </fieldset>
</template>

<style scoped>
.flow-selection {
  min-width: 0;
  margin: 0;
  padding: 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--background);
}
.flow-selection legend { padding: 0 4px; font-size: .8125rem; font-weight: 500; }
.flow-selection-modes, .flow-selection-tools { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.flow-selection-summary { margin-left: auto; color: var(--muted-foreground); font-size: .75rem; }
.flow-selection-body { display: grid; gap: 8px; margin-top: 8px; }
.flow-selection-tools :deep(input) { min-width: 160px; flex: 1 1 180px; }
.flow-selection-list { max-height: 180px; overflow: auto; padding: 4px; border: 1px solid var(--border); border-radius: var(--radius-sm); }
.flow-selection-option { display: flex; align-items: center; gap: 8px; min-width: 0; padding: 5px 6px; border-radius: var(--radius-sm); }
.flow-selection-option:hover { background: var(--muted); }
.flow-selection-option-label { min-width: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: .8125rem; }
.flow-selection-option code { max-width: 46%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted-foreground); font-size: .6875rem; }
.flow-selection-empty { padding: 14px 8px; text-align: center; color: var(--muted-foreground); font-size: .75rem; }
.flow-selection-warning { color: var(--destructive); font-size: .75rem; }
</style>
