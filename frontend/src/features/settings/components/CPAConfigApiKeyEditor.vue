<script setup lang="ts">
import { CopyIcon, EyeIcon, EyeOffIcon, KeyRoundIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { ref, watch } from 'vue'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useI18n } from '@/shared/i18n'
import { generateSecureApiKey } from '@/shared/utils/apiKey'

const props = defineProps<{
  modelValue: string
  inputId?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const { t } = useI18n()
const rows = ref<string[]>(linesFromValue(props.modelValue))
const revealed = ref<number[]>([])

function linesFromValue(value: string): string[] {
  if (value === '') return []
  return value.split(/\r?\n/).filter(Boolean)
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

function updateKey(index: number, value: string | number) {
  const next = [...rows.value]
  next[index] = String(value)
  commit(next)
}

function addKey() {
  commit([...rows.value, ''])
}

function generateKey() {
  const next = [...rows.value, generateSecureApiKey()]
  revealed.value = [...revealed.value, next.length - 1]
  commit(next)
}

function removeKey(index: number) {
  commit(rows.value.filter((_, rowIndex) => rowIndex !== index))
  revealed.value = revealed.value
    .filter(item => item !== index)
    .map(item => (item > index ? item - 1 : item))
}

function toggleReveal(index: number) {
  revealed.value = revealed.value.includes(index)
    ? revealed.value.filter(item => item !== index)
    : [...revealed.value, index]
}

async function copyKey(index: number) {
  const value = rows.value[index]
  if (!value || !navigator.clipboard) return
  await navigator.clipboard.writeText(value)
}
</script>

<template>
  <div id="cpa-config-api-keys-editor" class="cpa-api-key-editor">
    <div v-for="(key, index) in rows" :key="index" class="cpa-api-key-row">
      <Input
        :id="index === 0 ? props.inputId : undefined"
        :type="revealed.includes(index) ? 'text' : 'password'"
        :model-value="key"
        :placeholder="t('输入客户端 API 密钥', 'Enter client API key')"
        :aria-label="t(`客户端 API 密钥 ${index + 1}`, `Client API key ${index + 1}`)"
        autocomplete="new-password"
        spellcheck="false"
        class="cpa-api-key-input"
        @update:model-value="updateKey(index, $event)"
      />
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        :aria-label="revealed.includes(index) ? t('隐藏密钥', 'Hide key') : t('显示密钥', 'Show key')"
        :title="revealed.includes(index) ? t('隐藏密钥', 'Hide key') : t('显示密钥', 'Show key')"
        @click="toggleReveal(index)"
      >
        <EyeOffIcon v-if="revealed.includes(index)" />
        <EyeIcon v-else />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        :aria-label="t('复制密钥', 'Copy key')"
        :title="t('复制密钥', 'Copy key')"
        :disabled="!key"
        @click="copyKey(index)"
      >
        <CopyIcon />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        class="cpa-api-key-remove"
        :aria-label="t(`删除密钥 ${index + 1}`, `Delete key ${index + 1}`)"
        :title="t('删除密钥', 'Delete key')"
        @click="removeKey(index)"
      >
        <Trash2Icon />
      </Button>
    </div>
    <div class="cpa-api-key-actions">
      <Button type="button" size="sm" variant="outline" @click="addKey">
        <PlusIcon data-icon="inline-start" />
        {{ t('添加密钥', 'Add key') }}
      </Button>
      <Button type="button" size="sm" variant="secondary" @click="generateKey">
        <KeyRoundIcon data-icon="inline-start" />
        {{ t('生成安全密钥', 'Generate secure key') }}
      </Button>
    </div>
    <p class="cpa-api-key-hint">
      {{ t('密钥默认隐藏显示；生成后建议先复制并妥善保存。', 'Keys are hidden by default; copy and store a generated key securely.') }}
    </p>
  </div>
</template>

<style scoped>
.cpa-api-key-editor {
  display: grid;
  gap: 8px;
}

.cpa-api-key-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto auto;
  gap: 4px;
  align-items: center;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--cpa-surface-muted);
}

.cpa-api-key-input {
  font-family: var(--font-mono, ui-monospace, monospace);
}

.cpa-api-key-remove:hover {
  color: var(--destructive);
}

.cpa-api-key-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.cpa-api-key-hint {
  margin: 0;
  color: var(--muted-foreground);
  font-size: 12px;
}
</style>
