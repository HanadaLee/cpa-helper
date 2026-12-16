<script setup lang="ts">
import { PlusIcon, Trash2Icon } from '@lucide/vue'
import { ref, watch } from 'vue'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useI18n } from '@/shared/i18n'

const props = defineProps<{
  modelValue: string
  kind: 'string-list' | 'integer-list'
  inputId?: string
  placeholder?: string
  ariaLabel?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const { t } = useI18n()
const rows = ref<string[]>(linesFromValue(props.modelValue))

function linesFromValue(value: string): string[] {
  if (value === '') return []
  return value.split(/\r?\n/)
}

watch(() => props.modelValue, (value) => {
  const next = linesFromValue(value)
  if (next.join('\n') !== rows.value.join('\n')) {
    rows.value = next
  }
})

function commit(next: string[]) {
  rows.value = next
  emit('update:modelValue', next.join('\n'))
}

function updateRow(index: number, value: string | number) {
  const next = [...rows.value]
  next[index] = String(value)
  commit(next)
}

function addRow() {
  commit([...rows.value, ''])
}

function removeRow(index: number) {
  commit(rows.value.filter((_, rowIndex) => rowIndex !== index))
}
</script>

<template>
  <div class="cpa-list-editor">
    <div v-for="(item, index) in rows" :key="index" class="cpa-list-row">
      <Input
        :id="index === 0 ? props.inputId : undefined"
        :type="props.kind === 'integer-list' ? 'number' : 'text'"
        :model-value="item"
        :placeholder="props.placeholder"
        :aria-label="props.ariaLabel"
        @update:model-value="updateRow(index, $event)"
      />
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        class="cpa-list-remove"
        :aria-label="t(`删除第 ${index + 1} 项`, `Delete item ${index + 1}`)"
        :title="t('删除', 'Delete')"
        @click="removeRow(index)"
      >
        <Trash2Icon />
      </Button>
    </div>
    <Button type="button" size="sm" variant="outline" class="cpa-list-add" @click="addRow">
      <PlusIcon data-icon="inline-start" />
      {{ t('添加一项', 'Add item') }}
    </Button>
  </div>
</template>

<style scoped>
.cpa-list-editor {
  display: grid;
  gap: 8px;
}

.cpa-list-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 6px;
  align-items: center;
}

.cpa-list-remove {
  color: var(--muted-foreground);
}

.cpa-list-remove:hover {
  color: var(--destructive);
}

.cpa-list-add {
  width: fit-content;
}
</style>
