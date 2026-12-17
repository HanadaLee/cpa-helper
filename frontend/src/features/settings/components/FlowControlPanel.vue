<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { parseDocument } from 'yaml'
import { Gauge, Plus, RefreshCw, SaveIcon, TriangleAlertIcon } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { useI18n } from '@/shared/i18n'
import {
  getCPAConfig,
  getCPAFlowControl,
  previewCPAFlowControlMigration,
  updateCPAConfig,
  type CPAFlowControlMigrationPreview,
  type CPAFlowControlPolicy,
  type CPAFlowControlRule,
  type CPAFlowControlStatus,
} from '../api/settingsApi'
import FlowControlRuleEditor from './FlowControlRuleEditor.vue'
import { nextFlowRule } from './flowControlModel'

type FormState = {
  version: string
  enabled: boolean
  realtime: boolean
  resources: boolean
  intervalMs: string
  maxObservers: string
  maxWaiting: string
  maxWaitingPerKey: string
  maxWaitMs: string
  maxBytes: string
  maxBuckets: string
  maxHistory: string
  rules: CPAFlowControlRule[]
}

const { errorText, t } = useI18n()
const loading = ref(false)
const saving = ref(false)
const loaded = ref(false)
const loadError = ref('')
const statusError = ref('')
const status = ref<CPAFlowControlStatus | null>(null)
const basePolicy = ref<CPAFlowControlPolicy>({})
const migration = ref<CPAFlowControlMigrationPreview | null>(null)
const migrationBusy = ref(false)
const form = reactive<FormState>({
  version: '3',
  enabled: false,
  realtime: false,
  resources: false,
  intervalMs: '2000',
  maxObservers: '4',
  maxWaiting: '0',
  maxWaitingPerKey: '0',
  maxWaitMs: '0',
  maxBytes: '0',
  maxBuckets: '10000',
  maxHistory: '200000',
  rules: [],
})

function asRecord(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : null
}

function cloneValue<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}

function textValue(value: unknown): string {
  return typeof value === 'number' || typeof value === 'string' ? String(value) : ''
}

function parseFlowDocument(source: string): { doc: ReturnType<typeof parseDocument>, policy: CPAFlowControlPolicy } {
  const doc = parseDocument(source)
  if (doc.errors.length) {
    throw new Error(t('无法解析 CPA 配置 YAML，请先在 CPA 配置页修复源文件。', 'Cannot parse the CPA configuration YAML. Fix it in the CPA Configuration tab first.'))
  }
  const raw = doc.getIn(['flow-control'])
  if (raw !== undefined && raw !== null && !asRecord(raw)) {
    throw new Error(t('CPA 配置中的 flow-control 不是有效对象。', 'flow-control in the CPA configuration is not an object.'))
  }
  return { doc, policy: cloneValue((asRecord(raw) ?? {}) as CPAFlowControlPolicy) }
}

function fillForm(policy: CPAFlowControlPolicy) {
  const observation = asRecord(policy.observation) ?? {}
  const queue = asRecord(policy.queue) ?? {}
  const rules = Array.isArray(policy.rules) ? cloneValue(policy.rules as CPAFlowControlRule[]) : []
  const rawVersion = policy.version
  form.version = rawVersion === undefined || rawVersion === null
    ? (policy.enabled === true || rules.length ? '' : '3')
    : String(rawVersion)
  form.enabled = policy.enabled === true
  form.realtime = observation.realtime === true
  form.resources = observation.resources === true
  form.intervalMs = textValue(observation['interval-ms'])
  form.maxObservers = textValue(observation['max-observers'])
  form.maxWaiting = textValue(queue['max-waiting'])
  form.maxWaitingPerKey = textValue(queue['max-waiting-per-key'])
  form.maxWaitMs = textValue(queue['max-wait-ms'])
  form.maxBytes = textValue(queue['max-bytes'])
  form.maxBuckets = textValue(policy['max-buckets'])
  form.maxHistory = textValue(policy['max-history'])
  form.rules = rules
}

function setOptionalNumber(target: Record<string, unknown>, key: string, raw: string) {
  const text = raw.trim()
  if (!text) {
    delete target[key]
    return
  }
  const parsed = Number(text)
  target[key] = Number.isInteger(parsed) ? parsed : raw
}

function buildPolicy(): CPAFlowControlPolicy {
  const policy = cloneValue(basePolicy.value)
  if (form.version.trim()) {
    const version = Number(form.version)
    policy.version = Number.isInteger(version) ? version : form.version as unknown as number
  } else {
    delete policy.version
  }
  policy.enabled = form.enabled
  const observation: Record<string, unknown> = { ...(asRecord(policy.observation) ?? {}) }
  observation.realtime = form.realtime
  observation.resources = form.resources
  setOptionalNumber(observation, 'interval-ms', form.intervalMs)
  setOptionalNumber(observation, 'max-observers', form.maxObservers)
  policy.observation = observation
  const queue: Record<string, unknown> = { ...(asRecord(policy.queue) ?? {}) }
  setOptionalNumber(queue, 'max-waiting', form.maxWaiting)
  setOptionalNumber(queue, 'max-waiting-per-key', form.maxWaitingPerKey)
  setOptionalNumber(queue, 'max-wait-ms', form.maxWaitMs)
  setOptionalNumber(queue, 'max-bytes', form.maxBytes)
  if (Object.keys(queue).length || 'queue' in basePolicy.value) policy.queue = queue
  setOptionalNumber(policy, 'max-buckets', form.maxBuckets)
  setOptionalNumber(policy, 'max-history', form.maxHistory)
  policy.rules = cloneValue(form.rules)
  return policy
}

function integerField(raw: string, label: string, min: number, max: number, issues: string[]): number | undefined {
  const text = raw.trim()
  if (!text) return undefined
  if (!/^-?\d+$/.test(text)) {
    issues.push(t(`${label}必须是整数。`, `${label} must be an integer.`))
    return undefined
  }
  const value = Number(text)
  if (!Number.isSafeInteger(value) || value < min || value > max) {
    issues.push(t(`${label}必须在 ${min}–${max} 之间。`, `${label} must be between ${min} and ${max}.`))
    return undefined
  }
  return value
}

const numericIssues = computed<string[]>(() => {
  const issues: string[] = []
  const versionText = form.version.trim()
  if (versionText) integerField(versionText, t('协议版本', 'Schema version'), 0, 3, issues)
  integerField(form.intervalMs, t('观察采样间隔', 'Observation interval'), 500, 30000, issues)
  integerField(form.maxObservers, t('最大观察者数', 'Max observers'), 1, 16, issues)
  integerField(form.maxWaiting, t('最大排队数', 'Max waiting'), 0, 10000, issues)
  integerField(form.maxWaitingPerKey, t('单 Key 最大排队数', 'Max waiting per key'), 0, 10000, issues)
  integerField(form.maxWaitMs, t('最大等待时间', 'Max wait time'), 0, 300000, issues)
  integerField(form.maxBytes, t('排队最大字节数', 'Max queued bytes'), 0, 4 * 1024 * 1024 * 1024, issues)
  integerField(form.maxBuckets, t('最大计数组', 'Max buckets'), 1, 100000, issues)
  integerField(form.maxHistory, t('最大频率历史', 'Max frequency history'), 1, 2000000, issues)
  return issues
})

const ruleIssues = computed<string[]>(() => {
  if (!form.enabled) return []
  const issues: string[] = []
  const maxHistory = Number(form.maxHistory) || 200000
  if (form.rules.length > 128) issues.push(t('最多允许 128 条规则。', 'At most 128 rules are allowed.'))
  const seen = new Set<string>()
  form.rules.forEach((rule, index) => {
    const number = index + 1
    if (!/^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$/.test(rule.id)) {
      issues.push(t(`规则 #${number} 的 ID 无效。`, `Rule #${number} needs a valid ID.`))
    } else if (seen.has(rule.id)) {
      issues.push(t(`规则 ID 重复：${rule.id}`, `Duplicate rule ID: ${rule.id}`))
    }
    seen.add(rule.id)
    if (rule.stage !== 'request' && rule.stage !== 'attempt') {
      issues.push(t(`规则 #${number} 的阶段无效。`, `Rule #${number} has an invalid stage.`))
    }
    if (typeof rule['max-concurrent'] !== 'number' || !Number.isInteger(rule['max-concurrent']) || rule['max-concurrent'] < 0 || rule['max-concurrent'] > 100000) {
      issues.push(t(`规则 #${number} 的最大并发无效。`, `Rule #${number} has an invalid concurrency limit.`))
    }
    const windows = Array.isArray(rule.windows) ? rule.windows : []
    if (windows.length > 8) issues.push(t(`规则 #${number} 最多允许 8 个窗口。`, `Rule #${number} allows at most 8 windows.`))
    if ((rule['max-concurrent'] ?? 0) === 0 && windows.length === 0) {
      issues.push(t(`规则 #${number} 需要设置并发上限或至少一个滑动窗口。`, `Rule #${number} needs a concurrency limit or at least one window.`))
    }
    const periods = new Set<number>()
    windows.forEach((window, windowIndex) => {
      if (!Number.isInteger(window.requests) || window.requests < 1 || window.requests > maxHistory) {
        issues.push(t(`规则 #${number} 窗口 ${windowIndex + 1} 的请求数无效。`, `Rule #${number} window ${windowIndex + 1} has an invalid request count.`))
      }
      if (!Number.isInteger(window['period-ms']) || window['period-ms'] < 1 || window['period-ms'] > 31622400000 || periods.has(window['period-ms'])) {
        issues.push(t(`规则 #${number} 窗口 ${windowIndex + 1} 的周期无效或重复。`, `Rule #${number} window ${windowIndex + 1} has an invalid or duplicate period.`))
      }
      periods.add(window['period-ms'])
    })
    for (const [label, value] of [
      [t('Key', 'Keys'), (rule as Record<string, unknown>).keys],
      [t('模型', 'Models'), (rule as Record<string, unknown>).models],
      [t('账号', 'Accounts'), (rule as Record<string, unknown>).accounts],
    ] as const) {
      if (value !== undefined && (!Array.isArray(value) || value.length === 0 || value.length > 256)) {
        issues.push(t(`规则 #${number} 的${label}固定集合不能为空且最多 256 项。`, `Rule #${number} ${label.toLowerCase()} selection must contain 1–256 items.`))
      }
    }
    const allowed = rule.stage === 'request' ? new Set(['key', 'model']) : new Set(['key', 'model', 'account', 'provider', 'auth-kind'])
    for (const dimension of Array.isArray(rule['group-by']) ? rule['group-by'] as string[] : []) {
      if (!allowed.has(dimension)) issues.push(t(`规则 #${number} 的阶段不支持分组维度 ${dimension}。`, `Rule #${number} stage does not support grouping by ${dimension}.`))
    }
    if (rule.stage === 'request' && [rule.provider, rule.account, rule['auth-kind'], rule.credential].some(value => value !== undefined && value !== '')) {
      issues.push(t(`规则 #${number} 的请求阶段不能筛选上游账号或提供商。`, `Rule #${number} at request stage cannot filter upstream accounts or providers.`))
    }
    if (typeof rule.label === 'string' && (rule.label.includes('\r') || rule.label.includes('\n') || rule.label.includes(String.fromCharCode(0)) || rule.label.length > 256)) {
      issues.push(t(`规则 #${number} 的名称无效。`, `Rule #${number} has an invalid label.`))
    }
  })
  return issues
})

const blockingIssues = computed(() => form.enabled ? [...numericIssues.value, ...ruleIssues.value] : numericIssues.value)
const validationIssues = computed(() => [...numericIssues.value, ...ruleIssues.value])
const supported = computed(() => status.value?.supported === true && (status.value?.['schema-version'] ?? 0) >= 3)
const unsupported = computed(() => !statusError.value && status.value !== null && !supported.value)
const configurationFailure = computed(() => status.value?.['configuration-failure'] ?? null)
const configurationError = computed(() => status.value?.['configuration-error'] === true)
const legacyPolicy = computed(() => status.value?.['legacy-policy'] === true)
const state = computed<Record<string, unknown>>(() => asRecord(status.value?.state) ?? {})
const activeRequests = computed(() => Number(state.value['active-requests'] ?? 0) || 0)
const activeAttempts = computed(() => Number(state.value['active-attempts'] ?? 0) || 0)
const waitingRequests = computed(() => Number(state.value.waiting ?? 0) || 0)
const appliedPolicy = computed<CPAFlowControlPolicy>(() => status.value?.policy ?? {})
const configuredPolicy = computed<CPAFlowControlPolicy>(() => status.value?.['configured-policy'] ?? {})
const switchRows = computed(() => [
  { key: 'enabled', label: t('执行流控', 'Admission enabled'), draft: form.enabled, configured: status.value?.['configured-enabled'], applied: appliedPolicy.value.enabled },
  { key: 'realtime', label: t('实时观察', 'Realtime observation'), draft: form.realtime, configured: configuredPolicy.value.observation?.realtime, applied: appliedPolicy.value.observation?.realtime },
  { key: 'resources', label: t('资源采样', 'Resource sampling'), draft: form.resources, configured: configuredPolicy.value.observation?.resources, applied: appliedPolicy.value.observation?.resources },
])

function statePill(value: boolean | undefined): 'on' | 'off' | 'unknown' {
  if (value === true) return 'on'
  if (value === false) return 'off'
  return 'unknown'
}

function statePillLabel(value: boolean | undefined): string {
  if (value === true) return t('开启', 'On')
  if (value === false) return t('关闭', 'Off')
  return t('未知', 'Unknown')
}

async function reload() {
  loading.value = true
  loadError.value = ''
  statusError.value = ''
  migration.value = null
  try {
    const [configResult, statusResult] = await Promise.allSettled([getCPAConfig(), getCPAFlowControl()])
    if (configResult.status === 'rejected') throw configResult.reason
    const parsed = parseFlowDocument(configResult.value.content)
    basePolicy.value = parsed.policy
    fillForm(parsed.policy)
    if (statusResult.status === 'fulfilled') status.value = statusResult.value
    else {
      status.value = null
      statusError.value = errorText(statusResult.reason, '读取 CPA 流控状态失败', 'Failed to load CPA flow control status')
    }
    loaded.value = true
  } catch (error) {
    loadError.value = errorText(error, '加载流控配置失败', 'Failed to load flow control configuration')
    loaded.value = false
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value || !loaded.value) return
  if (blockingIssues.value.length) {
    const firstIssue = blockingIssues.value[0]
    if (firstIssue) toast.error(firstIssue)
    return
  }
  saving.value = true
  try {
    const latest = await getCPAConfig()
    const parsed = parseFlowDocument(latest.content)
    const policy = buildPolicy()
    parsed.doc.setIn(['flow-control'], policy)
    await updateCPAConfig({ ...latest, content: parsed.doc.toString({ lineWidth: 0 }) })
    basePolicy.value = policy
    toast.success(t('CPA 流控配置已保存', 'CPA flow control configuration saved'))
    const nextStatus = await getCPAFlowControl().catch(() => null)
    if (nextStatus) status.value = nextStatus
  } catch (error) {
    toast.error(errorText(error, '保存 CPA 流控配置失败', 'Failed to save CPA flow control configuration'))
  } finally {
    saving.value = false
  }
}

function updateRule(index: number, rule: CPAFlowControlRule) { form.rules.splice(index, 1, rule) }
function addRule() { form.rules.push(nextFlowRule(form.rules)) }
function removeRule(index: number) { form.rules.splice(index, 1) }

async function previewMigration() {
  if (migrationBusy.value) return
  migrationBusy.value = true
  try {
    migration.value = await previewCPAFlowControlMigration(buildPolicy())
  } catch (error) {
    toast.error(errorText(error, '流控迁移预览失败', 'Flow control migration preview failed'))
  } finally {
    migrationBusy.value = false
  }
}

function applyMigration() {
  const migrated = migration.value?.config
  if (!migrated) return
  basePolicy.value = cloneValue(migrated)
  fillForm(migrated)
  form.version = '3'
  toast.success(t('已采用迁移草稿，请检查后保存', 'Migration draft applied; review and save'))
}

defineExpose({ reload })
onMounted(() => { void reload() })
</script>

<template>
  <Card class="flow-control-panel">
    <CardHeader class="flow-control-header">
      <div class="min-w-0">
        <CardTitle>{{ t('CPA 流控配置', 'CPA Flow Control') }}</CardTitle>
        <CardDescription>{{ t('管理 CPA 本地联合作业的并发、滑动窗口与观察参数，保存时只更新 config.yaml 中的 flow-control 段。', 'Manage local request and attempt concurrency, rolling windows and observation settings. Saving only updates flow-control in config.yaml.') }}</CardDescription>
      </div>
      <CardAction>
        <Button :disabled="!loaded || saving || unsupported" @click="save">
          <Spinner v-if="saving" data-icon="inline-start" /><SaveIcon v-else data-icon="inline-start" />
          {{ t('保存流控配置', 'Save flow control') }}
        </Button>
      </CardAction>
    </CardHeader>
    <CardContent class="flow-control-content">
      <Alert v-if="loadError" variant="destructive">
        <TriangleAlertIcon />
        <AlertTitle>{{ t('加载失败', 'Loading failed') }}</AlertTitle>
        <AlertDescription>{{ loadError }}</AlertDescription>
      </Alert>
      <Alert v-if="statusError">
        <TriangleAlertIcon />
        <AlertTitle>{{ t('流控状态不可用', 'Flow control status unavailable') }}</AlertTitle>
        <AlertDescription>{{ statusError }} {{ t('仍可编辑草稿并保存。', 'You can still edit and save the draft.') }}</AlertDescription>
      </Alert>

      <div v-if="loading && !loaded" class="flow-control-loading">
        <Skeleton v-for="index in 6" :key="index" class="h-20 w-full" />
      </div>
      <template v-else-if="loaded">
        <Alert v-if="unsupported">
          <TriangleAlertIcon />
          <AlertTitle>{{ t('当前 CPA 不支持流控配置', 'This CPA does not support flow control') }}</AlertTitle>
          <AlertDescription>{{ t('请升级 CPA-Core-LTS；当前页面不会写入不兼容的配置。', 'Upgrade CPA-Core-LTS first; this page will not write an incompatible configuration.') }}</AlertDescription>
        </Alert>
        <Alert v-if="configurationError" variant="destructive">
          <TriangleAlertIcon />
          <AlertTitle>{{ t('CPA 流控配置应用失败', 'CPA flow control configuration failed') }}</AlertTitle>
          <AlertDescription>
            {{ configurationFailure?.message || t('CPA 正在继续使用上一份有效策略。', 'CPA continues using the last valid policy.') }}
            <template v-if="configurationFailure?.rule"> · {{ configurationFailure.rule }}</template>
          </AlertDescription>
        </Alert>
        <Alert v-if="legacyPolicy">
          <TriangleAlertIcon />
          <AlertTitle>{{ t('检测到旧版流控策略', 'Legacy flow control policy detected') }}</AlertTitle>
          <AlertDescription class="flex flex-wrap items-center justify-between gap-2">
            <span>{{ t('旧版规则保持原语义运行。请先预览迁移，再显式保存为版本 3。', 'Legacy rules keep their original semantics. Preview migration before saving as version 3.') }}</span>
            <Button size="sm" variant="outline" :disabled="migrationBusy" @click="previewMigration">
              <Spinner v-if="migrationBusy" data-icon="inline-start" /><RefreshCw v-else data-icon="inline-start" />{{ t('预览迁移', 'Preview migration') }}
            </Button>
          </AlertDescription>
        </Alert>

        <fieldset class="flow-control-fields" :disabled="unsupported || saving">
          <section class="flow-summary-grid">
            <Card size="sm">
              <CardHeader><CardDescription>{{ t('Core 能力', 'Core capability') }}</CardDescription><CardTitle class="text-lg">{{ supported ? t('支持 V3', 'V3 supported') : t('不可用', 'Unavailable') }}</CardTitle></CardHeader>
              <CardContent class="text-xs text-muted-foreground">schema {{ status?.['schema-version'] ?? '—' }}</CardContent>
            </Card>
            <Card size="sm">
              <CardHeader><CardDescription>{{ t('实际执行', 'Applied admission') }}</CardDescription><CardTitle class="text-lg">{{ appliedPolicy.enabled ? t('已开启', 'Enabled') : t('已关闭', 'Disabled') }}</CardTitle></CardHeader>
              <CardContent class="text-xs text-muted-foreground">{{ t('规则', 'Rules') }} {{ form.rules.length }} · {{ t('已配置', 'Configured') }} {{ configuredPolicy.enabled ? t('开启', 'On') : t('关闭', 'Off') }}</CardContent>
            </Card>
            <Card size="sm">
              <CardHeader><CardDescription>{{ t('活动请求', 'Active requests') }}</CardDescription><CardTitle class="text-lg tabular-nums">{{ activeRequests }} / {{ activeAttempts }}</CardTitle></CardHeader>
              <CardContent class="text-xs text-muted-foreground">{{ t('请求 / 执行阶段', 'request / attempt') }}</CardContent>
            </Card>
            <Card size="sm">
              <CardHeader><CardDescription>{{ t('等待队列', 'Waiting queue') }}</CardDescription><CardTitle class="text-lg tabular-nums">{{ waitingRequests }}</CardTitle></CardHeader>
              <CardContent class="text-xs text-muted-foreground">{{ t('仅统计已接入流控的调用', 'Only admitted-flow traffic') }}</CardContent>
            </Card>
          </section>

          <Alert v-if="validationIssues.length">
            <TriangleAlertIcon />
            <AlertTitle>{{ t('草稿校验提示', 'Draft validation') }}</AlertTitle>
            <AlertDescription>
              <ul class="flow-validation-list">
                <li v-for="issue in validationIssues.slice(0, 8)" :key="issue">{{ issue }}</li>
              </ul>
            </AlertDescription>
          </Alert>

          <section class="flow-section">
            <div class="flow-section-heading">
              <div>
                <h3>{{ t('运行开关与状态', 'Switches and status') }}</h3>
                <p>{{ t('草稿、已配置策略与实际运行策略分别显示；保存返回成功不等于已应用，请同步核对“实际执行”。', 'Draft, configured policy and applied policy are shown separately. A successful save does not guarantee application; verify Applied admission.') }}</p>
              </div>
            </div>
            <div class="flow-switch-grid">
              <div class="flow-switch-row">
                <div><strong>{{ t('启用流控执行', 'Enable admission') }}</strong><span>{{ t('关闭后不限制新调用，但保留规则。', 'Off stops limiting new calls while keeping rules.') }}</span></div>
                <Switch :model-value="form.enabled" :aria-label="t('启用流控执行', 'Enable admission')" @update:model-value="form.enabled = $event === true" />
              </div>
              <div class="flow-switch-row">
                <div><strong>{{ t('实时观察', 'Realtime observation') }}</strong><span>{{ t('允许观察端订阅共享汇总。', 'Allow observers to subscribe to shared summaries.') }}</span></div>
                <Switch :model-value="form.realtime" :aria-label="t('实时观察', 'Realtime observation')" @update:model-value="form.realtime = $event === true" />
              </div>
              <div class="flow-switch-row">
                <div><strong>{{ t('资源采样', 'Resource sampling') }}</strong><span>{{ t('查询时采样内存、goroutine 与磁盘。', 'Sample memory, goroutines and disk on demand.') }}</span></div>
                <Switch :model-value="form.resources" :aria-label="t('资源采样', 'Resource sampling')" @update:model-value="form.resources = $event === true" />
              </div>
            </div>
            <div class="flow-state-table" role="table" :aria-label="t('流控开关状态', 'Flow control switch status')">
              <div class="flow-state-row flow-state-head" role="row">
                <span>{{ t('开关', 'Switch') }}</span><span>{{ t('草稿', 'Draft') }}</span><span>{{ t('已配置', 'Configured') }}</span><span>{{ t('实际运行', 'Applied') }}</span>
              </div>
              <div v-for="row in switchRows" :key="row.key" class="flow-state-row" role="row">
                <strong>{{ row.label }}</strong>
                <Badge :variant="statePill(row.draft) === 'on' ? 'secondary' : 'outline'">{{ statePillLabel(row.draft) }}</Badge>
                <Badge :variant="statePill(row.configured) === 'on' ? 'secondary' : 'outline'">{{ statePillLabel(row.configured) }}</Badge>
                <Badge :variant="statePill(row.applied) === 'on' ? 'secondary' : 'outline'">{{ statePillLabel(row.applied) }}</Badge>
              </div>
            </div>
          </section>

          <section class="flow-section">
            <details class="flow-advanced" open>
              <summary>{{ t('队列、观察与容量参数', 'Queue, observation and limits') }}</summary>
              <FieldGroup class="flow-parameter-grid">
                <Field>
                  <FieldLabel for="flow-version">{{ t('协议版本', 'Schema version') }}</FieldLabel>
                  <Input id="flow-version" :model-value="form.version" placeholder="3" @update:model-value="form.version = String($event ?? '')" />
                  <FieldDescription>{{ t('新策略使用版本 3；旧策略迁移前不要随意修改。', 'New policies use version 3; do not change legacy policies before migration.') }}</FieldDescription>
                </Field>
                <Field>
                  <FieldLabel for="flow-interval">{{ t('观察采样间隔（毫秒）', 'Observation interval (ms)') }}</FieldLabel>
                  <Input id="flow-interval" type="number" :model-value="form.intervalMs" placeholder="2000" @update:model-value="form.intervalMs = String($event ?? '')" />
                </Field>
                <Field>
                  <FieldLabel for="flow-observers">{{ t('最大观察者数', 'Max observers') }}</FieldLabel>
                  <Input id="flow-observers" type="number" :model-value="form.maxObservers" placeholder="4" @update:model-value="form.maxObservers = String($event ?? '')" />
                </Field>
                <Field>
                  <FieldLabel for="flow-max-buckets">{{ t('最大计数组', 'Max buckets') }}</FieldLabel>
                  <Input id="flow-max-buckets" type="number" :model-value="form.maxBuckets" placeholder="10000" @update:model-value="form.maxBuckets = String($event ?? '')" />
                </Field>
                <Field>
                  <FieldLabel for="flow-max-history">{{ t('最大频率历史', 'Max frequency history') }}</FieldLabel>
                  <Input id="flow-max-history" type="number" :model-value="form.maxHistory" placeholder="200000" @update:model-value="form.maxHistory = String($event ?? '')" />
                </Field>
                <Field>
                  <FieldLabel for="flow-max-waiting">{{ t('最大排队数', 'Max waiting') }}</FieldLabel>
                  <Input id="flow-max-waiting" type="number" :model-value="form.maxWaiting" placeholder="0" @update:model-value="form.maxWaiting = String($event ?? '')" />
                </Field>
                <Field>
                  <FieldLabel for="flow-max-waiting-key">{{ t('单 Key 最大排队数', 'Max waiting per key') }}</FieldLabel>
                  <Input id="flow-max-waiting-key" type="number" :model-value="form.maxWaitingPerKey" placeholder="0" @update:model-value="form.maxWaitingPerKey = String($event ?? '')" />
                </Field>
                <Field>
                  <FieldLabel for="flow-max-wait-ms">{{ t('最大等待时间（毫秒）', 'Max wait (ms)') }}</FieldLabel>
                  <Input id="flow-max-wait-ms" type="number" :model-value="form.maxWaitMs" placeholder="0" @update:model-value="form.maxWaitMs = String($event ?? '')" />
                </Field>
                <Field>
                  <FieldLabel for="flow-max-bytes">{{ t('排队最大字节数', 'Max queued bytes') }}</FieldLabel>
                  <Input id="flow-max-bytes" type="number" :model-value="form.maxBytes" placeholder="0" @update:model-value="form.maxBytes = String($event ?? '')" />
                </Field>
              </FieldGroup>
            </details>
          </section>

          <section class="flow-section">
            <div class="flow-section-heading">
              <div>
                <h3>{{ t('规则', 'Rules') }}</h3>
                <p>{{ t('规则按 AND 叠加；同一字段内的集合为 OR。省略选择表示动态全部，显式空集合不匹配任何对象。', 'Rules combine with AND; selections within one field are OR. Omitted selections mean all current and future values, while an explicit empty set matches nothing.') }}</p>
              </div>
              <Button type="button" variant="outline" :disabled="saving || unsupported" @click="addRule">
                <Plus data-icon="inline-start" />{{ t('添加规则', 'Add rule') }}
              </Button>
            </div>
            <div v-if="!form.rules.length" class="flow-empty-rules">
              <Gauge />
              <span>{{ t('尚未配置规则；开启流控但规则为空时，仅记录受控调用，不施加并发或频率上限。', 'No rules yet. With admission enabled and no rules, calls are observed without concurrency or rate limits.') }}</span>
            </div>
            <FlowControlRuleEditor
              v-for="(rule, index) in form.rules"
              :key="`${index}-${rule.id}`"
              :rule="rule"
              :index="index"
              :status="status"
              :disabled="saving || unsupported"
              @change="updateRule(index, $event)"
              @remove="removeRule(index)"
            />
          </section>

          <section v-if="migration" class="flow-section flow-migration">
            <h3>{{ t('迁移预览结果', 'Migration preview') }}</h3>
            <p v-if="migration.ready">{{ t('配置可迁移到版本 3；请核对问题列表后再采用草稿。', 'The configuration can be migrated to version 3; review issues before applying the draft.') }}</p>
            <p v-else>{{ t('当前配置不能自动迁移，请手工修复下列问题。', 'The configuration cannot be migrated automatically; fix the issues below.') }}</p>
            <ul v-if="migration.issues?.length" class="flow-validation-list">
              <li v-for="(issue, index) in migration.issues" :key="index">{{ issue.rule ? `${issue.rule}: ` : '' }}{{ issue.reason }}</li>
            </ul>
            <Button v-if="migration.ready" type="button" variant="outline" :disabled="saving" @click="applyMigration">
              {{ t('采用迁移草稿', 'Apply migration draft') }}
            </Button>
          </section>
        </fieldset>
      </template>
    </CardContent>
  </Card>
</template>

<style scoped>
.flow-control-panel { min-width: 0; }
.flow-control-header { align-items: flex-start; }
.flow-control-header > div:first-child { display: grid; gap: 4px; }
.flow-control-content { display: grid; gap: 16px; }
.flow-control-fields { display: grid; gap: 16px; min-width: 0; margin: 0; padding: 0; border: 0; }
.flow-control-loading { display: grid; gap: 12px; }
.flow-summary-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
.flow-section { display: grid; gap: 12px; min-width: 0; padding-top: 16px; border-top: 1px solid var(--border); }
.flow-section-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.flow-section-heading h3, .flow-migration h3 { margin: 0; font-size: .95rem; font-weight: 600; }
.flow-section-heading p, .flow-migration p { margin: 4px 0 0; color: var(--muted-foreground); font-size: .78rem; line-height: 1.5; }
.flow-switch-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
.flow-switch-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-width: 0; padding: 12px; border: 1px solid var(--border); border-radius: var(--radius-lg); }
.flow-switch-row > div { display: grid; gap: 3px; min-width: 0; }
.flow-switch-row strong { font-size: .85rem; }
.flow-switch-row span { color: var(--muted-foreground); font-size: .72rem; line-height: 1.4; }
.flow-state-table { display: grid; overflow: hidden; border: 1px solid var(--border); border-radius: var(--radius-lg); }
.flow-state-row { display: grid; grid-template-columns: minmax(150px, 1fr) repeat(3, minmax(80px, 110px)); align-items: center; gap: 10px; padding: 8px 12px; border-top: 1px solid var(--border); font-size: .8rem; }
.flow-state-row:first-child { border-top: 0; }
.flow-state-head { color: var(--muted-foreground); background: var(--muted); font-size: .72rem; }
.flow-advanced { padding: 0; border: 1px solid var(--border); border-radius: var(--radius-lg); }
.flow-advanced summary { cursor: pointer; padding: 11px 12px; font-size: .85rem; font-weight: 600; }
.flow-parameter-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; padding: 0 12px 12px; }
.flow-empty-rules { display: flex; align-items: center; justify-content: center; gap: 10px; min-height: 100px; padding: 16px; border: 1px dashed var(--border); border-radius: var(--radius-lg); color: var(--muted-foreground); text-align: center; font-size: .82rem; }
.flow-empty-rules svg { flex: 0 0 auto; width: 20px; height: 20px; }
.flow-validation-list { display: grid; gap: 4px; margin: 0; padding-left: 18px; }
.flow-migration { padding: 14px; border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--muted); }
@media (max-width: 1000px) {
  .flow-summary-grid, .flow-switch-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .flow-parameter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 640px) {
  .flow-summary-grid, .flow-switch-grid, .flow-parameter-grid { grid-template-columns: minmax(0, 1fr); }
  .flow-state-row { grid-template-columns: minmax(100px, 1fr) repeat(3, minmax(54px, 70px)); }
  .flow-section-heading { flex-direction: column; }
}
</style>
