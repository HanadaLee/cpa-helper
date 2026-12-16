<script setup lang="ts">
import { ChevronDownIcon } from '@lucide/vue'
import { computed, ref, watch } from 'vue'

import { Badge } from '@/components/ui/badge'
import { Textarea } from '@/components/ui/textarea'
import { useI18n } from '@/shared/i18n'

const props = defineProps<{
  modelValue: string
  label: string
  description?: string
  inputId?: string
  placeholder?: string
  dirty?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const { t } = useI18n()
const open = ref(false)
const configured = computed(() => {
  const text = props.modelValue.trim()
  return text !== '' && text !== '[]' && text !== '{}'
})

watch(() => props.dirty, (dirty) => {
  if (dirty) open.value = true
})

function onToggle(event: Event) {
  open.value = (event.currentTarget as HTMLDetailsElement).open
}
</script>

<template>
  <details class="cpa-yaml-block" :open="open" @toggle="onToggle">
    <summary>
      <span class="cpa-yaml-summary-main">
        <span class="cpa-yaml-title">{{ props.label }}</span>
        <Badge v-if="props.dirty" variant="secondary">{{ t('未保存', 'Unsaved') }}</Badge>
        <Badge v-else-if="configured" variant="outline">{{ t('已配置', 'Configured') }}</Badge>
        <Badge v-else variant="outline">{{ t('未设置', 'Not set') }}</Badge>
      </span>
      <ChevronDownIcon class="cpa-yaml-chevron" aria-hidden="true" />
    </summary>
    <div class="cpa-yaml-content">
      <p v-if="props.description" class="cpa-yaml-description">{{ props.description }}</p>
      <Textarea
        :id="props.inputId"
        :model-value="props.modelValue"
        :placeholder="props.placeholder"
        class="cpa-yaml-textarea"
        spellcheck="false"
        @update:model-value="emit('update:modelValue', String($event))"
      />
    </div>
  </details>
</template>

<style scoped>
.cpa-yaml-block {
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--cpa-surface-muted);
}

.cpa-yaml-block[open] {
  background: var(--background);
}

.cpa-yaml-block summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 44px;
  padding: 10px 12px;
  cursor: pointer;
  list-style: none;
  user-select: none;
}

.cpa-yaml-block summary::-webkit-details-marker {
  display: none;
}

.cpa-yaml-summary-main {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.cpa-yaml-title {
  color: var(--foreground);
  font-size: 13px;
  font-weight: 600;
}

.cpa-yaml-chevron {
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  color: var(--muted-foreground);
  transition: transform 160ms ease;
}

.cpa-yaml-block[open] .cpa-yaml-chevron {
  transform: rotate(180deg);
}

.cpa-yaml-content {
  display: grid;
  gap: 8px;
  padding: 0 12px 12px;
  border-top: 1px solid var(--border);
}

.cpa-yaml-description {
  margin: 10px 0 0;
  color: var(--muted-foreground);
  font-size: 12px;
  line-height: 1.5;
}

.cpa-yaml-textarea {
  min-height: 11rem;
  margin-top: 2px;
  font-family: var(--font-mono, ui-monospace, monospace);
  white-space: pre;
}
</style>
