<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldTitle,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  ChevronDown,
  ChevronUp,
  Play,
  Plus,
  RefreshCw,
  Square,
  Trash2,
  X,
} from '@lucide/vue'

import { hasPermission, PERMISSIONS } from '@/features/auth/permissions'
import { useCurrentUser } from '@/features/auth/state/currentUser'
import {
  getCodexKeeperSettings,
  getCodexKeeperStatus,
  getCodexKeeperUpstreamCooldownTargets,
  previewCodexKeeperSchedule,
  runCodexKeeperOnce,
  startCodexKeeper,
  stopCodexKeeper,
  updateCodexKeeperSettings,
} from '@/features/codex-keeper/api/codexKeeperApi'
import { useI18n } from '@/shared/i18n'
import type {
  CodexKeeperCooldownRule,
  CodexKeeperPriorityRule,
  CodexKeeperSettings,
  CodexKeeperSettingsUpdatePayload,
  CodexKeeperStatus,
  CodexKeeperUpstreamCooldownRule,
  CodexKeeperUpstreamCooldownTarget,
} from '@/shared/types/api'
import { formatDateTime } from '@/shared/utils/format'
import FilterCombobox from '@/shared/ui/FilterCombobox.vue'

const message = toast
const { errorText, t } = useI18n()
const { currentUser } = useCurrentUser()
const canViewUpstreamCooldown = computed(() =>
  hasPermission(currentUser.value, PERMISSIONS.credentialsView)
  && hasPermission(currentUser.value, PERMISSIONS.upstreamsView),
)
const canManageUpstreamCooldown = computed(() =>
  canViewUpstreamCooldown.value
  && hasPermission(currentUser.value, PERMISSIONS.credentialsInspectionManage)
  && hasPermission(currentUser.value, PERMISSIONS.upstreamsManage),
)
const isLoading = ref(false)
const isActing = ref(false)
const status = ref<CodexKeeperStatus | null>(null)
type PriorityRuleEditor = {
  key: number
  account_type: string
  priority: number | string
}
const priorityRules = ref<PriorityRuleEditor[]>([])
let nextPriorityRuleKey = 1
type CooldownRuleEditor = {
  status_code: number
  keywords: string
  duration_minutes: number
  description: string
}
const cooldownRules = ref<CooldownRuleEditor[]>([])
type UpstreamCooldownRuleEditor = {
  key: number
  status_code: number
  keywords: string
  duration_minutes: number
  description: string
  target_ids: string[]
}
const upstreamCooldownRules = ref<UpstreamCooldownRuleEditor[]>([])
const upstreamCooldownTargets = ref<CodexKeeperUpstreamCooldownTarget[]>([])
const upstreamCooldownTargetsLoading = ref(false)
const upstreamCooldownTargetsError = ref('')
let nextUpstreamCooldownRuleKey = 1
let upstreamCooldownTargetsSequence = 0
const nextRunTimes = ref<string[]>([])
const schedulePreviewError = ref('')
let statusTimer: number | undefined
let schedulePreviewTimer: number | undefined

const conditionalRefreshIntervalOptions = computed(() => [
  { label: t('关闭', 'Off'), value: 0 },
  { label: t('5 秒', '5 seconds'), value: 5 },
  { label: t('10 秒', '10 seconds'), value: 10 },
  { label: t('30 秒', '30 seconds'), value: 30 },
  { label: t('60 秒', '60 seconds'), value: 60 },
])

const form = reactive({
  reset_credit_lead_minutes: 0,
  schedule_cron: '*/30 * * * *',
  quota_threshold: 100,
  usage_timeout_seconds: 30,
  cpa_timeout_seconds: 30,
  max_retries: 2,
  worker_threads: 8,
  conditional_refresh_interval_seconds: 30,
  account_refresh_cache_minutes: 10,
  dry_run: true,
  enable_credential_websockets: false,
  auto_start_daemon: false,
})

const upstreamCooldownSectionLabels: Record<string, readonly [string, string]> = {
  'gemini-api-key': ['Gemini', 'Gemini'],
  'interactions-api-key': ['Interactions', 'Interactions'],
  'meta-api-key': ['Meta', 'Meta'],
  'codex-api-key': ['Codex', 'Codex'],
  'xai-api-key': ['xAI', 'xAI'],
  'claude-api-key': ['Claude', 'Claude'],
  'vertex-api-key': ['Vertex', 'Vertex'],
  'openai-compatibility': ['OpenAI 兼容', 'OpenAI Compatible'],
}

function upstreamCooldownSectionLabel(section: string): string {
  const labels = upstreamCooldownSectionLabels[section]
  return labels ? t(labels[0], labels[1]) : section
}

function normalizeUpstreamCooldownTargetID(value: string): string {
  return value.trim().toLowerCase()
}

function normalizeUpstreamCooldownTargetIDs(values: readonly string[]): string[] {
  const seen = new Set<string>()
  const normalized: string[] = []
  for (const value of values) {
    const targetID = normalizeUpstreamCooldownTargetID(value)
    if (!targetID || seen.has(targetID)) {
      continue
    }
    seen.add(targetID)
    normalized.push(targetID)
  }
  return normalized
}

function upstreamCooldownTargetLabel(target: CodexKeeperUpstreamCooldownTarget): string {
  const label = [
    upstreamCooldownSectionLabel(target.section),
    target.name.trim(),
    target.key_hint.trim(),
  ].filter(Boolean).join(' · ')
  return target.disabled ? `${label} · ${t('已禁用', 'Disabled')}` : label
}

const availableUpstreamCooldownTargetIDs = computed(() => new Set(
  upstreamCooldownTargets.value
    .map((target) => normalizeUpstreamCooldownTargetID(target.id))
    .filter(Boolean),
))

const upstreamCooldownTargetOptions = computed(() => {
  const options: Array<{ label: string, value: string }> = []
  const seen = new Set<string>()
  for (const target of upstreamCooldownTargets.value) {
    const id = normalizeUpstreamCooldownTargetID(target.id)
    if (!id || seen.has(id)) {
      continue
    }
    seen.add(id)
    options.push({ label: upstreamCooldownTargetLabel(target), value: id })
  }
  for (const rule of upstreamCooldownRules.value) {
    for (const rawTargetID of rule.target_ids) {
      const id = normalizeUpstreamCooldownTargetID(rawTargetID)
      if (!id || seen.has(id)) {
        continue
      }
      seen.add(id)
      const label = upstreamCooldownTargetsLoading.value && !upstreamCooldownTargetsError.value
        ? t(`加载中 · ${id}`, `Loading · ${id}`)
        : t(`已失效 · ${id}`, `Unavailable · ${id}`)
      options.push({ label, value: id })
    }
  }
  return options
})

function upstreamCooldownUnavailableTargetIDs(rule: UpstreamCooldownRuleEditor): string[] {
  if (upstreamCooldownTargetsLoading.value && !upstreamCooldownTargetsError.value) {
    return []
  }
  return normalizeUpstreamCooldownTargetIDs(rule.target_ids).filter(
    (targetID) => !availableUpstreamCooldownTargetIDs.value.has(targetID),
  )
}

function upstreamCooldownSelectedTargetLabel(targetID: string): string {
  const normalized = normalizeUpstreamCooldownTargetID(targetID)
  return upstreamCooldownTargetOptions.value.find((option) => option.value === normalized)?.label ?? normalized
}

function removeUpstreamCooldownTargetID(rule: UpstreamCooldownRuleEditor, targetID: string) {
  const normalized = normalizeUpstreamCooldownTargetID(targetID)
  rule.target_ids = rule.target_ids.filter((item) => normalizeUpstreamCooldownTargetID(item) !== normalized)
}

const runningModes = computed(() => new Set(status.value?.running_modes ?? []))
const isDaemonRunning = computed(() => status.value?.daemon_running === true)
const isRunOnceBlocked = computed(
  () => runningModes.value.has('once') || runningModes.value.has('daemon'),
)
function sortPriorityRules(rules: CodexKeeperPriorityRule[]): CodexKeeperPriorityRule[] {
  return [...rules].sort((left, right) => {
    const priorityDiff = Number(right.priority) - Number(left.priority)
    if (priorityDiff !== 0) {
      return priorityDiff
    }
    return left.account_type.localeCompare(right.account_type)
  })
}

function applySettings(nextSettings: CodexKeeperSettings) {
  form.reset_credit_lead_minutes = nextSettings.reset_credit_lead_minutes ?? 0
  form.schedule_cron = nextSettings.schedule_cron
  form.quota_threshold = nextSettings.quota_threshold
  form.usage_timeout_seconds = nextSettings.usage_timeout_seconds
  form.cpa_timeout_seconds = nextSettings.cpa_timeout_seconds
  form.max_retries = nextSettings.max_retries
  form.worker_threads = nextSettings.worker_threads
  form.conditional_refresh_interval_seconds = nextSettings.conditional_refresh_interval_seconds
  form.account_refresh_cache_minutes = nextSettings.account_refresh_cache_minutes
  form.dry_run = nextSettings.dry_run
  form.enable_credential_websockets = nextSettings.enable_credential_websockets
  form.auto_start_daemon = nextSettings.auto_start_daemon
  nextRunTimes.value = nextSettings.next_run_times
  schedulePreviewError.value = ''
  priorityRules.value = sortPriorityRules(nextSettings.priority_rules).map((rule) => ({
    key: nextPriorityRuleKey++,
    account_type: rule.account_type,
    priority: rule.priority,
  }))
  cooldownRules.value = (nextSettings.cooldown_rules ?? []).map((rule) => ({
    status_code: rule.status_code,
    keywords: rule.keywords.join(', '),
    duration_minutes: rule.duration_minutes,
    description: rule.description,
  }))
  const upstreamRules = canViewUpstreamCooldown.value ? nextSettings.upstream_cooldown_rules : undefined
  upstreamCooldownRules.value = (upstreamRules ?? []).map((rule) => ({
    key: nextUpstreamCooldownRuleKey++,
    status_code: rule.status_code,
    keywords: rule.keywords.join(', '),
    duration_minutes: rule.duration_minutes,
    description: rule.description,
    target_ids: normalizeUpstreamCooldownTargetIDs(rule.target_ids),
  }))
}

async function loadUpstreamCooldownTargets() {
  const sequence = ++upstreamCooldownTargetsSequence
  upstreamCooldownTargetsLoading.value = true
  upstreamCooldownTargetsError.value = ''
  try {
    const response = await getCodexKeeperUpstreamCooldownTargets()
    if (sequence !== upstreamCooldownTargetsSequence) {
      return
    }
    upstreamCooldownTargets.value = Array.isArray(response.targets) ? response.targets : []
  } catch (error) {
    if (sequence !== upstreamCooldownTargetsSequence) {
      return
    }
    upstreamCooldownTargets.value = []
    upstreamCooldownTargetsError.value = errorText(error, '加载上游冷却目标失败', 'Failed to load upstream cooldown targets')
  } finally {
    if (sequence === upstreamCooldownTargetsSequence) {
      upstreamCooldownTargetsLoading.value = false
    }
  }
}

async function loadAll() {
  isLoading.value = true
  if (canViewUpstreamCooldown.value) {
    void loadUpstreamCooldownTargets()
  }
  try {
    const [settings, nextStatus] = await Promise.all([
      getCodexKeeperSettings(),
      getCodexKeeperStatus(),
    ])
    applySettings(settings)
    status.value = nextStatus
  } catch (error) {
    message.error(errorText(error, '加载巡检配置失败', 'Failed to load inspection settings'))
  } finally {
    isLoading.value = false
  }
}

async function loadStatus() {
  try {
    status.value = await getCodexKeeperStatus()
  } catch {
    return
  }
}

function normalizedRules(): CodexKeeperPriorityRule[] {
  const seen = new Set<string>()
  return priorityRules.value
    .map((rule) => {
      const rawPriority = String(rule.priority).trim()
      return {
        account_type: rule.account_type.trim().toLowerCase(),
        priority: rawPriority === '' ? Number.NaN : Number(rawPriority),
      }
    })
    .filter((rule) => {
      if (!rule.account_type || seen.has(rule.account_type)) {
        return false
      }
      seen.add(rule.account_type)
      return Number.isFinite(rule.priority) && rule.priority >= 0 && rule.priority <= 20
    })
}

function parseCooldownKeywords(text: string): string[] {
  const seen = new Set<string>()
  const keywords: string[] = []
  for (const part of text.split(/[,，\n]+/)) {
    const keyword = part.trim()
    if (!keyword) {
      continue
    }
    const key = keyword.toLowerCase()
    if (seen.has(key)) {
      continue
    }
    seen.add(key)
    keywords.push(keyword)
  }
  return keywords
}

function normalizedCooldownRules(): CodexKeeperCooldownRule[] {
  if (cooldownRules.value.length > 32) {
    throw new Error(t('冷却规则不能超过 32 条', 'No more than 32 cooldown rules are allowed'))
  }
  return cooldownRules.value.map((rule, index) => {
    const statusCode = Number(rule.status_code)
    const durationMinutes = Number(rule.duration_minutes)
    if (!Number.isInteger(statusCode) || statusCode < 400 || statusCode > 599) {
      throw new Error(t(`规则 #${index + 1} 的错误码必须为 400-599 的整数`, `Rule #${index + 1} status code must be an integer from 400 to 599`))
    }
    if (!Number.isInteger(durationMinutes) || durationMinutes < 1 || durationMinutes > 10080) {
      throw new Error(t(`规则 #${index + 1} 的持续时间必须为 1-10080 分钟`, `Rule #${index + 1} duration must be between 1 and 10080 minutes`))
    }
    const keywords = parseCooldownKeywords(rule.keywords)
    if (keywords.length === 0) {
      throw new Error(t(`规则 #${index + 1} 至少需要填写一个关键词`, `Rule #${index + 1} requires at least one keyword`))
    }
    if (keywords.length > 32 || keywords.some((keyword) => [...keyword].length > 128)) {
      throw new Error(t(`规则 #${index + 1} 的关键词最多 32 个，且每个不超过 128 个字符`, `Rule #${index + 1} supports at most 32 keywords of up to 128 characters each`))
    }
    const description = rule.description.trim()
    if ([...description].length > 200) {
      throw new Error(t(`规则 #${index + 1} 的描述不能超过 200 个字符`, `Rule #${index + 1} description cannot exceed 200 characters`))
    }
    return {
      status_code: statusCode,
      keywords,
      duration_minutes: durationMinutes,
      description,
    }
  })
}

function normalizedUpstreamCooldownRules(): CodexKeeperUpstreamCooldownRule[] {
  if (upstreamCooldownRules.value.length > 32) {
    throw new Error(t('上游冷却规则不能超过 32 条', 'No more than 32 upstream cooldown rules are allowed'))
  }
  return upstreamCooldownRules.value.map((rule, index) => {
    const statusCode = Number(rule.status_code)
    const durationMinutes = Number(rule.duration_minutes)
    if (!Number.isInteger(statusCode) || statusCode < 400 || statusCode > 599) {
      throw new Error(t(`规则 #${index + 1} 的错误码必须为 400-599 的整数`, `Rule #${index + 1} status code must be an integer from 400 to 599`))
    }
    if (!Number.isInteger(durationMinutes) || durationMinutes < 1 || durationMinutes > 10080) {
      throw new Error(t(`规则 #${index + 1} 的持续时间必须为 1-10080 分钟`, `Rule #${index + 1} duration must be between 1 and 10080 minutes`))
    }
    const keywords = parseCooldownKeywords(rule.keywords)
    if (keywords.length === 0) {
      throw new Error(t(`规则 #${index + 1} 至少需要填写一个关键词`, `Rule #${index + 1} requires at least one keyword`))
    }
    if (keywords.length > 32 || keywords.some((keyword) => [...keyword].length > 128)) {
      throw new Error(t(`规则 #${index + 1} 的关键词最多 32 个，且每个不超过 128 个字符`, `Rule #${index + 1} supports at most 32 keywords of up to 128 characters each`))
    }
    const description = rule.description.trim()
    if ([...description].length > 200) {
      throw new Error(t(`规则 #${index + 1} 的描述不能超过 200 个字符`, `Rule #${index + 1} description cannot exceed 200 characters`))
    }
    const targetIDs = normalizeUpstreamCooldownTargetIDs(rule.target_ids)
    if (targetIDs.length === 0) {
      throw new Error(t(`规则 #${index + 1} 至少需要选择一个上游目标`, `Rule #${index + 1} must select at least one upstream target`))
    }
    if (targetIDs.length > 128) {
      throw new Error(t(`规则 #${index + 1} 最多选择 128 个上游目标`, `Rule #${index + 1} can select at most 128 upstream targets`))
    }
    return {
      status_code: statusCode,
      keywords,
      duration_minutes: durationMinutes,
      description,
      target_ids: targetIDs,
    }
  })
}

function settingsPayload(): CodexKeeperSettingsUpdatePayload {
  if (!Number.isInteger(form.reset_credit_lead_minutes) || form.reset_credit_lead_minutes < 0 || form.reset_credit_lead_minutes > 10080) {
    throw new Error(t('重置次数倒计时须为 0 至 10080 的整数分钟', 'Enter a reset lead time between 0 and 10080 whole minutes'))
  }
  const rules = normalizedRules()
  if (rules.length !== priorityRules.value.length) {
    throw new Error(t('凭证类型不可为空或重复，优先级必须在 0 ~ 20', 'Credential types cannot be empty or duplicated, and priorities must be 0-20'))
  }

  return {
    ...form,
    priority_rules: rules,
    cooldown_rules: normalizedCooldownRules(),
    ...(canManageUpstreamCooldown.value ? { upstream_cooldown_rules: normalizedUpstreamCooldownRules() } : {}),
  }
}

function validateSettings() {
  settingsPayload()
}

async function saveSettings() {
  const saved = await updateCodexKeeperSettings(settingsPayload())
  applySettings(saved)
}

async function loadSchedulePreview() {
  const scheduleCron = form.schedule_cron.trim()
  if (!scheduleCron) {
    nextRunTimes.value = []
    schedulePreviewError.value = t('请填写 Cron 表达式', 'Enter a Cron expression')
    return
  }
  try {
    const preview = await previewCodexKeeperSchedule({ schedule_cron: scheduleCron })
    if (form.schedule_cron.trim() !== scheduleCron) {
      return
    }
    nextRunTimes.value = preview.next_run_times
    schedulePreviewError.value = ''
  } catch (error) {
    if (form.schedule_cron.trim() !== scheduleCron) {
      return
    }
    nextRunTimes.value = []
    schedulePreviewError.value = errorText(
      error,
      'Cron 表达式无效，请使用 5 段格式',
      'Invalid Cron expression. Use the 5-field format',
    )
  }
}

function queueSchedulePreview() {
  if (schedulePreviewTimer !== undefined) {
    window.clearTimeout(schedulePreviewTimer)
  }
  schedulePreviewTimer = window.setTimeout(() => {
    void loadSchedulePreview()
  }, 350)
}

async function runAction(action: () => Promise<void>, successText: string) {
  isActing.value = true
  try {
    await action()
    message.success(successText)
    await loadStatus()
  } catch (error) {
    message.error(errorText(error, '操作失败', 'Operation failed'))
  } finally {
    isActing.value = false
  }
}

function addRule() {
  priorityRules.value.push({ key: nextPriorityRuleKey++, account_type: '', priority: 0 })
}

function addCooldownRule(values: Partial<CooldownRuleEditor> = {}) {
  cooldownRules.value.push({
    status_code: values.status_code ?? 429,
    keywords: values.keywords ?? '',
    duration_minutes: values.duration_minutes ?? 15,
    description: values.description ?? '',
  })
}

function addCooldownTemplate(kind: 'overload' | 'rate-limit' | 'maintenance') {
  if (kind === 'overload') {
    addCooldownRule({
      status_code: 529,
      keywords: 'overloaded, unavailable, capacity',
      duration_minutes: 30,
      description: t('上游过载 - 暂停 30 分钟', 'Upstream overloaded - pause 30 minutes'),
    })
    return
  }
  if (kind === 'rate-limit') {
    addCooldownRule({
      status_code: 429,
      keywords: 'rate limit, too many requests, overloaded',
      duration_minutes: 15,
      description: t('上游限流 - 暂停 15 分钟', 'Upstream rate limited - pause 15 minutes'),
    })
    return
  }
  addCooldownRule({
    status_code: 503,
    keywords: 'unavailable, maintenance, overloaded',
    duration_minutes: 30,
    description: t('服务不可用 - 暂停 30 分钟', 'Service unavailable - pause 30 minutes'),
  })
}

function moveCooldownRule(index: number, offset: number) {
  const target = index + offset
  if (target < 0 || target >= cooldownRules.value.length) {
    return
  }
  const [rule] = cooldownRules.value.splice(index, 1)
  if (rule) {
    cooldownRules.value.splice(target, 0, rule)
  }
}

function removeCooldownRule(index: number) {
  cooldownRules.value.splice(index, 1)
}

function updateCooldownRuleNumber(rule: CooldownRuleEditor, field: 'status_code' | 'duration_minutes', value: string | number) {
  rule[field] = numberInput(value, 0)
}

function addUpstreamCooldownRule(values: Partial<Omit<UpstreamCooldownRuleEditor, 'key'>> = {}) {
  upstreamCooldownRules.value.push({
    key: nextUpstreamCooldownRuleKey++,
    status_code: values.status_code ?? 429,
    keywords: values.keywords ?? '',
    duration_minutes: values.duration_minutes ?? 15,
    description: values.description ?? '',
    target_ids: normalizeUpstreamCooldownTargetIDs(values.target_ids ?? []),
  })
}

function addUpstreamCooldownTemplate(kind: 'overload' | 'rate-limit' | 'maintenance') {
  if (kind === 'overload') {
    addUpstreamCooldownRule({
      status_code: 529,
      keywords: 'overloaded, unavailable, capacity',
      duration_minutes: 30,
      description: t('上游过载 - 暂停 30 分钟', 'Upstream overloaded - pause 30 minutes'),
    })
    return
  }
  if (kind === 'rate-limit') {
    addUpstreamCooldownRule({
      status_code: 429,
      keywords: 'rate limit, too many requests, overloaded',
      duration_minutes: 15,
      description: t('上游限流 - 暂停 15 分钟', 'Upstream rate limited - pause 15 minutes'),
    })
    return
  }
  addUpstreamCooldownRule({
    status_code: 503,
    keywords: 'unavailable, maintenance, overloaded',
    duration_minutes: 30,
    description: t('服务不可用 - 暂停 30 分钟', 'Service unavailable - pause 30 minutes'),
  })
}

function moveUpstreamCooldownRule(index: number, offset: number) {
  const target = index + offset
  if (target < 0 || target >= upstreamCooldownRules.value.length) {
    return
  }
  const [rule] = upstreamCooldownRules.value.splice(index, 1)
  if (rule) {
    upstreamCooldownRules.value.splice(target, 0, rule)
  }
}

function removeUpstreamCooldownRule(index: number) {
  upstreamCooldownRules.value.splice(index, 1)
}

function updateUpstreamCooldownRuleNumber(
  rule: UpstreamCooldownRuleEditor,
  field: 'status_code' | 'duration_minutes',
  value: string | number,
) {
  rule[field] = numberInput(value, 0)
}

function updateUpstreamCooldownTargetIDs(rule: UpstreamCooldownRuleEditor, value: unknown) {
  const values = Array.isArray(value)
    ? value
    : value === null || value === undefined
      ? []
      : [value]
  rule.target_ids = normalizeUpstreamCooldownTargetIDs(
    values.filter((item): item is string => typeof item === 'string'),
  )
}

function removeRule(rule: PriorityRuleEditor) {
  const index = priorityRules.value.indexOf(rule)
  if (index >= 0) {
    priorityRules.value.splice(index, 1)
  }
}

function numberInput(value: string | number, fallback: number): number {
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : fallback
}

function setConditionalRefreshInterval(value: unknown) {
  if (typeof value === 'number' && Number.isFinite(value)) {
    form.conditional_refresh_interval_seconds = value
  }
}

defineExpose({ saveSettings, validateSettings, reload: loadAll })

onMounted(() => {
  void loadAll()
  statusTimer = window.setInterval(() => {
    void loadStatus()
  }, 3000)
})

watch(() => form.schedule_cron, queueSchedulePreview)

onBeforeUnmount(() => {
  if (statusTimer !== undefined) {
    window.clearInterval(statusTimer)
  }
  if (schedulePreviewTimer !== undefined) {
    window.clearTimeout(schedulePreviewTimer)
  }
})
</script>

<template>
  <div class="keeper-settings-grid">
    <Card class="keeper-config-panel">
      <CardHeader class="keeper-card-header">
        <div class="min-w-0">
          <CardTitle>{{ t('巡检配置', 'Inspection Configuration') }}</CardTitle>
          <CardDescription>{{ t('配置巡检调度、执行参数与后台运行方式。', 'Configure inspection scheduling, execution, and background behavior.') }}</CardDescription>
        </div>
        <div class="config-actions">
          <Button size="sm" variant="outline" :disabled="isLoading" @click="loadAll">
            <Spinner v-if="isLoading" data-icon="inline-start" />
            <RefreshCw v-else data-icon="inline-start" />
            {{ t('重新加载', 'Reload') }}
          </Button>
          <Button
            size="sm"
            variant="outline"
            :disabled="isActing || isRunOnceBlocked"
            @click="runAction(runCodexKeeperOnce, t('已开始执行一轮', 'Started one inspection run'))"
          >
            <Spinner v-if="isActing" data-icon="inline-start" />
            <Play v-else data-icon="inline-start" />
            {{ t('执行一轮', 'Run Once') }}
          </Button>
          <Button
            size="sm"
            :disabled="isActing || isDaemonRunning"
            @click="runAction(startCodexKeeper, t('已开始自动巡检', 'Automatic inspection started'))"
          >
            <Play data-icon="inline-start" />
            {{ t('开始自动巡检', 'Start Automatic Inspection') }}
          </Button>
          <Button
            size="sm"
            variant="outline"
            :disabled="isActing || !isDaemonRunning"
            @click="runAction(stopCodexKeeper, t('已请求停止', 'Stop requested'))"
          >
            <Square data-icon="inline-start" />
            {{ t('停止', 'Stop') }}
          </Button>
        </div>
      </CardHeader>

      <CardContent class="config-panel-inner">
        <section class="config-block">
          <h3 class="config-block-title">{{ t('调度', 'Schedule') }}</h3>
          <div class="schedule-grid">
            <Field>
              <FieldLabel for="keeper-schedule-cron">{{ t('Cron 表达式', 'Cron Expression') }}</FieldLabel>
              <Input
                id="keeper-schedule-cron"
                v-model="form.schedule_cron"
                :placeholder="t('例如 */30 * * * *', 'For example, */30 * * * *')"
              />
            </Field>
            <div class="schedule-preview">
              <div class="preview-title">{{ t('后续 5 次调用', 'Next 5 Runs') }}</div>
              <div v-if="schedulePreviewError" class="preview-error">{{ schedulePreviewError }}</div>
              <div v-else-if="nextRunTimes.length" class="preview-grid">
                <span v-for="time in nextRunTimes" :key="time" class="preview-time">
                  {{ formatDateTime(time) }}
                </span>
              </div>
              <div v-else class="preview-muted">{{ t('填写 Cron 表达式后显示', 'Enter a Cron expression to preview') }}</div>
            </div>
          </div>

          <FieldGroup class="conditional-refresh-grid">
            <Field>
              <FieldLabel>{{ t('按条件扫描间隔', 'Conditional Scan Interval') }}</FieldLabel>
              <Select
                :model-value="form.conditional_refresh_interval_seconds"
                @update:model-value="setConditionalRefreshInterval"
              >
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem
                      v-for="option in conditionalRefreshIntervalOptions"
                      :key="option.value"
                      :value="option.value"
                    >
                      {{ option.label }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field>
              <FieldLabel for="keeper-refresh-cache">{{ t('凭证刷新缓存（分钟）', 'Credential Refresh Cache (minutes)') }}</FieldLabel>
              <Input
                id="keeper-refresh-cache"
                type="number"
                min="1"
                step="1"
                :model-value="form.account_refresh_cache_minutes"
                @update:model-value="form.account_refresh_cache_minutes = numberInput($event, 10)"
              />
            </Field>
          </FieldGroup>

          <div class="conditional-refresh-help">
            <p>
              <strong>{{ t('按条件扫描间隔：', 'Conditional scan interval:') }}</strong>{{ t('后台自动巡检开启后，每隔多久检查一次是否有凭证需要刷新；会查找缓存时间内有实际请求的凭证、额度刷新时间已到的凭证、检测异常凭证，并同步本地记录与 CPA 当前凭证列表的差异。', 'How often automatic inspection checks whether credentials need refreshing after it is enabled. It looks for credentials with actual requests during the cache window, expired quota refresh times, inspection errors, and differences between local records and the current CPA credential list.') }}
            </p>
            <p>
              <strong>{{ t('凭证刷新缓存：', 'Credential refresh cache:') }}</strong>{{ t('控制自动任务的防重复时间；同一凭证在缓存时间内不会被自动巡检或按条件扫描重复刷新，手动刷新会绕过缓存但会更新缓存时间。', 'Controls duplicate prevention for automatic tasks. The same credential will not be refreshed repeatedly by automatic inspection or conditional scans during the cache window. Manual refresh bypasses the cache but updates the cache time.') }}
            </p>
          </div>
        </section>

        <section class="config-block">
          <h3 class="config-block-title">{{ t('上游重置次数', 'Upstream reset credits') }}</h3>
          <FieldGroup>
            <Field>
              <FieldLabel for="keeper-credit-lead">{{ t('到期前自动使用（分钟）', 'Automatically redeem before expiry (minutes)') }}</FieldLabel>
              <Input id="keeper-credit-lead" type="number" min="0" max="10080" step="1" :model-value="form.reset_credit_lead_minutes" @update:model-value="form.reset_credit_lead_minutes = numberInput($event, 0)" />
              <FieldDescription>{{ t('0 表示关闭。设为 60 表示到期前 1 小时无需确认使用已有次数。独立于常规巡检的启停和模拟模式，不购买次数。', 'Set to 0 to disable, or 60 to redeem banked credits within one hour of expiry without confirmation. Runs independently of scheduled inspections and their dry-run mode. Never purchases credits.') }}</FieldDescription>
            </Field>
          </FieldGroup>
        </section>

        <section class="config-block">
          <h3 class="config-block-title">{{ t('执行参数', 'Execution Parameters') }}</h3>
          <FieldGroup class="params-grid">
            <Field>
              <FieldLabel for="keeper-quota-threshold">{{ t('额度阈值（%）', 'Quota Threshold (%)') }}</FieldLabel>
              <Input id="keeper-quota-threshold" type="number" min="0" max="100" :model-value="form.quota_threshold" @update:model-value="form.quota_threshold = numberInput($event, 100)" />
            </Field>
            <Field>
              <FieldLabel for="keeper-usage-timeout">{{ t('额度检测超时（秒）', 'Quota Check Timeout (seconds)') }}</FieldLabel>
              <Input id="keeper-usage-timeout" type="number" min="1" :model-value="form.usage_timeout_seconds" @update:model-value="form.usage_timeout_seconds = numberInput($event, 30)" />
            </Field>
            <Field>
              <FieldLabel for="keeper-cpa-timeout">{{ t('凭证管理接口超时（秒）', 'Credential API Timeout (seconds)') }}</FieldLabel>
              <Input id="keeper-cpa-timeout" type="number" min="1" :model-value="form.cpa_timeout_seconds" @update:model-value="form.cpa_timeout_seconds = numberInput($event, 30)" />
            </Field>
            <Field>
              <FieldLabel for="keeper-max-retries">{{ t('失败重试次数', 'Failure Retries') }}</FieldLabel>
              <Input id="keeper-max-retries" type="number" min="0" max="5" :model-value="form.max_retries" @update:model-value="form.max_retries = numberInput($event, 2)" />
            </Field>
            <Field>
              <FieldLabel for="keeper-workers">{{ t('凭证处理并发数', 'Credential Processing Concurrency') }}</FieldLabel>
              <Input id="keeper-workers" type="number" min="1" max="64" :model-value="form.worker_threads" @update:model-value="form.worker_threads = numberInput($event, 8)" />
            </Field>
          </FieldGroup>

          <FieldGroup class="switch-row">
            <Field orientation="horizontal" class="switch-setting">
              <FieldContent>
                <FieldTitle>{{ t('只检查不修改', 'Check Only') }}</FieldTitle>
                <FieldDescription>{{ t('开启后只模拟处理，不会禁用凭证或调整优先级。', 'When enabled, processing is simulated and credentials are not disabled or reprioritized.') }}</FieldDescription>
              </FieldContent>
              <Switch v-model="form.dry_run" />
            </Field>
            <Field orientation="horizontal" class="switch-setting">
              <FieldContent>
                <FieldTitle>{{ t('启用凭证 WebSocket', 'Enable Credential WebSocket') }}</FieldTitle>
                <FieldDescription>{{ t('刷新时为每个 Codex 凭证写入 websockets=true，用于 Responses API 的 WebSocket 传输。', 'During refresh, write websockets=true to each Codex credential for Responses API WebSocket transport.') }}</FieldDescription>
              </FieldContent>
              <Switch v-model="form.enable_credential_websockets" />
            </Field>
            <Field orientation="horizontal" class="switch-setting">
              <FieldContent>
                <FieldTitle>{{ t('启动后自动巡检', 'Auto Inspect on Startup') }}</FieldTitle>
                <FieldDescription>{{ t('每次 CPA-Helper 启动后，自动按上面的计划检查凭证。', 'Automatically inspect credentials using the schedule above whenever CPA-Helper starts.') }}</FieldDescription>
              </FieldContent>
              <Switch v-model="form.auto_start_daemon" />
            </Field>
          </FieldGroup>
        </section>

        <section class="config-block runtime-block">
          <h3 class="config-block-title">{{ t('运行信息', 'Runtime Information') }}</h3>
          <div class="runtime-info-grid">
            <div class="runtime-stat">
              <span class="runtime-label">CLIProxyAPI</span>
              <strong class="runtime-value">
                {{ status ? t('使用系统设置中的地址和管理密钥', 'Using the system settings URL and admin key') : t('等待加载', 'Waiting to load') }}
              </strong>
            </div>
            <div class="runtime-stat">
              <span class="runtime-label">{{ t('最近开始', 'Last Started') }}</span>
              <strong class="runtime-value">{{ formatDateTime(status?.last_started_at ?? null) }}</strong>
            </div>
            <div class="runtime-stat">
              <span class="runtime-label">{{ t('最近完成', 'Last Finished') }}</span>
              <strong class="runtime-value">{{ formatDateTime(status?.last_finished_at ?? null) }}</strong>
            </div>
          </div>
        </section>
      </CardContent>
    </Card>

    <Card class="priority-rules-panel">
      <CardHeader class="keeper-card-header">
        <div class="min-w-0">
          <CardTitle>{{ t('凭证类型优先级', 'Credential Type Priorities') }}</CardTitle>
          <CardDescription>
            {{ t('凭证当前优先级超过 20 时视为手动优先，巡检不会覆盖；0 ~ 20 会按这里的凭证类型规则维护。', 'Current credential priorities above 20 are treated as manual priority and will not be overwritten. Priorities from 0 to 20 are maintained using the credential type rules here.') }}
          </CardDescription>
        </div>
        <Button size="sm" variant="outline" @click="addRule">
          <Plus data-icon="inline-start" />
          {{ t('新增规则', 'Add Rule') }}
        </Button>
      </CardHeader>
      <CardContent>
        <div class="priority-table-shell">
          <Table class="priority-table">
            <TableHeader>
              <TableRow>
                <TableHead>{{ t('凭证类型', 'Credential Type') }}</TableHead>
                <TableHead class="w-28">{{ t('优先级', 'Priority') }}</TableHead>
                <TableHead class="w-12"><span class="sr-only">{{ t('操作', 'Actions') }}</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableEmpty v-if="priorityRules.length === 0" :colspan="3">
                {{ t('暂无优先级规则', 'No priority rules') }}
              </TableEmpty>
              <TableRow v-for="rule in priorityRules" v-else :key="rule.key">
                <TableCell>
                  <Input
                    v-model="rule.account_type"
                    :aria-label="t('凭证类型', 'Credential type')"
                    :placeholder="t('例如 pro_20x', 'For example, pro_20x')"
                  />
                </TableCell>
                <TableCell>
                  <Input
                    v-model="rule.priority"
                    type="number"
                    min="0"
                    max="20"
                    :aria-label="t('优先级', 'Priority')"
                  />
                </TableCell>
                <TableCell class="text-right">
                  <Button size="icon-sm" variant="ghost" :aria-label="t('移除', 'Remove')" @click="removeRule(rule)">
                    <Trash2 />
                  </Button>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
      </CardContent>
    </Card>

    <Card class="cooldown-rules-panel">
      <CardHeader class="keeper-card-header">
        <div class="min-w-0">
          <CardTitle>{{ t('凭证冷却规则', 'Credential Cooldown Rules') }}</CardTitle>
          <CardDescription>
            {{ t('根据上游错误码和返回关键词自动暂停整个凭证，冷却结束后自动恢复。', 'Pause an entire credential when an upstream status code and response keyword match, then restore it after the cooldown.') }}
          </CardDescription>
        </div>
        <div class="config-actions">
          <Button type="button" size="sm" variant="outline" @click="addCooldownTemplate('overload')">+ 529 {{ t('过载', 'Overload') }}</Button>
          <Button type="button" size="sm" variant="outline" @click="addCooldownTemplate('rate-limit')">+ 429 {{ t('限流', 'Rate limit') }}</Button>
          <Button type="button" size="sm" variant="outline" @click="addCooldownTemplate('maintenance')">+ 503 {{ t('维护', 'Maintenance') }}</Button>
          <Button type="button" size="sm" @click="addCooldownRule()">
            <Plus data-icon="inline-start" />
            {{ t('新增规则', 'Add Rule') }}
          </Button>
        </div>
      </CardHeader>
      <CardContent class="config-panel-inner">
        <div class="cooldown-rule-note">
          {{ t('规则按顺序匹配，需同时满足错误码与关键词；命中后暂停整个账号，到期自动恢复。关键词不区分大小写，多个关键词用逗号分隔，命中任意一个即可。', 'Rules match in order and require both the status code and a keyword. A match pauses the whole account and restores it after expiry. Matching is case-insensitive; separate keywords with commas and any one keyword matches.') }}
        </div>
        <div v-if="form.dry_run" class="cooldown-rule-warning">
          {{ t('“只检查不修改”当前已开启，冷却规则只会记录命中，不会实际暂停凭证。', '"Check Only" is enabled, so cooldown rules will only log matches and will not pause credentials.') }}
        </div>
        <div v-if="cooldownRules.length === 0" class="cooldown-rule-empty">
          {{ t('暂无冷却规则，可使用上方快捷模板或新增规则。', 'No cooldown rules yet. Use a template above or add a rule.') }}
        </div>
        <div v-else class="cooldown-rule-list">
          <section v-for="(rule, index) in cooldownRules" :key="index" class="cooldown-rule-card" data-testid="cooldown-rule-card">
            <div class="cooldown-rule-head">
              <strong>{{ t(`规则 #${index + 1}`, `Rule #${index + 1}`) }}</strong>
              <div class="cooldown-rule-actions">
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  :disabled="index === 0"
                  :aria-label="t(`上移规则 #${index + 1}`, `Move rule #${index + 1} up`)"
                  @click="moveCooldownRule(index, -1)"
                >
                  <ChevronUp />
                </Button>
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  :disabled="index === cooldownRules.length - 1"
                  :aria-label="t(`下移规则 #${index + 1}`, `Move rule #${index + 1} down`)"
                  @click="moveCooldownRule(index, 1)"
                >
                  <ChevronDown />
                </Button>
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  class="text-destructive"
                  :aria-label="t(`删除规则 #${index + 1}`, `Delete rule #${index + 1}`)"
                  @click="removeCooldownRule(index)"
                >
                  <Trash2 />
                </Button>
              </div>
            </div>
            <div class="cooldown-rule-fields">
              <Field>
                <FieldLabel :for="`cooldown-rule-status-${index}`">{{ t('错误码', 'Status Code') }}</FieldLabel>
                <Input
                  :id="`cooldown-rule-status-${index}`"
                  type="number"
                  min="400"
                  max="599"
                  :model-value="rule.status_code"
                  @update:model-value="updateCooldownRuleNumber(rule, 'status_code', $event)"
                />
              </Field>
              <Field>
                <FieldLabel :for="`cooldown-rule-duration-${index}`">{{ t('持续时间（分钟）', 'Duration (minutes)') }}</FieldLabel>
                <Input
                  :id="`cooldown-rule-duration-${index}`"
                  type="number"
                  min="1"
                  max="10080"
                  :model-value="rule.duration_minutes"
                  @update:model-value="updateCooldownRuleNumber(rule, 'duration_minutes', $event)"
                />
              </Field>
            </div>
            <Field>
              <FieldLabel :for="`cooldown-rule-keywords-${index}`">{{ t('关键词', 'Keywords') }}</FieldLabel>
              <Input
                :id="`cooldown-rule-keywords-${index}`"
                v-model="rule.keywords"
                :placeholder="t('例如 unavailable, maintenance, overloaded', 'For example: unavailable, maintenance, overloaded')"
              />
              <FieldDescription>{{ t('多个关键词用逗号分隔，匹配时命中任意一个即可。', 'Separate multiple keywords with commas; any one keyword can match.') }}</FieldDescription>
            </Field>
            <Field>
              <FieldLabel :for="`cooldown-rule-description-${index}`">{{ t('描述', 'Description') }}</FieldLabel>
              <Input
                :id="`cooldown-rule-description-${index}`"
                v-model="rule.description"
                :placeholder="t('例如服务不可用 - 暂停 30 分钟', 'For example: Service unavailable - pause 30 minutes')"
              />
            </Field>
          </section>
        </div>
      </CardContent>
    </Card>

    <Card v-if="canViewUpstreamCooldown" class="cooldown-rules-panel upstream-cooldown-rules-panel">
      <CardHeader class="keeper-card-header">
        <div class="min-w-0">
          <CardTitle>{{ t('上游冷却规则', 'Upstream Cooldown Rules') }}</CardTitle>
          <CardDescription>
            {{ t('根据上游错误码和返回关键词自动暂停所选上游，冷却结束后自动恢复。规则只作用于所选上游；OpenAI 兼容上游因 CPA Core 只支持提供商组级禁用，命中组内已选密钥会暂时禁用整个提供商组。', 'Pause selected upstreams when an upstream status code and response keyword match, then restore them after the cooldown. Rules affect only the selected upstreams. Because CPA Core can disable OpenAI-compatible upstreams only at provider-group level, a match on a selected key in the group temporarily disables the entire provider group.') }}
          </CardDescription>
        </div>
        <div v-if="canManageUpstreamCooldown" class="config-actions">
          <Button type="button" size="sm" variant="outline" @click="addUpstreamCooldownTemplate('overload')">+ 529 {{ t('上游异常', 'Upstream error') }}</Button>
          <Button type="button" size="sm" variant="outline" @click="addUpstreamCooldownTemplate('rate-limit')">+ 429 {{ t('上游限流', 'Upstream rate limit') }}</Button>
          <Button type="button" size="sm" variant="outline" @click="addUpstreamCooldownTemplate('maintenance')">+ 503 {{ t('上游不可用', 'Upstream unavailable') }}</Button>
          <Button type="button" size="sm" @click="addUpstreamCooldownRule()">
            <Plus data-icon="inline-start" />
            {{ t('新增规则', 'Add Rule') }}
          </Button>
        </div>
        <span v-else class="text-sm text-muted-foreground">{{ t('只读', 'Read only') }}</span>
      </CardHeader>
      <CardContent class="config-panel-inner">
        <div v-if="canManageUpstreamCooldown" class="cooldown-rule-note">
          {{ t('规则按顺序匹配，需同时满足错误码与关键词，并且只作用于所选上游。每条规则至少选择一个当前上游目标；关键词不区分大小写，多个关键词用逗号分隔，命中任意一个即可。OpenAI 兼容上游因 CPA Core 只支持提供商组级禁用，命中组内已选密钥会暂时禁用整个提供商组。', 'Rules match in order and require both the status code and a keyword, and affect only the selected upstreams. Each rule must select at least one current upstream target. Matching is case-insensitive; separate keywords with commas and any one keyword matches. Because CPA Core can disable OpenAI-compatible upstreams only at provider-group level, a match on a selected key in the group temporarily disables the entire provider group.') }}
        </div>
        <div v-if="form.dry_run" class="cooldown-rule-warning">
          {{ t('“只检查不修改”当前已开启，上游冷却规则只会记录命中，不会实际暂停所选上游。', '"Check Only" is enabled, so upstream cooldown rules will only log matches and will not pause selected upstreams.') }}
        </div>
        <div v-if="upstreamCooldownTargetsError" class="cooldown-rule-warning" role="alert">
          {{ t(`上游目标列表加载失败：${upstreamCooldownTargetsError}。已保存的目标已标记为“已失效”。`, `Failed to load upstream targets: ${upstreamCooldownTargetsError}. Saved targets are marked unavailable.`) }}
        </div>
        <div v-if="upstreamCooldownRules.length === 0" class="cooldown-rule-empty">
          {{ canManageUpstreamCooldown ? t('暂无上游冷却规则，可使用上方快捷模板或新增规则。', 'No upstream cooldown rules yet. Use a template above or add a rule.') : t('暂无上游冷却规则。', 'No upstream cooldown rules yet.') }}
        </div>
        <div v-else class="cooldown-rule-list">
          <section
            v-for="(rule, index) in upstreamCooldownRules"
            :key="rule.key"
            class="cooldown-rule-card"
            data-testid="upstream-cooldown-rule-card"
          >
            <div class="cooldown-rule-head">
              <strong>{{ t(`规则 #${index + 1}`, `Rule #${index + 1}`) }}</strong>
              <div v-if="canManageUpstreamCooldown" class="cooldown-rule-actions">
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  :disabled="index === 0"
                  :aria-label="t(`上移规则 #${index + 1}`, `Move rule #${index + 1} up`)"
                  @click="moveUpstreamCooldownRule(index, -1)"
                >
                  <ChevronUp />
                </Button>
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  :disabled="index === upstreamCooldownRules.length - 1"
                  :aria-label="t(`下移规则 #${index + 1}`, `Move rule #${index + 1} down`)"
                  @click="moveUpstreamCooldownRule(index, 1)"
                >
                  <ChevronDown />
                </Button>
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  class="text-destructive"
                  :aria-label="t(`删除规则 #${index + 1}`, `Delete rule #${index + 1}`)"
                  @click="removeUpstreamCooldownRule(index)"
                >
                  <Trash2 />
                </Button>
              </div>
            </div>
            <Field>
              <FieldLabel>{{ t('目标上游', 'Target Upstreams') }}</FieldLabel>
              <FilterCombobox
                v-if="canManageUpstreamCooldown"
                :model-value="rule.target_ids"
                :options="upstreamCooldownTargetOptions"
                multiple
                class="upstream-cooldown-target-picker"
                :placeholder="t('选择一个或多个上游', 'Select one or more upstreams')"
                :search-placeholder="t('搜索上游', 'Search upstreams')"
                :empty-text="t('没有匹配的上游', 'No matching upstreams')"
                @update:model-value="updateUpstreamCooldownTargetIDs(rule, $event)"
              />
              <div v-if="rule.target_ids.length" class="upstream-cooldown-target-selection">
                <span
                  v-for="targetID in rule.target_ids"
                  :key="targetID"
                  class="upstream-cooldown-target-chip"
                  :class="{ 'is-unavailable': upstreamCooldownUnavailableTargetIDs(rule).includes(normalizeUpstreamCooldownTargetID(targetID)) }"
                >
                  <span class="truncate" :title="upstreamCooldownSelectedTargetLabel(targetID)">
                    {{ upstreamCooldownSelectedTargetLabel(targetID) }}
                  </span>
                  <button
                    v-if="canManageUpstreamCooldown"
                    type="button"
                    :aria-label="t(`移除目标 ${upstreamCooldownSelectedTargetLabel(targetID)}`, `Remove target ${upstreamCooldownSelectedTargetLabel(targetID)}`)"
                    @click="removeUpstreamCooldownTargetID(rule, targetID)"
                  >
                    <X aria-hidden="true" />
                  </button>
                </span>
              </div>
              <FieldDescription v-if="canManageUpstreamCooldown">
                {{ t('至少选择一个上游目标；点击选项可多选，再次点击取消。已禁用的上游会附带提示。', 'Select at least one upstream target. Click options to select or clear them. Disabled upstreams are labeled.') }}
              </FieldDescription>
              <p v-if="upstreamCooldownUnavailableTargetIDs(rule).length" class="upstream-cooldown-target-warning">
                {{ t(`包含 ${upstreamCooldownUnavailableTargetIDs(rule).length} 个已失效目标。`, `${upstreamCooldownUnavailableTargetIDs(rule).length} unavailable target(s) selected.`) }}
              </p>
            </Field>
            <div class="cooldown-rule-fields">
              <Field>
                <FieldLabel :for="`upstream-cooldown-rule-status-${rule.key}`">{{ t('错误码', 'Status Code') }}</FieldLabel>
                <Input
                  :id="`upstream-cooldown-rule-status-${rule.key}`"
                  :readonly="!canManageUpstreamCooldown"
                  type="number"
                  min="400"
                  max="599"
                  :model-value="rule.status_code"
                  @update:model-value="updateUpstreamCooldownRuleNumber(rule, 'status_code', $event)"
                />
              </Field>
              <Field>
                <FieldLabel :for="`upstream-cooldown-rule-duration-${rule.key}`">{{ t('持续时间（分钟）', 'Duration (minutes)') }}</FieldLabel>
                <Input
                  :id="`upstream-cooldown-rule-duration-${rule.key}`"
                  :readonly="!canManageUpstreamCooldown"
                  type="number"
                  min="1"
                  max="10080"
                  :model-value="rule.duration_minutes"
                  @update:model-value="updateUpstreamCooldownRuleNumber(rule, 'duration_minutes', $event)"
                />
              </Field>
            </div>
            <Field>
              <FieldLabel :for="`upstream-cooldown-rule-keywords-${rule.key}`">{{ t('关键词', 'Keywords') }}</FieldLabel>
              <Input
                :id="`upstream-cooldown-rule-keywords-${rule.key}`"
                v-model="rule.keywords"
                :readonly="!canManageUpstreamCooldown"
                :placeholder="t('例如 unavailable, maintenance, overloaded', 'For example: unavailable, maintenance, overloaded')"
              />
              <FieldDescription>{{ t('多个关键词用逗号分隔，匹配时命中任意一个即可。', 'Separate multiple keywords with commas; any one keyword can match.') }}</FieldDescription>
            </Field>
            <Field>
              <FieldLabel :for="`upstream-cooldown-rule-description-${rule.key}`">{{ t('描述', 'Description') }}</FieldLabel>
              <Input
                :id="`upstream-cooldown-rule-description-${rule.key}`"
                v-model="rule.description"
                :readonly="!canManageUpstreamCooldown"
                :placeholder="t('例如服务不可用 - 暂停 30 分钟', 'For example: Service unavailable - pause 30 minutes')"
              />
            </Field>
          </section>
        </div>
      </CardContent>
    </Card>
  </div>
</template>

<style scoped>
.keeper-settings-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.5fr) minmax(320px, .82fr);
  align-items: start;
  gap: 16px;
  min-width: 0;
}

.keeper-card-header {
  display: flex;
  flex-direction: row;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
}

.config-panel-inner {
  display: grid;
  gap: 1rem;
  min-width: 0;
}

.config-actions {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: .5rem;
}

.config-block {
  min-width: 0;
}

.config-block + .config-block {
  padding-top: 1rem;
  border-top: 1px solid var(--border);
}

.config-block-title {
  margin: 0 0 .875rem;
  color: var(--foreground);
  font-size: .8125rem;
  font-weight: 600;
  line-height: 1.2;
}

.schedule-grid {
  display: grid;
  grid-template-columns: minmax(13.75rem, .82fr) minmax(0, 1fr);
  gap: .75rem;
  align-items: end;
}

.conditional-refresh-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(11.25rem, 1fr));
  gap: .75rem;
  margin-top: 1rem;
}

.conditional-refresh-help {
  display: grid;
  gap: .25rem;
  margin: .75rem 0 0;
  color: var(--muted-foreground);
  font-size: .75rem;
  line-height: 1.45;
}

.conditional-refresh-help p {
  margin: 0;
}

.params-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(5.75rem, 1fr));
  gap: .75rem;
}

.switch-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(13.75rem, 1fr));
  gap: .75rem;
  margin-top: 1rem;
}

.switch-setting {
  width: 100%;
  min-height: 5rem;
  min-width: 0;
  padding: .875rem 0 0;
  border: 0;
  border-top: 1px solid var(--border);
  border-radius: 0;
  background: transparent;
}

.schedule-preview {
  min-width: 0;
  min-height: 3.375rem;
  padding: .25rem 0;
}

.preview-title {
  margin-bottom: .3125rem;
  color: var(--foreground);
  font-size: .75rem;
  font-weight: 600;
}

.preview-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: .25rem;
}

.preview-time {
  min-width: 0;
  padding: .1875rem .3125rem;
  overflow: hidden;
  border-radius: var(--radius-md);
  background: var(--muted);
  color: var(--foreground);
  font-size: .75rem;
  text-align: center;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.preview-muted,
.preview-error {
  color: var(--muted-foreground);
  font-size: .75rem;
}

.preview-error {
  color: var(--destructive);
}

.runtime-info-grid {
  display: grid;
  grid-template-columns: minmax(11.25rem, 1.25fr) repeat(2, minmax(7.5rem, 1fr));
  gap: .5rem;
}

.runtime-stat {
  min-width: 0;
  padding: 0 .75rem;
  border-inline-start: 1px solid var(--border);
}

.runtime-stat:first-child {
  padding-inline-start: 0;
  border-inline-start: 0;
}

.runtime-label {
  display: block;
  margin-bottom: .1875rem;
  color: var(--muted-foreground);
  font-size: .75rem;
  line-height: 1.2;
}

.runtime-value {
  display: block;
  min-width: 0;
  overflow: hidden;
  color: var(--foreground);
  font-size: .75rem;
  font-weight: 600;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.priority-table-shell {
  min-width: 0;
  overflow-x: auto;
}

.priority-rules-panel {
  align-self: start;
}

.priority-table {
  min-width: 20rem;
}

.cooldown-rules-panel {
  grid-column: 1 / -1;
  align-self: start;
}

.cooldown-rule-note,
.cooldown-rule-warning,
.cooldown-rule-empty {
  padding: .75rem .875rem;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  font-size: .8125rem;
  line-height: 1.5;
}

.cooldown-rule-note {
  background: color-mix(in oklch, var(--primary) 7%, var(--card));
  color: var(--foreground);
}

.cooldown-rule-warning {
  border-color: color-mix(in oklch, var(--cpa-warning) 35%, var(--border));
  background: color-mix(in oklch, var(--cpa-warning) 10%, var(--card));
  color: var(--foreground);
}

.cooldown-rule-empty {
  background: var(--muted);
  color: var(--muted-foreground);
  text-align: center;
}

.cooldown-rule-list {
  display: grid;
}

.cooldown-rule-card {
  display: grid;
  gap: .75rem;
  min-width: 0;
  padding: 1rem 0;
  border: 0;
  border-top: 1px solid var(--border);
  border-radius: 0;
  background: transparent;
}

.cooldown-rule-card:first-child {
  padding-top: 0;
  border-top: 0;
}

.cooldown-rule-card:last-child {
  padding-bottom: 0;
}

.cooldown-rule-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .75rem;
}

.cooldown-rule-head strong {
  color: var(--muted-foreground);
  font-size: .75rem;
  font-weight: 600;
}

.cooldown-rule-actions {
  display: flex;
  align-items: center;
  gap: .25rem;
}

.cooldown-rule-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: .75rem;
}

.upstream-cooldown-target-picker {
  width: 100%;
}

.upstream-cooldown-target-selection {
  display: flex;
  flex-wrap: wrap;
  gap: .375rem;
  min-width: 0;
}

.upstream-cooldown-target-chip {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: .25rem;
  padding: .1875rem .25rem .1875rem .5rem;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--muted);
  color: var(--foreground);
  font-size: .75rem;
  line-height: 1.25;
}

.upstream-cooldown-target-chip.is-unavailable {
  border-color: color-mix(in oklch, var(--destructive) 35%, var(--border));
  color: var(--destructive);
}

.upstream-cooldown-target-chip > span {
  min-width: 0;
}

.upstream-cooldown-target-chip > button {
  display: inline-flex;
  width: 1rem;
  height: 1rem;
  flex: 0 0 auto;
  cursor: pointer;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: inherit;
}

.upstream-cooldown-target-chip > button:hover {
  background: color-mix(in oklch, currentColor 12%, transparent);
}

.upstream-cooldown-target-chip > button svg {
  width: .6875rem;
  height: .6875rem;
}

.upstream-cooldown-target-warning {
  margin: 0;
  color: var(--destructive);
  font-size: .75rem;
  line-height: 1.4;
}

@media (max-width: 1180px) {
  .keeper-settings-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 760px) {
  .keeper-card-header {
    flex-direction: column;
  }

  .config-actions {
    width: 100%;
    justify-content: flex-start;
  }

  .schedule-grid,
  .conditional-refresh-grid,
  .runtime-info-grid,
  .cooldown-rule-fields {
    grid-template-columns: 1fr;
  }

  .params-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .preview-grid,
  .switch-row {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 480px) {
  .params-grid {
    grid-template-columns: 1fr;
  }

  .config-actions > button {
    flex: 1 1 auto;
  }
}
</style>
