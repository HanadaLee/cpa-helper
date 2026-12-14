<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { parseDocument } from 'yaml'
import { Globe, Pencil, Plus, RefreshCw, Trash2 } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { apiClient } from '@/shared/api/apiClient'
import { useI18n } from '@/shared/i18n'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableEmpty, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { getCPAConfig, updateCPAConfig, type CPAConfigResponse } from '@/features/settings/api/settingsApi'
import { cpaConfigPath } from '@/features/settings/components/cpaConfigPaths'
import { listProxies, proxyLabel, type ProxyServer } from './proxies'

const { t } = useI18n()
const items = ref<ProxyServer[]>([])
const globalUrl = ref<string | null>(null)
const busy = ref(false)
const search = ref('')
const draft = ref<ProxyServer | null>(null)
const mode = ref<'edit' | 'delete' | 'global'>('edit')
const visible = computed(() => items.value.filter(item => `${item.name} ${proxyLabel(item.url)}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const title = computed(() => {
  if (mode.value === 'delete') return t('删除代理', 'Delete proxy')
  if (mode.value === 'global') return draft.value?.url === globalUrl.value ? t('取消全局代理', 'Clear global proxy') : t('设为全局代理', 'Set global proxy')
  return draft.value?.id ? t('编辑代理', 'Edit proxy') : t('新增代理', 'Add proxy')
})

function readProxy(config: CPAConfigResponse) {
  const doc = parseDocument(config.content)
  if (doc.errors.length) throw new Error(t('无法解析 CPA 配置', 'Cannot parse CPA configuration'))
  const path = cpaConfigPath({ path: ['proxy-url'] }, config.api_version ?? 0)
  return { doc, path, url: String(doc.getIn(path) ?? '').trim() }
}

async function reload() {
  busy.value = true
  globalUrl.value = null
  try {
    items.value = await listProxies()
    try { globalUrl.value = readProxy(await getCPAConfig()).url } catch {
      toast.error(t('无法读取全局代理，仍可管理代理列表', 'Global settings unavailable. The proxy list is still editable.'))
    }
  } catch { toast.error(t('加载代理失败', 'Failed to load proxies')) } finally { busy.value = false }
}

function open(action: typeof mode.value, item: ProxyServer = { id: 0, name: '', url: '' }) {
  mode.value = action
  draft.value = { ...item }
}

async function submit() {
  const item = draft.value
  if (!item || busy.value) return
  busy.value = true
  try {
    if (mode.value === 'global') {
      const config = await getCPAConfig()
      const { doc, path, url } = readProxy(config)
      if (url !== globalUrl.value) {
        draft.value = null
        globalUrl.value = url
        throw new Error(t('全局代理已变化，请重新确认', 'Global proxy changed. Confirm again.'))
      }
      const next = url === item.url ? '' : item.url
      doc.setIn(path, next)
      const saved = await updateCPAConfig({ ...config, content: doc.toString({ lineWidth: 0 }) })
      globalUrl.value = readProxy(saved).url
      if (globalUrl.value !== next) throw new Error(t('全局代理未生效，请检查设置', 'The global proxy did not take effect. Check settings.'))
    } else if (mode.value === 'delete') {
      await apiClient.delete(`/proxies/${item.id}`)
    } else if (item.id) {
      await apiClient.put(`/proxies/${item.id}`, item)
    } else {
      await apiClient.post('/proxies', item)
    }
    draft.value = null
    toast.success(t('操作成功', 'Done'))
    if (mode.value !== 'global') await reload()
  } catch (error) { toast.error(error instanceof Error ? error.message : t('操作失败', 'Operation failed')) } finally { busy.value = false }
}
onMounted(reload)
</script>

<template>
  <section class="page">
    <div class="page-toolbar">
      <h1 data-page-title class="page-title">{{ t('代理管理', 'Proxy Management') }}</h1>
      <div class="flex gap-2">
        <Button variant="outline" :disabled="busy" @click="reload"><RefreshCw data-icon="inline-start" />{{ t('刷新', 'Refresh') }}</Button>
        <Button :disabled="busy" @click="open('edit')"><Plus data-icon="inline-start" />{{ t('新增代理', 'Add proxy') }}</Button>
      </div>
    </div>
    <div class="rounded-xl border bg-card">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b p-4">
        <Input v-model="search" class="max-w-sm" :placeholder="t('搜索名称或代理地址', 'Search by name or proxy address')" />
        <span class="text-sm text-muted-foreground">{{ t('全局代理', 'Global proxy') }} · {{ globalUrl === null ? '—' : globalUrl ? proxyLabel(globalUrl) : t('未设置', 'Not set') }}</span>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{{ t('名称', 'Name') }}</TableHead>
            <TableHead>{{ t('代理地址', 'Proxy URL') }}</TableHead>
            <TableHead class="text-right">{{ t('操作', 'Actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="item in visible" :key="item.id">
            <TableCell>{{ item.name || '—' }} <Badge v-if="item.url === globalUrl">{{ t('全局', 'Global') }}</Badge></TableCell>
            <TableCell><code>{{ proxyLabel(item.url) }}</code></TableCell>
            <TableCell>
              <div class="flex justify-end gap-1">
                <Button size="sm" variant="outline" :disabled="busy || globalUrl === null" @click="open('global', item)">
                  <Globe data-icon="inline-start" />{{ globalUrl === item.url ? t('取消全局代理', 'Clear global proxy') : t('设为全局代理', 'Set global proxy') }}
                </Button>
                <Button size="sm" variant="ghost" :disabled="busy" @click="open('edit', item)"><Pencil data-icon="inline-start" />{{ t('编辑', 'Edit') }}</Button>
                <Button size="sm" variant="ghost" :disabled="busy || item.url === globalUrl" @click="open('delete', item)"><Trash2 data-icon="inline-start" />{{ t('删除', 'Delete') }}</Button>
              </div>
            </TableCell>
          </TableRow>
          <TableEmpty v-if="!visible.length" :colspan="3">{{ busy ? t('加载中…', 'Loading…') : t('暂无匹配的代理', 'No matching proxies') }}</TableEmpty>
        </TableBody>
      </Table>
    </div>
    <Dialog :open="!!draft" @update:open="!$event && !busy && (draft = null)">
      <DialogContent v-if="draft">
        <DialogHeader>
          <DialogTitle>{{ title }}</DialogTitle>
          <DialogDescription v-if="mode === 'global'">{{ t('将更新系统设置中的全局代理，不修改单独指定代理的上游或凭证。', 'Updates the global proxy in Settings without changing individual overrides.') }} {{ proxyLabel(draft.url) }}</DialogDescription>
          <DialogDescription v-else-if="mode === 'delete'">{{ proxyLabel(draft.url) }} · {{ t('仅从列表移除。读取仍使用此地址的上游或凭证时会重新收录。', 'Only removes this entry. Reading a resource that still uses it will add it again.') }}</DialogDescription>
          <DialogDescription v-else>{{ t('支持 HTTP、HTTPS、SOCKS5 和 SOCKS5H。编辑目录不会批量替换现有配置。', 'Supports HTTP, HTTPS, SOCKS5 and SOCKS5H. Catalog edits do not replace existing settings.') }}</DialogDescription>
        </DialogHeader>
        <FieldGroup v-if="mode === 'edit'">
          <Field><FieldLabel for="proxy-name">{{ t('名称', 'Name') }}</FieldLabel><Input id="proxy-name" v-model="draft.name" maxlength="128" /></Field>
          <Field><FieldLabel for="proxy-url">{{ t('代理 URL', 'Proxy URL') }}</FieldLabel><Input id="proxy-url" v-model="draft.url" :disabled="draft.id !== 0 && items.find(i => i.id === draft?.id)?.url === globalUrl" autocomplete="off" placeholder="socks5://127.0.0.1:1080" /></Field>
        </FieldGroup>
        <DialogFooter>
          <Button variant="outline" :disabled="busy" @click="draft = null">{{ t('取消', 'Cancel') }}</Button>
          <Button :variant="mode === 'delete' ? 'destructive' : 'default'" :disabled="busy || !draft.url.trim()" @click="submit">{{ mode === 'edit' ? t('保存', 'Save') : t('确认', 'Confirm') }}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </section>
</template>
