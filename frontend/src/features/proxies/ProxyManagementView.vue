<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { Activity, Copy, Pencil, Plus, RefreshCw, Trash2 } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableEmpty, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { apiClient } from '@/shared/api/apiClient'
import { useI18n } from '@/shared/i18n'
import { copyToClipboard } from '@/shared/utils/clipboard'
import { formatDateTime } from '@/shared/utils/format'
import { hasPermission, PERMISSIONS } from '@/features/auth/permissions'
import { useCurrentUser } from '@/features/auth/state/currentUser'
import ProxyEditorDialog from './ProxyEditorDialog.vue'
import {
  listProxies,
  parseProxyURL,
  proxyAddress,
  proxyLabel,
  proxyProtocol,
  proxyProtocolLabel,
  testSavedProxy,
  type ProxyProtocol,
  type ProxyServer,
} from './proxies'

type LatencyState = { status: 'idle' | 'loading' | 'ok' | 'error'; ms?: number; message?: string }

const { errorText, t } = useI18n()
const { currentUser } = useCurrentUser()
const canManageProxies = computed(() => hasPermission(currentUser.value, PERMISSIONS.proxiesManage))
const items = ref<ProxyServer[]>([])
const globalUrl = ref<string | null>(null)
const busy = ref(false)
const testingAll = ref(false)
const search = ref('')
const protocolFilter = ref<'all' | ProxyProtocol>('all')
const latencies = reactive<Record<number, LatencyState>>({})
const editorOpen = ref(false)
const editorProxy = ref<ProxyServer | null>(null)
const deleteTarget = ref<ProxyServer | null>(null)
const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  return items.value.filter((item) => {
    if (protocolFilter.value !== 'all' && proxyProtocol(item.url) !== protocolFilter.value) return false
    if (!query) return true
    return `${item.name} ${item.url} ${proxyAddress(item.url)}`.toLowerCase().includes(query)
  })
})

async function reload() {
  busy.value = true
  globalUrl.value = null
  try {
    items.value = await listProxies()
    try {
      const response = await apiClient.get<{ url?: string }>('/proxies/global')
      globalUrl.value = String(response.url ?? '').trim()
    } catch {
      toast.error(t('无法读取全局代理', 'Unable to read the global proxy'))
    }
  } catch (error) {
    toast.error(errorText(error, '加载代理失败', 'Failed to load proxies'))
  } finally {
    busy.value = false
  }
}

function openEdit(item?: ProxyServer) {
  if (!canManageProxies.value) return
  editorProxy.value = item ?? null
  editorOpen.value = true
}

async function setGlobalProxy(item: ProxyServer, enabled: boolean) {
  if (!canManageProxies.value) return
  if (busy.value || globalUrl.value === null) return
  busy.value = true
  try {
    const current = await apiClient.get<{ url?: string }>('/proxies/global')
    const url = String(current.url ?? '').trim()
    if (url !== globalUrl.value) {
      globalUrl.value = url
      throw new Error(t('全局代理已变化，请重新确认', 'Global proxy changed. Confirm again.'))
    }
    const next = enabled ? item.url : ''
    const saved = await apiClient.put<{ url?: string }>('/proxies/global', { url: next, expected_url: url })
    globalUrl.value = String(saved.url ?? '').trim()
    if (globalUrl.value !== next) throw new Error(t('全局代理未生效，请检查设置', 'The global proxy did not take effect. Check settings.'))
    toast.success(enabled ? t('已设为全局代理', 'Set as global proxy') : t('已取消全局代理', 'Global proxy cleared'))
  } catch (error) {
    toast.error(errorText(error, '更新全局代理失败', 'Failed to update global proxy'))
  } finally {
    busy.value = false
  }
}

async function deleteProxy() {
  if (!canManageProxies.value) return
  const target = deleteTarget.value
  if (!target?.id || busy.value) return
  busy.value = true
  try {
    await apiClient.delete(`/proxies/${target.id}`)
    deleteTarget.value = null
    toast.success(t('代理已删除', 'Proxy deleted'))
    await reload()
  } catch (error) {
    toast.error(errorText(error, '删除代理失败', 'Failed to delete proxy'))
  } finally {
    busy.value = false
  }
}

async function testItem(item: ProxyServer) {
  if (!item.id || latencies[item.id]?.status === 'loading') return
  latencies[item.id] = { status: 'loading' }
  try {
    const result = await testSavedProxy(item.id)
    latencies[item.id] = { status: 'ok', ms: result.latency_ms }
  } catch (error) {
    latencies[item.id] = { status: 'error', message: errorText(error, '延迟测试失败', 'Latency test failed') }
  }
}

async function testAllVisible() {
  if (testingAll.value || !visible.value.length) return
  testingAll.value = true
  try {
    for (const item of visible.value) await testItem(item)
  } finally {
    testingAll.value = false
  }
}

function authDisplay(item: ProxyServer): string {
  const parsed = parseProxyURL(item.url)
  if (!parsed.hasAuth) return t('无认证', 'No auth')
  if (parsed.username && parsed.password) return `${parsed.username} · ••••••`
  return parsed.username || '••••••'
}

function associationSummary(item: ProxyServer): string {
  const accounts = item.accounts ?? []
  const upstreams = item.upstreams ?? []
  if (!accounts.length && !upstreams.length) return t('未关联', 'Unassigned')
  return t(`账号 ${accounts.length} · 上游 ${upstreams.length}`, `Accounts ${accounts.length} · Upstreams ${upstreams.length}`)
}

function associationTooltip(item: ProxyServer): string {
  const lines: string[] = []
  for (const account of item.accounts ?? []) lines.push(`${t('账号', 'Account')}: ${account.name}${account.detail ? ` (${account.detail})` : ''}`)
  for (const upstream of item.upstreams ?? []) lines.push(`${t('上游', 'Upstream')}: ${upstream.name}${upstream.detail ? ` (${upstream.detail})` : ''}`)
  return lines.join('\n') || t('未被任何上游或认证文件使用', 'Not used by any upstream or auth file')
}

function latencyClass(state?: LatencyState): string {
  if (!state || state.status === 'idle') return 'text-muted-foreground'
  if (state.status === 'ok') {
    if ((state.ms ?? 0) < 500) return 'text-emerald-600 dark:text-emerald-400'
    if ((state.ms ?? 0) < 1500) return 'text-amber-600 dark:text-amber-400'
    return 'text-orange-600 dark:text-orange-400'
  }
  if (state.status === 'error') return 'text-destructive'
  return 'text-muted-foreground'
}

async function copyAddress(item: ProxyServer) {
  try {
    await copyToClipboard(proxyAddress(item.url))
    toast.success(t('地址已复制', 'Address copied'))
  } catch (error) {
    toast.error(errorText(error, '复制失败', 'Copy failed'))
  }
}

onMounted(reload)
</script>

<template>
  <section class="page proxy-page">
    <div class="page-toolbar">
      <h1 data-page-title class="page-title">{{ t('代理管理', 'Proxy Management') }}</h1>
      <div class="flex flex-wrap gap-2">
        <Button variant="outline" :disabled="busy || testingAll || !visible.length" @click="testAllVisible">
          <Spinner v-if="testingAll" data-icon="inline-start" /><Activity v-else data-icon="inline-start" />
          {{ t('测试连接', 'Test connections') }}
        </Button>
        <Button variant="outline" :disabled="busy" @click="reload"><RefreshCw data-icon="inline-start" />{{ t('刷新', 'Refresh') }}</Button>
        <Button v-if="canManageProxies" :disabled="busy" @click="openEdit()"><Plus data-icon="inline-start" />{{ t('新增代理', 'Add proxy') }}</Button>
      </div>
    </div>

    <div class="panel proxy-panel">
      <div class="flex flex-wrap items-center gap-3 border-b border-border px-4 py-3">
        <Input v-model="search" class="max-w-sm" :placeholder="t('搜索名称或地址', 'Search name or address')" />
        <Select v-model="protocolFilter">
          <SelectTrigger class="w-36" :aria-label="t('筛选协议', 'Filter protocol')">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              <SelectItem value="all">{{ t('全部协议', 'All protocols') }}</SelectItem>
              <SelectItem value="http">HTTP</SelectItem>
              <SelectItem value="https">HTTPS</SelectItem>
              <SelectItem value="socks5">SOCKS5</SelectItem>
              <SelectItem value="socks5h">SOCKS5H</SelectItem>
            </SelectGroup>
          </SelectContent>
        </Select>
        <span class="ml-auto text-sm text-muted-foreground">
          {{ t('全局代理', 'Global proxy') }} · <code>{{ globalUrl === null ? '—' : globalUrl ? proxyLabel(globalUrl) : t('未设置', 'Not set') }}</code>
        </span>
      </div>

      <div class="overflow-x-auto">
        <Table class="min-w-[1120px]">
          <TableHeader>
            <TableRow>
              <TableHead class="w-[15%]">{{ t('名称', 'Name') }}</TableHead>
              <TableHead class="w-[8%]">{{ t('协议', 'Protocol') }}</TableHead>
              <TableHead class="w-[17%]">{{ t('地址', 'Address') }}</TableHead>
              <TableHead class="w-[12%]">{{ t('认证', 'Authentication') }}</TableHead>
              <TableHead class="w-[14%]">{{ t('关联账号 / 上游', 'Accounts / upstreams') }}</TableHead>
              <TableHead class="w-[11%]">{{ t('延迟', 'Latency') }}</TableHead>
              <TableHead class="w-[11%]">{{ t('创建时间', 'Created') }}</TableHead>
              <TableHead class="w-[7%] text-center">{{ t('全局', 'Global') }}</TableHead>
              <TableHead v-if="canManageProxies" class="w-[5%] text-right">{{ t('操作', 'Actions') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="item in visible" :key="item.id">
              <TableCell class="font-medium">{{ item.name || '—' }}</TableCell>
              <TableCell><Badge variant="secondary">{{ proxyProtocolLabel(item.url) }}</Badge></TableCell>
              <TableCell>
                <div class="flex items-center gap-1.5">
                  <code class="truncate text-xs" :title="proxyLabel(item.url)">{{ proxyAddress(item.url) }}</code>
                  <Button variant="ghost" size="icon-xs" :aria-label="t('复制地址', 'Copy address')" :title="t('复制地址', 'Copy address')" @click="copyAddress(item)"><Copy /></Button>
                </div>
              </TableCell>
              <TableCell><span class="truncate text-sm">{{ authDisplay(item) }}</span></TableCell>
              <TableCell>
                <span class="block truncate text-sm" :title="associationTooltip(item)">{{ associationSummary(item) }}</span>
                <span v-if="item.accounts?.length || item.upstreams?.length" class="block truncate text-xs text-muted-foreground" :title="associationTooltip(item)">
                  {{ [...(item.accounts ?? []).map(entry => entry.name), ...(item.upstreams ?? []).map(entry => entry.name)].slice(0, 2).join('、') }}
                </span>
              </TableCell>
              <TableCell>
                <div class="flex items-center gap-1.5">
                  <span class="text-sm tabular-nums" :class="latencyClass(latencies[item.id])" :title="latencies[item.id]?.message">
                    <template v-if="latencies[item.id]?.status === 'loading'">{{ t('测试中…', 'Testing…') }}</template>
                    <template v-else-if="latencies[item.id]?.status === 'ok'">{{ latencies[item.id]?.ms }} ms</template>
                    <template v-else-if="latencies[item.id]?.status === 'error'">{{ t('失败', 'Failed') }}</template>
                    <template v-else>—</template>
                  </span>
                  <Button variant="ghost" size="icon-xs" :disabled="latencies[item.id]?.status === 'loading'" :aria-label="t(`测试 ${item.name || item.url} 延迟`, `Test latency for ${item.name || item.url}`)" :title="t('测试到 gstatic 的延迟', 'Test latency to gstatic')" @click="testItem(item)"><Activity /></Button>
                </div>
              </TableCell>
              <TableCell class="text-sm text-muted-foreground">{{ item.created_at ? formatDateTime(item.created_at) : '—' }}</TableCell>
              <TableCell class="text-center">
                <Switch
                  :model-value="item.url === globalUrl"
                  :disabled="!canManageProxies || busy || globalUrl === null"
                  :aria-label="t(`将 ${proxyLabel(item.url)} 设为全局代理`, `Set ${proxyLabel(item.url)} as global proxy`)"
                  @update:model-value="setGlobalProxy(item, $event)"
                />
              </TableCell>
              <TableCell v-if="canManageProxies">
                <div class="flex justify-end gap-0.5">
                  <Button variant="ghost" size="icon-sm" :disabled="busy" :aria-label="t(`编辑 ${item.name || proxyLabel(item.url)}`, `Edit ${item.name || proxyLabel(item.url)}`)" :title="t('编辑', 'Edit')" @click="openEdit(item)"><Pencil /></Button>
                  <Button variant="ghost" size="icon-sm" :disabled="busy" :aria-label="t(`删除 ${item.name || proxyLabel(item.url)}`, `Delete ${item.name || proxyLabel(item.url)}`)" :title="t('删除', 'Delete')" @click="deleteTarget = item"><Trash2 /></Button>
                </div>
              </TableCell>
            </TableRow>
            <TableEmpty v-if="!visible.length" :colspan="canManageProxies ? 9 : 8">{{ busy ? t('加载中…', 'Loading…') : t('暂无匹配的代理', 'No matching proxies') }}</TableEmpty>
          </TableBody>
        </Table>
      </div>
    </div>

    <ProxyEditorDialog v-if="canManageProxies" v-model:open="editorOpen" :proxy="editorProxy" @saved="reload" />

    <Dialog v-if="canManageProxies" :open="!!deleteTarget" @update:open="!$event && !busy && (deleteTarget = null)">
      <DialogContent v-if="deleteTarget">
        <DialogHeader>
          <DialogTitle>{{ t('删除代理', 'Delete proxy') }}</DialogTitle>
          <DialogDescription>
            {{ proxyLabel(deleteTarget.url) }} · {{ t('删除后会同时清除全局设置、上游和认证文件中使用此代理的配置。', 'Deleting also clears this proxy from global settings, upstreams and auth files.') }}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" :disabled="busy" @click="deleteTarget = null">{{ t('取消', 'Cancel') }}</Button>
          <Button variant="destructive" :disabled="busy" @click="deleteProxy">{{ t('删除', 'Delete') }}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </section>
</template>

<style scoped>
.proxy-panel {
  border-color: var(--cpa-border);
  box-shadow: var(--cpa-shadow-card);
}

.proxy-page :deep([data-slot="table-container"]) {
  outline: none;
}
</style>
