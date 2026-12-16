<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { FileCode2Icon, RefreshCwIcon, SearchIcon, Settings2Icon, TriangleAlertIcon, XIcon } from '@lucide/vue'
import { parse, parseDocument, stringify } from 'yaml'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel, FieldTitle } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { getCPAConfig, updateCPAConfig } from '@/features/settings/api/settingsApi'
import { useI18n } from '@/shared/i18n'
import { cpaConfigFields, cpaConfigGroups, cpaConfigSections } from './cpaConfigFields'
import type { CPAConfigFieldDefinition } from './cpaConfigFields'
import { cpaConfigPath } from './cpaConfigPaths'
import CPAConfigApiKeyEditor from './CPAConfigApiKeyEditor.vue'
import CPAConfigListEditor from './CPAConfigListEditor.vue'
import CPAConfigYamlBlock from './CPAConfigYamlBlock.vue'

type ConfigValue = string | boolean
const UNSET_SELECT_VALUE = '__cpa_unset__'

const { errorText, t } = useI18n()
const isLoading = ref(false)
const isLoaded = ref(false)
const loadError = ref('')
const activeSection = ref('listener')
const searchQuery = ref('')
const editorMode = ref<'visual' | 'source'>('visual')
const sourceContent = ref('')
const sourceBaseline = ref('')
const apiVersion = ref(0)
const revision = ref('')
const values = reactive<Record<string, ConfigValue>>({})
const valueBaseline = ref<Record<string, ConfigValue>>({})

const visualDirty = computed(() => cpaConfigFields.some(field => values[field.key] !== valueBaseline.value[field.key]))
const sourceDirty = computed(() => sourceContent.value !== sourceBaseline.value)
const isDirty = computed(() => visualDirty.value || sourceDirty.value)
const visibleSections = computed(() => cpaConfigSections.filter(section => !section.v8Only || apiVersion.value === 8))
const availableSections = computed(() => visibleSections.value.map(section => ({
  ...section,
  fields: section.fields.filter(field => apiVersion.value !== 8 || field.key !== 'gemini-cli-endpoint'),
})))
const dirtyFieldKeys = computed(() => new Set(
  cpaConfigFields
    .filter(field => values[field.key] !== valueBaseline.value[field.key])
    .map(field => field.key),
))
const dirtyFieldCount = computed(() => dirtyFieldKeys.value.size)
const filteredFields = computed(() => new Map(
  availableSections.value.map(section => [section.key, section.fields.filter(field => matchesSearch(field))]),
))
const filteredSections = computed(() => availableSections.value.filter(section => (filteredFields.value.get(section.key)?.length ?? 0) > 0))
const currentSection = computed(() => availableSections.value.find(section => section.key === activeSection.value) ?? availableSections.value[0])
const currentGroup = computed(() => cpaConfigGroups.find(group => group.key === currentSection.value?.group))
const currentFields = computed(() => {
  if (!currentSection.value) return []
  if (!searchQuery.value.trim()) return currentSection.value.fields
  return filteredFields.value.get(currentSection.value.key) ?? []
})
const groupedSections = computed(() => cpaConfigGroups
  .map(group => ({
    ...group,
    sections: availableSections.value.filter(section => section.group === group.key),
  }))
  .filter(group => group.sections.length > 0))
const currentSectionDirtyCount = computed(() => currentSection.value
  ? sectionDirtyCount(currentSection.value)
  : 0)

function fieldLabel(field: CPAConfigFieldDefinition): string {
  return t(field.labelZH, field.labelEN)
}

function fieldDescription(field: CPAConfigFieldDefinition): string {
  if (!field.descriptionZH || !field.descriptionEN) {
    return ''
  }
  return t(field.descriptionZH, field.descriptionEN)
}

function matchesSearch(field: CPAConfigFieldDefinition): boolean {
  const query = searchQuery.value.trim().toLowerCase()
  if (!query) return true
  const haystack = [
    fieldLabel(field),
    field.key,
    field.descriptionZH ?? '',
    field.descriptionEN ?? '',
    cpaConfigPath(field, apiVersion.value).join('.'),
  ].join(' ').toLowerCase()
  return haystack.includes(query)
}

function matchCount(section: (typeof cpaConfigSections)[number]): number {
  if (!searchQuery.value.trim()) return 0
  return filteredFields.value.get(section.key)?.length ?? 0
}

function sectionDirtyCount(section: { fields: CPAConfigFieldDefinition[] }): number {
  return section.fields.reduce((count, field) => count + (dirtyFieldKeys.value.has(field.key) ? 1 : 0), 0)
}

function groupDirtyCount(sections: Array<{ fields: CPAConfigFieldDefinition[] }>): number {
  return sections.reduce((count, section) => count + sectionDirtyCount(section), 0)
}

function isFieldDirty(field: CPAConfigFieldDefinition): boolean {
  return dirtyFieldKeys.value.has(field.key)
}

function isFieldWide(field: CPAConfigFieldDefinition): boolean {
  return Boolean(field.wide || field.kind === 'yaml' || field.kind === 'yaml-object' || field.kind === 'string-list' || field.kind === 'integer-list')
}

function selectSection(key: string) {
  activeSection.value = key
}

function scalarValue(field: CPAConfigFieldDefinition): string {
  const value = values[field.key]
  return typeof value === 'string' ? value : ''
}

function selectValue(field: CPAConfigFieldDefinition): string {
  const value = scalarValue(field)
  if (value === '' && field.options?.some(option => option.value === '')) {
    return UNSET_SELECT_VALUE
  }
  return value
}

function booleanValue(field: CPAConfigFieldDefinition): boolean {
  return values[field.key] === true
}

function updateScalar(field: CPAConfigFieldDefinition, value: unknown) {
  values[field.key] = typeof value === 'string' || typeof value === 'number' ? String(value) : ''
}

function updateSelect(field: CPAConfigFieldDefinition, value: unknown) {
  updateScalar(field, value === UNSET_SELECT_VALUE ? '' : value)
}

function updateBoolean(field: CPAConfigFieldDefinition, value: boolean) {
  values[field.key] = value
}

function documentError(content: string): string {
  const document = parseDocument(content)
  return document.errors[0]?.message ?? ''
}

function yamlFragment(value: unknown): string {
  if (value === undefined || value === null) {
    return '[]'
  }
  return stringify(value, { indent: 2 }).trimEnd()
}

function valueAtPath(root: unknown, path: string[]): unknown {
  let current = root
  for (const part of path) {
    if (typeof current !== 'object' || current === null || Array.isArray(current)) {
      return undefined
    }
    current = (current as Record<string, unknown>)[part]
  }
  return current
}

function readFieldValue(root: unknown, field: CPAConfigFieldDefinition): ConfigValue {
  let raw = valueAtPath(root, cpaConfigPath(field, apiVersion.value))
  if (apiVersion.value === 0 && field.key === 'rm-panel-repo' && (raw === undefined || raw === null)) {
    raw = valueAtPath(root, ['remote-management', 'panel-repo'])
  }
  switch (field.kind) {
    case 'boolean':
      return typeof raw === 'boolean' ? raw : field.defaultValue === true
    case 'string-list':
    case 'integer-list':
      return Array.isArray(raw) ? raw.map(item => String(item)).join('\n') : ''
    case 'yaml':
      return yamlFragment(raw)
    case 'yaml-object':
      return raw === undefined || raw === null ? '' : yamlFragment(raw)
    case 'select':
      if (typeof raw === 'boolean') {
        return String(raw)
      }
      return raw === undefined || raw === null ? String(field.defaultValue ?? '') : String(raw)
    default:
      return raw === undefined || raw === null ? String(field.defaultValue ?? '') : String(raw)
  }
}

function applyContent(content: string) {
  const document = parseDocument(content)
  const error = document.errors[0]
  if (error) {
    throw new Error(error.message)
  }
  const parsed = document.toJS()
  const nextBaseline: Record<string, ConfigValue> = {}
  for (const field of cpaConfigFields) {
    const value = readFieldValue(parsed, field)
    values[field.key] = value
    nextBaseline[field.key] = value
  }
  sourceContent.value = content
  sourceBaseline.value = content
  valueBaseline.value = nextBaseline
}

function lines(value: string): string[] {
  return value.split(/\r?\n/).map(item => item.trim()).filter(Boolean)
}

function writeFieldValue(document: ReturnType<typeof parseDocument>, field: CPAConfigFieldDefinition) {
  if (values[field.key] === valueBaseline.value[field.key]) {
    return
  }
  const value = values[field.key]
  const path = cpaConfigPath(field, apiVersion.value)
  if (field.key === 'rm-panel-repo') {
    document.deleteIn([apiVersion.value === 8 ? 'management' : 'remote-management', 'panel-repo'])
  }
  switch (field.kind) {
    case 'boolean':
      document.setIn(path, value === true)
      break
    case 'number':
    case 'decimal': {
      const text = String(value).trim()
      if (text === '') {
        document.deleteIn(path)
        break
      }
      const number = Number(text)
      if (field.kind === 'number' && (!/^-?\d+$/.test(text) || !Number.isSafeInteger(number))) {
        throw new Error(t(`${field.labelZH}必须是整数`, `${field.labelEN} must be an integer`))
      }
      if (field.kind === 'decimal' && (!/^\d+(?:\.\d+)?$/.test(text) || !Number.isFinite(number))) {
        throw new Error(t(`${field.labelZH}必须是非负数字`, `${field.labelEN} must be a non-negative number`))
      }
      if (field.key === 'usage-detail-max-records' && number < 0) {
        throw new Error(t('内存用量明细上限不能为负数', 'The in-memory usage detail limit cannot be negative'))
      }
      if (field.key === 'kv-ttl-refresh-threshold' && number >= 1) {
        throw new Error(t('KV 刷新阈值必须大于等于 0 且小于 1', 'KV refresh threshold must be at least 0 and less than 1'))
      }
      if (field.key === 'port' && (number < 1 || number > 65535)) {
        throw new Error(t('监听端口必须在 1 到 65535 之间', 'Listen port must be between 1 and 65535'))
      }
      document.setIn(path, number)
      break
    }
    case 'string-list':
      document.setIn(path, lines(String(value)))
      break
    case 'integer-list': {
      const items = lines(String(value))
      const integers = items.map(item => Number(item))
      if (integers.some(item => !Number.isSafeInteger(item) || item < 0)) {
        throw new Error(t(`${field.labelZH}只能包含非负整数`, `${field.labelEN} may only contain non-negative integers`))
      }
      document.setIn(path, integers)
      break
    }
    case 'yaml': {
      const text = String(value).trim()
      let parsed: unknown
      try {
        parsed = text === '' ? [] : parse(text)
      } catch (error) {
        const detail = error instanceof Error ? error.message : String(error)
        throw new Error(`${fieldLabel(field)}: ${detail}`)
      }
      if (!Array.isArray(parsed)) {
        throw new Error(t(`${field.labelZH}必须是 YAML 数组`, `${field.labelEN} must be a YAML array`))
      }
      document.setIn(path, parsed)
      break
    }
    case 'yaml-object': {
      const text = String(value).trim()
      if (!text) { document.deleteIn(path); break }
      const parsed: unknown = parse(text)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        throw new Error(t(`${field.labelZH}必须是 YAML 对象`, `${field.labelEN} must be a YAML object`))
      }
      document.setIn(path, parsed)
      break
    }
    case 'select':
      if (field.key === 'disable-image-generation' && (value === 'true' || value === 'false')) {
        document.setIn(path, value === 'true')
      } else if (value === '' && field.defaultValue === '') {
        document.deleteIn(path)
      } else {
        document.setIn(path, String(value))
      }
      break
    default:
      document.setIn(path, String(value))
  }
}

function composedContent(): string {
  const sourceError = documentError(sourceContent.value)
  if (sourceError) {
    throw new Error(t(`完整 YAML 存在语法错误：${sourceError}`, `The full YAML contains a syntax error: ${sourceError}`))
  }
  const document = parseDocument(sourceContent.value)
  for (const field of cpaConfigFields) {
    writeFieldValue(document, field)
  }
  const content = String(document)
  if (content.trim() === '') {
    throw new Error(t('CPA 配置内容不能为空', 'CPA configuration cannot be empty'))
  }
  const resultError = documentError(content)
  if (resultError) {
    throw new Error(resultError)
  }
  return content
}

async function loadConfig() {
  isLoading.value = true
  loadError.value = ''
  try {
    const response = await getCPAConfig()
    apiVersion.value = response.api_version ?? 0
    revision.value = response.revision ?? ''
    applyContent(response.content)
    isLoaded.value = true
  } catch (error) {
    isLoaded.value = false
    loadError.value = errorText(error, '加载 CPA 配置失败', 'Failed to load CPA configuration')
  } finally {
    isLoading.value = false
  }
}

function validateSettings() {
  if (!isLoaded.value || !isDirty.value) {
    return
  }
  composedContent()
}

async function saveSettings() {
  if (!isLoaded.value || !isDirty.value) {
    return
  }
  const response = await updateCPAConfig({ content: composedContent(), api_version: apiVersion.value, revision: revision.value })
  apiVersion.value = response.api_version ?? 0
  revision.value = response.revision ?? ''
  applyContent(response.content)
}

defineExpose({ saveSettings, validateSettings, reload: loadConfig })

watch(searchQuery, () => {
  if (!searchQuery.value.trim()) return
  const matchTotal = filteredFields.value.get(activeSection.value)?.length ?? 0
  if (matchTotal === 0 && filteredSections.value.length > 0) {
    activeSection.value = filteredSections.value[0]!.key
  }
})

watch(visibleSections, (sections) => {
  if (!sections.some(section => section.key === activeSection.value) && sections.length > 0) {
    activeSection.value = sections[0]!.key
  }
})

onMounted(loadConfig)
</script>

<template>
  <Card class="cpa-config-panel">
    <CardHeader>
      <div class="min-w-0">
        <CardTitle class="flex items-center gap-2">
          <Settings2Icon class="size-4 text-muted-foreground" />
          {{ t('CPA 配置', 'CPA Configuration') }}
          <Badge v-if="isDirty" variant="secondary">{{ t('未保存', 'Unsaved') }}</Badge>
        </CardTitle>
        <CardDescription>
          {{ t('通过可视化表单或源文件管理 CPA 的完整 config.yaml，未知字段会原样保留。', 'Manage the complete CPA config.yaml visually or as source while preserving unknown fields.') }}
        </CardDescription>
      </div>
      <CardAction>
        <Button size="sm" variant="outline" :disabled="isLoading" @click="loadConfig">
          <Spinner v-if="isLoading" data-icon="inline-start" />
          <RefreshCwIcon v-else data-icon="inline-start" />
          {{ t('重新加载', 'Reload') }}
        </Button>
      </CardAction>
    </CardHeader>

    <CardContent>
      <div v-if="isLoading && !isLoaded" class="cpa-config-skeleton">
        <Skeleton class="h-8 w-full max-w-3xl" />
        <Skeleton class="h-64 w-full" />
      </div>

      <Alert v-else-if="loadError" variant="destructive">
        <TriangleAlertIcon />
        <AlertTitle>{{ t('无法读取 CPA 配置', 'Unable to load CPA configuration') }}</AlertTitle>
        <AlertDescription>{{ loadError }}</AlertDescription>
      </Alert>

      <div v-else-if="isLoaded" class="cpa-config-workspace">
        <div class="cpa-config-toolbar">
          <div v-if="editorMode === 'visual'" class="cpa-config-search-field">
            <SearchIcon aria-hidden="true" />
            <Input
              v-model="searchQuery"
              class="cpa-config-search-input"
              :placeholder="t('搜索设置项、字段名或说明', 'Search settings, field names, or descriptions')"
              :aria-label="t('搜索 CPA 设置项', 'Search CPA settings')"
            />
            <Button
              v-if="searchQuery"
              type="button"
              variant="ghost"
              size="icon-sm"
              :aria-label="t('清空搜索', 'Clear search')"
              @click="searchQuery = ''"
            >
              <XIcon />
            </Button>
          </div>
          <div class="cpa-config-toolbar-meta">
            <Badge v-if="dirtyFieldCount > 0" variant="secondary">
              {{ t(`${dirtyFieldCount} 项已修改`, `${dirtyFieldCount} changed`) }}
            </Badge>
            <Select v-model="editorMode">
              <SelectTrigger class="cpa-config-mode-select" :aria-label="t('配置编辑模式', 'Configuration editor mode')">
                <SelectValue />
              </SelectTrigger>
              <SelectContent align="end">
                <SelectGroup>
                  <SelectItem value="visual">{{ t('可视化编辑', 'Visual editor') }}</SelectItem>
                  <SelectItem value="source">{{ t('源文件编辑', 'Source editor') }}</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </div>
        </div>

        <div v-if="editorMode === 'visual'" class="cpa-config-editor-layout">
          <nav class="cpa-config-nav" :aria-label="t('CPA 配置导航', 'CPA configuration navigation')">
            <div v-for="group in groupedSections" :key="group.key" class="cpa-config-nav-group">
              <div class="cpa-config-nav-group-heading">
                <span>{{ t(group.labelZH, group.labelEN) }}</span>
                <Badge v-if="groupDirtyCount(group.sections) > 0" variant="secondary">
                  {{ groupDirtyCount(group.sections) }}
                </Badge>
              </div>
              <div class="cpa-config-nav-list">
                <button
                  v-for="section in group.sections"
                  :key="section.key"
                  type="button"
                  class="cpa-config-nav-item"
                  :class="{ 'is-active': currentSection?.key === section.key }"
                  :aria-current="currentSection?.key === section.key ? 'page' : undefined"
                  @click="selectSection(section.key)"
                >
                  <span class="cpa-config-nav-label">{{ t(section.labelZH, section.labelEN) }}</span>
                  <span class="cpa-config-nav-meta">
                    <Badge v-if="searchQuery.trim() && matchCount(section) > 0" variant="outline">
                      {{ matchCount(section) }}
                    </Badge>
                    <span
                      v-if="sectionDirtyCount(section) > 0"
                      class="cpa-config-dirty-dot"
                      :aria-label="t('包含已修改项', 'Contains changes')"
                    />
                  </span>
                </button>
              </div>
            </div>
          </nav>

          <div class="cpa-config-content">
            <header class="cpa-config-section-heading">
              <div class="cpa-config-section-copy">
                <span v-if="currentGroup" class="cpa-config-breadcrumb">
                  {{ t(currentGroup.labelZH, currentGroup.labelEN) }}
                </span>
                <h3>{{ currentSection ? t(currentSection.labelZH, currentSection.labelEN) : '' }}</h3>
                <p v-if="currentSection">{{ t(currentSection.descriptionZH, currentSection.descriptionEN) }}</p>
              </div>
              <Badge v-if="currentSectionDirtyCount > 0" variant="secondary">
                {{ t(`${currentSectionDirtyCount} 项已修改`, `${currentSectionDirtyCount} changed`) }}
              </Badge>
            </header>

            <div v-if="currentFields.length === 0" class="cpa-config-search-empty">
              {{ t('当前页面没有匹配的设置项。', 'No matching settings on this page.') }}
            </div>

            <FieldGroup v-else class="cpa-config-grid">
              <div
                v-for="field in currentFields"
                :id="`cpa-config-field-${field.key}`"
                :key="field.key"
                class="cpa-config-field"
                :class="{ 'cpa-config-wide': isFieldWide(field), 'is-dirty': isFieldDirty(field) }"
              >
                <Field
                  v-if="field.kind === 'boolean'"
                  orientation="horizontal"
                  class="cpa-config-switch"
                >
                  <FieldContent>
                    <FieldTitle class="cpa-config-field-title">
                      {{ fieldLabel(field) }}
                      <span v-if="isFieldDirty(field)" class="cpa-config-dirty-dot" aria-hidden="true" />
                    </FieldTitle>
                    <FieldDescription v-if="fieldDescription(field)">{{ fieldDescription(field) }}</FieldDescription>
                  </FieldContent>
                  <Switch :model-value="booleanValue(field)" @update:model-value="updateBoolean(field, $event)" />
                </Field>

                <div v-else-if="field.key === 'api-keys'" class="cpa-config-custom-field">
                  <FieldLabel :for="`cpa-config-${field.key}`">
                    {{ fieldLabel(field) }}
                    <span v-if="isFieldDirty(field)" class="cpa-config-dirty-dot" aria-hidden="true" />
                  </FieldLabel>
                  <CPAConfigApiKeyEditor
                    :input-id="`cpa-config-${field.key}`"
                    :model-value="scalarValue(field)"
                    @update:model-value="updateScalar(field, $event)"
                  />
                  <FieldDescription v-if="fieldDescription(field)">{{ fieldDescription(field) }}</FieldDescription>
                </div>

                <div
                  v-else-if="field.kind === 'string-list' || field.kind === 'integer-list'"
                  class="cpa-config-custom-field"
                >
                  <FieldLabel :for="`cpa-config-${field.key}`">
                    {{ fieldLabel(field) }}
                    <span v-if="isFieldDirty(field)" class="cpa-config-dirty-dot" aria-hidden="true" />
                  </FieldLabel>
                  <CPAConfigListEditor
                    :input-id="`cpa-config-${field.key}`"
                    :kind="field.kind === 'integer-list' ? 'integer-list' : 'string-list'"
                    :model-value="scalarValue(field)"
                    :placeholder="field.placeholder"
                    :aria-label="fieldLabel(field)"
                    @update:model-value="updateScalar(field, $event)"
                  />
                  <FieldDescription v-if="fieldDescription(field)">{{ fieldDescription(field) }}</FieldDescription>
                </div>

                <CPAConfigYamlBlock
                  v-else-if="field.kind === 'yaml' || field.kind === 'yaml-object'"
                  :input-id="`cpa-config-${field.key}`"
                  :label="fieldLabel(field)"
                  :description="fieldDescription(field)"
                  :model-value="scalarValue(field)"
                  :placeholder="field.placeholder"
                  :dirty="isFieldDirty(field)"
                  @update:model-value="updateScalar(field, $event)"
                />

                <Field v-else>
                  <FieldLabel :for="`cpa-config-${field.key}`">
                    {{ fieldLabel(field) }}
                    <span v-if="isFieldDirty(field)" class="cpa-config-dirty-dot" aria-hidden="true" />
                  </FieldLabel>
                  <Select
                    v-if="field.kind === 'select'"
                    :model-value="selectValue(field)"
                    @update:model-value="updateSelect(field, $event)"
                  >
                    <SelectTrigger :id="`cpa-config-${field.key}`"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        <SelectItem
                          v-for="option in field.options"
                          :key="option.value"
                          :value="option.value === '' ? UNSET_SELECT_VALUE : option.value"
                        >
                          {{ t(option.labelZH, option.labelEN) }}
                        </SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                  <Input
                    v-else
                    :id="`cpa-config-${field.key}`"
                    :type="field.secret ? 'password' : field.kind === 'number' || field.kind === 'decimal' ? 'number' : 'text'"
                    :step="field.kind === 'decimal' ? 'any' : undefined"
                    :model-value="scalarValue(field)"
                    :placeholder="field.placeholder"
                    @update:model-value="updateScalar(field, $event)"
                  />
                  <FieldDescription v-if="fieldDescription(field)">{{ fieldDescription(field) }}</FieldDescription>
                </Field>
              </div>
            </FieldGroup>
          </div>
        </div>

        <div v-else class="cpa-config-source-wrap">
          <Alert class="mb-4">
            <FileCode2Icon />
            <AlertTitle>{{ t('完整配置源码', 'Complete configuration source') }}</AlertTitle>
            <AlertDescription>
              {{ t('这里包含 CPA 当前与未来版本的全部配置项。保存前会校验 YAML，但具体参数范围仍由 CPA 后端校验。', 'This contains every setting from current and future CPA versions. YAML is validated before saving; CPA still validates parameter ranges.') }}
            </AlertDescription>
          </Alert>
          <Textarea
            v-model="sourceContent"
            class="cpa-config-source"
            spellcheck="false"
            :aria-label="t('CPA 完整 YAML 配置', 'Complete CPA YAML configuration')"
          />
        </div>
      </div>
    </CardContent>
  </Card>
</template>

<style scoped>
.cpa-config-skeleton {
  display: grid;
  gap: 1rem;
}

.cpa-config-workspace {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 1rem;
}

.cpa-config-toolbar {
  display: flex;
  flex-wrap: wrap;
  min-width: 0;
  align-items: center;
  gap: .75rem;
}

.cpa-config-search-field {
  display: flex;
  flex: 1 1 24rem;
  max-width: 36rem;
  min-width: 0;
  align-items: center;
  gap: .5rem;
  padding: 0 .375rem 0 .625rem;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--background);
}

.cpa-config-search-field:focus-within {
  border-color: var(--ring);
  box-shadow: 0 0 0 3px color-mix(in oklch, var(--ring) 22%, transparent);
}

.cpa-config-search-field > svg {
  flex: 0 0 auto;
  width: 15px;
  height: 15px;
  color: var(--muted-foreground);
}

.cpa-config-search-input {
  border: 0;
  background: transparent;
  box-shadow: none;
  padding-inline: 0;
}

.cpa-config-search-input:focus-visible {
  box-shadow: none;
}

.cpa-config-toolbar-meta {
  display: flex;
  align-items: center;
  gap: .75rem;
  margin-left: auto;
}

.cpa-config-mode-select {
  width: 10rem;
  flex: 0 0 auto;
}

.cpa-config-editor-layout {
  display: grid;
  grid-template-columns: 13.5rem minmax(0, 1fr);
  gap: 1.25rem;
  align-items: start;
  min-width: 0;
}

.cpa-config-nav {
  position: sticky;
  top: 1rem;
  display: grid;
  align-content: start;
  gap: 1rem;
  max-height: calc(100vh - 2rem);
  overflow: auto;
  padding-right: .75rem;
  border-right: 1px solid var(--border);
}

.cpa-config-nav-group {
  display: grid;
  gap: .375rem;
}

.cpa-config-nav-group-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .5rem;
  padding: 0 .5rem;
  color: var(--muted-foreground);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: .04em;
  text-transform: uppercase;
}

.cpa-config-nav-list {
  display: grid;
  gap: 2px;
}

.cpa-config-nav-item {
  display: flex;
  width: 100%;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: .5rem;
  padding: .48rem .625rem;
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--muted-foreground);
  font-size: 13px;
  line-height: 1.35;
  text-align: left;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease;
}

.cpa-config-nav-item:hover {
  background: var(--muted);
  color: var(--foreground);
}

.cpa-config-nav-item.is-active {
  border-color: var(--border);
  background: var(--secondary);
  color: var(--foreground);
  font-weight: 600;
}

.cpa-config-nav-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cpa-config-nav-meta {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 4px;
}

.cpa-config-dirty-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  margin-left: .35rem;
  border-radius: 999px;
  background: var(--cpa-warning);
  vertical-align: middle;
}

.cpa-config-content {
  min-width: 0;
}

.cpa-config-section-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 1rem;
  padding-bottom: .875rem;
  border-bottom: 1px solid var(--border);
}

.cpa-config-section-copy {
  min-width: 0;
}

.cpa-config-breadcrumb {
  display: block;
  color: var(--muted-foreground);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: .04em;
  text-transform: uppercase;
}

.cpa-config-section-heading h3 {
  margin: .18rem 0 0;
  color: var(--foreground);
  font-size: 1.05rem;
  font-weight: 700;
}

.cpa-config-section-heading p {
  max-width: 74ch;
  margin: .32rem 0 0;
  color: var(--muted-foreground);
  font-size: .8125rem;
  line-height: 1.55;
}

.cpa-config-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
  align-items: start;
}

.cpa-config-wide {
  grid-column: 1 / -1;
}

.cpa-config-field {
  min-width: 0;
}

.cpa-config-field.is-dirty .cpa-config-switch {
  border-color: color-mix(in oklch, var(--cpa-warning) 45%, var(--border));
  background: color-mix(in oklch, var(--cpa-warning) 5%, var(--cpa-surface-muted));
}

.cpa-config-field-title {
  display: inline-flex;
  align-items: center;
  gap: .35rem;
}

.cpa-config-custom-field {
  display: grid;
  gap: .4rem;
  min-width: 0;
}

.cpa-config-switch {
  min-height: 4.75rem;
  padding: .875rem;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--cpa-surface-muted);
}

.cpa-config-search-empty {
  display: grid;
  min-height: 10rem;
  place-items: center;
  padding: 1rem;
  border: 1px dashed var(--border);
  border-radius: var(--radius-lg);
  color: var(--muted-foreground);
  font-size: 13px;
  text-align: center;
}

.cpa-config-source-wrap {
  min-width: 0;
}

.cpa-config-source {
  min-height: 34rem;
  max-height: 72vh;
  overflow: auto;
  font-family: var(--font-mono, ui-monospace, monospace);
  line-height: 1.55;
  white-space: pre;
}

@media (max-width: 960px) {
  .cpa-config-editor-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .cpa-config-nav {
    position: static;
    max-height: 18rem;
    padding-right: 0;
    padding-bottom: .75rem;
    border-right: 0;
    border-bottom: 1px solid var(--border);
  }

  .cpa-config-toolbar-meta {
    width: 100%;
    justify-content: space-between;
  }

  .cpa-config-search-field {
    max-width: none;
  }
}

@media (max-width: 800px) {
  .cpa-config-grid {
    grid-template-columns: 1fr;
  }

  .cpa-config-wide {
    grid-column: auto;
  }
}
</style>
