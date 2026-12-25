<script setup lang="ts">
import ProxyInput from '@/features/proxies/ProxyInput.vue'
import type { Component } from 'vue'
import { computed, defineAsyncComponent, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useConfirmDialog } from '@/shared/ui/confirm-dialog'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldTitle,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import UpstreamWeightField from '@/features/upstreams/components/UpstreamWeightField.vue'
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from '@/components/ui/input-group'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import {
  Activity,
  BarChart3,
  Bot,
  Cloud,
  Code2,
  Download,
  Eye,
  KeyRound,
  List,
  MoreHorizontal,
  Network,
  PauseCircle,
  Pencil,
  Plus,
  RefreshCw,
  ReceiptText,
  Search,
  Sparkles,
  Trash2,
  X,
} from '@lucide/vue'

import {
  discoverUpstreamModels,
  getUpstreamUsage,
  listUpstreamSections,
  replaceUpstreamSection,
  updateUpstreamAnnotation,
  upstreamSectionNames,
  validUpstreamWeight,
  type DiscoveredUpstreamModel,
  type UpstreamAnnotation,
  type UpstreamItem,
  type UpstreamSection,
  type UpstreamUsageResponse,
  type UpstreamUsageRow,
} from '@/features/upstreams/api/upstreamApi'
import {
  getAccessResources,
  listResourceTags,
  updateResourceTagUpstreams,
  type AccessResourceTag,
  type AccessUpstreamOption,
} from '@/features/access/api/accessApi'
import { regularAccessTags } from '@/features/access/accessTags'
import { hasPermission, PERMISSIONS } from '@/features/auth/permissions'
import { useCurrentUser } from '@/features/auth/state/currentUser'
import { useI18n } from '@/shared/i18n'
import DateTimeRangePicker from '@/shared/ui/DateTimeRangePicker.vue'
import FilterCombobox from '@/shared/ui/FilterCombobox.vue'
import HealthStatusBar from '@/shared/ui/HealthStatusBar.vue'
import MoneyAmount from '@/shared/ui/MoneyAmount.vue'
import type { HealthStatusBucket } from '@/shared/types/api'
import { beijingDayRange, clampDateRangeToNow, formatCompact, formatDateTime, formatInteger, formatLocalDateTimeParam, formatUsd } from '@/shared/utils/format'

interface SectionDefinition {
  name: UpstreamSection
  label: string
  description: string
  icon: Component
}

interface UpstreamTableRow {
  key: string
  section: UpstreamSection
  index: number
  item: UpstreamItem
}

type QuickRange = 'today' | 'yesterday' | 'last24h' | 'last3d' | 'last7d' | 'last30d'

interface HeaderFormRow {
  key: string
  value: string
}

interface ModelFormRow {
  name: string
  alias: string
  displayName: string
  raw?: UpstreamItem
}

interface APIKeyFormRow {
  apiKey: string
  credentialId: string
  proxyUrl: string
  weight: number | null
  raw?: UpstreamItem
  resourceTagIds: number[]
  tagMappingLocked: boolean
  originalTagKey: string
}

interface UpstreamTagIdentity {
  credentialId: string
  fingerprint: string
  key: string
}

type UpstreamTagChange = {
  original: UpstreamTagIdentity | null
  next: UpstreamTagIdentity | null
  desiredTagIds: number[] | null
}

interface UpstreamForm {
  displayName: string
  remark: string
  credentialId: string
  connectionPool: string
  name: string
  apiKey: string
  baseUrl: string
  proxyUrl: string
  prefix: string
  priority: number | null
  weight: number | null
  disabled: boolean
  websockets: boolean
  httpToWebsockets: boolean
  disableImageGeneration: string
  disableCooling: boolean
  headers: HeaderFormRow[]
  models: ModelFormRow[]
  excludedModels: string
  apiKeyEntries: APIKeyFormRow[]
  cloakMode: string | null
  cloakStrict: boolean
  cloakCacheUserId: boolean
  cloakSensitiveWords: string
  experimentalCCHSigning: boolean
  resourceTagIds: number[]
  tagMappingLocked: boolean
  originalTagIdentity: UpstreamTagIdentity | null
}

type DrawerMode = 'detail' | 'edit' | 'create'
type UpstreamBulkAction = 'enable' | 'disable' | 'delete'
type UpstreamCollectionState = Awaited<ReturnType<typeof listUpstreamSections>>

const message = toast
const router = useRouter()
const { currentUser } = useCurrentUser()
const UpstreamUsageDetail = defineAsyncComponent(() => import('@/features/upstreams/components/UpstreamUsageDetail.vue'))
const dialog = useConfirmDialog()
const { errorText, t } = useI18n()
const isLoading = ref(false)
const isSaving = ref(false)
const mutatingKey = ref('')
const loadError = ref('')
const apiVersion = ref(0)
const configRevision = ref('')
const usageSourceKeys = ref<Partial<Record<UpstreamSection, string[][]>>>({})
const recentRequests = ref<Partial<Record<UpstreamSection, HealthStatusBucket[][]>>>({})
const usageResponse = ref<UpstreamUsageResponse | null>(null)
const usageLoading = ref(false)
const usageError = ref('')
const dateRange = ref<[number, number]>(clampDateRangeToNow(beijingDayRange()))
const activeQuickRange = ref<QuickRange | null>('today')
const activeSection = ref<UpstreamSection>('gemini-api-key')
const searchText = ref('')
const typeFilter = ref<UpstreamSection | null>(null)
const selectedUpstreamKeys = ref<string[]>([])
const bulkAction = ref<UpstreamBulkAction | null>(null)
const drawerOpen = ref(false)
const drawerMode = ref<DrawerMode>('detail')
const editingIndex = ref(-1)
const selectedItem = ref<UpstreamItem | null>(null)
const modelDiscoveryOpen = ref(false)
const isDiscoveringModels = ref(false)
const modelDiscoveryError = ref('')
const modelDiscoverySearch = ref('')
const discoveredModels = ref<DiscoveredUpstreamModel[]>([])
const selectedDiscoveredModelNames = ref<string[]>([])
const createTypeOpen = ref(false)
const sections = reactive<Record<UpstreamSection, UpstreamItem[]>>({
  'interactions-api-key': [],
  'meta-api-key': [],
  'gemini-api-key': [],
  'codex-api-key': [],
  'xai-api-key': [],
  'claude-api-key': [],
  'vertex-api-key': [],
  'openai-compatibility': [],
})
const resourceTags = ref<AccessResourceTag[]>([])
const accessUpstreams = ref<AccessUpstreamOption[]>([])
const tagMembershipsLoaded = ref(false)
const tagNamesByCredential = ref<Record<string, string[]>>({})
const editorOriginalTagIdentities = ref<Array<{ identity: UpstreamTagIdentity; locked: boolean }>>([])
const form = reactive<UpstreamForm>(emptyForm())
const focusedSecretField = ref<string | null>(null)
let usageSequence = 0

const sectionDefinitions = computed<SectionDefinition[]>(() => [
  { name: 'gemini-api-key', label: 'Gemini', description: t('Gemini API 密钥', 'Gemini API keys'), icon: Sparkles },
  { name: 'interactions-api-key', label: 'Interactions', description: t('Google Interactions 上游', 'Google Interactions upstreams'), icon: Sparkles },
  { name: 'meta-api-key', label: 'Meta', description: t('Meta 上游', 'Meta upstreams'), icon: Bot },
  { name: 'codex-api-key', label: 'Codex', description: t('Codex 上游', 'Codex upstreams'), icon: Code2 },
  { name: 'xai-api-key', label: 'xAI', description: t('xAI 上游', 'xAI upstreams'), icon: KeyRound },
  { name: 'claude-api-key', label: 'Claude', description: t('Claude API 密钥', 'Claude API keys'), icon: Bot },
  { name: 'vertex-api-key', label: 'Vertex', description: t('Vertex API 密钥', 'Vertex API keys'), icon: Cloud },
  {
    name: 'openai-compatibility',
    label: t('OpenAI 兼容', 'OpenAI Compatible'),
    description: t('OpenAI 兼容提供商', 'OpenAI-compatible providers'),
    icon: Network,
  },
])
const typeFilterOptions = computed(() =>
  sectionDefinitions.value.map((definition) => ({
    label: definition.label,
    value: definition.name,
  })),
)

const activeDefinition = computed(
  () => sectionDefinitions.value.find((definition) => definition.name === activeSection.value) ?? sectionDefinitions.value[0],
)
const isOpenAISection = computed(() => activeSection.value === 'openai-compatibility')
const isClaudeSection = computed(() => activeSection.value === 'claude-api-key')
const canDiscoverModels = computed(() => !['vertex-api-key', 'interactions-api-key', 'meta-api-key'].includes(activeSection.value))
const canManageUpstreams = computed(() => hasPermission(currentUser.value, PERMISSIONS.upstreamsManage))
const totalResources = computed(() => upstreamSectionNames.reduce((total, name) => total + sections[name].length, 0))
const canViewUsageInsights = computed(() => hasPermission(currentUser.value, PERMISSIONS.insightsUsageRead))
const canViewBillingInsights = computed(() => hasPermission(currentUser.value, PERMISSIONS.insightsBillingRead))
const canViewRecordInsights = computed(() => hasPermission(currentUser.value, PERMISSIONS.insightsRecordsRead))
const hasInsightShortcuts = computed(() => canViewUsageInsights.value || canViewBillingInsights.value || canViewRecordInsights.value)
const existingModelNameSet = computed(() => new Set(
  form.models.map((model) => model.name.trim().toLowerCase()).filter(Boolean),
))
const filteredDiscoveredModels = computed(() => {
  const query = modelDiscoverySearch.value.trim().toLowerCase()
  if (!query) return discoveredModels.value
  return discoveredModels.value.filter((model) => (
    `${model.name} ${model.alias ?? ''} ${model.display_name ?? ''}`.toLowerCase().includes(query)
  ))
})
const selectableDiscoveredModels = computed(() => filteredDiscoveredModels.value.filter(
  (model) => !existingModelNameSet.value.has(model.name.trim().toLowerCase()),
))
const discoveredSelectionState = computed<boolean | 'indeterminate'>(() => {
  if (selectableDiscoveredModels.value.length === 0) return false
  const selected = new Set(selectedDiscoveredModelNames.value)
  const count = selectableDiscoveredModels.value.filter((model) => selected.has(model.name)).length
  if (count === 0) return false
  return count === selectableDiscoveredModels.value.length ? true : 'indeterminate'
})
const activeResources = computed(() =>
  upstreamSectionNames.reduce(
    (total, name) => total + sections[name].filter((item) => !upstreamDisabled(name, item)).length,
    0,
  ),
)
const disabledResources = computed(() => Math.max(0, totalResources.value - activeResources.value))
const normalizedSearch = computed(() => searchText.value.trim().toLowerCase())
const activeFilterCount = computed(() =>
  Number(normalizedSearch.value.length > 0) + Number(typeFilter.value !== null),
)
const allUpstreamRows = computed<UpstreamTableRow[]>(() =>
  upstreamSectionNames.flatMap((section) =>
    sections[section].map((item, index) => ({ key: upstreamRowKey(section, item, index), section, index, item })),
  ),
)
const filteredRows = computed<UpstreamTableRow[]>(() =>
  allUpstreamRows.value.filter((row) => (
    (typeFilter.value === null || row.section === typeFilter.value) &&
    upstreamSearchText(row.item).includes(normalizedSearch.value)
  )),
)
const isBulkOperationRunning = computed(() => bulkAction.value !== null)
const isUpstreamMutationRunning = computed(() =>
  isSaving.value || isLoading.value || isBulkOperationRunning.value || Boolean(mutatingKey.value),
)
const selectableFilteredRows = computed(() =>
  filteredRows.value.filter(() => !isUpstreamMutationRunning.value),
)
const filteredSelectedCount = computed(() => {
  const selected = new Set(selectedUpstreamKeys.value)
  return selectableFilteredRows.value.filter((row) => selected.has(row.key)).length
})
const filteredSelectionState = computed<boolean | 'indeterminate'>(() => {
  if (selectableFilteredRows.value.length === 0 || filteredSelectedCount.value === 0) return false
  return filteredSelectedCount.value === selectableFilteredRows.value.length ? true : 'indeterminate'
})
const selectedUpstreamRows = computed(() => {
  const selected = new Set(selectedUpstreamKeys.value)
  return filteredRows.value.filter((row) => selected.has(row.key))
})
const selectedDisabledUpstreamRows = computed(() =>
  selectedUpstreamRows.value.filter((row) => upstreamDisabled(row.section, row.item)),
)
const selectedEnabledUpstreamRows = computed(() =>
  selectedUpstreamRows.value.filter((row) => !upstreamDisabled(row.section, row.item)),
)
const selectedUpstreamCount = computed(() => selectedUpstreamRows.value.length)
const canBulkDeleteUpstreams = computed(() =>
  selectedUpstreamCount.value > 0 && !isBulkOperationRunning.value,
)
const canBulkEnableUpstreams = computed(() =>
  selectedDisabledUpstreamRows.value.length > 0 && !isBulkOperationRunning.value,
)
const canBulkDisableUpstreams = computed(() =>
  selectedEnabledUpstreamRows.value.length > 0 && !isBulkOperationRunning.value,
)
const quickRanges = computed<Array<{ key: QuickRange, label: string }>>(() => [
  { key: 'today', label: t('今日', 'Today') },
  { key: 'yesterday', label: t('昨日', 'Yesterday') },
  { key: 'last24h', label: t('近 24 小时', 'Last 24 hours') },
  { key: 'last3d', label: t('近 3 日', 'Last 3 days') },
  { key: 'last7d', label: t('近 7 日', 'Last 7 days') },
  { key: 'last30d', label: t('近 30 日', 'Last 30 days') },
])
const usageRevisionMatches = computed(() => (
  usageResponse.value !== null && usageResponse.value.revision === configRevision.value
))
const selectedUsage = computed<UpstreamUsageRow | null>(() => {
  if (!usageRevisionMatches.value || editingIndex.value < 0) return null
  return usageResponse.value?.sections[activeSection.value]?.[editingIndex.value] ?? null
})

const drawerTitle = computed(() => {
  const provider = activeDefinition.value?.label ?? ''
  if (drawerMode.value === 'create') return t(`新建 ${provider} 上游`, `New ${provider} upstream`)
  if (drawerMode.value === 'edit') return t(`编辑 ${provider} 上游`, `Edit ${provider} upstream`)
  return t(`${provider} 上游详情`, `${provider} upstream details`)
})

const drawerContentClass = computed(() => cn(
  'overflow-hidden data-[side=right]:w-full',
  drawerMode.value === 'detail'
    ? 'data-[side=right]:sm:max-w-[560px]'
    : 'data-[side=right]:sm:max-w-[720px]',
))

function emptyForm(): UpstreamForm {
  return {
    credentialId: '',
    displayName: '',
    remark: '',
    connectionPool: '',
    name: '',
    apiKey: '',
    baseUrl: '',
    proxyUrl: '',
    prefix: '',
    priority: null,
    weight: null,
    disabled: false,
    websockets: false,
    httpToWebsockets: false,
    disableImageGeneration: '',
    disableCooling: false,
    headers: [],
    models: [],
    excludedModels: '',
    apiKeyEntries: [],
    cloakMode: null,
    cloakStrict: false,
    cloakCacheUserId: false,
    cloakSensitiveWords: '',
    experimentalCCHSigning: false,
    resourceTagIds: [],
    tagMappingLocked: false,
    originalTagIdentity: null,
  }
}

function replaceForm(next: UpstreamForm) {
  Object.assign(form, next)
}

function readString(item: UpstreamItem, key: string): string {
  const value = item[key]
  return typeof value === 'string' ? value.trim() : ''
}

function readNumber(item: UpstreamItem, key: string): number | null {
  const value = item[key]
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return parsed
  }
  return null
}

function readDisableImageGeneration(item: UpstreamItem): string {
  const value = item['disable-image-generation']
  if (typeof value === 'boolean') return String(value)
  return value === 'chat' || value === 'passthrough' ? value : ''
}

function readObject(value: unknown): UpstreamItem | null {
  return value !== null && typeof value === 'object' && !Array.isArray(value) ? (value as UpstreamItem) : null
}

function readObjectArray(item: UpstreamItem, key: string): UpstreamItem[] {
  const value = item[key]
  return Array.isArray(value) ? value.map(readObject).filter((entry): entry is UpstreamItem => entry !== null) : []
}

function stringArray(item: UpstreamItem, key: string): string[] {
  const value = item[key]
  return Array.isArray(value) ? value.map((entry) => String(entry).trim()).filter(Boolean) : []
}

function primaryAPIKey(section: UpstreamSection, item: UpstreamItem): string {
  if (section === 'openai-compatibility') {
    return readString(readObjectArray(item, 'api-key-entries')[0] ?? {}, 'api-key')
  }
  return readString(item, 'api-key')
}

function maskSecret(secret: string): string {
  if (!secret) return '-'
  if (secret.length > 8) return `${secret.slice(0, 4)}···${secret.slice(-4)}`
  if (secret.length > 4) return `${secret.slice(0, 2)}···${secret.slice(-2)}`
  if (secret.length > 2) return `${secret.slice(0, 1)}···${secret.slice(-1)}`
  return secret
}

function secretFieldValue(field: string, secret: string): string {
  return focusedSecretField.value === field || !secret ? secret : maskSecret(secret)
}

function focusSecretField(field: string, secret: string, event: FocusEvent) {
  focusedSecretField.value = field
  const input = event.currentTarget as HTMLInputElement | null
  if (input) {
    input.value = secret
    input.select()
  }
}

function clearFocusedSecretField(field: string) {
  if (focusedSecretField.value === field) focusedSecretField.value = null
}

function removeAPIKeyEntry(index: number) {
  form.apiKeyEntries.splice(index, 1)
  focusedSecretField.value = null
}

function upstreamRowKey(section: UpstreamSection, item: UpstreamItem, index: number): string {
  const reference = upstreamV8Reference(item)
  if (reference) return `${section}:v8:${reference.group}:${reference.key}`
  const credentialID = readString(item, 'credential-id')
  if (credentialID) return `${section}:credential:${credentialID}`
  return `${section}:index:${index}`
}

function annotationOf(item: UpstreamItem): UpstreamAnnotation {
  const data = readObject(item._helper) ?? {}
  return { display_name: readString(data, 'display_name'), remark: readString(data, 'remark') }
}

function upstreamTitle(section: UpstreamSection, item: UpstreamItem, index: number): string {
  const label = annotationOf(item).display_name
  if (label) return label
  if (section === 'openai-compatibility') return readString(item, 'name') || t(`提供商 #${index + 1}`, `Provider #${index + 1}`)
  return readString(item, 'prefix') || t(`配置 #${index + 1}`, `Config #${index + 1}`)
}

function upstreamDisabled(section: UpstreamSection, item: UpstreamItem): boolean {
  if (section === 'openai-compatibility') return item.disabled === true
  return stringArray(item, 'excluded-models').includes('*')
}

function setUpstreamEnabled(section: UpstreamSection, item: UpstreamItem, enabled: boolean): UpstreamItem {
  const next = { ...item }
  if (section === 'openai-compatibility') {
    next.disabled = !enabled
    return next
  }
  const excluded = stringArray(next, 'excluded-models').filter((model) => model !== '*')
  if (!enabled) excluded.unshift('*')
  if (excluded.length > 0) next['excluded-models'] = excluded
  else delete next['excluded-models']
  return next
}

function modelCount(item: UpstreamItem): number {
  return readObjectArray(item, 'models').length
}

function headerCount(item: UpstreamItem): number {
  return Object.keys(readObject(item.headers) ?? {}).length
}

function upstreamSearchText(item: UpstreamItem): string {
  const entries = readObjectArray(item, 'api-key-entries')
  return [
    annotationOf(item).display_name,
    annotationOf(item).remark,
    readString(item, 'name'),
    readString(item, 'api-key'),
    readString(item, 'base-url'),
    readString(item, 'proxy-url'),
    readString(item, 'prefix'),
    ...entries.flatMap((entry) => [readString(entry, 'api-key'), readString(entry, 'proxy-url')]),
  ]
    .join('\n')
    .toLowerCase()
}

function usageForRow(row: UpstreamTableRow): UpstreamUsageRow | null {
  if (!usageRevisionMatches.value) return null
  return usageResponse.value?.sections[row.section]?.[row.index] ?? null
}

function healthForRow(row: UpstreamTableRow): HealthStatusBucket[] {
  return recentRequests.value[row.section]?.[row.index] ?? []
}

function sourceKeysForRow(row: UpstreamTableRow): string[] {
  const configured = usageSourceKeys.value[row.section]?.[row.index]
  if (Array.isArray(configured) && configured.length) {
    return configured.filter((key): key is string => typeof key === 'string' && key.length > 0)
  }
  const usage = usageForRow(row)
  if (Array.isArray(usage?.source_keys) && usage.source_keys.length) {
    return usage.source_keys.filter((key): key is string => typeof key === 'string' && key.length > 0)
  }
  return usage?.source_key ? [usage.source_key] : []
}

function openInsightShortcut(path: '/admin/usage' | '/admin/billing' | '/admin/records', row: UpstreamTableRow) {
  const query: Record<string, string> = {}
  const sourceKeys = sourceKeysForRow(row)
  if (sourceKeys.length) {
    query.source_key = sourceKeys.join(',')
    query.source_label = upstreamTitle(row.section, row.item, row.index)
  }
  void router.push({ path, query })
}

function formatUsageRangeLabel(): string {
  const start = formatDateTime(dateRange.value[0]).slice(0, 16)
  const end = formatDateTime(dateRange.value[1]).slice(0, 16)
  return `${start} — ${end}`
}

function buildQuickRange(value: QuickRange): [number, number] {
  const now = Date.now()
  if (value === 'today') return [beijingDayRange(0, now)[0], now]
  if (value === 'yesterday') return beijingDayRange(-1, now)
  const days = { last24h: 1, last3d: 3, last7d: 7, last30d: 30 }[value]
  return [now - days * 86_400_000, now]
}

function invalidateUsage() {
  usageSequence += 1
  usageLoading.value = false
  usageResponse.value = null
  usageError.value = ''
}

async function loadUsage() {
  const sequence = ++usageSequence
  const expectedRevision = configRevision.value
  const start = formatLocalDateTimeParam(dateRange.value[0])
  const end = formatLocalDateTimeParam(dateRange.value[1])
  usageLoading.value = true
  usageError.value = ''
  usageResponse.value = null
  try {
    const next = await getUpstreamUsage(start, end)
    if (sequence !== usageSequence) return
    if (expectedRevision !== configRevision.value || next.revision !== configRevision.value) {
      usageError.value = t('上游配置已更新，请刷新用量', 'Upstream configuration changed; refresh usage')
      return
    }
    usageResponse.value = next
  } catch (error) {
    if (sequence !== usageSequence) return
    usageError.value = errorText(error, '上游用量加载失败', 'Failed to load upstream usage')
  } finally {
    if (sequence === usageSequence) usageLoading.value = false
  }
}

function selectQuickRange(value: unknown) {
  if (typeof value !== 'string' || !quickRanges.value.some((item) => item.key === value)) return
  activeQuickRange.value = value as QuickRange
  dateRange.value = buildQuickRange(value as QuickRange)
  void loadUsage()
}

function setCustomRange(value: [number, number] | null) {
  if (!value) return
  activeQuickRange.value = null
  dateRange.value = clampDateRangeToNow(value)
  void loadUsage()
}

function applyUpstreamState(next: UpstreamCollectionState) {
  const previousRevision = configRevision.value
  for (const name of upstreamSectionNames) sections[name] = next.sections[name]
  usageSourceKeys.value = next.usageSourceKeys
  recentRequests.value = next.recentRequests
  apiVersion.value = next.apiVersion
  configRevision.value = next.revision
  if (previousRevision !== next.revision) invalidateUsage()
  const availableKeys = new Set(allUpstreamRows.value.map((row) => row.key))
  selectedUpstreamKeys.value = selectedUpstreamKeys.value.filter((key) => availableKeys.has(key))
}

function sectionDefinitionFor(section: UpstreamSection): SectionDefinition {
  return sectionDefinitions.value.find((definition) => definition.name === section) ?? sectionDefinitions.value[0]!
}

function setUpstreamTypeFilter(value: unknown) {
  typeFilter.value = typeof value === 'string' && upstreamSectionNames.includes(value as UpstreamSection)
    ? value as UpstreamSection
    : null
}

function isUpstreamSelected(row: UpstreamTableRow): boolean {
  return selectedUpstreamKeys.value.includes(row.key)
}

function setUpstreamSelected(row: UpstreamTableRow, selected: boolean | 'indeterminate') {
  const keys = new Set(selectedUpstreamKeys.value)
  if (selected === true) keys.add(row.key)
  else keys.delete(row.key)
  selectedUpstreamKeys.value = [...keys]
}

function setAllFilteredUpstreams(selected: boolean | 'indeterminate') {
  const keys = new Set(selectedUpstreamKeys.value)
  for (const row of selectableFilteredRows.value) {
    if (selected === true) keys.add(row.key)
    else keys.delete(row.key)
  }
  selectedUpstreamKeys.value = [...keys]
}

watch([searchText, typeFilter], () => {
  selectedUpstreamKeys.value = []
})

function openCreateTypeDialog() {
  if (!canManageUpstreams.value || isUpstreamMutationRunning.value) return
  createTypeOpen.value = true
}

function createUpstreamOfType(section: UpstreamSection) {
  if (!canManageUpstreams.value || isUpstreamMutationRunning.value) return
  createTypeOpen.value = false
  activeSection.value = section
  void openEditor()
}

async function loadUpstreams(showSuccess = false) {
  isLoading.value = true
  loadError.value = ''
  try {
    const next = await listUpstreamSections()
    applyUpstreamState(next)
    if (showSuccess) message.success(t('上游配置已刷新', 'Upstream configurations refreshed'))
  } catch (error) {
    loadError.value = errorText(error, '加载上游配置失败', 'Failed to load upstream configurations')
  } finally {
    isLoading.value = false
  }
}

async function loadAll(showSuccess = false) {
  await loadUpstreams(showSuccess)
  if (activeQuickRange.value) dateRange.value = buildQuickRange(activeQuickRange.value)
  if (!loadError.value) await loadUsage()
}

async function reloadAfterMutation() {
  invalidateUsage()
  await loadUpstreams()
  if (!loadError.value) await loadUsage()
}

function regularResourceTags(items: AccessResourceTag[]): AccessResourceTag[] {
  return regularAccessTags(items).filter((tag) => tag.id > 0)
}

function normalizedStringList(values: string[]): string[] {
  const seen = new Set<string>()
  const result: string[] = []
  for (const value of values) {
    const trimmed = value.trim()
    const key = trimmed.toLowerCase()
    if (!trimmed || seen.has(key)) continue
    seen.add(key)
    result.push(trimmed)
  }
  return result.sort((left, right) => left.toLowerCase().localeCompare(right.toLowerCase()) || left.localeCompare(right))
}

function normalizedLowercaseList(values: string[]): string[] {
  return normalizedStringList(values).map((value) => value.toLowerCase())
}

function sameStringSet(left: string[], right: string[]): boolean {
  const normalizedLeft = normalizedLowercaseList(left)
  const normalizedRight = normalizedLowercaseList(right)
  return normalizedLeft.length === normalizedRight.length && normalizedLeft.every((value, index) => value === normalizedRight[index])
}

function uniqueTagIDs(ids: number[]): number[] {
  return [...new Set(ids.filter((id) => Number.isSafeInteger(id) && id > 0))].sort((left, right) => left - right)
}

function toggleUpstreamTagID(target: number[], tagID: number, checked: boolean | 'indeterminate') {
  if (checked === true) {
    if (!target.includes(tagID)) target.push(tagID)
  } else {
    const index = target.indexOf(tagID)
    if (index >= 0) target.splice(index, 1)
  }
}

function upstreamV8Reference(item: UpstreamItem): { group: number; key: number } | null {
  const metadata = readObject(item._cpa_v8)
  if (!metadata) return null
  const group = readNumber(metadata, 'group')
  const key = readNumber(metadata, 'key')
  if (group === null || key === null || !Number.isSafeInteger(group) || !Number.isSafeInteger(key) || group < 0) return null
  return { group, key }
}

function accessUpstreamKeyForDisplay(
  section: UpstreamSection,
  groupIndex: number | null,
  keyIndex: number | null,
  credentialID: string,
): string {
  if (groupIndex !== null && keyIndex !== null) {
    const exact = accessUpstreams.value.find((item) => (
      item.section === section && item.group_index === groupIndex && item.key_index === keyIndex
    ))
    if (exact?.key) return exact.key.trim().toLowerCase()
  }
  const normalizedCredentialID = credentialID.trim().toLowerCase()
  if (normalizedCredentialID) {
    const matches = accessUpstreams.value.filter((item) => (
      item.section === section && item.credential_id.trim().toLowerCase() === normalizedCredentialID
    ))
    if (matches.length === 1 && matches[0]?.key) return matches[0].key.trim().toLowerCase()
  }
  return normalizedCredentialID
}

async function loadTagMemberships(): Promise<boolean> {
  const [tagResult, resourceResult] = await Promise.allSettled([listResourceTags(), getAccessResources()])
  if (tagResult.status !== 'fulfilled') {
    resourceTags.value = []
    accessUpstreams.value = []
    tagNamesByCredential.value = {}
    tagMembershipsLoaded.value = false
    return false
  }
  const items = Array.isArray(tagResult.value.items) ? tagResult.value.items : []
  resourceTags.value = regularResourceTags(items)
  accessUpstreams.value = resourceResult.status === 'fulfilled' && Array.isArray(resourceResult.value.upstreams)
    ? resourceResult.value.upstreams
    : []
  const next: Record<string, string[]> = {}
  for (const tag of resourceTags.value) {
    for (const upstream of tag.upstreams ?? []) {
      for (const candidate of [upstream.credential_id, upstream.key]) {
        const key = candidate.trim().toLowerCase()
        if (!key) continue
        const names = next[key] ?? []
        if (!names.includes(tag.name)) names.push(tag.name)
        next[key] = names
      }
    }
  }
  tagNamesByCredential.value = next
  tagMembershipsLoaded.value = true
  return true
}

function upstreamTagNames(section: UpstreamSection, item: UpstreamItem): string[] {
  const metadata = upstreamV8Reference(item)
  const entries = section === 'openai-compatibility' ? readObjectArray(item, 'api-key-entries') : [item]
  const names = new Set<string>()
  entries.forEach((entry, index) => {
    const credentialID = readString(entry, 'credential-id')
    const key = accessUpstreamKeyForDisplay(
      section,
      metadata?.group ?? null,
      section === 'openai-compatibility' ? index : (metadata?.key ?? null),
      credentialID,
    )
    if (!key) return
    for (const name of tagNamesByCredential.value[key] ?? []) names.add(name)
  })
  return [...names]
}

async function upstreamFingerprint(section: UpstreamSection, baseURL: string, apiKey: string): Promise<string> {
  const normalizedKey = apiKey.trim()
  if (!normalizedKey) return ''
  const subtle = globalThis.crypto?.subtle
  if (!subtle) return ''
  try {
    const bytes = new TextEncoder().encode(`${section}\0${baseURL.trim()}\0${normalizedKey}`)
    const digest = await subtle.digest('SHA-256', bytes)
    return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('')
  } catch {
    return ''
  }
}

async function upstreamTagIdentity(
  section: UpstreamSection,
  baseURL: string,
  apiKey: string,
  credentialID: string,
): Promise<UpstreamTagIdentity | null> {
  const normalizedCredentialID = credentialID.trim().toLowerCase()
  const fingerprint = await upstreamFingerprint(section, baseURL, apiKey)
  if (!normalizedCredentialID && !fingerprint) return null
  return {
    credentialId: normalizedCredentialID,
    fingerprint,
    key: normalizedCredentialID || `fp:${fingerprint}`,
  }
}

function upstreamRefMatchesIdentity(
  ref: AccessResourceTag['upstreams'][number],
  identity: UpstreamTagIdentity,
): boolean {
  if (identity.credentialId) {
    return ref.credential_id.trim().toLowerCase() === identity.credentialId ||
      ref.key.trim().toLowerCase() === identity.key
  }
  if (!identity.fingerprint) return false
  return ref.fingerprint.trim().toLowerCase() === identity.fingerprint ||
    ref.key.trim().toLowerCase() === identity.key
}

function tagContainsUpstreamIdentity(tag: AccessResourceTag, identity: UpstreamTagIdentity): boolean {
  return tag.upstreams.some((ref) => upstreamRefMatchesIdentity(ref, identity))
}

function resourceTagIDsForIdentity(identity: UpstreamTagIdentity): number[] {
  return resourceTags.value
    .filter((tag) => tagContainsUpstreamIdentity(tag, identity))
    .map((tag) => tag.id)
    .sort((left, right) => left - right)
}

function buildUpstreamTagUpdates(changes: UpstreamTagChange[]): Array<{ tag: AccessResourceTag; upstreams: string[] }> {
  const updates: Array<{ tag: AccessResourceTag; upstreams: string[] }> = []
  for (const tag of resourceTags.value) {
    const currentKeys = normalizedLowercaseList(tag.upstreams.map((ref) => ref.key))
    const removedKeys = new Set<string>()
    for (const change of changes) {
      if (!change.original || change.desiredTagIds === null) continue
      for (const ref of tag.upstreams) {
        if (upstreamRefMatchesIdentity(ref, change.original) && ref.key.trim()) {
          removedKeys.add(ref.key.trim().toLowerCase())
        }
      }
    }
    const nextKeys = currentKeys.filter((key) => !removedKeys.has(key))
    for (const change of changes) {
      if (!change.next || change.desiredTagIds === null || !change.desiredTagIds.includes(tag.id)) continue
      nextKeys.push(change.next.key.trim().toLowerCase())
    }
    const normalizedNext = normalizedLowercaseList(nextKeys)
    if (!sameStringSet(currentKeys, normalizedNext)) {
      updates.push({ tag, upstreams: normalizedNext })
    }
  }
  return updates.sort((left, right) => left.tag.id - right.tag.id || left.tag.name.localeCompare(right.tag.name))
}

async function persistUpstreamResourceTags(updates: Array<{ tag: AccessResourceTag; upstreams: string[] }>) {
  const failures: Array<{ tag: AccessResourceTag; error: unknown }> = []
  const syncErrors: Array<{ tag: AccessResourceTag; message: string }> = []
  for (const update of updates) {
    try {
      const response = await updateResourceTagUpstreams(update.tag.id, normalizedLowercaseList(update.upstreams))
      if (response.sync.last_error) {
        syncErrors.push({ tag: update.tag, message: response.sync.last_error })
      }
    } catch (error) {
      failures.push({ tag: update.tag, error })
    }
  }
  return { failures, syncErrors }
}

function formFromItem(item: UpstreamItem): UpstreamForm {
  const cloak = readObject(item.cloak) ?? {}
  return {
    displayName: annotationOf(item).display_name,
    remark: annotationOf(item).remark,
    credentialId: readString(item, 'credential-id'),
    connectionPool: item['connection-pool'] ? JSON.stringify(item['connection-pool'], null, 2) : '',
    name: readString(item, 'name'),
    apiKey: readString(item, 'api-key'),
    baseUrl: readString(item, 'base-url'),
    proxyUrl: readString(item, 'proxy-url'),
    prefix: readString(item, 'prefix'),
    priority: readNumber(item, 'priority'),
    weight: readNumber(item, 'weight'),
    disabled: upstreamDisabled(activeSection.value, item),
    websockets: item.websockets === true,
    httpToWebsockets: item['http-to-websockets'] === true,
    disableImageGeneration: readDisableImageGeneration(item),
    disableCooling: item['disable-cooling'] === true,
    headers: Object.entries(readObject(item.headers) ?? {}).map(([key, value]) => ({ key, value: String(value) })),
    models: readObjectArray(item, 'models').map((model) => ({
      name: readString(model, 'name'),
      alias: readString(model, 'alias'),
      displayName: readString(model, 'display-name'),
      raw: model,
    })),
    excludedModels: stringArray(item, 'excluded-models').filter((model) => model !== '*').join('\n'),
    apiKeyEntries: readObjectArray(item, 'api-key-entries').map((entry) => ({
      credentialId: readString(entry, 'credential-id'),
      apiKey: readString(entry, 'api-key'),
      proxyUrl: readString(entry, 'proxy-url'),
      weight: readNumber(entry, 'weight'),
      raw: entry,
      resourceTagIds: [],
      tagMappingLocked: false,
      originalTagKey: '',
    })),
    cloakMode: readString(cloak, 'mode') || null,
    cloakStrict: cloak['strict-mode'] === true,
    cloakCacheUserId: cloak['cache-user-id'] === true,
    cloakSensitiveWords: stringArray(cloak, 'sensitive-words').join('\n'),
    experimentalCCHSigning: item['experimental-cch-signing'] === true,
    resourceTagIds: [],
    tagMappingLocked: false,
    originalTagIdentity: null,
  }
}

function openDetail(row: UpstreamTableRow) {
  activeSection.value = row.section
  selectedItem.value = row.item
  editingIndex.value = row.index
  drawerMode.value = 'detail'
  drawerOpen.value = true
}

async function openEditor(row?: UpstreamTableRow) {
  if (!canManageUpstreams.value) return
  focusedSecretField.value = null
  if (row) activeSection.value = row.section
  editingIndex.value = row?.index ?? -1
  selectedItem.value = row?.item ?? null
  replaceForm(row ? formFromItem(row.item) : emptyForm())
  if (isOpenAISection.value && form.apiKeyEntries.length === 0) addAPIKeyEntry()
  editorOriginalTagIdentities.value = []
  const tagsLoaded = await loadTagMemberships()
  if (row && activeSection.value === 'openai-compatibility') {
    const groupBaseURL = readString(row.item, 'base-url')
    const originalEntries = readObjectArray(row.item, 'api-key-entries')
    const identities = await Promise.all(originalEntries.map((entry) => upstreamTagIdentity(
      'openai-compatibility',
      readString(entry, 'base-url') || groupBaseURL,
      readString(entry, 'api-key'),
      readString(entry, 'credential-id'),
    )))
    const counts = new Map<string, number>()
    for (const identity of identities) {
      if (!identity) continue
      counts.set(identity.key, (counts.get(identity.key) ?? 0) + 1)
    }
    editorOriginalTagIdentities.value = identities.flatMap((identity) => (
      identity ? [{ identity, locked: !tagsLoaded || (counts.get(identity.key) ?? 0) > 1 }] : []
    ))
    form.apiKeyEntries.forEach((entry, index) => {
      const identity = identities[index] ?? null
      const duplicate = identity ? (counts.get(identity.key) ?? 0) > 1 : false
      entry.originalTagKey = identity?.key ?? ''
      entry.tagMappingLocked = entry.raw !== undefined && (!tagsLoaded || !identity || duplicate)
      entry.resourceTagIds = identity ? resourceTagIDsForIdentity(identity) : []
    })
  } else if (row) {
    const identity = await upstreamTagIdentity(
      activeSection.value,
      readString(row.item, 'base-url'),
      readString(row.item, 'api-key'),
      readString(row.item, 'credential-id'),
    )
    form.originalTagIdentity = identity
    form.tagMappingLocked = !tagsLoaded || !identity
    form.resourceTagIds = identity ? resourceTagIDsForIdentity(identity) : []
    editorOriginalTagIdentities.value = identity ? [{ identity, locked: form.tagMappingLocked }] : []
  } else {
    form.originalTagIdentity = null
    form.tagMappingLocked = false
    form.resourceTagIds = []
  }
  resetModelDiscovery()
  originalConfig = configFormSnapshot()
  drawerMode.value = row ? 'edit' : 'create'
  drawerOpen.value = true
}

function addHeader() {
  form.headers.push({ key: '', value: '' })
}

function addModel() {
  form.models.push({ name: '', alias: '', displayName: '' })
}

function addAPIKeyEntry() {
  form.apiKeyEntries.push({
    apiKey: '',
    proxyUrl: '',
    credentialId: '',
    weight: null,
    resourceTagIds: [],
    tagMappingLocked: false,
    originalTagKey: '',
  })
}

function resetModelDiscovery() {
  modelDiscoveryOpen.value = false
  isDiscoveringModels.value = false
  modelDiscoveryError.value = ''
  modelDiscoverySearch.value = ''
  discoveredModels.value = []
  selectedDiscoveredModelNames.value = []
}

function modelDiscoveryCredentials(): { apiKey: string, authIndex: string } {
  if (isOpenAISection.value) {
    const entry = form.apiKeyEntries.find((candidate) => (
      candidate.apiKey.trim() || readString(candidate.raw ?? {}, 'auth-index')
    ))
    return {
      apiKey: entry?.apiKey.trim() ?? '',
      authIndex: readString(entry?.raw ?? {}, 'auth-index'),
    }
  }
  return {
    apiKey: form.apiKey.trim(),
    authIndex: readString(selectedItem.value ?? {}, 'auth-index'),
  }
}

function modelDiscoveryHeaders(): Record<string, string> {
  const headers: Record<string, string> = {}
  for (const row of form.headers) {
    const name = row.key.trim()
    if (name) headers[name] = row.value.trim()
  }
  return headers
}

async function loadDiscoveredModels() {
  if (!canDiscoverModels.value || isDiscoveringModels.value) return
  isDiscoveringModels.value = true
  modelDiscoveryError.value = ''
  try {
    const credentials = modelDiscoveryCredentials()
    discoveredModels.value = await discoverUpstreamModels({
      section: activeSection.value,
      base_url: form.baseUrl.trim(),
      api_key: credentials.apiKey || undefined,
      auth_index: credentials.authIndex || undefined,
      headers: modelDiscoveryHeaders(),
    })
    selectedDiscoveredModelNames.value = []
  } catch (error) {
    modelDiscoveryError.value = errorText(error, '获取上游模型失败', 'Failed to fetch upstream models')
  } finally {
    isDiscoveringModels.value = false
  }
}

async function openModelDiscovery() {
  modelDiscoveryOpen.value = true
  modelDiscoverySearch.value = ''
  discoveredModels.value = []
  selectedDiscoveredModelNames.value = []
  await loadDiscoveredModels()
}

function setDiscoveredModelSelected(name: string, checked: unknown) {
  const selected = new Set(selectedDiscoveredModelNames.value)
  if (checked === true) selected.add(name)
  else selected.delete(name)
  selectedDiscoveredModelNames.value = [...selected]
}

function setAllDiscoveredModels(checked: unknown) {
  const selected = new Set(selectedDiscoveredModelNames.value)
  for (const model of selectableDiscoveredModels.value) {
    if (checked === true) selected.add(model.name)
    else selected.delete(model.name)
  }
  selectedDiscoveredModelNames.value = [...selected]
}

function applyDiscoveredModels() {
  const selected = new Set(selectedDiscoveredModelNames.value)
  const existing = new Set(existingModelNameSet.value)
  let added = 0
  for (const model of discoveredModels.value) {
    const name = model.name.trim()
    const key = name.toLowerCase()
    if (!name || !selected.has(model.name) || existing.has(key)) continue
    existing.add(key)
    form.models.push({
      name,
      alias: model.alias?.trim() ?? '',
      displayName: model.display_name?.trim() ?? '',
    })
    added++
  }
  if (added === 0) return
  modelDiscoveryOpen.value = false
  message.success(t(`已添加 ${added} 个模型`, `${added} models added`))
}

function setPriority(value: string | number) {
  if (value === '') {
    form.priority = null
    return
  }
  const parsed = Number(value)
  form.priority = Number.isFinite(parsed) ? Math.trunc(parsed) : null
}

function setCloakMode(value: unknown) {
  form.cloakMode = value === 'auto' || value === 'always' || value === 'never' ? value : null
}

function setDisableImageGeneration(value: unknown) {
  form.disableImageGeneration = value === 'true' || value === 'false' || value === 'chat' || value === 'passthrough'
    ? value
    : ''
}

function setOptionalString(target: UpstreamItem, key: string, value: string) {
  const normalized = value.trim()
  if (normalized) target[key] = normalized
  else delete target[key]
}

function formHeaders(): Record<string, string> | undefined {
  const result: Record<string, string> = {}
  for (const row of form.headers) {
    const key = row.key.trim()
    if (key) result[key] = row.value.trim()
  }
  return Object.keys(result).length > 0 ? result : undefined
}

function formModels(): UpstreamItem[] | undefined {
  const result = form.models
    .map((row) => {
      const name = row.name.trim()
      if (!name) return null
      const model: UpstreamItem = { ...(row.raw ?? {}), name }
      setOptionalString(model, 'alias', row.alias)
      setOptionalString(model, 'display-name', row.displayName)
      return model
    })
    .filter((model): model is UpstreamItem => model !== null)
  return result.length > 0 ? result : undefined
}

function lineValues(value: string): string[] {
  return [...new Set(value.split(/\r?\n/).map((entry) => entry.trim()).filter(Boolean))]
}

function retainUneditedV8Fields(payload: UpstreamItem): UpstreamItem {
  if (apiVersion.value !== 8 || !selectedItem.value) return payload
  const baseline = formFromItem(selectedItem.value)
  const fields: Record<string, (keyof UpstreamForm)[]> = {
    'credential-id': ['credentialId'],
    'connection-pool': ['connectionPool'],
    models: ['models'], headers: ['headers'], 'base-url': ['baseUrl'], prefix: ['prefix'],
    priority: ['priority'], 'disable-cooling': ['disableCooling'], name: ['name'],
    'api-key-entries': ['apiKeyEntries'], disabled: ['disabled'], 'api-key': ['apiKey'],
    'proxy-url': ['proxyUrl'], websockets: ['websockets'], 'http-to-websockets': ['httpToWebsockets'],
    'disable-image-generation': ['disableImageGeneration'], 'excluded-models': ['excludedModels', 'disabled'],
    cloak: ['cloakMode', 'cloakStrict', 'cloakCacheUserId', 'cloakSensitiveWords'],
    'experimental-cch-signing': ['experimentalCCHSigning'],
  }
  // The old form normalizes empty/false values when composing an entire row.
  // Do not turn an untouched inherited value into an explicit V8 key override.
  for (const [field, properties] of Object.entries(fields)) {
    if (properties.every(property => JSON.stringify(form[property]) === JSON.stringify(baseline[property]))) {
      if (Object.prototype.hasOwnProperty.call(selectedItem.value, field)) payload[field] = selectedItem.value[field]
      else delete payload[field]
    }
  }
  return payload
}

function applyKeyWeight(item: UpstreamItem, weight: number | null) {
  // Preserve an untouched null or omitted field; an explicit zero is not a default.
  if (weight === readNumber(item, 'weight')) return
  if (weight === null) delete item.weight
  else item.weight = weight
}

function buildPayload(): UpstreamItem | null {
  const keys = isOpenAISection.value ? form.apiKeyEntries : [form]
  if (keys.some(key => !validUpstreamWeight(key.weight))) {
    message.error(t('轮询权重必须是不超过 1000000 的整数', 'Routing weight must be an integer no greater than 1000000'))
    return null
  }
  const existing = selectedItem.value ? { ...selectedItem.value } : {}
  if (apiVersion.value === 8) {
    const text = form.connectionPool.trim()
    if (!text) delete existing['connection-pool']
    else {
      try {
        const pool: unknown = JSON.parse(text)
        if (!pool || typeof pool !== 'object' || Array.isArray(pool)) throw new Error('object required')
        existing['connection-pool'] = pool
      } catch {
        message.error(t('连接池配置必须是 JSON 对象', 'Connection pool configuration must be a JSON object'))
        return null
      }
    }
  }
  const models = formModels()
  const headers = formHeaders()
  if (models) existing.models = models
  else delete existing.models
  if (headers) existing.headers = headers
  else delete existing.headers
  setOptionalString(existing, 'base-url', form.baseUrl)
  setOptionalString(existing, 'prefix', form.prefix)
  if (form.priority === null) delete existing.priority
  else existing.priority = Math.trunc(form.priority)
  if (form.disableCooling) existing['disable-cooling'] = true
  else delete existing['disable-cooling']

  if (isOpenAISection.value) {
    const name = form.name.trim()
    const baseUrl = form.baseUrl.trim()
    const entries = form.apiKeyEntries
      .map((row) => {
        const apiKey = row.apiKey.trim()
        if (!apiKey) return null
        const entry: UpstreamItem = { ...(row.raw ?? {}), 'api-key': apiKey }
        applyKeyWeight(entry, row.weight)
        if (apiVersion.value === 8 && row.credentialId !== readString(row.raw ?? {}, 'credential-id')) {
          setOptionalString(entry, 'credential-id', row.credentialId)
        }
        if (apiVersion.value !== 8 || !row.raw || row.proxyUrl !== readString(row.raw, 'proxy-url')) {
          setOptionalString(entry, 'proxy-url', row.proxyUrl)
        }
        return entry
      })
      .filter((entry): entry is UpstreamItem => entry !== null)
    if (!name || !baseUrl || entries.length === 0) {
      message.error(t('请填写提供商名称、服务地址和至少一个 API 密钥', 'Enter a provider name, base URL, and at least one API key'))
      return null
    }
    existing.name = name
    existing['base-url'] = baseUrl
    existing['api-key-entries'] = entries
    existing.disabled = form.disabled
    return retainUneditedV8Fields(existing)
  }

  const apiKey = form.apiKey.trim()
  if (!apiKey) {
    message.error(t('请填写 API 密钥', 'Enter an API key'))
    return null
  }
  if ((activeSection.value === 'codex-api-key' || activeSection.value === 'xai-api-key') && !form.baseUrl.trim()) {
    message.error(t('请填写服务地址', 'Enter a base URL'))
    return null
  }
  existing['api-key'] = apiKey
  applyKeyWeight(existing, form.weight)
  if (apiVersion.value === 8) setOptionalString(existing, 'credential-id', form.credentialId)
  setOptionalString(existing, 'proxy-url', form.proxyUrl)
  if (form.websockets) existing.websockets = true
  else delete existing.websockets
  if (activeSection.value === 'codex-api-key' && apiVersion.value === 8) {
    if (form.httpToWebsockets) existing['http-to-websockets'] = true
    else delete existing['http-to-websockets']
    const imageMode = form.disableImageGeneration
    if (imageMode === 'true') existing['disable-image-generation'] = true
    else if (imageMode === 'false') existing['disable-image-generation'] = false
    else if (imageMode === 'chat' || imageMode === 'passthrough') existing['disable-image-generation'] = imageMode
    else delete existing['disable-image-generation']
  }
  const excluded = lineValues(form.excludedModels).filter((model) => model !== '*')
  if (form.disabled) excluded.unshift('*')
  if (excluded.length > 0) existing['excluded-models'] = excluded
  else delete existing['excluded-models']

  if (isClaudeSection.value) {
    const cloak: UpstreamItem = { ...(readObject(existing.cloak) ?? {}) }
    setOptionalString(cloak, 'mode', form.cloakMode ?? '')
    if (form.cloakStrict) cloak['strict-mode'] = true
    else delete cloak['strict-mode']
    if (form.cloakCacheUserId) cloak['cache-user-id'] = true
    else delete cloak['cache-user-id']
    const sensitiveWords = lineValues(form.cloakSensitiveWords)
    if (sensitiveWords.length > 0) cloak['sensitive-words'] = sensitiveWords
    else delete cloak['sensitive-words']
    if (Object.keys(cloak).length > 0) existing.cloak = cloak
    else delete existing.cloak
    if (form.experimentalCCHSigning) existing['experimental-cch-signing'] = true
    else delete existing['experimental-cch-signing']
  }
  return retainUneditedV8Fields(existing)
}

async function planUpstreamTagChanges(
  section: UpstreamSection,
  payload: UpstreamItem,
): Promise<{ changes: UpstreamTagChange[]; skipped: number }> {
  if (section !== 'openai-compatibility') {
    if (form.tagMappingLocked) return { changes: [], skipped: 1 }
    const next = await upstreamTagIdentity(
      section,
      readString(payload, 'base-url') || form.baseUrl,
      readString(payload, 'api-key'),
      readString(payload, 'credential-id'),
    )
    if (!next) return { changes: [], skipped: 1 }
    return {
      changes: [{
        original: form.originalTagIdentity,
        next,
        desiredTagIds: uniqueTagIDs(form.resourceTagIds),
      }],
      skipped: 0,
    }
  }

  const changes: UpstreamTagChange[] = []
  const matchedOriginalKeys = new Set<string>()
  let skipped = 0
  const baseURL = readString(payload, 'base-url') || form.baseUrl
  for (const row of form.apiKeyEntries) {
    if (!row.apiKey.trim()) continue
    if (row.raw !== undefined && row.tagMappingLocked) {
      if (row.originalTagKey) matchedOriginalKeys.add(row.originalTagKey)
      skipped += 1
      continue
    }
    if (row.originalTagKey) matchedOriginalKeys.add(row.originalTagKey)
    const originalEntry = row.originalTagKey
      ? editorOriginalTagIdentities.value.find((item) => item.identity.key === row.originalTagKey)
      : undefined
    const next = await upstreamTagIdentity(
      section,
      readString(row.raw ?? {}, 'base-url') || baseURL,
      row.apiKey,
      row.credentialId,
    )
    if (!next) {
      if (originalEntry) {
        changes.push({ original: originalEntry.identity, next: null, desiredTagIds: [] })
      }
      skipped += 1
      continue
    }
    changes.push({
      original: originalEntry?.identity ?? null,
      next,
      desiredTagIds: uniqueTagIDs(row.resourceTagIds),
    })
  }
  for (const original of editorOriginalTagIdentities.value) {
    if (matchedOriginalKeys.has(original.identity.key)) continue
    if (original.locked) {
      skipped += 1
      continue
    }
    changes.push({ original: original.identity, next: null, desiredTagIds: [] })
  }

  const nextKeyCounts = new Map<string, number>()
  for (const change of changes) {
    if (!change.next) continue
    nextKeyCounts.set(change.next.key, (nextKeyCounts.get(change.next.key) ?? 0) + 1)
  }
  for (const change of changes) {
    if (change.next && (nextKeyCounts.get(change.next.key) ?? 0) > 1) {
      change.desiredTagIds = null
      skipped += 1
    }
  }
  return { changes, skipped }
}

let originalConfig = ''

function configFormSnapshot() {
  return JSON.stringify({ ...form, displayName: undefined, remark: undefined })
}

async function saveUpstream() {
  if (!canManageUpstreams.value || isSaving.value) return
  const section = activeSection.value
  const item = selectedItem.value
  if (item && item !== sections[section][editingIndex.value]) {
    message.error(t('上游列表已刷新，请重新打开编辑器', 'The upstream list changed. Reopen the editor.'))
    return
  }
  const previous = annotationOf(item ?? {})
  const value = { display_name: form.displayName.trim(), remark: form.remark.trim() }
  const annotationChanged = previous.display_name !== value.display_name || previous.remark !== value.remark
  if (item && annotationChanged && originalConfig === configFormSnapshot()) {
    isSaving.value = true
    try {
      const saved = await updateUpstreamAnnotation(section, editingIndex.value, configRevision.value, previous, value)
      item._helper = saved
      drawerOpen.value = false
      message.success(t('显示名称和备注已保存', 'Display name and notes saved'))
    } catch (error) {
      message.error(errorText(error, '保存显示名称和备注失败', 'Failed to save display name and notes'))
    } finally {
      isSaving.value = false
    }
    return
  }
  const payload = buildPayload()
  if (!payload) return
  const identityChanged = item && (
    readString(item, 'base-url') !== readString(payload, 'base-url')
    || (isOpenAISection.value ? readString(item, 'name') !== form.name.trim() : readString(item, 'api-key') !== form.apiKey.trim())
  )
  if (annotationChanged || (identityChanged && (value.display_name || value.remark))) {
    payload._helper_edit = value
  }
  const tagPlan = await planUpstreamTagChanges(section, payload)
  isSaving.value = true
  let configSaved = false
  try {
    const current = [...sections[section]]
    if (editingIndex.value >= 0) current.splice(editingIndex.value, 1, payload)
    else current.push(payload)
    await replaceUpstreamSection(section, current, apiVersion.value, configRevision.value)
    configSaved = true
    invalidateUsage()
    delete payload._helper_edit
    sections[section] = current
    await reloadAfterMutation()
    if (!await loadTagMemberships()) {
      drawerOpen.value = false
      message.error(t('上游配置已保存，但无法加载资源标签，未修改标签关联', 'Upstream saved, but resource tags could not be loaded; tag associations were not changed'))
      return
    }
    const updates = buildUpstreamTagUpdates(tagPlan.changes)
    let failures: Array<{ tag: AccessResourceTag; error: unknown }> = []
    let syncErrors: Array<{ tag: AccessResourceTag; message: string }> = []
    if (updates.length > 0) {
      const result = await persistUpstreamResourceTags(updates)
      failures = result.failures
      syncErrors = result.syncErrors
      await loadTagMemberships()
    }
    drawerOpen.value = false
    if (failures.length > 0) {
      const detail = failures
        .map((failure) => `${failure.tag.name}: ${errorText(failure.error, '更新资源标签失败', 'Failed to update resource tag')}`)
        .join('; ')
      message.error(t(`上游配置已保存，但资源标签更新失败：${detail}`, `Upstream saved, but resource tag updates failed: ${detail}`))
    } else if (syncErrors.length > 0) {
      const detail = syncErrors.map((failure) => `${failure.tag.name}: ${failure.message}`).join('; ')
      message.error(t(`上游配置与资源标签已保存，但授权同步失败：${detail}`, `Upstream and resource tags saved, but authorization sync failed: ${detail}`))
    } else {
      message.success(editingIndex.value >= 0 ? t('上游配置已更新', 'Upstream updated') : t('上游配置已创建', 'Upstream created'))
      if (tagPlan.skipped > 0) {
        message.warning(t(
          `${tagPlan.skipped} 个密钥的历史标签无法唯一匹配，已跳过其标签修改`,
          `Skipped tag updates for ${tagPlan.skipped} key(s) whose existing tag mapping could not be matched uniquely`,
        ))
      }
    }
  } catch (error) {
    if (configSaved) {
      drawerOpen.value = false
      message.error(errorText(error, '上游已保存，但更新资源标签失败', 'Upstream saved, but failed to update resource tags'))
    } else {
      message.error(errorText(error, '保存上游配置失败', 'Failed to save upstream'))
    }
  } finally {
    isSaving.value = false
  }
}

async function toggleUpstream(row: UpstreamTableRow, enabled: boolean) {
  if (!canManageUpstreams.value || isUpstreamMutationRunning.value) return
  mutatingKey.value = row.key
  try {
    const section = row.section
    const next = [...sections[section]]
    const item = setUpstreamEnabled(section, row.item, enabled)
    next.splice(row.index, 1, item)
    await replaceUpstreamSection(section, next, apiVersion.value, configRevision.value)
    invalidateUsage()
    sections[section] = next
    await reloadAfterMutation()
    message.success(enabled ? t('上游已启用', 'Upstream enabled') : t('上游已停用', 'Upstream disabled'))
  } catch (error) {
    message.error(errorText(error, '更新上游状态失败', 'Failed to update upstream status'))
  } finally {
    mutatingKey.value = ''
  }
}

function handleToggleUpstream(row: UpstreamTableRow, value: unknown) {
  void toggleUpstream(row, Boolean(value))
}

function confirmDelete(row: UpstreamTableRow) {
  if (!canManageUpstreams.value || isUpstreamMutationRunning.value) return
  const section = row.section
  dialog.warning({
    title: t('删除上游', 'Delete upstream'),
    content: t(
      `确定要删除“${upstreamTitle(section, row.item, row.index)}”吗？此操作不可撤销。`,
      `Delete “${upstreamTitle(section, row.item, row.index)}”? This cannot be undone.`,
    ),
    positiveText: t('删除', 'Delete'),
    negativeText: t('取消', 'Cancel'),
    onPositiveClick: async () => {
      mutatingKey.value = row.key
      try {
        const next = sections[section].filter((_, index) => index !== row.index)
        await replaceUpstreamSection(section, next, apiVersion.value, configRevision.value)
        invalidateUsage()
        sections[section] = next
        await reloadAfterMutation()
        message.success(t('上游已删除', 'Upstream deleted'))
      } catch (error) {
        message.error(errorText(error, '删除上游失败', 'Failed to delete upstream'))
      } finally {
        mutatingKey.value = ''
      }
    },
  })
}

function targetsForBulkAction(action: UpstreamBulkAction): UpstreamTableRow[] {
  if (action === 'enable') return [...selectedDisabledUpstreamRows.value]
  if (action === 'disable') return [...selectedEnabledUpstreamRows.value]
  return [...selectedUpstreamRows.value]
}

function confirmBulkUpstreamAction(action: UpstreamBulkAction) {
  if (!canManageUpstreams.value || isUpstreamMutationRunning.value) return
  const targets = targetsForBulkAction(action)
  if (targets.length === 0) return
  const zhongwenAction = action === 'enable' ? '启用' : action === 'disable' ? '禁用' : '删除'
  const englishAction = action === 'enable' ? 'enable' : action === 'disable' ? 'disable' : 'delete'
  const content = action === 'delete'
    ? t(`确定要删除已选的 ${targets.length} 个上游吗？此操作不可撤销。`, `Delete the ${targets.length} selected upstreams? This cannot be undone.`)
    : t(`确认${zhongwenAction}已选的 ${targets.length} 个上游？`, `${englishAction[0]!.toUpperCase()}${englishAction.slice(1)} the ${targets.length} selected upstreams?`)
  dialog.warning({
    title: t(`批量${zhongwenAction}上游`, `Bulk ${englishAction[0]!.toUpperCase()}${englishAction.slice(1)} Upstreams`),
    content,
    positiveText: t(zhongwenAction, englishAction[0]!.toUpperCase() + englishAction.slice(1)),
    negativeText: t('取消', 'Cancel'),
    onPositiveClick: () => applyBulkUpstreamAction(action),
  })
}

async function applyBulkUpstreamAction(action: UpstreamBulkAction) {
  if (!canManageUpstreams.value || isUpstreamMutationRunning.value) return
  const targets = targetsForBulkAction(action)
  if (targets.length === 0) return

  bulkAction.value = action
  const total = targets.length
  let completed = 0
  const failures: unknown[] = []
  const grouped = new Map<UpstreamSection, UpstreamTableRow[]>()
  for (const row of targets) {
    const rows = grouped.get(row.section) ?? []
    rows.push(row)
    grouped.set(row.section, rows)
  }

  try {
    for (const [section, rows] of grouped) {
      const indexes = new Set(rows.map((row) => row.index))
      const next = action === 'delete'
        ? sections[section].filter((_, index) => !indexes.has(index))
        : sections[section].map((item, index) => (
            indexes.has(index) ? setUpstreamEnabled(section, item, action === 'enable') : item
          ))
      try {
        await replaceUpstreamSection(section, next, apiVersion.value, configRevision.value)
        sections[section] = next
        invalidateUsage()
        applyUpstreamState(await listUpstreamSections())
        completed += rows.length
      } catch (error) {
        failures.push(error)
        break
      }
    }

    selectedUpstreamKeys.value = []
    if (completed > 0) await loadUsage()

    const failed = total - completed
    const zhAction = action === 'enable' ? '启用' : action === 'disable' ? '禁用' : '删除'
    const enAction = action === 'enable' ? 'enabled' : action === 'disable' ? 'disabled' : 'deleted'
    if (completed > 0 && failed > 0) {
      message.warning(t(
        `批量${zhAction}完成：成功 ${completed} 个，失败 ${failed} 个`,
        `Bulk ${action} complete: ${completed} succeeded, ${failed} failed`,
      ))
    } else if (failed > 0) {
      message.error(failures[0]
        ? errorText(failures[0], `批量${zhAction}上游失败`, `Failed to bulk ${action} upstreams`)
        : t(`批量${zhAction}失败：失败 ${failed} 个`, `Bulk ${action} failed: ${failed} failed`))
    } else {
      message.success(t(`已${zhAction} ${completed} 个上游`, `${completed} upstreams ${enAction}`))
    }
  } finally {
    bulkAction.value = null
  }
}

void loadAll()
void loadTagMemberships()
</script>

<template>
  <section class="page upstream-page" :aria-busy="isLoading || usageLoading">
    <div class="page-toolbar upstream-header">
      <h1 data-page-title class="page-title">{{ t('上游管理', 'Upstream Management') }}</h1>
      <div class="upstream-header-actions">
        <Button v-if="canManageUpstreams" :disabled="isUpstreamMutationRunning" @click="openCreateTypeDialog">
          <Plus data-icon="inline-start" />
          {{ t('新建', 'New') }}
        </Button>
        <Button variant="outline" :disabled="isUpstreamMutationRunning || usageLoading" @click="loadAll(true)">
          <Spinner v-if="isLoading || usageLoading" data-icon="inline-start" />
          <RefreshCw v-else data-icon="inline-start" />
          {{ t('刷新', 'Refresh') }}
        </Button>
      </div>
    </div>

    <Card size="sm">
      <CardContent class="flex flex-col gap-3">
        <div class="upstream-time-row">
          <Tabs :model-value="activeQuickRange ?? undefined" @update:model-value="selectQuickRange">
            <TabsList class="grid h-auto w-full grid-cols-3 xl:grid-cols-6" :aria-label="t('快捷时间范围', 'Quick time ranges')">
              <TabsTrigger v-for="item in quickRanges" :key="item.key" :value="item.key">{{ item.label }}</TabsTrigger>
            </TabsList>
          </Tabs>
          <DateTimeRangePicker :model-value="dateRange" @update:model-value="setCustomRange" />
        </div>
      </CardContent>
    </Card>

    <div class="metric-grid">
      <Card>
        <CardHeader class="flex flex-row items-start justify-between gap-3">
          <div class="flex min-w-0 flex-col gap-1">
            <CardDescription>{{ t('上游总数', 'Total Upstreams') }}</CardDescription>
            <CardTitle class="text-2xl tabular-nums">{{ totalResources }}</CardTitle>
          </div>
          <div class="flex size-9 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <Network class="size-5" />
          </div>
        </CardHeader>
        <CardContent class="text-xs text-muted-foreground">
          {{ t('全部上游配置', 'All upstream configurations') }}
        </CardContent>
      </Card>
      <Card>
        <CardHeader class="flex flex-row items-start justify-between gap-3">
          <div class="flex min-w-0 flex-col gap-1">
            <CardDescription>{{ t('启用中', 'Enabled') }}</CardDescription>
            <CardTitle class="text-2xl tabular-nums">{{ activeResources }}</CardTitle>
          </div>
          <div class="flex size-9 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <Activity class="size-5" />
          </div>
        </CardHeader>
        <CardContent class="text-xs text-muted-foreground">
          {{ t('可参与调度', 'Available for scheduling') }}
        </CardContent>
      </Card>
      <Card>
        <CardHeader class="flex flex-row items-start justify-between gap-3">
          <div class="flex min-w-0 flex-col gap-1">
            <CardDescription>{{ t('已禁用', 'Disabled') }}</CardDescription>
            <CardTitle class="text-2xl tabular-nums">{{ disabledResources }}</CardTitle>
          </div>
          <div class="flex size-9 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <PauseCircle class="size-5" />
          </div>
        </CardHeader>
        <CardContent class="text-xs text-muted-foreground">
          {{ t('当前停用', 'Inactive upstreams') }}
        </CardContent>
      </Card>
    </div>

    <Card class="upstream-workbench gap-0 py-0">
      <CardHeader class="provider-list-header">
        <div class="provider-list-heading">
          <div class="provider-list-heading__main">
            <CardTitle>{{ t('上游列表', 'Upstream List') }}</CardTitle>
            <Badge v-if="activeFilterCount > 0" variant="secondary">
              {{ t(`已筛选 ${activeFilterCount} 项`, `${activeFilterCount} filters active`) }}
            </Badge>
          </div>
          <div v-if="canManageUpstreams" class="provider-toolbar__actions">
            <span v-if="selectedUpstreamCount > 0" class="provider-selection-summary">
              {{ t(`已选择 ${selectedUpstreamCount} 个上游`, `${selectedUpstreamCount} upstreams selected`) }}
            </span>
            <div class="provider-bulk-actions">
              <Button
                variant="outline"
                size="sm"
                :disabled="!canBulkEnableUpstreams || isUpstreamMutationRunning"
                @click="confirmBulkUpstreamAction('enable')"
              >
                <Spinner v-if="bulkAction === 'enable'" data-icon="inline-start" />
                <Activity v-else data-icon="inline-start" />
                {{ t('启用', 'Enable') }}
              </Button>
              <Button
                variant="outline"
                size="sm"
                :disabled="!canBulkDisableUpstreams || isUpstreamMutationRunning"
                @click="confirmBulkUpstreamAction('disable')"
              >
                <Spinner v-if="bulkAction === 'disable'" data-icon="inline-start" />
                <PauseCircle v-else data-icon="inline-start" />
                {{ t('禁用', 'Disable') }}
              </Button>
              <Button
                variant="destructive"
                size="sm"
                :disabled="!canBulkDeleteUpstreams || isUpstreamMutationRunning"
                @click="confirmBulkUpstreamAction('delete')"
              >
                <Spinner v-if="bulkAction === 'delete'" data-icon="inline-start" />
                <Trash2 v-else data-icon="inline-start" />
                {{ t('删除', 'Delete') }}
              </Button>
            </div>
          </div>
        </div>
        <div class="provider-filter-grid">
          <InputGroup>
            <InputGroupAddon>
              <Search aria-hidden="true" />
            </InputGroupAddon>
            <InputGroupInput
              v-model="searchText"
              :placeholder="t('搜索名称、备注、密钥或地址', 'Search names, notes, keys, or URLs')"
            />
            <InputGroupAddon v-if="searchText" align="inline-end">
              <InputGroupButton
                :aria-label="t('清空搜索', 'Clear search')"
                :title="t('清空搜索', 'Clear search')"
                @click="searchText = ''"
              >
                <X aria-hidden="true" />
              </InputGroupButton>
            </InputGroupAddon>
          </InputGroup>
          <FilterCombobox
            :model-value="typeFilter"
            :options="typeFilterOptions"
            :placeholder="t('类型', 'Type')"
            :search-placeholder="t('搜索类型', 'Search types')"
            :empty-text="t('没有匹配类型', 'No matching types')"
            :icon="Network"
            @update:model-value="setUpstreamTypeFilter"
          />
        </div>
      </CardHeader>
      <CardContent class="min-h-0 p-0">
        <div class="provider-panel">
          <div class="provider-panel__header">
            <div v-if="loadError || usageError || usageResponse?.partial" class="provider-alerts">
              <Alert v-if="loadError" variant="destructive">
                <AlertTitle>{{ t('无法加载上游配置', 'Unable to load upstream configurations') }}</AlertTitle>
                <AlertDescription>{{ loadError }}</AlertDescription>
              </Alert>
              <Alert v-if="usageError" variant="destructive">
                <AlertTitle>{{ t('上游用量暂不可用', 'Upstream usage unavailable') }}</AlertTitle>
                <AlertDescription>{{ usageError }}</AlertDescription>
              </Alert>
              <Alert v-if="usageResponse?.partial">
                <AlertTitle>{{ t('部分时间范围超出明细保留期', 'Part of this range is outside detail retention') }}</AlertTitle>
                <AlertDescription>
                  {{ t('当前仅统计仍保留明细的时间段，未保留部分未计入。', 'Only usage with retained details is included; older usage is excluded.') }}
                </AlertDescription>
              </Alert>
            </div>
          </div>

          <div class="provider-table-shell">
            <Table
              class="table-fixed"
              :class="canManageUpstreams ? 'min-w-[1056px]' : 'min-w-[1012px]'"
            >
              <TableHeader>
                <TableRow>
                  <TableHead v-if="canManageUpstreams" class="w-11">
                    <Checkbox
                      :model-value="filteredSelectionState"
                      :disabled="selectableFilteredRows.length === 0"
                      :aria-label="t('选择当前列表上游', 'Select upstreams in this list')"
                      @update:model-value="setAllFilteredUpstreams"
                    />
                  </TableHead>
                  <TableHead class="w-[172px]">
                    {{ t('密钥 / 名称', 'Key / Name') }}
                  </TableHead>
                  <TableHead class="w-[100px]">{{ t('类型', 'Type') }}</TableHead>
                  <TableHead class="w-[154px]">{{ t('服务地址', 'Base URL') }}</TableHead>
                  <TableHead class="w-[64px] text-center">{{ t('优先级', 'Priority') }}</TableHead>
                  <TableHead class="w-[240px]">{{ t('用量', 'Usage') }}</TableHead>
                  <TableHead class="w-[180px]">{{ t('健康状态', 'Health') }}</TableHead>
                  <TableHead class="w-[60px]">{{ t('状态', 'Status') }}</TableHead>
                  <TableHead class="w-[42px]">
                    <span class="sr-only">{{ t('操作', 'Actions') }}</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <template v-if="isLoading && filteredRows.length === 0">
                  <TableRow v-for="rowIndex in 6" :key="`upstream-skeleton-${rowIndex}`">
                    <TableCell v-for="columnIndex in (canManageUpstreams ? 9 : 8)" :key="columnIndex">
                      <Skeleton class="h-4 w-full" />
                    </TableCell>
                  </TableRow>
                </template>

                <TableEmpty v-else-if="filteredRows.length === 0" :colspan="canManageUpstreams ? 9 : 8">
                  {{ activeFilterCount > 0 ? t('当前筛选下暂无上游配置', 'No upstream configurations match the current filter') : t('暂无上游配置', 'No upstream configurations') }}
                </TableEmpty>

                <TableRow v-for="row in filteredRows" v-else :key="row.key">
                  <TableCell v-if="canManageUpstreams">
                    <Checkbox
                      :model-value="isUpstreamSelected(row)"
                      :disabled="isUpstreamMutationRunning"
                      :aria-label="t(`选择 ${upstreamTitle(row.section, row.item, row.index)}`, `Select ${upstreamTitle(row.section, row.item, row.index)}`)"
                      @update:model-value="setUpstreamSelected(row, $event)"
                    />
                  </TableCell>
                  <TableCell>
                    <div class="identity-cell">
                      <strong :title="upstreamTitle(row.section, row.item, row.index)">
                        {{ upstreamTitle(row.section, row.item, row.index) }}
                      </strong>
                      <span v-if="annotationOf(row.item).remark" class="upstream-remark" :title="annotationOf(row.item).remark">
                        {{ annotationOf(row.item).remark }}
                      </span>
                      <code>{{ maskSecret(primaryAPIKey(row.section, row.item)) }}</code>
                      <div v-if="upstreamTagNames(row.section, row.item).length" class="flex flex-wrap gap-1">
                        <Badge v-for="tagName in upstreamTagNames(row.section, row.item)" :key="tagName" variant="outline">{{ tagName }}</Badge>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant="outline"
                      class="upstream-type-badge"
                      :title="sectionDefinitionFor(row.section).description"
                    >
                      <component :is="sectionDefinitionFor(row.section).icon" class="size-3.5" />
                      <span class="truncate">{{ sectionDefinitionFor(row.section).label }}</span>
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <code class="url-cell" :title="readString(row.item, 'base-url') || '-'">
                      {{ readString(row.item, 'base-url') || '-' }}
                    </code>
                  </TableCell>
                  <TableCell class="text-center tabular-nums">
                    {{ readNumber(row.item, 'priority') ?? '-' }}
                  </TableCell>
                  <TableCell>
                    <Skeleton v-if="usageLoading && !usageForRow(row)" class="h-11 w-full" />
                    <template v-else-if="usageForRow(row)?.ambiguous">
                      <span class="block">—</span>
                      <Badge variant="outline" class="mt-1">{{ t('归属不唯一', 'Ambiguous') }}</Badge>
                    </template>
                    <div v-else-if="usageForRow(row)" class="upstream-usage-cell">
                      <div class="upstream-usage-item">
                        <span
                          class="upstream-usage-chip"
                          :title="t(`请求 ${formatInteger(usageForRow(row)?.records ?? 0)}，失败 ${formatInteger(usageForRow(row)?.failed_records ?? 0)}`, `Requests ${formatInteger(usageForRow(row)?.records ?? 0)}, failed ${formatInteger(usageForRow(row)?.failed_records ?? 0)}`)"
                        >
                          <span class="upstream-usage-chip-label">{{ t('请求', 'Requests') }}</span>
                          <strong class="upstream-usage-chip-value">{{ formatInteger(usageForRow(row)?.records ?? 0) }}</strong>
                        </span>
                        <span
                          class="upstream-usage-chip"
                          :class="{ 'is-danger': (usageForRow(row)?.failed_records ?? 0) > 0 }"
                          :title="formatInteger(usageForRow(row)?.failed_records ?? 0)"
                        >
                          <span class="upstream-usage-chip-label">{{ t('失败', 'Failed') }}</span>
                          <strong class="upstream-usage-chip-value">{{ formatInteger(usageForRow(row)?.failed_records ?? 0) }}</strong>
                        </span>
                        <span
                          class="upstream-usage-chip"
                          :title="formatInteger(usageForRow(row)?.total_tokens ?? 0)"
                        >
                          <span class="upstream-usage-chip-label">Tokens</span>
                          <strong class="upstream-usage-chip-value">{{ formatCompact(usageForRow(row)?.total_tokens ?? 0) }}</strong>
                        </span>
                        <span
                          class="upstream-usage-chip"
                          :title="t(
                            `按当前模型价格估算，完整金额 ${formatUsd(usageForRow(row)?.base_cost_usd, 4)}`,
                            `Estimated from current model prices; exact amount ${formatUsd(usageForRow(row)?.base_cost_usd, 4)}`,
                          )"
                        >
                          <span class="upstream-usage-chip-label">{{ t('费用', 'Cost') }}</span>
                          <strong class="upstream-usage-chip-value"><MoneyAmount :value="usageForRow(row)?.base_cost_usd" :digits="2" /></strong>
                        </span>
                      </div>
                      <div v-if="(usageForRow(row)?.unpriced_records ?? 0) > 0" class="upstream-usage-notes">
                        <span
                          :title="t('因缺少价格或用量明细不完整、数据不一致等原因，这些请求未计入估算费用。', 'These requests are excluded from estimated cost. Possible causes include missing prices or incomplete or inconsistent usage data.')"
                        >
                          {{ t(`未定价 ${usageForRow(row)?.unpriced_records}`, `${usageForRow(row)?.unpriced_records} unpriced`) }}
                        </span>
                      </div>
                    </div>
                    <span v-else>—</span>
                  </TableCell>
                  <TableCell>
                    <HealthStatusBar :buckets="healthForRow(row)" />
                  </TableCell>
                  <TableCell>
                    <div class="status-control">
                      <Switch
                        :model-value="!upstreamDisabled(row.section, row.item)"
                        :disabled="!canManageUpstreams || isSaving || isLoading || isBulkOperationRunning || mutatingKey === row.key"
                        :aria-label="t('切换上游状态', 'Toggle upstream status')"
                        @update:model-value="handleToggleUpstream(row, $event)"
                      />
                      <Spinner v-if="mutatingKey === row.key" />
                    </div>
                  </TableCell>
                  <TableCell class="text-right">
                    <DropdownMenu>
                      <DropdownMenuTrigger as-child>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          :disabled="isUpstreamMutationRunning"
                          :aria-label="t(`打开 ${upstreamTitle(row.section, row.item, row.index)} 的操作菜单`, `Open actions for ${upstreamTitle(row.section, row.item, row.index)}`)"
                        >
                          <MoreHorizontal />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end" class="w-44">
                        <DropdownMenuGroup>
                          <DropdownMenuItem @select="openDetail(row)">
                            <Eye />
                            <span>{{ t('详情', 'Details') }}</span>
                          </DropdownMenuItem>
                          <DropdownMenuItem v-if="canManageUpstreams" :disabled="isUpstreamMutationRunning" @select="openEditor(row)">
                            <Pencil />
                            <span>{{ t('编辑', 'Edit') }}</span>
                          </DropdownMenuItem>
                        </DropdownMenuGroup>
                        <template v-if="hasInsightShortcuts && sourceKeysForRow(row).length">
                          <DropdownMenuSeparator />
                          <DropdownMenuGroup>
                            <DropdownMenuItem v-if="canViewUsageInsights" @select="openInsightShortcut('/admin/usage', row)">
                              <BarChart3 />
                              <span>{{ t('用量分析', 'Usage Analytics') }}</span>
                            </DropdownMenuItem>
                            <DropdownMenuItem v-if="canViewBillingInsights" @select="openInsightShortcut('/admin/billing', row)">
                              <ReceiptText />
                              <span>{{ t('费用核算', 'Cost Accounting') }}</span>
                            </DropdownMenuItem>
                            <DropdownMenuItem v-if="canViewRecordInsights" @select="openInsightShortcut('/admin/records', row)">
                              <List />
                              <span>{{ t('请求明细', 'Request Records') }}</span>
                            </DropdownMenuItem>
                          </DropdownMenuGroup>
                        </template>
                        <template v-if="canManageUpstreams">
                          <DropdownMenuSeparator />
                          <DropdownMenuItem variant="destructive" :disabled="isUpstreamMutationRunning" @select="confirmDelete(row)">
                            <Trash2 />
                            <span>{{ t('删除', 'Delete') }}</span>
                          </DropdownMenuItem>
                        </template>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
        </div>
      </CardContent>
    </Card>

    <Sheet v-model:open="drawerOpen">
      <SheetContent side="right" :class="drawerContentClass" @open-auto-focus.prevent>
        <SheetHeader>
          <SheetTitle>{{ drawerTitle }}</SheetTitle>
          <SheetDescription>{{ activeDefinition?.description }}</SheetDescription>
        </SheetHeader>

        <div class="sheet-body">
          <template v-if="drawerMode === 'detail' && selectedItem">
            <dl class="detail-list">
              <div class="detail-row">
                <dt>{{ t('显示名称', 'Display name') }}</dt>
                <dd>{{ upstreamTitle(activeSection, selectedItem, editingIndex) }}</dd>
              </div>
              <div v-if="annotationOf(selectedItem).remark" class="detail-row">
                <dt>{{ t('备注', 'Notes') }}</dt>
                <dd class="whitespace-pre-wrap wrap-anywhere">{{ annotationOf(selectedItem).remark }}</dd>
              </div>
              <div class="detail-row">
                <dt>{{ isOpenAISection ? t('提供商', 'Provider') : t('API 密钥', 'API key') }}</dt>
                <dd>
                  {{ isOpenAISection ? readString(selectedItem, 'name') || '-' : maskSecret(primaryAPIKey(activeSection, selectedItem)) }}
                </dd>
              </div>
              <div class="detail-row">
                <dt>{{ t('服务地址', 'Base URL') }}</dt>
                <dd><code>{{ readString(selectedItem, 'base-url') || '-' }}</code></dd>
              </div>
              <div class="detail-row">
                <dt>{{ t('代理 URL', 'Proxy URL') }}</dt>
                <dd><code>{{ readString(selectedItem, 'proxy-url') || '-' }}</code></dd>
              </div>
              <div class="detail-row">
                <dt>{{ t('前缀', 'Prefix') }}</dt>
                <dd>{{ readString(selectedItem, 'prefix') || '-' }}</dd>
              </div>
              <div class="detail-row">
                <dt>{{ t('优先级', 'Priority') }}</dt>
                <dd>{{ readNumber(selectedItem, 'priority') ?? '-' }}</dd>
              </div>
              <div class="detail-row">
                <dt>{{ t('轮询权重', 'Routing weight') }}</dt>
                <dd v-if="isOpenAISection">
                  {{ readObjectArray(selectedItem, 'api-key-entries').map((entry, i) => `#${i + 1}: ${readNumber(entry, 'weight') ?? 1}`).join(' · ') || '—' }}
                </dd>
                <dd v-else>{{ readNumber(selectedItem, 'weight') ?? 1 }}</dd>
              </div>
              <div class="detail-row">
                <dt>{{ t('模型 / 请求头 / 密钥', 'Models / Headers / Keys') }}</dt>
                <dd>
                  {{ modelCount(selectedItem) }} / {{ headerCount(selectedItem) }} /
                  {{ isOpenAISection ? readObjectArray(selectedItem, 'api-key-entries').length : 1 }}
                </dd>
              </div>
              <div class="detail-row">
                <dt>{{ t('状态', 'Status') }}</dt>
                <dd>
                  <Badge :variant="upstreamDisabled(activeSection, selectedItem) ? 'destructive' : 'secondary'">
                    {{ upstreamDisabled(activeSection, selectedItem) ? t('已停用', 'Disabled') : t('活跃', 'Active') }}
                  </Badge>
                </dd>
              </div>
            </dl>
            <UpstreamUsageDetail
              :usage="selectedUsage"
              :loading="usageLoading"
              :error="usageError"
              :range-label="formatUsageRangeLabel()"
              :partial="usageResponse?.partial ?? false"
            />
            <Button
              v-if="canManageUpstreams"
              class="w-full"
              @click="openEditor({ key: '', section: activeSection, index: editingIndex, item: selectedItem })"
            >
              <Pencil data-icon="inline-start" />
              {{ t('编辑', 'Edit') }}
            </Button>
          </template>

          <form
            v-else
            id="upstream-editor-form"
            class="upstream-form"
            @submit.prevent="saveUpstream"
          >
            <FieldGroup>
              <Field>
                <FieldLabel for="upstream-display-name">{{ t('显示名称', 'Display name') }}</FieldLabel>
                <Input
                  id="upstream-display-name"
                  v-model="form.displayName"
                  maxlength="128"
                  :placeholder="t('留空使用默认名称', 'Leave blank for the default name')"
                />
              </Field>
              <Field>
                <FieldLabel for="upstream-remark">{{ t('备注', 'Notes') }}</FieldLabel>
                <Textarea
                  id="upstream-remark"
                  v-model="form.remark"
                  :rows="2"
                  maxlength="1000"
                  :placeholder="t('例如用途、维护人或到期时间', 'Purpose, owner, or expiration date')"
                />
                <FieldDescription>{{ t('显示名称和备注仅保存在 Helper 中，具有上游查看权限的用户可见。', 'Display names and notes are stored in Helper and visible to upstream viewers.') }}</FieldDescription>
              </Field>
              <Field v-if="isOpenAISection">
                <FieldLabel for="upstream-name">{{ t('提供商名称', 'Provider name') }}</FieldLabel>
                <Input
                  id="upstream-name"
                  v-model="form.name"
                  required
                  :placeholder="t('例如 OpenRouter', 'e.g. OpenRouter')"
                />
                <FieldDescription v-if="selectedItem && form.name.trim() !== readString(selectedItem, 'name')" class="text-destructive">
                  {{ t('修改提供商名称可能影响路由、用量归属和冷却恢复。仅需改名时，请使用显示名称。', 'Changing the provider name may affect routing, usage attribution, and cooldown recovery. Use the display name for a cosmetic change.') }}
                </FieldDescription>
              </Field>
              <Field v-else>
                <FieldLabel for="upstream-api-key">{{ t('API 密钥', 'API key') }}</FieldLabel>
                <Input
                  id="upstream-api-key"
                  :model-value="secretFieldValue('single', form.apiKey)"
                  type="text"
                  required
                  :placeholder="t('API 密钥', 'API key')"
                  @focus="focusSecretField('single', form.apiKey, $event)"
                  @blur="clearFocusedSecretField('single')"
                  @update:model-value="form.apiKey = String($event ?? '')"
                />
              </Field>
              <Field v-if="apiVersion === 8 && !isOpenAISection">
                <FieldLabel for="upstream-credential-id">{{ t('上游凭证 ID', 'Upstream credential ID') }}</FieldLabel>
                <Input id="upstream-credential-id" v-model="form.credentialId" maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._\-]{0,63}" />
              </Field>

              <FieldGroup class="form-grid">
                <Field>
                  <FieldLabel for="upstream-base-url">{{ t('服务地址', 'Base URL') }}</FieldLabel>
                  <Input
                    id="upstream-base-url"
                    v-model="form.baseUrl"
                    :required="isOpenAISection || activeSection === 'codex-api-key' || activeSection === 'xai-api-key'"
                    placeholder="https://api.example.com/v1"
                  />
                </Field>
                <Field v-if="!isOpenAISection">
                  <FieldLabel for="upstream-proxy-url">{{ t('代理 URL', 'Proxy URL') }}</FieldLabel>
                  <ProxyInput id="upstream-proxy-url" v-model="form.proxyUrl" />
                </Field>
                <Field :class="cn(!isOpenAISection && 'col-span-full')">
                  <FieldLabel for="upstream-prefix">{{ t('前缀', 'Prefix') }}</FieldLabel>
                  <Input id="upstream-prefix" v-model="form.prefix" />
                </Field>
                <Field>
                  <FieldLabel for="upstream-priority">{{ t('优先级', 'Priority') }}</FieldLabel>
                  <Input
                    id="upstream-priority"
                    type="number"
                    step="1"
                    :model-value="form.priority ?? ''"
                    @update:model-value="setPriority"
                  />
                </Field>
                <UpstreamWeightField v-if="!isOpenAISection" id="upstream-weight" v-model="form.weight" />
              </FieldGroup>

              <Field v-if="!isOpenAISection">
                <FieldLabel>{{ t('关联资源标签', 'Associated resource tags') }}</FieldLabel>
                <div
                  v-if="resourceTags.length"
                  class="resource-tag-picker"
                  data-testid="upstream-resource-tags"
                >
                  <label v-for="tag in resourceTags" :key="tag.id" class="resource-tag-option">
                    <Checkbox
                      :model-value="form.resourceTagIds.includes(tag.id)"
                      :disabled="isSaving || form.tagMappingLocked"
                      @update:model-value="toggleUpstreamTagID(form.resourceTagIds, tag.id, $event)"
                    />
                    <span>{{ tag.name }}</span>
                  </label>
                </div>
                <FieldDescription v-if="form.tagMappingLocked">
                  {{ t('无法安全匹配此上游的现有标签，保存时不会修改其标签关联。', 'Existing tags for this upstream could not be matched safely, so saving will not change its tag associations.') }}
                </FieldDescription>
                <FieldDescription v-else-if="resourceTags.length">
                  {{ t('保存时同步更新普通资源标签成员关系。', 'Regular resource tag memberships are updated when you save.') }}
                </FieldDescription>
                <FieldDescription v-else>
                  {{ t('暂无普通资源标签，可在「标签管理」中创建。', 'No regular resource tags yet. Create one in Tag Management.') }}
                </FieldDescription>
              </Field>

              <FieldGroup class="switch-grid">
                <Field orientation="horizontal" class="switch-option">
                  <FieldContent>
                    <FieldTitle>{{ t('停用此上游', 'Disable this upstream') }}</FieldTitle>
                  </FieldContent>
                  <Switch v-model="form.disabled" />
                </Field>
                <Field
                  v-if="activeSection === 'codex-api-key' || activeSection === 'xai-api-key'"
                  orientation="horizontal"
                  class="switch-option"
                >
                  <FieldContent>
                    <FieldTitle>{{ t('启用 WebSockets', 'Enable WebSockets') }}</FieldTitle>
                  </FieldContent>
                  <Switch v-model="form.websockets" />
                </Field>
                <Field
                  v-if="apiVersion === 8 && activeSection === 'codex-api-key'"
                  orientation="horizontal"
                  class="switch-option"
                >
                  <FieldContent>
                    <FieldTitle>{{ t('HTTP 转 WebSockets', 'HTTP to WebSockets') }}</FieldTitle>
                    <FieldDescription>{{ t('普通 HTTP 请求使用上游 WebSocket 传输。', 'Route regular HTTP requests through the upstream WebSocket transport.') }}</FieldDescription>
                  </FieldContent>
                  <Switch id="upstream-http-to-websockets" v-model="form.httpToWebsockets" />
                </Field>
                <Field orientation="horizontal" class="switch-option">
                  <FieldContent>
                    <FieldTitle>{{ t('禁用冷却调度', 'Disable cooldown scheduling') }}</FieldTitle>
                  </FieldContent>
                  <Switch v-model="form.disableCooling" />
                </Field>
              </FieldGroup>

              <FieldGroup v-if="apiVersion === 8">
                <Field v-if="activeSection === 'codex-api-key'">
                  <FieldLabel for="upstream-disable-image-generation">{{ t('图像生成限制', 'Image generation restriction') }}</FieldLabel>
                  <Select :model-value="form.disableImageGeneration || 'inherit'" @update:model-value="setDisableImageGeneration">
                    <SelectTrigger id="upstream-disable-image-generation"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        <SelectItem value="inherit">{{ t('继承分组或全局设置', 'Inherit group or global setting') }}</SelectItem>
                        <SelectItem value="false">{{ t('不限制', 'Disabled') }}</SelectItem>
                        <SelectItem value="true">{{ t('全部禁用', 'Disable all') }}</SelectItem>
                        <SelectItem value="chat">{{ t('仅禁用聊天入口', 'Disable chat only') }}</SelectItem>
                        <SelectItem value="passthrough">{{ t('仅禁用透传入口', 'Disable passthrough only') }}</SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                  <FieldDescription>{{ t('仅影响此 Codex 上游凭证；空值继承分组默认或全局设置。', 'Applies only to this Codex API-key credential; inherit uses the group default or global setting.') }}</FieldDescription>
                </Field>
                <Field>
                  <FieldLabel for="upstream-connection-pool">{{ t('连接池配置（JSON）', 'Connection pool configuration (JSON)') }}</FieldLabel>
                  <Textarea id="upstream-connection-pool" v-model="form.connectionPool" :rows="4" :placeholder="t('留空使用分组默认值；设置 enabled: false 可停用', 'Leave empty to inherit the group; set enabled: false to disable')" />
                </Field>
              </FieldGroup>

              <section v-if="isOpenAISection" class="form-section">
                <div class="form-section__header">
                  <div>
                    <h3>{{ t('API 密钥条目', 'API key entries') }}</h3>
                    <p>{{ t('加权轮询时按密钥分配请求。权重留空默认为 1，非正数不参与加权轮询。', 'Weighted routing distributes requests per key. Blank defaults to 1; non-positive weights are excluded.') }}</p>
                  </div>
                  <Button type="button" size="sm" variant="outline" @click="addAPIKeyEntry">
                    <Plus data-icon="inline-start" />
                    {{ t('添加密钥', 'Add key') }}
                  </Button>
                </div>
                <FieldGroup
                  v-for="(entry, index) in form.apiKeyEntries"
                  :key="index"
                  class="form-grid"
                >
                  <Field :class="cn(apiVersion !== 8 && 'col-span-full')">
                    <FieldLabel :for="`upstream-key-${index}`">{{ t(`API 密钥 #${index + 1}`, `API key #${index + 1}`) }}</FieldLabel>
                    <InputGroup>
                      <InputGroupInput
                        :id="`upstream-key-${index}`"
                        :model-value="secretFieldValue(`entry-${index}`, entry.apiKey)"
                        type="text"
                        :placeholder="t(`API 密钥 #${index + 1}`, `API key #${index + 1}`)"
                        @focus="focusSecretField(`entry-${index}`, entry.apiKey, $event)"
                        @blur="clearFocusedSecretField(`entry-${index}`)"
                        @update:model-value="entry.apiKey = String($event ?? '')"
                      />
                      <InputGroupAddon align="inline-end">
                        <InputGroupButton
                          type="button"
                          :disabled="form.apiKeyEntries.length <= 1"
                          :aria-label="t('删除密钥', 'Delete key')"
                          @click="removeAPIKeyEntry(index)"
                        >
                          <Trash2 />
                        </InputGroupButton>
                      </InputGroupAddon>
                    </InputGroup>
                  </Field>
                  <Field v-if="apiVersion === 8">
                    <FieldLabel :for="`upstream-id-${index}`">{{ t(`上游凭证 ID #${index + 1}`, `Upstream credential ID #${index + 1}`) }}</FieldLabel>
                    <Input :id="`upstream-id-${index}`" v-model="entry.credentialId" :placeholder="t('上游凭证 ID', 'Upstream credential ID')" maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._\-]{0,63}" />
                  </Field>
                  <Field>
                    <FieldLabel :for="`upstream-proxy-${index}`">{{ t('代理 URL', 'Proxy URL') }}</FieldLabel>
                    <ProxyInput :id="`upstream-proxy-${index}`" v-model="entry.proxyUrl" :placeholder="t('代理 URL（可选）', 'Proxy URL (optional)')" />
                  </Field>
                  <UpstreamWeightField :id="`upstream-weight-${index}`" v-model="entry.weight" :key-number="index + 1" />
                  <Field class="col-span-full">
                    <FieldLabel>{{ t(`关联资源标签 #${index + 1}`, `Associated resource tags #${index + 1}`) }}</FieldLabel>
                    <div
                      v-if="resourceTags.length"
                      class="resource-tag-picker"
                      :data-testid="`upstream-entry-resource-tags-${index}`"
                    >
                      <label v-for="tag in resourceTags" :key="tag.id" class="resource-tag-option">
                        <Checkbox
                          :model-value="entry.resourceTagIds.includes(tag.id)"
                          :disabled="isSaving || entry.tagMappingLocked"
                          @update:model-value="toggleUpstreamTagID(entry.resourceTagIds, tag.id, $event)"
                        />
                        <span>{{ tag.name }}</span>
                      </label>
                    </div>
                    <FieldDescription v-if="entry.tagMappingLocked">
                      {{ t('无法安全匹配此密钥的现有标签，保存时不会修改其标签关联。', 'Existing tags for this key could not be matched safely, so saving will not change its tag associations.') }}
                    </FieldDescription>
                    <FieldDescription v-else-if="resourceTags.length">
                      {{ t('此密钥保存时同步更新普通资源标签成员关系。', 'This key updates its regular resource tag memberships when saved.') }}
                    </FieldDescription>
                    <FieldDescription v-else>
                      {{ t('暂无普通资源标签，可在「标签管理」中创建。', 'No regular resource tags yet. Create one in Tag Management.') }}
                    </FieldDescription>
                  </Field>
                </FieldGroup>
              </section>

              <section class="form-section">
                <div class="form-section__header">
                  <div>
                    <h3>{{ t('自定义请求头', 'Custom headers') }}</h3>
                    <p>{{ t('请求上游时附加的 Header。', 'Headers appended to upstream requests.') }}</p>
                  </div>
                  <Button type="button" size="sm" variant="outline" @click="addHeader">
                    <Plus data-icon="inline-start" />
                    {{ t('添加请求头', 'Add header') }}
                  </Button>
                </div>
                <div v-if="form.headers.length === 0" class="form-empty">
                  {{ t('未配置请求头', 'No custom headers') }}
                </div>
                <div v-for="(header, index) in form.headers" :key="index" class="repeat-row">
                  <Input v-model="header.key" placeholder="Header-Name" />
                  <Input v-model="header.value" :placeholder="t('值', 'Value')" />
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    :aria-label="t('删除请求头', 'Delete header')"
                    @click="form.headers.splice(index, 1)"
                  >
                    <Trash2 />
                  </Button>
                </div>
              </section>

              <section class="form-section">
                <div class="form-section__header">
                  <div>
                    <h3>{{ t('自定义模型', 'Custom models') }}</h3>
                    <p>{{ t('配置上游模型名称、路由别名和显示名称。', 'Configure upstream model names, routing aliases, and display names.') }}</p>
                  </div>
                  <div class="form-section__actions">
                    <Button
                      v-if="canDiscoverModels"
                      type="button"
                      size="sm"
                      variant="outline"
                      :disabled="isSaving || isDiscoveringModels"
                      @click="openModelDiscovery"
                    >
                      <Spinner v-if="isDiscoveringModels" data-icon="inline-start" />
                      <Download v-else data-icon="inline-start" />
                      {{ t('获取模型', 'Fetch models') }}
                    </Button>
                    <Button type="button" size="sm" variant="outline" @click="addModel">
                      <Plus data-icon="inline-start" />
                      {{ t('添加模型', 'Add model') }}
                    </Button>
                  </div>
                </div>
                <div v-if="form.models.length === 0" class="form-empty">
                  {{ t('未限制自定义模型', 'No custom model list') }}
                </div>
                <div
                  v-for="(model, index) in form.models"
                  :key="index"
                  class="repeat-row repeat-row--models"
                >
                  <Input v-model="model.name" :placeholder="t('上游模型名称', 'Upstream model name')" />
                  <Input v-model="model.alias" :placeholder="t('路由别名（可选）', 'Routing alias (optional)')" />
                  <Input v-model="model.displayName" :placeholder="t('显示名称（可选）', 'Display name (optional)')" />
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    :aria-label="t('删除模型', 'Delete model')"
                    @click="form.models.splice(index, 1)"
                  >
                    <Trash2 />
                  </Button>
                </div>
              </section>

              <Field v-if="!isOpenAISection">
                <FieldLabel for="upstream-excluded-models">{{ t('排除模型', 'Excluded models') }}</FieldLabel>
                <Textarea
                  id="upstream-excluded-models"
                  v-model="form.excludedModels"
                  :placeholder="t('每行一个模型或通配规则', 'One model or wildcard rule per line')"
                />
              </Field>

              <section v-if="isClaudeSection" class="form-section">
                <div class="form-section__header">
                  <div>
                    <h3>Cloak</h3>
                    <p>{{ t('Claude 请求混淆与缓存设置。', 'Claude request cloaking and cache settings.') }}</p>
                  </div>
                </div>
                <FieldGroup class="form-grid">
                  <Field>
                    <FieldLabel for="cloak-mode">{{ t('模式', 'Mode') }}</FieldLabel>
                    <div class="flex items-center gap-2">
                      <Select :model-value="form.cloakMode ?? undefined" @update:model-value="setCloakMode">
                        <SelectTrigger id="cloak-mode" class="flex-1">
                          <SelectValue :placeholder="t('未设置', 'Not set')" />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectGroup>
                            <SelectItem value="auto">{{ t('自动', 'Auto') }}</SelectItem>
                            <SelectItem value="always">{{ t('始终', 'Always') }}</SelectItem>
                            <SelectItem value="never">{{ t('从不', 'Never') }}</SelectItem>
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                      <Button
                        v-if="form.cloakMode"
                        type="button"
                        size="icon-sm"
                        variant="ghost"
                        :aria-label="t('清除模式', 'Clear mode')"
                        @click="form.cloakMode = null"
                      >
                        <X />
                      </Button>
                    </div>
                  </Field>
                  <Field>
                    <FieldLabel for="cloak-sensitive-words">{{ t('敏感词', 'Sensitive words') }}</FieldLabel>
                    <Textarea
                      id="cloak-sensitive-words"
                      v-model="form.cloakSensitiveWords"
                      :placeholder="t('每行一个敏感词', 'One sensitive word per line')"
                    />
                  </Field>
                </FieldGroup>
                <FieldGroup class="switch-grid">
                  <Field orientation="horizontal" class="switch-option">
                    <FieldTitle>{{ t('严格模式', 'Strict mode') }}</FieldTitle>
                    <Switch v-model="form.cloakStrict" />
                  </Field>
                  <Field orientation="horizontal" class="switch-option">
                    <FieldTitle>{{ t('缓存 user_id', 'Cache user_id') }}</FieldTitle>
                    <Switch v-model="form.cloakCacheUserId" />
                  </Field>
                  <Field orientation="horizontal" class="switch-option">
                    <FieldTitle>{{ t('实验性 CCH 签名', 'Experimental CCH signing') }}</FieldTitle>
                    <Switch v-model="form.experimentalCCHSigning" />
                  </Field>
                </FieldGroup>
              </section>
            </FieldGroup>
          </form>
        </div>

        <SheetFooter v-if="drawerMode !== 'detail'" class="flex-row justify-end border-0 shadow-none">
          <Button type="button" variant="outline" :disabled="isSaving" @click="drawerOpen = false">
            {{ t('取消', 'Cancel') }}
          </Button>
          <Button type="submit" form="upstream-editor-form" :disabled="isSaving">
            <Spinner v-if="isSaving" data-icon="inline-start" />
            {{ drawerMode === 'create' ? t('创建', 'Create') : t('保存', 'Save') }}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>

    <Dialog v-model:open="modelDiscoveryOpen">
      <DialogContent class="sm:max-w-[680px]">
        <DialogHeader>
          <DialogTitle>{{ t('获取模型', 'Fetch models') }}</DialogTitle>
          <DialogDescription>
            {{ t('从当前上游端点读取模型，选择后合并到自定义模型列表。', 'Read models from the current upstream endpoint and merge selected models into the custom list.') }}
          </DialogDescription>
        </DialogHeader>

        <div class="model-discovery-toolbar">
          <InputGroup>
            <InputGroupAddon><Search aria-hidden="true" /></InputGroupAddon>
            <InputGroupInput
              v-model="modelDiscoverySearch"
              :placeholder="t('搜索模型', 'Search models')"
            />
            <InputGroupAddon v-if="modelDiscoverySearch" align="inline-end">
              <InputGroupButton
                :aria-label="t('清空搜索', 'Clear search')"
                @click="modelDiscoverySearch = ''"
              >
                <X />
              </InputGroupButton>
            </InputGroupAddon>
          </InputGroup>
          <Button type="button" size="sm" variant="outline" :disabled="isDiscoveringModels" @click="loadDiscoveredModels">
            <Spinner v-if="isDiscoveringModels" data-icon="inline-start" />
            <RefreshCw v-else data-icon="inline-start" />
            {{ t('重新加载', 'Reload') }}
          </Button>
        </div>

        <Alert v-if="modelDiscoveryError" variant="destructive">
          <AlertTitle>{{ t('获取模型失败', 'Failed to fetch models') }}</AlertTitle>
          <AlertDescription>{{ modelDiscoveryError }}</AlertDescription>
        </Alert>
        <div v-else-if="isDiscoveringModels && discoveredModels.length === 0" class="model-discovery-skeletons">
          <Skeleton v-for="index in 5" :key="index" class="h-10 w-full" />
        </div>
        <div v-else-if="discoveredModels.length === 0" class="model-discovery-empty">
          {{ t('端点未返回任何模型', 'The endpoint returned no models') }}
        </div>
        <template v-else>
          <div class="model-discovery-batch">
            <label class="model-discovery-select-all">
              <Checkbox
                :model-value="discoveredSelectionState"
                :disabled="selectableDiscoveredModels.length === 0"
                @update:model-value="setAllDiscoveredModels"
              />
              <span>{{ t('选择当前结果', 'Select current results') }}</span>
            </label>
            <span>{{ t(`已选择 ${selectedDiscoveredModelNames.length} 个`, `${selectedDiscoveredModelNames.length} selected`) }}</span>
          </div>
          <div class="model-discovery-list" role="list">
            <label
              v-for="model in filteredDiscoveredModels"
              :key="model.name"
              :class="cn('model-discovery-row', { 'is-existing': existingModelNameSet.has(model.name.trim().toLowerCase()) })"
              role="listitem"
            >
              <Checkbox
                :model-value="existingModelNameSet.has(model.name.trim().toLowerCase()) || selectedDiscoveredModelNames.includes(model.name)"
                :disabled="existingModelNameSet.has(model.name.trim().toLowerCase())"
                @update:model-value="setDiscoveredModelSelected(model.name, $event)"
              />
              <span class="model-discovery-copy">
                <span class="model-discovery-name">{{ model.name }}</span>
                <span v-if="model.display_name || model.alias" class="model-discovery-meta">
                  {{ model.display_name || model.alias }}
                </span>
              </span>
              <Badge v-if="existingModelNameSet.has(model.name.trim().toLowerCase())" variant="secondary">
                {{ t('已添加', 'Added') }}
              </Badge>
            </label>
          </div>
        </template>

        <DialogFooter class="sm:justify-between">
          <span class="model-discovery-footer-count">
            {{ t(`共 ${discoveredModels.length} 个模型`, `${discoveredModels.length} models`) }}
          </span>
          <div class="model-discovery-footer-actions">
            <Button type="button" variant="outline" @click="modelDiscoveryOpen = false">
              {{ t('关闭', 'Close') }}
            </Button>
            <Button type="button" :disabled="selectedDiscoveredModelNames.length === 0" @click="applyDiscoveredModels">
              {{ t('添加所选模型', 'Add selected models') }}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="createTypeOpen">
      <DialogContent class="sm:max-w-[640px]">
        <DialogHeader>
          <DialogTitle>{{ t('选择上游类型', 'Select Upstream Type') }}</DialogTitle>
          <DialogDescription>{{ t('选择要创建的上游类型。', 'Choose the type of upstream to create.') }}</DialogDescription>
        </DialogHeader>
        <div class="upstream-type-picker">
          <Button
            v-for="definition in sectionDefinitions"
            :key="definition.name"
            type="button"
            variant="outline"
            class="upstream-type-option"
            @click="createUpstreamOfType(definition.name)"
          >
            <component :is="definition.icon" class="size-4 shrink-0" />
            <span class="upstream-type-option-copy">
              <strong>{{ definition.label }}</strong>
              <small>{{ definition.description }}</small>
            </span>
            <Badge variant="secondary" class="tabular-nums">{{ sections[definition.name].length }}</Badge>
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  </section>
</template>

<style scoped>
.upstream-page {
  grid-template-rows: auto auto auto minmax(0, 1fr);
  min-height: 0;
}

.metric-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}

.upstream-time-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(360px, 480px);
  gap: .625rem;
  align-items: center;
}

.upstream-time-row > * {
  min-width: 0;
}

.upstream-workbench {
  min-height: 0;
  overflow: hidden;
}

.upstream-header-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: .5rem;
  flex-wrap: wrap;
}

.provider-list-header {
  display: grid;
  gap: .75rem;
  padding: 1rem;
  border-bottom: 1px solid var(--border);
}

.provider-list-heading {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: .75rem;
  flex-wrap: wrap;
}

.provider-list-heading__main {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: .75rem;
  flex-wrap: wrap;
}

.provider-filter-grid {
  display: grid;
  grid-template-columns: minmax(220px, 1.4fr) minmax(180px, .6fr);
  gap: .5rem;
  min-width: 0;
}

.provider-panel {
  display: grid;
  min-width: 0;
  grid-template-rows: auto minmax(0, 1fr);
}

.provider-panel__header {
  min-width: 0;
}

.provider-alerts {
  display: flex;
  flex-direction: column;
  gap: .5rem;
  padding: .75rem 1rem 0;
}

.provider-selection-summary {
  color: var(--muted-foreground);
  font-size: .75rem;
  white-space: nowrap;
}

.provider-toolbar__actions {
  display: flex;
  align-items: center;
  gap: .5rem;
  flex-wrap: wrap;
  justify-content: flex-end;
  min-width: 0;
}

.provider-bulk-actions {
  display: flex;
  align-items: center;
  gap: .5rem;
  flex-wrap: wrap;
}

.provider-table-shell {
  min-width: 0;
  overflow-x: auto;
}

.upstream-type-badge {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: .375rem;
}

.upstream-type-badge > span {
  min-width: 0;
}

.upstream-usage-cell {
  display: grid;
  gap: .375rem;
  min-width: 0;
  padding: .25rem 0;
}

.upstream-usage-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, .84fr) minmax(0, 1.08fr) minmax(0, 1.4fr);
  gap: .1875rem;
  min-width: 0;
  min-height: 2.375rem;
}

.upstream-usage-chip {
  --usage-accent: var(--cpa-primary);
  display: grid;
  align-content: center;
  gap: .125rem;
  min-width: 0;
  min-height: 2.375rem;
  padding: .375rem .25rem;
  overflow: hidden;
  background:
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--usage-accent) 5%, var(--cpa-surface-raised)),
      color-mix(in srgb, var(--cpa-surface-muted) 90%, var(--cpa-surface-raised))
    );
  border: 1px solid color-mix(in srgb, var(--usage-accent) 18%, var(--cpa-border));
  border-radius: var(--cpa-radius-sm);
  box-shadow: inset 0 1px 0 color-mix(in srgb, var(--cpa-surface-raised) 70%, transparent);
}

.upstream-usage-chip:nth-child(2) {
  --usage-accent: var(--muted-foreground);
}

.upstream-usage-chip.is-danger {
  --usage-accent: var(--destructive);
}

.upstream-usage-chip:nth-child(3) {
  --usage-accent: var(--cpa-accent-blue);
}

.upstream-usage-chip:nth-child(4) {
  --usage-accent: var(--cpa-accent-orange);
}

.upstream-usage-chip-label,
.upstream-usage-chip-value {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.upstream-usage-chip-label {
  color: color-mix(in srgb, var(--usage-accent) 62%, var(--cpa-text-muted));
  font-size: .625rem;
  font-weight: 700;
  line-height: 1.1;
}

.upstream-usage-chip-value {
  display: block;
  color: var(--cpa-text-strong);
  font-size: .75rem;
  font-weight: 800;
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
}

.upstream-usage-notes {
  display: flex;
  flex-wrap: wrap;
  gap: .25rem .5rem;
  color: var(--muted-foreground);
  font-size: .6875rem;
  line-height: 1.25;
}

.upstream-usage-chip.is-danger .upstream-usage-chip-value {
  color: var(--destructive);
}

.upstream-type-picker {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: .625rem;
}

.upstream-type-option {
  display: flex;
  height: auto;
  min-height: 4rem;
  align-items: center;
  justify-content: flex-start;
  gap: .625rem;
  padding: .75rem;
  text-align: left;
}

.upstream-type-option-copy {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: .125rem;
}

.upstream-type-option-copy strong,
.upstream-type-option-copy small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.upstream-type-option-copy strong {
  color: var(--foreground);
  font-size: .8125rem;
}

.upstream-type-option-copy small {
  color: var(--muted-foreground);
  font-size: .6875rem;
}

.identity-cell {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: .1875rem;
}

.identity-cell strong,
.upstream-remark,
.url-cell {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.identity-cell code,
.upstream-remark,
.url-cell {
  color: var(--muted-foreground);
  font-size: .6875rem;
}

.status-control {
  display: flex;
  align-items: center;
  gap: .5rem;
}

.sheet-body {
  min-height: 0;
  flex: 1;
  overflow-y: auto;
  padding: 0 1rem 1rem;
}

.detail-list {
  display: grid;
  gap: 0;
  margin: 0 0 1rem;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
}

.detail-row {
  display: grid;
  grid-template-columns: 8rem minmax(0, 1fr);
  gap: 1rem;
  padding: .75rem 1rem;
  border-bottom: 1px solid var(--border);
}

.detail-row:last-child {
  border-bottom: 0;
}

.detail-row dt {
  color: var(--muted-foreground);
  font-size: .75rem;
}

.detail-row dd {
  min-width: 0;
  overflow-wrap: anywhere;
}

.upstream-form {
  display: grid;
  gap: 1rem;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
}

.resource-tag-picker {
  display: flex;
  flex-wrap: wrap;
  gap: .5rem;
}

.resource-tag-option {
  display: inline-flex;
  align-items: center;
  gap: .375rem;
  min-height: 2rem;
  padding: .3125rem .625rem;
  border: 1px solid var(--border);
  border-radius: calc(var(--radius) - 2px);
  background: var(--background);
  font-size: .8125rem;
  cursor: pointer;
}

.resource-tag-option:hover {
  background: var(--muted);
}

.switch-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: .75rem;
}

.switch-option {
  min-height: 3.25rem;
  padding: .75rem;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--muted) 22%, transparent);
}

.form-section {
  display: grid;
  gap: .75rem;
  padding: 1rem;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--muted) 18%, transparent);
}

.form-section__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: .75rem;
}

.form-section__actions,
.model-discovery-footer-actions {
  display: flex;
  align-items: center;
  gap: .5rem;
}

.model-discovery-toolbar {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: .5rem;
}

.model-discovery-skeletons {
  display: flex;
  flex-direction: column;
  gap: .5rem;
}

.model-discovery-empty {
  display: grid;
  min-height: 10rem;
  place-items: center;
  color: var(--muted-foreground);
}

.model-discovery-batch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .75rem;
  color: var(--muted-foreground);
  font-size: .75rem;
}

.model-discovery-select-all,
.model-discovery-row {
  display: flex;
  align-items: center;
  cursor: pointer;
}

.model-discovery-select-all {
  gap: .5rem;
  color: var(--foreground);
}

.model-discovery-list {
  max-height: min(44vh, 22rem);
  overflow-y: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
}

.model-discovery-row {
  gap: .75rem;
  min-height: 2.75rem;
  padding: .5rem .75rem;
  border-bottom: 1px solid var(--border);
}

.model-discovery-row:last-child {
  border-bottom: 0;
}

.model-discovery-row:hover {
  background: var(--muted);
}

.model-discovery-row.is-existing {
  cursor: default;
  color: var(--muted-foreground);
}

.model-discovery-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: .125rem;
}

.model-discovery-name,
.model-discovery-meta {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.model-discovery-name {
  font-weight: 500;
}

.model-discovery-meta,
.model-discovery-footer-count {
  color: var(--muted-foreground);
  font-size: .75rem;
}

.form-section__header h3 {
  margin: 0;
  font-size: .875rem;
  font-weight: 600;
}

.form-section__header p {
  margin: .1875rem 0 0;
  color: var(--muted-foreground);
  font-size: .75rem;
}

.form-empty {
  padding: .75rem;
  color: var(--muted-foreground);
  font-size: .75rem;
  text-align: center;
}

.repeat-row {
  display: grid;
  grid-template-columns: minmax(0, .8fr) minmax(0, 1.2fr) 2rem;
  gap: .5rem;
  align-items: center;
}

.repeat-row--models {
  grid-template-columns: repeat(3, minmax(0, 1fr)) 2rem;
}

@media (max-width: 980px) {
  .metric-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 1200px) {
  .upstream-time-row {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 700px) {
  .provider-list-heading {
    align-items: flex-start;
  }

  .provider-toolbar__actions {
    width: 100%;
    justify-content: flex-start;
  }

  .provider-filter-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .upstream-type-picker {
    grid-template-columns: minmax(0, 1fr);
  }

  .detail-row,
  .form-grid,
  .switch-grid,
  .repeat-row,
  .repeat-row--models {
    grid-template-columns: 1fr;
  }

  .detail-row {
    gap: .25rem;
  }

  .repeat-row > :last-child {
    justify-self: end;
  }

  .form-section__header {
    align-items: stretch;
    flex-direction: column;
  }

  .form-section__actions,
  .model-discovery-footer-actions,
  .model-discovery-toolbar {
    width: 100%;
  }

  .form-section__actions > *,
  .model-discovery-footer-actions > * {
    flex: 1;
  }

  .model-discovery-toolbar {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
