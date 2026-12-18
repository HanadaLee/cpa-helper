<script setup lang="ts">
import type { Component } from 'vue'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { useConfirmDialog } from '@/shared/ui/confirm-dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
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
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import ModelPriceEditor from '@/features/pricing/components/ModelPriceEditor.vue'
import QuotaMultiplierDialog from '@/features/pricing/components/QuotaMultiplierDialog.vue'
import UsageRepricingDialog from '@/features/usage/components/UsageRepricingDialog.vue'
import TimePicker from '@/shared/ui/TimePicker.vue'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Skeleton } from '@/components/ui/skeleton'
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
  CircleAlert,
  CalendarDays,
  Database,
  History,
  Layers3,
  ListFilter,
  MoreHorizontal,
  Pencil,
  Plus,
  RefreshCw,
  ReceiptText,
  Search,
  Server,
  Settings2,
  Trash2,
} from '@lucide/vue'

import {
  deleteModelPrice,
  getPricingSyncProxySettings,
  getPricingHolidayCalendar,
  listModelPriceCatalog,
  listModelPrices,
  syncModelsDevModelPrices,
  updatePricingSyncProxySettings,
  syncPricingHolidayCalendar,
  updatePricingCalendarSettings,
} from '@/features/pricing/api/pricingApi'
import type {
  PricingSyncProxySettingsPayload,
  ModelPrice,
  ModelPriceCatalogResponse,
  PricingHolidayCalendar,
} from '@/shared/types/api'
import { formatDateTime, formatInteger, formatModelPrice } from '@/shared/utils/format'
import { billingUnitForModel, type RatePrefix } from '@/features/pricing/rates'
import { hasPermission, PERMISSIONS } from '@/features/auth/permissions'
import { useCurrentUser } from '@/features/auth/state/currentUser'
import { useI18n } from '@/shared/i18n'
import FilterCombobox from '@/shared/ui/FilterCombobox.vue'
import TablePaginationFooter from '@/shared/ui/TablePaginationFooter.vue'

type PriceRowStatus = 'missing' | 'synced' | 'manual'
type PriceStatusFilter = 'cpa' | 'missing' | 'synced' | 'manual' | 'library'
type BillingUnit = 'token' | 'request'
type PriceTier = {
  key: string
  label: string
  prefix: RatePrefix
  multiplier: number
}

interface PriceDisplayRow {
  key: string
  in_cpa: boolean
  id: string
  name: string
  owner: string | null
  suggested_provider: string
  price: ModelPrice | null
  provider: string
  model: string
  billing_unit: BillingUnit
  status: PriceRowStatus
}

const message = toast
const dialog = useConfirmDialog()
const { errorText, serverText, t } = useI18n()
const { currentUser } = useCurrentUser()
const canManageModels = computed(() => hasPermission(currentUser.value, PERMISSIONS.modelsManage))
const canSyncModels = computed(() => hasPermission(currentUser.value, PERMISSIONS.modelsSyncManage))
const canRepriceModels = computed(() => hasPermission(currentUser.value, PERMISSIONS.modelsRepricingManage))
const canRepriceUsage = computed(() => hasPermission(currentUser.value, PERMISSIONS.insightsBillingReprice))
const isLoading = ref(false)
const isSyncing = ref(false)
const modalOpen = ref(false)
const editorPrice = ref<Partial<ModelPrice>>({})
const repricingModel = ref('')
const historyPrice = ref<ModelPrice | null>(null)
const proxyModalOpen = ref(false)
const isProxyLoading = ref(false)
const isProxySaving = ref(false)
const calendarModalOpen = ref(false)
const calendarYear = ref(Number(new Intl.DateTimeFormat('en-US', { timeZone: 'Asia/Shanghai', year: 'numeric' }).format(new Date())))
const calendarDays = ref<PricingHolidayCalendar['days']>([])
const calendarSourceURL = ref('')
const calendarConfigured = ref(false)
const calendarSyncedAt = ref<string | null>(null)
const peakOnMakeupDays = ref(false)
const peakPeriods = ref<PricingHolidayCalendar['peak_periods']>([])
const isCalendarLoading = ref(false)
const isCalendarSaving = ref(false)
const isCalendarSyncing = ref(false)
const prices = ref<ModelPrice[]>([])
const catalog = ref<ModelPriceCatalogResponse | null>(null)
const selectedProvider = ref<string | null>(null)
const selectedStatus = ref<PriceStatusFilter | null>('cpa')
const searchQuery = ref('')
const page = ref(1)
const pageSize = ref(20)
const proxyForm = reactive<PricingSyncProxySettingsPayload>({
  enabled: false,
  proxy_url: '',
})

const priceRows = computed<PriceDisplayRow[]>(() => {
  const rows: PriceDisplayRow[] = []
  const catalogPriceIds = new Set<number>()
  for (const model of catalog.value?.models ?? []) {
    if (model.price) {
      catalogPriceIds.add(model.price.id)
    }
    const provider = model.price?.provider || model.suggested_provider || model.owner || providerFromModelId(model.id)
    const billingUnit = billingUnitForPrice(model.price, model.id)
    rows.push({
      key: `catalog:${model.id}`,
      in_cpa: true,
      id: model.id,
      name: model.name || model.id,
      owner: model.owner,
      suggested_provider: model.suggested_provider,
      price: model.price,
      provider,
      model: model.price?.model || model.id,
      billing_unit: billingUnit,
      status: model.price ? priceStatus(model.price, model.id) : 'missing',
    })
  }
  for (const price of prices.value) {
    if (catalogPriceIds.has(price.id)) {
      continue
    }
    rows.push({
      key: `price:${price.id}`,
      in_cpa: false,
      id: price.model,
      name: price.model,
      owner: null,
      suggested_provider: '',
      price,
      provider: price.provider,
      model: price.model,
      billing_unit: billingUnitForPrice(price, price.model),
      status: priceStatus(price, price.model),
    })
  }
  return rows
})

const providerOptions = computed(() =>
  [...new Set(priceRows.value.map((row) => row.provider).filter(Boolean))]
    .sort((a, b) => a.localeCompare(b))
    .map((provider) => ({ label: provider, value: provider })),
)

const pricingSyncProxyHint = computed(() =>
  t(
    '价格数据来自 models.dev；如果当前网络无法访问，可以启用代理后再同步。',
    'Price data is downloaded from models.dev. If it is not reachable from this network, enable a proxy and sync again.',
  ),
)

const statusOptions = computed<Array<{ label: string; value: PriceStatusFilter }>>(() => [
  { label: t('CPA 可用模型', 'CPA available models'), value: 'cpa' },
  { label: t('未定价', 'Unpriced'), value: 'missing' },
  { label: t('自动同步', 'Synced'), value: 'synced' },
  { label: t('手动', 'Manual'), value: 'manual' },
  { label: t('仅有价格', 'Prices only'), value: 'library' },
])

const filteredPrices = computed(() => {
  return priceRows.value.filter((row) => {
    if (selectedProvider.value && row.provider !== selectedProvider.value) {
      return false
    }
    if (selectedStatus.value && !rowMatchesStatus(row, selectedStatus.value)) {
      return false
    }
    return priceMatchesSearch(row)
  })
})

const pagedPrices = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return filteredPrices.value.slice(start, start + pageSize.value)
})

watch([selectedProvider, selectedStatus, searchQuery], () => {
  page.value = 1
})

function updatePricePage(value: number) {
  page.value = value
}

function updatePricePageSize(value: number) {
  pageSize.value = value
  page.value = 1
}

function handleProviderFilterChange(value: unknown) {
  selectedProvider.value = typeof value === 'string' ? value : null
}

function handleStatusFilterChange(value: unknown) {
  selectedStatus.value = statusOptions.value.some((option) => option.value === value)
    ? value as PriceStatusFilter
    : null
}

function normalizePriceSearch(value: string) {
  return value.trim().toLowerCase()
}

function providerFromModelId(modelId: string) {
  const separator = modelId.indexOf('/')
  return separator > 0 ? modelId.slice(0, separator) : ''
}

function billingUnitForPrice(price: ModelPrice | null, fallbackModel: string): BillingUnit {
  if (price?.billing_unit === 'request') {
    return 'request'
  }
  if (price?.billing_unit === 'token') {
    return 'token'
  }
  return billingUnitForModel(price?.model || fallbackModel)
}

function priceReadyForBilling(price: ModelPrice, fallbackModel: string): boolean {
  return billingUnitForPrice(price, fallbackModel) === 'request' ? typeof price.request_usd === 'number' : true
}

function priceStatus(price: ModelPrice, fallbackModel: string): PriceRowStatus {
  if (!priceReadyForBilling(price, fallbackModel)) {
    return 'missing'
  }
  return price.auto_synced ? 'synced' : 'manual'
}

function rowMatchesStatus(row: PriceDisplayRow, status: PriceStatusFilter) {
  switch (status) {
    case 'cpa':
      return row.in_cpa
    case 'library':
      return !row.in_cpa
    default:
      return row.status === status
  }
}

const normalizedSearchQuery = computed(() => normalizePriceSearch(searchQuery.value))

const filteredPriceCount = computed(() => filteredPrices.value.length)

const totalPriceCount = computed(() => priceRows.value.length)
const cpaModelCount = computed(() => catalog.value?.models.length ?? 0)
const unpricedModelCount = computed(
  () => catalog.value?.unpriced_models ?? priceRows.value.filter((row) => row.in_cpa && row.status === 'missing').length,
)
const syncedPriceCount = computed(() => prices.value.filter((price) => price.auto_synced).length)
const manualPriceCount = computed(() => prices.value.filter((price) => !price.auto_synced).length)
const catalogNotice = computed(() => {
  const current = catalog.value
  if (!current) {
    return ''
  }
  if (!current.has_api_keys) {
    return t('尚未绑定 API Key，无法查询 CPA 可用模型。', 'Bind an API key to check which models are available in CPA.')
  }
  if (current.queryable_api_key_count === 0) {
    return t(
      '当前没有可查询的 API Key；已禁用、额度暂停或缺少完整密钥的 Key 不参与模型查询。',
      'No API keys can be queried. Disabled, quota-paused, or incomplete keys are excluded.',
    )
  }
  if (current.errors.length > 0) {
    const details = current.errors
      .slice(0, 3)
      .map((item) =>
        t(
          `${item.description}：${serverText(item.message, '查询失败', 'Query failed')}`,
          `${item.description}: ${serverText(item.message, '查询失败', 'Query failed')}`,
        ),
      )
      .join(t('；', '; '))
    return t(`部分 Key 查询 CPA 模型失败：${details}`, `Some keys failed to query CPA models: ${details}`)
  }
  return ''
})
interface PriceMetricCard {
  key: string
  label: string
  value: string
  footnote: string
  icon: Component
}

const priceMetrics = computed<PriceMetricCard[]>(() => [
  {
    key: 'models',
    label: t('CPA 模型', 'CPA models'),
    value: formatInteger(cpaModelCount.value),
    footnote: catalog.value
      ? t(
          `可查询 Key ${formatInteger(catalog.value.queryable_api_key_count)} / ${formatInteger(catalog.value.api_key_count)}`,
          `Queryable keys ${formatInteger(catalog.value.queryable_api_key_count)} / ${formatInteger(catalog.value.api_key_count)}`,
        )
      : t('等待刷新', 'Waiting for refresh'),
    icon: Layers3,
  },
  {
    key: 'unpriced',
    label: t('未定价', 'Unpriced'),
    value: formatInteger(unpricedModelCount.value),
    footnote: t(
      `筛选后 ${formatInteger(filteredPriceCount.value)} / ${formatInteger(totalPriceCount.value)}`,
      `Filtered ${formatInteger(filteredPriceCount.value)} / ${formatInteger(totalPriceCount.value)}`,
    ),
    icon: Server,
  },
  {
    key: 'synced',
    label: t('自动同步', 'Price sync'),
    value: formatInteger(syncedPriceCount.value),
    footnote: t('自动维护', 'Auto maintained'),
    icon: RefreshCw,
  },
  {
    key: 'manual',
    label: t('手动价格', 'Manual prices'),
    value: formatInteger(manualPriceCount.value),
    footnote: t('优先保留', 'Preserved first'),
    icon: Database,
  },
])

function priceMatchesSearch(row: PriceDisplayRow) {
  if (!normalizedSearchQuery.value) {
    return true
  }
  return (
    row.provider.toLowerCase().includes(normalizedSearchQuery.value) ||
    row.model.toLowerCase().includes(normalizedSearchQuery.value) ||
    row.id.toLowerCase().includes(normalizedSearchQuery.value) ||
    row.name.toLowerCase().includes(normalizedSearchQuery.value) ||
    (row.owner ?? '').toLowerCase().includes(normalizedSearchQuery.value) ||
    row.suggested_provider.toLowerCase().includes(normalizedSearchQuery.value)
  )
}

async function refresh() {
  isLoading.value = true
  try {
    const [nextPrices, nextCatalog] = await Promise.all([listModelPrices(), listModelPriceCatalog()])
    prices.value = nextPrices
    catalog.value = nextCatalog
    const lastPage = Math.max(1, Math.ceil(filteredPrices.value.length / pageSize.value))
    page.value = Math.min(page.value, lastPage)
  } catch (error) {
    message.error(errorText(error, '加载模型价格失败', 'Failed to load model prices'))
  } finally {
    isLoading.value = false
  }
}

function openEditor(price: Partial<ModelPrice> = {}) {
  editorPrice.value = price
  modalOpen.value = true
}

function openCreateForRow(row: PriceDisplayRow) {
  openEditor({
    provider: row.provider || row.suggested_provider || row.owner || '',
    model: row.id,
  })
}

function handlePriceSaved() {
  modalOpen.value = false
  void refresh()
}

async function syncPrices() {
  isSyncing.value = true
  try {
    const result = await syncModelsDevModelPrices()
    message.success(
      t(
        `同步完成：models.dev 价格 ${result.imported} 条，手动价格保留 ${result.skipped_manual} 条`,
        `Sync complete: ${result.imported} models.dev prices imported, ${result.skipped_manual} manual prices preserved`,
      ),
    )
    await refresh()
  } catch (error) {
    const detail = errorText(error, '同步模型价格失败', 'Failed to sync model prices')
    message.error(t(`${detail}。${pricingSyncProxyHint.value}`, `${detail}. ${pricingSyncProxyHint.value}`))
  } finally {
    isSyncing.value = false
  }
}

async function openProxySettings() {
  proxyModalOpen.value = true
  isProxyLoading.value = true
  try {
    const settings = await getPricingSyncProxySettings()
    proxyForm.enabled = settings.enabled
    proxyForm.proxy_url = settings.proxy_url
  } catch (error) {
    message.error(errorText(error, '加载代理配置失败', 'Failed to load proxy settings'))
  } finally {
    isProxyLoading.value = false
  }
}

async function saveProxySettings() {
  const payload: PricingSyncProxySettingsPayload = {
    enabled: proxyForm.enabled,
    proxy_url: proxyForm.proxy_url.trim(),
  }
  if (payload.enabled && !payload.proxy_url) {
    message.error(t('启用代理时必须填写代理地址', 'Proxy URL is required when proxy is enabled'))
    return
  }
  isProxySaving.value = true
  try {
    const saved = await updatePricingSyncProxySettings(payload)
    proxyForm.enabled = saved.enabled
    proxyForm.proxy_url = saved.proxy_url
    proxyModalOpen.value = false
    message.success(t('代理配置已保存', 'Proxy settings saved'))
  } catch (error) {
    message.error(errorText(error, '保存代理配置失败', 'Failed to save proxy settings'))
  } finally {
    isProxySaving.value = false
  }
}

function confirmDelete(row: ModelPrice) {
  dialog.warning({
    title: t('删除价格', 'Delete price'),
    content: `${row.provider} / ${row.model}`,
    positiveText: t('删除', 'Delete'),
    negativeText: t('取消', 'Cancel'),
    onPositiveClick: async () => {
      await deleteModelPrice(row.id)
      message.success(t('模型价格已删除', 'Model price deleted'))
      await refresh()
    },
  })
}

function priceTiers(row: PriceDisplayRow): PriceTier[] {
  const price = row.price
  if (!price) return [{ key: 'base', label: '-', prefix: '', multiplier: 1 }]
  const tiers: PriceTier[] = []
  const addTier = (key: string, label: string, prefix: PriceTier['prefix'], supportsFast = true, supportsUltraFast = true) => {
    tiers.push({ key, label, prefix, multiplier: 1 })
    if (supportsFast && price.fast_enabled) {
      tiers.push({ key: `${key}-fast`, label: `${label} · FAST`, prefix, multiplier: price.fast_multiplier })
    }
    if (supportsUltraFast && price.ultrafast_enabled) {
      tiers.push({ key: `${key}-ultrafast`, label: `${label} · ULTRAFAST`, prefix, multiplier: price.ultrafast_multiplier })
    }
  }
  addTier('base', price.off_peak_enabled ? t('常规 · 空闲', 'Standard · off-peak') : t('常规', 'Standard'), '')
  if (price.off_peak_enabled) addTier('peak', t('常规 · 高峰', 'Standard · peak'), 'peak_')
  if (price.long_context_enabled) {
    const fastSuffix = price.fast_enabled && price.long_context_fast_unsupported ? t(' · 无 FAST', ' · no FAST') : ''
    const suffix = fastSuffix + (price.ultrafast_enabled && price.long_context_ultrafast_unsupported ? t(' · 无 ULTRAFAST', ' · no ULTRAFAST') : '')
    addTier('long', (price.off_peak_enabled ? t('长上下文 · 空闲', 'Long context · off-peak') : t('长上下文', 'Long context')) + suffix, 'long_context_', !price.long_context_fast_unsupported, !price.long_context_ultrafast_unsupported)
    if (price.off_peak_enabled) addTier('long-peak', t('长上下文 · 高峰', 'Long context · peak') + suffix, 'long_context_peak_', !price.long_context_fast_unsupported, !price.long_context_ultrafast_unsupported)
  }
  return tiers
}

function multipliedPriceValue(value: number | null | undefined, multiplier: number): string {
  if (typeof value !== 'number') return '-'
  return formatModelPrice(value, multiplier)
}

function tierPriceValue(row: PriceDisplayRow, tier: PriceTier, field: 'input' | 'output' | 'cache_read' | 'cache_creation' | 'request'): string {
  if (!row.price) return '-'
  if (field === 'request') {
    if (row.billing_unit !== 'request') return '-'
    const requestPrice = tier.prefix === 'peak_' ? row.price.peak_request_usd ?? row.price.request_usd : row.price.request_usd
    return multipliedPriceValue(requestPrice, tier.multiplier)
  }
  if (row.billing_unit === 'request') return '-'
  return multipliedPriceValue(row.price[`${tier.prefix}${field}_usd_per_million`], tier.multiplier)
}

async function loadCalendarYear() {
  isCalendarLoading.value = true
  try {
    applyCalendar(await getPricingHolidayCalendar(calendarYear.value))
  } catch (error) {
    message.error(errorText(error, '加载节假日失败', 'Failed to load holidays'))
  } finally {
    isCalendarLoading.value = false
  }
}

function applyCalendar(calendar: PricingHolidayCalendar) {
  calendarDays.value = calendar.days ?? (calendar.dates ?? []).map((date) => ({ date, name: '', is_off_day: true }))
  calendarSourceURL.value = calendar.source_url || `https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/${calendar.year}.json`
  calendarConfigured.value = calendar.configured
  calendarSyncedAt.value = calendar.synced_at ?? null
  peakOnMakeupDays.value = calendar.peak_on_makeup_days ?? false
  peakPeriods.value = (calendar.peak_periods ?? []).map((period) => ({ ...period }))
}

async function openCalendar() {
  calendarModalOpen.value = true
  await loadCalendarYear()
}

async function syncCalendar() {
  isCalendarSyncing.value = true
  try {
    const pendingPeakOnMakeupDays = peakOnMakeupDays.value
    const pendingPeakPeriods = peakPeriods.value.map((period) => ({ ...period }))
    applyCalendar(await syncPricingHolidayCalendar(calendarYear.value))
    peakOnMakeupDays.value = pendingPeakOnMakeupDays
    peakPeriods.value = pendingPeakPeriods
    message.success(t('节假日已从 holiday-cn 同步', 'Holidays synced from holiday-cn'))
  } catch (error) {
    message.error(errorText(error, '同步节假日失败，已保留本地数据', 'Holiday sync failed; cached data was retained'))
  } finally {
    isCalendarSyncing.value = false
  }
}

async function saveCalendarSettings() {
  isCalendarSaving.value = true
  try {
    const settings = await updatePricingCalendarSettings(peakOnMakeupDays.value, peakPeriods.value)
    peakOnMakeupDays.value = settings.peak_on_makeup_days
    peakPeriods.value = settings.peak_periods
    message.success(t('峰谷计费选项已保存', 'Peak pricing settings saved'))
    calendarModalOpen.value = false
  } catch (error) {
    message.error(errorText(error, '保存计费选项失败', 'Failed to save pricing setting'))
  } finally {
    isCalendarSaving.value = false
  }
}

function billingUnitLabel(row: PriceDisplayRow): string {
  return row.billing_unit === 'request' ? t('按次', 'Per call') : t('按 Token', 'Per token')
}

function billingUnitVariant(row: PriceDisplayRow): 'secondary' | 'outline' {
  return row.billing_unit === 'request' ? 'secondary' : 'outline'
}

function priceStatusLabel(row: PriceDisplayRow): string {
  if (row.status === 'missing') {
    return t('未定价', 'Unpriced')
  }
  return row.status === 'synced'
    ? (row.price?.source === 'models.dev' ? 'models.dev' : t('历史同步', 'Legacy sync'))
    : t('手动', 'Manual')
}

function priceStatusVariant(row: PriceDisplayRow): 'destructive' | 'secondary' | 'outline' {
  if (row.status === 'missing') {
    return 'destructive'
  }
  return row.status === 'synced' ? 'secondary' : 'outline'
}

onMounted(() => {
  void refresh()
})

</script>

<template>
  <section class="page price-page">
    <div class="page-toolbar">
      <h1 data-page-title class="page-title">{{ t('模型管理', 'Model Management') }}</h1>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <Button v-if="canSyncModels" variant="outline" :disabled="isSyncing" @click="syncPrices">
          <Spinner v-if="isSyncing" data-icon="inline-start" />
          <RefreshCw v-else data-icon="inline-start" />
          {{ t('同步 models.dev', 'Sync models.dev') }}
        </Button>
        <Button v-if="canSyncModels" variant="outline" :disabled="isSyncing" @click="openProxySettings">
          <Settings2 data-icon="inline-start" />
          {{ t('代理配置', 'Proxy settings') }}
        </Button>
        <Button v-if="canSyncModels" variant="outline" @click="openCalendar">
          <CalendarDays data-icon="inline-start" />
          {{ t('节假日日历', 'Holiday calendar') }}
        </Button>
        <Button v-if="canManageModels" @click="openEditor()">
          <Plus data-icon="inline-start" />
          {{ t('新增价格', 'Add price') }}
        </Button>
      </div>
    </div>

    <div class="metric-grid price-metrics">
      <Card v-for="metric in priceMetrics" :key="metric.key" class="price-metric-card border border-border ring-0">
        <CardHeader class="flex flex-row items-start justify-between gap-3">
          <div class="flex min-w-0 flex-col gap-1">
            <CardDescription>{{ metric.label }}</CardDescription>
            <CardTitle class="text-2xl tabular-nums">{{ metric.value }}</CardTitle>
          </div>
          <div class="flex size-9 items-center justify-center rounded-lg bg-primary/10 text-primary" aria-hidden="true">
            <component :is="metric.icon" class="size-5" />
          </div>
        </CardHeader>
        <CardContent class="text-xs text-muted-foreground">
          {{ metric.footnote }}
        </CardContent>
      </Card>
    </div>

    <section class="panel table-panel price-table-panel">
      <div class="price-table-top">
        <Alert v-if="catalogNotice" class="price-alert">
          <CircleAlert />
          <AlertDescription>{{ catalogNotice }}</AlertDescription>
        </Alert>

        <div class="table-toolbar">
          <div class="price-toolbar-layout">
            <div class="price-filters">
              <span class="filter-label">{{ t('筛选', 'Filters') }}</span>

              <FilterCombobox
                class="provider-filter"
                :model-value="selectedProvider"
                :options="providerOptions"
                :placeholder="t('服务商', 'Provider')"
                :search-placeholder="t('搜索服务商', 'Search providers')"
                :empty-text="t('没有匹配的服务商', 'No matching providers')"
                :icon="Server"
                @update:model-value="handleProviderFilterChange"
              />

              <FilterCombobox
                class="status-filter"
                :model-value="selectedStatus"
                :options="statusOptions"
                :placeholder="t('状态', 'Status')"
                :icon="ListFilter"
                :searchable="false"
                @update:model-value="handleStatusFilterChange"
              />

              <InputGroup class="price-search">
                <InputGroupAddon>
                  <Search />
                </InputGroupAddon>
                <InputGroupInput
                  v-model="searchQuery"
                  :placeholder="t('搜索模型或服务商', 'Search models or providers')"
                />
              </InputGroup>
            </div>

            <span class="result-count">
              {{ t(`共 ${filteredPriceCount} / ${totalPriceCount} 条`, `${filteredPriceCount} / ${totalPriceCount} items`) }}
            </span>
          </div>
        </div>
      </div>

      <div class="price-table">
        <Table class="rate-tier-table">
          <TableHeader class="sticky top-0 bg-card">
            <TableRow>
              <TableHead class="price-model-column w-[190px]">{{ t('模型', 'Model') }}</TableHead>
              <TableHead class="price-secondary-column w-[70px]">{{ t('服务商', 'Provider') }}</TableHead>
              <TableHead class="w-[175px]">{{ t('费率档位', 'Rate tier') }}</TableHead>
              <TableHead class="w-[88px] text-right whitespace-normal leading-tight">{{ t('每次', 'Per call') }}</TableHead>
              <TableHead class="w-[88px] text-right whitespace-normal leading-tight">{{ t('输入 /MTok', 'Input /MTok') }}</TableHead>
              <TableHead class="w-[88px] text-right whitespace-normal leading-tight">{{ t('输出 /MTok', 'Output /MTok') }}</TableHead>
              <TableHead class="price-secondary-column w-[88px] text-right whitespace-normal leading-tight">{{ t('缓存读 /MTok', 'Cache read /MTok') }}</TableHead>
              <TableHead class="price-secondary-column w-[88px] text-right whitespace-normal leading-tight">{{ t('缓存写 /MTok', 'Cache write /MTok') }}</TableHead>
              <TableHead class="w-[70px]">
                <span class="sr-only">{{ t('操作', 'Actions') }}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <template v-if="isLoading && filteredPrices.length === 0">
              <TableRow v-for="rowIndex in 8" :key="`price-skeleton-${rowIndex}`">
                <TableCell v-for="columnIndex in 9" :key="columnIndex" :class="{ 'price-secondary-column': [2, 7, 8].includes(columnIndex) }">
                  <Skeleton class="h-4 w-full" />
                </TableCell>
              </TableRow>
            </template>

            <TableEmpty v-else-if="filteredPrices.length === 0" :colspan="9">
              <template v-if="selectedStatus === 'cpa' && !cpaModelCount">
                {{ t('暂无 CPA 可用模型', 'No models available in CPA') }}
                <Button v-if="prices.length" variant="link" size="sm" @click="selectedStatus = null">
                  {{ t('查看全部价格', 'View all prices') }}
                </Button>
              </template>
              <template v-else>{{ t('暂无匹配的模型', 'No matching models') }}</template>
            </TableEmpty>

            <TableRow v-for="row in pagedPrices" v-else :key="row.key">
              <TableCell>
                <div class="model-cell">
                  <div class="model-title-row">
                    <span class="model-name" :title="row.id">{{ row.id }}</span>
                  </div>
                  <div v-if="row.name && row.name !== row.id" class="model-sub" :title="row.name">
                    {{ row.name }}
                  </div>
                  <div class="model-price-badges">
                    <Badge :variant="priceStatusVariant(row)">{{ priceStatusLabel(row) }}</Badge>
                    <Badge :variant="billingUnitVariant(row)">{{ billingUnitLabel(row) }}</Badge>
                    <Badge v-if="row.in_cpa" variant="secondary" :title="t('CPA 可用模型', 'CPA available model')">CPA</Badge>
                    <Badge v-if="row.price && (row.price.quota_multiplier ?? 1) !== 1" variant="outline">
                      {{ t('用户', 'User') }} ×{{ row.price.quota_multiplier }}
                    </Badge>
                  </div>
                </div>
              </TableCell>
              <TableCell class="price-secondary-column">
                <div class="provider-cell">
                  <div class="provider-main" :title="row.provider || '-'">{{ row.provider || '-' }}</div>
                  <div v-if="row.owner && row.owner !== row.provider" class="model-sub">
                    {{ t('所有者', 'Owner') }}: {{ row.owner }}
                  </div>
                </div>
              </TableCell>
              <TableCell>
                <div class="rate-tier-stack">
                  <div v-for="tier in priceTiers(row)" :key="tier.key" class="rate-tier-line" :title="tier.label">{{ tier.label }}</div>
                </div>
              </TableCell>
              <TableCell class="text-right tabular-nums"><div class="rate-tier-stack"><div v-for="tier in priceTiers(row)" :key="tier.key" class="rate-tier-line">{{ tierPriceValue(row, tier, 'request') }}</div></div></TableCell>
              <TableCell class="text-right tabular-nums"><div class="rate-tier-stack"><div v-for="tier in priceTiers(row)" :key="tier.key" class="rate-tier-line">{{ tierPriceValue(row, tier, 'input') }}</div></div></TableCell>
              <TableCell class="text-right tabular-nums"><div class="rate-tier-stack"><div v-for="tier in priceTiers(row)" :key="tier.key" class="rate-tier-line">{{ tierPriceValue(row, tier, 'output') }}</div></div></TableCell>
              <TableCell class="price-secondary-column text-right tabular-nums"><div class="rate-tier-stack"><div v-for="tier in priceTiers(row)" :key="tier.key" class="rate-tier-line">{{ tierPriceValue(row, tier, 'cache_read') }}</div></div></TableCell>
              <TableCell class="price-secondary-column text-right tabular-nums"><div class="rate-tier-stack"><div v-for="tier in priceTiers(row)" :key="tier.key" class="rate-tier-line">{{ tierPriceValue(row, tier, 'cache_creation') }}</div></div></TableCell>
              <TableCell class="text-right">
                <div class="flex items-center justify-end">
                  <DropdownMenu v-if="row.price && (canManageModels || (row.status !== 'missing' && canRepriceUsage) || canRepriceModels)">
                    <DropdownMenuTrigger as-child>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        class="price-actions-trigger"
                        :aria-label="t(`打开 ${row.id} 的操作菜单`, `Open actions for ${row.id}`)"
                      >
                        <MoreHorizontal />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" :side-offset="4" class="w-40">
                      <DropdownMenuGroup>
                        <DropdownMenuItem v-if="canManageModels" @select="openEditor(row.price)">
                          <Pencil />
                          <span>{{ t('编辑', 'Edit') }}</span>
                        </DropdownMenuItem>
                        <DropdownMenuItem v-if="row.status !== 'missing' && canRepriceUsage" @select="repricingModel = row.id">
                          <ReceiptText />
                          <span>{{ t('补计费用', 'Settle usage') }}</span>
                        </DropdownMenuItem>
                        <DropdownMenuItem v-if="canRepriceModels" @select="historyPrice = row.price">
                          <History />
                          <span>{{ t('覆盖历史倍率', 'Apply to history') }}</span>
                        </DropdownMenuItem>
                        <DropdownMenuItem v-if="canManageModels" variant="destructive" @select="confirmDelete(row.price)">
                          <Trash2 />
                          <span>{{ t('删除', 'Delete') }}</span>
                        </DropdownMenuItem>
                      </DropdownMenuGroup>
                    </DropdownMenuContent>
                  </DropdownMenu>
                  <Button v-else-if="!row.price && canManageModels" variant="ghost" size="sm" @click="openCreateForRow(row)">{{ t('设价', 'Set') }}</Button>
                </div>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>

        <div v-if="isLoading && filteredPrices.length > 0" class="table-loading-overlay">
          <Spinner />
        </div>
      </div>

      <TablePaginationFooter
        :page="page"
        :page-size="pageSize"
        :total="filteredPriceCount"
        @update:page="updatePricePage"
        @update:page-size="updatePricePageSize"
      />
    </section>

    <UsageRepricingDialog v-if="repricingModel" :filters="{ scope: 'admin', model: repricingModel }" @close="repricingModel = ''" />
    <QuotaMultiplierDialog v-if="historyPrice" :price="historyPrice" @close="historyPrice = null" />
    <Dialog v-model:open="modalOpen">
      <DialogContent class="overflow-hidden p-0 sm:max-w-3xl">
        <ModelPriceEditor :initial="editorPrice" @cancel="modalOpen = false" @saved="handlePriceSaved" />
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="proxyModalOpen">
      <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <form class="flex flex-col gap-5" @submit.prevent="saveProxySettings">
          <DialogHeader>
            <DialogTitle>{{ t('models.dev 代理配置', 'models.dev proxy settings') }}</DialogTitle>
            <DialogDescription>
              {{ t('为 models.dev 价格同步配置网络代理。', 'Configure a network proxy for models.dev price synchronization.') }}
            </DialogDescription>
          </DialogHeader>

          <Alert>
            <CircleAlert />
            <AlertDescription>{{ pricingSyncProxyHint }}</AlertDescription>
          </Alert>

          <FieldGroup>
            <Field orientation="horizontal" class="proxy-switch-row">
              <FieldContent>
                <FieldLabel for="pricing-sync-proxy-enabled">{{ t('使用代理', 'Use proxy') }}</FieldLabel>
                <FieldDescription>
                  {{ t('同步时通过下方代理地址访问 GitHub。', 'Use the proxy URL below when synchronizing from GitHub.') }}
                </FieldDescription>
              </FieldContent>
              <Switch
                id="pricing-sync-proxy-enabled"
                v-model="proxyForm.enabled"
                :disabled="isProxyLoading || isProxySaving"
              />
            </Field>
            <Field :data-disabled="!proxyForm.enabled || isProxyLoading || isProxySaving || undefined">
              <FieldLabel for="pricing-sync-proxy-url">{{ t('代理地址', 'Proxy URL') }}</FieldLabel>
              <Input
                id="pricing-sync-proxy-url"
                v-model="proxyForm.proxy_url"
                :disabled="!proxyForm.enabled || isProxyLoading || isProxySaving"
                :placeholder="t('http://127.0.0.1:7890 或 socks5://127.0.0.1:1080', 'http://127.0.0.1:7890 or socks5://127.0.0.1:1080')"
              />
            </Field>
          </FieldGroup>

          <DialogFooter>
            <Button type="button" variant="outline" :disabled="isProxySaving" @click="proxyModalOpen = false">
              {{ t('取消', 'Cancel') }}
            </Button>
            <Button type="submit" :disabled="isProxySaving">
              <Spinner v-if="isProxySaving" data-icon="inline-start" />
              {{ t('保存', 'Save') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="calendarModalOpen">
      <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-xl">
        <form class="flex flex-col gap-5" @submit.prevent="saveCalendarSettings">
          <DialogHeader>
            <DialogTitle>{{ t('峰谷计费节假日日历', 'Peak pricing holiday calendar') }}</DialogTitle>
            <DialogDescription>{{ t('从 holiday-cn 获取放假与调休上班日期；后台每日自动刷新当前年份，失败时保留本地缓存。未公布年份全天使用空闲费率。', 'Fetch off-days and makeup workdays from holiday-cn. The server refreshes the current year daily and retains cached data on failure. Unpublished years use off-peak rates all day.') }}</DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel for="pricing-calendar-year">{{ t('年份', 'Year') }}</FieldLabel>
              <InputGroup>
                <InputGroupInput id="pricing-calendar-year" v-model.number="calendarYear" type="number" min="2000" max="2100" step="1" :disabled="isCalendarLoading || isCalendarSaving || isCalendarSyncing" />
                <InputGroupAddon align="inline-end">
                  <Button type="button" variant="ghost" size="sm" :disabled="isCalendarLoading || isCalendarSaving || isCalendarSyncing" @click="loadCalendarYear">{{ t('查看缓存', 'View cache') }}</Button>
                </InputGroupAddon>
              </InputGroup>
            </Field>
            <Field>
              <div class="flex items-center justify-between gap-2">
                <FieldLabel>{{ t('日期数据', 'Calendar data') }}</FieldLabel>
                <Button type="button" variant="outline" size="sm" :disabled="isCalendarLoading || isCalendarSyncing || isCalendarSaving" @click="syncCalendar">
                  <Spinner v-if="isCalendarSyncing" data-icon="inline-start" />
                  <RefreshCw v-else data-icon="inline-start" />
                  {{ t('从 holiday-cn 同步', 'Sync from holiday-cn') }}
                </Button>
              </div>
              <FieldDescription>{{ calendarSyncedAt ? t(`最近同步：${formatDateTime(calendarSyncedAt)}`, `Last synced: ${formatDateTime(calendarSyncedAt)}`) : calendarConfigured ? t('正在使用本地预置数据，尚未从 holiday-cn 同步。', 'Using preloaded local data; not yet synced from holiday-cn.') : t('该年份尚无已公布的节假日数据，全天使用空闲价。', 'No published calendar for this year; off-peak rates apply all day.') }}</FieldDescription>
              <div class="max-h-64 overflow-y-auto rounded-lg border border-border">
                <Table>
                  <TableHeader class="sticky top-0 bg-card">
                    <TableRow>
                      <TableHead>{{ t('日期', 'Date') }}</TableHead>
                      <TableHead>{{ t('节日', 'Holiday') }}</TableHead>
                      <TableHead>{{ t('类型', 'Type') }}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    <TableEmpty v-if="calendarDays.length === 0" :colspan="3">{{ t('暂无已公布日期', 'No published dates') }}</TableEmpty>
                    <TableRow v-for="day in calendarDays" :key="day.date">
                      <TableCell class="font-mono">{{ day.date }}</TableCell>
                      <TableCell>{{ day.name || '-' }}</TableCell>
                      <TableCell><Badge :variant="day.is_off_day ? 'secondary' : 'outline'">{{ day.is_off_day ? t('休息日', 'Off-day') : t('调休上班', 'Makeup workday') }}</Badge></TableCell>
                    </TableRow>
                  </TableBody>
                </Table>
              </div>
            </Field>
            <Field>
              <div class="flex items-center justify-between gap-2">
                <FieldLabel>{{ t('高峰时段（北京时间）', 'Peak hours (Beijing time)') }}</FieldLabel>
                <Button type="button" variant="outline" size="sm" :disabled="peakPeriods.length >= 8 || isCalendarLoading || isCalendarSaving" @click="peakPeriods.push({ start: '', end: '' })">
                  <Plus data-icon="inline-start" />{{ t('添加时段', 'Add period') }}
                </Button>
              </div>
              <FieldDescription>{{ t('仅工作日及开启计费的调休上班日适用；按开始时间排序，时段不可重叠或跨日。', 'Applies only on workdays and opted-in makeup days. Order by start time; periods cannot overlap or cross midnight.') }}</FieldDescription>
              <div v-for="(period, index) in peakPeriods" :key="index" class="flex items-center gap-2">
                <TimePicker v-model="period.start" :aria-label="t(`第 ${index + 1} 段开始时间`, `Period ${index + 1} start`)" :disabled="isCalendarLoading || isCalendarSaving" />
                <span class="text-muted-foreground">–</span>
                <TimePicker v-model="period.end" :aria-label="t(`第 ${index + 1} 段结束时间`, `Period ${index + 1} end`)" :disabled="isCalendarLoading || isCalendarSaving" />
                <Button type="button" variant="ghost" size="icon-sm" :aria-label="t(`删除第 ${index + 1} 段`, `Remove period ${index + 1}`)" :disabled="peakPeriods.length <= 1 || isCalendarLoading || isCalendarSaving" @click="peakPeriods.splice(index, 1)"><Trash2 /></Button>
              </div>
            </Field>
            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel for="pricing-peak-on-makeup-days">{{ t('调休日按高峰价计算', 'Charge peak rates on makeup workdays') }}</FieldLabel>
                <FieldDescription>{{ t('仅对数据源标记的调休上班日生效，并且仅在上方设置的高峰时段使用高峰价；普通周末仍为空闲价。', 'Only published makeup workdays use peak rates during the configured hours. Ordinary weekends remain off-peak.') }}</FieldDescription>
              </FieldContent>
              <Switch id="pricing-peak-on-makeup-days" v-model="peakOnMakeupDays" :disabled="isCalendarLoading || isCalendarSyncing || isCalendarSaving" />
            </Field>
            <a v-if="calendarSourceURL" :href="calendarSourceURL" target="_blank" rel="noopener noreferrer" class="text-sm text-primary underline-offset-4 hover:underline">{{ t('查看年份数据源', 'View yearly data source') }}</a>
          </FieldGroup>
          <DialogFooter>
            <Button type="button" variant="outline" @click="calendarModalOpen = false">{{ t('取消', 'Cancel') }}</Button>
            <Button type="submit" :disabled="isCalendarLoading || isCalendarSyncing || isCalendarSaving">{{ t('保存选项', 'Save setting') }}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </section>
</template>
<style src="@/styles/rate-tiers.css"></style>
<style scoped>
.price-metrics {
  grid-template-columns: repeat(4, minmax(150px, 1fr));
}

.price-metric-card {
  min-width: 0;
}

@media (max-width: 1100px) {
  .price-secondary-column {
    display: none;
  }

  .price-model-column {
    width: 170px;
  }
}

.price-metric-card :deep([data-slot="card-header"]) {
  padding-bottom: 10px;
}

.price-metric-card :deep([data-slot="card-content"]) {
  padding-top: 0;
}

.price-table-panel,
.price-table {
  max-width: 100%;
  min-width: 0;
  min-height: 0;
}

.price-table-panel {
  overflow: hidden;
  padding: 0;
}

.price-table-top {
  display: grid;
  gap: 8px;
}

.table-toolbar {
  padding: 12px 16px;
  border-bottom: 1px solid var(--border);
  background: transparent;
}

.price-toolbar-layout {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
  min-width: 0;
}

.price-filters {
  display: flex;
  flex: 1 1 auto;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
  max-width: 100%;
}

.filter-label,
.result-count {
  color: var(--muted-foreground);
  font-size: 12px;
  white-space: nowrap;
}

.provider-filter {
  width: 210px;
}

.status-filter {
  width: 160px;
}

.price-search {
  width: min(300px, 100%);
}

.price-table {
  position: relative;
  overflow: hidden;
  background: transparent;
}

.table-loading-overlay {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  background: color-mix(in oklch, var(--background) 62%, transparent);
}

.price-actions-trigger {
  color: var(--muted-foreground);
}

.model-cell,
.provider-cell {
  min-width: 0;
}

.model-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.model-price-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 4px;
}

.model-name,
.provider-main {
  max-width: 100%;
  min-width: 0;
  overflow: hidden;
  color: var(--foreground);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.model-sub {
  margin-top: 2px;
  overflow: hidden;
  color: var(--muted-foreground);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.proxy-switch-row {
  gap: 20px;
  padding: 14px 16px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: color-mix(in oklch, var(--muted) 45%, transparent);
}

@media (max-width: 980px) {
  .price-toolbar-layout {
    align-items: flex-start;
    flex-direction: column;
  }

  .provider-filter {
    width: min(200px, calc(100vw - 32px));
  }

  .status-filter {
    width: min(170px, calc(100vw - 32px));
  }

  .price-search {
    width: min(260px, calc(100vw - 32px));
  }
}

@media (max-width: 620px) {
  .price-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .price-filters {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    width: 100%;
  }

  .filter-label {
    display: none;
  }

  .provider-filter,
  .status-filter,
  .price-search {
    width: 100%;
  }

  .price-search {
    grid-column: 1 / -1;
  }

}
</style>
