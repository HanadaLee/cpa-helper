<script setup lang="ts">
import type { Component, HTMLAttributes } from 'vue'
import { computed, ref } from 'vue'
import { Check, ChevronDown, X } from '@lucide/vue'
import { ComboboxInput as RekaComboboxInput } from 'reka-ui'
import { InputGroup, InputGroupAddon } from '@/components/ui/input-group'
import {
  Combobox,
  ComboboxAnchor,
  ComboboxCancel,
  ComboboxEmpty,
  ComboboxGroup,
  ComboboxItem,
  ComboboxItemIndicator,
  ComboboxList,
  ComboboxTrigger,
  ComboboxViewport,
} from '@/components/ui/combobox'
import { useI18n } from '@/shared/i18n'

export type FilterComboboxPrimitive = string | number

export interface FilterComboboxOption {
  label: string
  value: FilterComboboxPrimitive
}

type FilterComboboxModelValue = FilterComboboxPrimitive | FilterComboboxPrimitive[] | null

const props = withDefaults(defineProps<{
  modelValue: FilterComboboxModelValue
  options: FilterComboboxOption[]
  placeholder: string
  searchPlaceholder?: string
  emptyText?: string
  clearText?: string
  icon?: Component
  multiple?: boolean
  // Kept for caller compatibility; every filter dropdown always exposes search.
  searchable?: boolean
  searchThreshold?: number
  class?: HTMLAttributes['class']
}>(), {
  searchPlaceholder: '',
  emptyText: '',
  clearText: '',
  icon: undefined,
  multiple: false,
  searchable: undefined,
  searchThreshold: 8,
  class: undefined,
})

const emit = defineEmits<{
  (event: 'update:modelValue', value: FilterComboboxModelValue): void
}>()

const { t } = useI18n()
const inputText = ref('')

const selectedValues = computed<FilterComboboxPrimitive[]>(() => {
  if (Array.isArray(props.modelValue)) return props.modelValue
  return props.modelValue === null ? [] : [props.modelValue]
})

const selectedOptions = computed(() =>
  selectedValues.value.flatMap((value) => {
    const option = props.options.find(item => item.value === value)
    return option ? [option] : []
  }),
)

const selectedOption = computed(() => selectedOptions.value[0] ?? null)
const comboboxValue = computed(() => props.multiple ? selectedOptions.value : selectedOption.value)
const resolvedEmptyText = computed(
  () => props.emptyText || t('没有匹配选项', 'No matching options'),
)
const resolvedClearText = computed(
  () => props.clearText || t('清除选择', 'Clear selection'),
)
const showClear = computed(() => selectedOptions.value.length > 0 || inputText.value.length > 0)

function readOptionValue(value: unknown): FilterComboboxPrimitive | null {
  if (typeof value === 'string' || typeof value === 'number') return value
  if (typeof value === 'object' && value !== null && 'value' in value) {
    const optionValue = value.value
    if (typeof optionValue === 'string' || typeof optionValue === 'number') return optionValue
  }
  return null
}

function updateValue(value: unknown) {
  const rawValues = Array.isArray(value) ? value : [value]
  const nextValues = rawValues.flatMap((item) => {
    const optionValue = readOptionValue(item)
    return optionValue === null ? [] : [optionValue]
  })

  if (props.multiple) {
    emit('update:modelValue', nextValues)
    return
  }

  const nextValue = nextValues[0] ?? null
  const nextOption = nextValue === null
    ? null
    : props.options.find(option => option.value === nextValue) ?? null
  inputText.value = nextOption?.label ?? ''
  emit('update:modelValue', nextValue)
}

function handleInputText(value: string) {
  inputText.value = value
}

function displayValue(value: FilterComboboxOption | FilterComboboxOption[] | null) {
  if (Array.isArray(value)) return value.map(option => option.label).join(', ')
  return value?.label ?? ''
}

function clearInputText() {
  inputText.value = ''
}
</script>

<template>
  <Combobox
    :class="props.class"
    :model-value="comboboxValue"
    :multiple="multiple"
    :reset-model-value-on-clear="true"
    :open-on-click="true"
    :open-on-focus="true"
    by="value"
    @update:model-value="updateValue"
  >
    <ComboboxAnchor as-child>
      <InputGroup class="filter-combobox-control">
        <InputGroupAddon v-if="icon" align="inline-start" class="filter-combobox-icon">
          <component :is="icon" />
        </InputGroupAddon>
        <RekaComboboxInput
          data-slot="input-group-control"
          :model-value="inputText"
          :display-value="displayValue"
          :placeholder="placeholder"
          :aria-label="placeholder"
          class="filter-combobox-input"
          @update:model-value="handleInputText"
        />
        <ComboboxCancel v-if="showClear" as-child>
          <button
            type="button"
            class="filter-combobox-action"
            :aria-label="resolvedClearText"
            @click="clearInputText"
          >
            <X />
          </button>
        </ComboboxCancel>
        <ComboboxTrigger as-child>
          <button
            type="button"
            class="filter-combobox-action filter-combobox-chevron"
            tabindex="-1"
            :aria-label="t('打开选项', 'Open options')"
          >
            <ChevronDown />
          </button>
        </ComboboxTrigger>
      </InputGroup>
    </ComboboxAnchor>

    <ComboboxList align="start" side="bottom">
      <ComboboxViewport class="filter-combobox-viewport p-0.5">
        <ComboboxEmpty>{{ resolvedEmptyText }}</ComboboxEmpty>
        <ComboboxGroup>
          <ComboboxItem
            v-for="option in options"
            :key="String(option.value)"
            :value="option"
            :text-value="option.label"
            class="filter-combobox-option"
          >
            <span class="truncate">{{ option.label }}</span>
            <ComboboxItemIndicator>
              <Check />
            </ComboboxItemIndicator>
          </ComboboxItem>
        </ComboboxGroup>
      </ComboboxViewport>
    </ComboboxList>
  </Combobox>
</template>

<style scoped>
.filter-combobox-control {
  width: 100%;
  border-color: var(--input);
  background: var(--card);
  box-shadow: var(--cpa-shadow-card);
}

.filter-combobox-icon {
  flex-shrink: 0;
  padding-right: 0.125rem;
  padding-left: 0.625rem;
}

.filter-combobox-icon :deep(svg) {
  width: 0.875rem;
  height: 0.875rem;
}

.filter-combobox-input {
  min-width: 0;
  flex: 1;
  height: 2rem;
  border: 0;
  border-radius: 0;
  background: transparent;
  padding: 0.25rem;
  font-size: 0.8125rem;
  line-height: 1.25rem;
  color: var(--foreground);
  box-shadow: none;
  outline: none;
}

.filter-combobox-input::placeholder {
  color: var(--muted-foreground);
  opacity: 1;
}

.filter-combobox-input:focus-visible {
  box-shadow: none;
}

.filter-combobox-action {
  display: inline-flex;
  width: 1.75rem;
  height: 1.75rem;
  flex-shrink: 0;
  cursor: pointer;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 0.375rem;
  background: transparent;
  color: var(--muted-foreground);
  transition: color 120ms ease, background-color 120ms ease;
}

.filter-combobox-action:hover {
  background: var(--muted);
  color: var(--foreground);
}

.filter-combobox-action:focus-visible {
  outline: 2px solid var(--ring);
  outline-offset: -2px;
}

.filter-combobox-action:last-child {
  margin-right: 0.1875rem;
}

.filter-combobox-action :deep(svg) {
  width: 0.875rem;
  height: 0.875rem;
}

.filter-combobox-chevron :deep(svg) {
  transition: transform 120ms ease;
}

.filter-combobox-chevron[aria-expanded='true'] :deep(svg) {
  transform: rotate(180deg);
}

:global(.filter-combobox-option) {
  padding-top: 0.375rem;
  padding-bottom: 0.375rem;
  font-size: 0.8125rem;
  line-height: 1.25rem;
}

:global(.filter-combobox-viewport) {
  max-height: min(16rem, var(--reka-popper-available-height, 16rem));
  overflow-y: auto;
  overscroll-behavior: contain;
}

:global(.filter-combobox-viewport::-webkit-scrollbar) {
  display: block;
  width: 0.5rem;
  height: 0.5rem;
}

:global(.filter-combobox-viewport::-webkit-scrollbar-track) {
  background: transparent;
}

:global(.filter-combobox-viewport::-webkit-scrollbar-thumb) {
  min-height: 1.75rem;
  border: 2px solid transparent;
  border-radius: 999px;
  background: color-mix(in srgb, var(--muted-foreground) 42%, transparent);
  background-clip: padding-box;
}

:global(.filter-combobox-viewport::-webkit-scrollbar-thumb:hover) {
  background: color-mix(in srgb, var(--muted-foreground) 62%, transparent);
  background-clip: padding-box;
}
</style>
