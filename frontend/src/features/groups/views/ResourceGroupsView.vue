<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { FolderKanban, KeyRound, Network, Pencil, Plus, RefreshCw, ShieldCheck, Trash2, Users } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableEmpty, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import {
  createResourceGroup,
  deleteResourceGroup,
  getResourceGroupResources,
  listResourceGroups,
  synchronizeResourceGroups,
  updateResourceGroup,
  type ResourceGroup,
  type ResourceGroupResources,
  type ResourceGroupSyncMeta,
  type ResourceGroupUpstreamOption,
} from '@/features/groups/api/groupsApi'
import { useI18n } from '@/shared/i18n'
import { useConfirmDialog } from '@/shared/ui/confirm-dialog'
import { formatDateTime } from '@/shared/utils/format'

interface UpstreamChoice extends ResourceGroupUpstreamOption {
  unavailable?: boolean
}

const { errorText, t } = useI18n()
const confirm = useConfirmDialog()
const groups = ref<ResourceGroup[]>([])
const resources = ref<ResourceGroupResources>({
  users: [],
  upstreams: [],
  credentials: [],
  core_error: '',
  sync: { last_success_at: null, last_error: '', updated_at: null },
})
const sync = ref<ResourceGroupSyncMeta>({ last_success_at: null, last_error: '', updated_at: null })
const loading = ref(false)
const saving = ref(false)
const synchronizing = ref(false)
const editorOpen = ref(false)
const editingID = ref<number | null>(null)
const editingOriginal = ref<ResourceGroup | null>(null)
const userSearch = ref('')
const upstreamSearch = ref('')
const credentialSearch = ref('')
const formName = ref('')
const formDescription = ref('')
const selectedUsers = ref<number[]>([])
const selectedUpstreams = ref<string[]>([])
const selectedAuthFiles = ref<string[]>([])

const sectionLabels: Record<string, string> = {
  'gemini-api-key': 'Gemini',
  'interactions-api-key': 'Interactions',
  'codex-api-key': 'Codex',
  'xai-api-key': 'xAI',
  'meta-api-key': 'Meta',
  'claude-api-key': 'Claude',
  'vertex-api-key': 'Vertex',
  'openai-compatibility': t('OpenAI 兼容', 'OpenAI Compatible'),
}

const userByID = computed(() => new Map(resources.value.users.map(item => [item.id, item])))
const credentialByKey = computed(() => new Map(resources.value.credentials.map(item => [item.key, item])))
const upstreamChoices = computed<UpstreamChoice[]>(() => {
  const choices: UpstreamChoice[] = resources.value.upstreams.map(item => ({ ...item }))
  const known = new Set(choices.map(item => item.key))
  for (const ref of editingOriginal.value?.upstreams ?? []) {
    if (known.has(ref.key)) continue
    known.add(ref.key)
    choices.push({
      section: '',
      family: '',
      group_index: 0,
      key_index: 0,
      group_name: '',
      credential_id: ref.credential_id,
      key: ref.key,
      fingerprint: ref.fingerprint,
      base_url: '',
      key_hint: '',
      assignable: false,
      unavailable: true,
    })
  }
  return choices
})
const credentialChoices = computed(() => {
  const choices = resources.value.credentials.map(item => ({ ...item, unavailable: false }))
  const known = new Set(choices.map(item => item.key))
  for (const name of editingOriginal.value?.auth_files ?? []) {
    if (known.has(name)) continue
    known.add(name)
    choices.push({
      name,
      key: name,
      provider: '',
      email: '',
      label: '',
      unavailable: true,
    })
  }
  return choices
})
const filteredUsers = computed(() => {
  const query = userSearch.value.trim().toLowerCase()
  return resources.value.users.filter(item => !query || `${item.username} ${item.nickname}`.toLowerCase().includes(query))
})
const filteredUpstreams = computed(() => {
  const query = upstreamSearch.value.trim().toLowerCase()
  return upstreamChoices.value.filter(item => !item.assignable || !query || upstreamText(item).toLowerCase().includes(query))
})
const filteredCredentials = computed(() => {
  const query = credentialSearch.value.trim().toLowerCase()
  return credentialChoices.value.filter(item => !query || `${item.name} ${item.provider} ${item.email} ${item.label}`.toLowerCase().includes(query))
})
const selectedCount = computed(() => selectedUsers.value.length + selectedUpstreams.value.length + selectedAuthFiles.value.length)

function resetForm() {
  editingID.value = null
  editingOriginal.value = null
  formName.value = ''
  formDescription.value = ''
  selectedUsers.value = []
  selectedUpstreams.value = []
  selectedAuthFiles.value = []
  userSearch.value = ''
  upstreamSearch.value = ''
  credentialSearch.value = ''
}

async function loadGroups() {
  loading.value = true
  try {
    const [groupResponse, resourceResponse] = await Promise.all([
      listResourceGroups(),
      getResourceGroupResources(),
    ])
    groups.value = groupResponse.items
    sync.value = groupResponse.sync
    resources.value = resourceResponse
  } catch (error) {
    toast.error(errorText(error, '加载分组失败', 'Failed to load resource groups'))
  } finally {
    loading.value = false
  }
}

async function runSync(showSuccess = true) {
  if (synchronizing.value) return
  synchronizing.value = true
  try {
    const result = await synchronizeResourceGroups()
    sync.value = result.sync
    if (result.sync.last_error) throw new Error(result.sync.last_error)
    if (showSuccess) toast.success(t('分组授权已同步', 'Group permissions synchronized'))
    await loadGroups()
  } catch (error) {
    toast.error(errorText(error, '同步分组授权失败', 'Failed to synchronize group permissions'))
    await loadGroups()
  } finally {
    synchronizing.value = false
  }
}

function openCreate() {
  resetForm()
  editorOpen.value = true
}

function openEdit(group: ResourceGroup) {
  resetForm()
  editingID.value = group.id
  editingOriginal.value = group
  formName.value = group.name
  formDescription.value = group.description
  selectedUsers.value = [...group.user_ids]
  selectedUpstreams.value = group.upstreams.map(item => item.key)
  selectedAuthFiles.value = [...group.auth_files]
  editorOpen.value = true
}

function toggleValue<T>(values: T[], value: T, checked: boolean | 'indeterminate') {
  if (checked === true) {
    if (!values.includes(value)) values.push(value)
  } else {
    const index = values.indexOf(value)
    if (index >= 0) values.splice(index, 1)
  }
}

function userLabel(item: { username: string; nickname: string }): string {
  return item.nickname.trim() || item.username
}

function upstreamText(item: UpstreamChoice): string {
  const section = sectionLabels[item.section] || item.section || t('已移除的上游', 'Removed upstream')
  return [section, item.group_name, item.base_url, item.key_hint, item.credential_id].filter(Boolean).join(' ')
}

function upstreamTitle(item: UpstreamChoice): string {
  if (item.unavailable) return t(`已移除或未配置的上游：${item.credential_id || item.key}`, `Missing upstream: ${item.credential_id || item.key}`)
  const section = sectionLabels[item.section] || item.section
  const group = item.group_name || t(`配置 #${item.group_index + 1}`, `Config #${item.group_index + 1}`)
  return `${section} · ${group}`
}

function upstreamDetail(item: UpstreamChoice): string {
  if (item.unavailable) return t('当前 CPA 配置中不存在，保存后将从分组移除。', 'Not present in the current CPA configuration. Save to remove it from this group.')
  return [item.base_url || t('继承默认地址', 'Inherited endpoint'), item.key_hint, item.assignable ? '' : t('缺少 API KEY，无法授权', 'No API key; cannot authorize')].filter(Boolean).join(' · ')
}

function groupUserSummary(group: ResourceGroup): string {
  const names = group.user_ids
    .map(id => userByID.value.get(id))
    .filter((item): item is NonNullable<typeof item> => Boolean(item))
    .map(userLabel)
  if (!names.length) return t('无用户', 'No users')
  return names.length <= 3 ? names.join('、') : `${names.slice(0, 3).join('、')} +${names.length - 3}`
}

function credentialTitle(key: string): string {
  return credentialByKey.value.get(key)?.name || key
}

function credentialDetail(item: { provider: string; email: string; label: string }): string {
  return [item.provider, item.email, item.label].filter(Boolean).join(' · ')
}

async function saveGroup() {
  const name = formName.value.trim()
  if (!name) {
    toast.error(t('请输入分组名称', 'Group name is required'))
    return
  }
  if (saving.value) return
  saving.value = true
  try {
    const payload = {
      name,
      description: formDescription.value.trim(),
      user_ids: [...selectedUsers.value],
      upstreams: [...selectedUpstreams.value],
      auth_files: [...selectedAuthFiles.value],
    }
    const response = editingID.value === null
      ? await createResourceGroup(payload)
      : await updateResourceGroup(editingID.value, payload)
    if (response.sync.last_error) {
      toast.error(t(`分组已保存，但同步 CPA Core 失败：${response.sync.last_error}`, `Group saved, but CPA Core synchronization failed: ${response.sync.last_error}`))
    } else {
      toast.success(editingID.value === null ? t('分组已创建', 'Group created') : t('分组已保存', 'Group saved'))
    }
    editorOpen.value = false
    await loadGroups()
  } catch (error) {
    toast.error(errorText(error, '保存分组失败', 'Failed to save resource group'))
  } finally {
    saving.value = false
  }
}

function removeGroup(group: ResourceGroup) {
  confirm.warning({
    title: t(`删除分组「${group.name}」`, `Delete group ${group.name}`),
    content: t(
      '删除后，该分组提供的授权会从 CPA Core 同步撤销；其他分组和手工授权名单不受影响。',
      'Permissions granted by this group will be revoked in CPA Core. Other groups and manual allowlist entries are preserved.',
    ),
    positiveText: t('删除', 'Delete'),
    onPositiveClick: async () => {
      try {
        const result = await deleteResourceGroup(group.id)
        if (result.sync.last_error) {
          toast.error(t(`分组已删除，但同步 CPA Core 失败：${result.sync.last_error}`, `Group deleted, but CPA Core synchronization failed: ${result.sync.last_error}`))
        } else {
          toast.success(t('分组已删除', 'Group deleted'))
        }
        await loadGroups()
      } catch (error) {
        toast.error(errorText(error, '删除分组失败', 'Failed to delete resource group'))
      }
    },
  })
}

onMounted(loadGroups)
</script>

<template>
  <section class="page">
    <div class="page-toolbar">
      <h1 data-page-title class="page-title">{{ t('分组管理', 'Resource Groups') }}</h1>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <Button variant="outline" :disabled="loading" @click="loadGroups">
          <Spinner v-if="loading" data-icon="inline-start" /><RefreshCw v-else data-icon="inline-start" />
          {{ t('刷新', 'Refresh') }}
        </Button>
        <Button variant="outline" :disabled="synchronizing || loading" @click="runSync()">
          <Spinner v-if="synchronizing" data-icon="inline-start" /><ShieldCheck v-else data-icon="inline-start" />
          {{ t('同步授权', 'Sync permissions') }}
        </Button>
        <Button @click="openCreate"><Plus data-icon="inline-start" />{{ t('新增分组', 'New group') }}</Button>
      </div>
    </div>

    <Alert v-if="sync.last_error || resources.core_error" variant="destructive">
      <AlertTitle>{{ t('分组授权同步异常', 'Group permission sync issue') }}</AlertTitle>
      <AlertDescription>
        <span v-if="resources.core_error">{{ resources.core_error }}</span>
        <span v-if="sync.last_error"> {{ sync.last_error }}</span>
      </AlertDescription>
    </Alert>

    <div class="panel">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border p-4">
        <div class="ml-auto flex items-center gap-2 text-sm text-muted-foreground">
          <Badge variant="outline">{{ t(`${groups.length} 个分组`, `${groups.length} groups`) }}</Badge>
          <span v-if="sync.last_success_at">{{ t('最近同步', 'Last synced') }} {{ formatDateTime(sync.last_success_at) }}</span>
        </div>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead class="w-[24%]">{{ t('分组', 'Group') }}</TableHead>
            <TableHead class="w-[24%]">{{ t('用户', 'Users') }}</TableHead>
            <TableHead class="w-[14%]">{{ t('上游', 'Upstreams') }}</TableHead>
            <TableHead class="w-[20%]">{{ t('认证文件', 'Auth files') }}</TableHead>
            <TableHead class="w-[10%]">{{ t('更新时间', 'Updated') }}</TableHead>
            <TableHead class="w-[8%] text-right">{{ t('操作', 'Actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="loading && !groups.length">
            <TableRow v-for="index in 4" :key="index">
              <TableCell v-for="column in 6" :key="column"><Skeleton class="h-4 w-full" /></TableCell>
            </TableRow>
          </template>
          <TableEmpty v-else-if="!groups.length" :colspan="6">
            {{ t('暂无分组。新增分组后，可将用户与上游、认证文件关联以限制访问。', 'No groups yet. Create one to restrict upstreams and auth files to selected users.') }}
          </TableEmpty>
          <TableRow v-for="group in groups" v-else :key="group.id">
            <TableCell>
              <div class="flex min-w-0 flex-col gap-1">
                <span class="font-medium">{{ group.name }}</span>
                <span class="truncate text-xs text-muted-foreground" :title="group.description">{{ group.description || '—' }}</span>
              </div>
            </TableCell>
            <TableCell>
              <div class="flex items-center gap-2">
                <Users class="size-4 text-muted-foreground" aria-hidden="true" />
                <span class="truncate" :title="groupUserSummary(group)">{{ group.user_ids.length ? `${group.user_ids.length} · ${groupUserSummary(group)}` : t('无用户（拒绝所有）', 'No users (deny all)') }}</span>
              </div>
            </TableCell>
            <TableCell>
              <div class="flex items-center gap-2">
                <FolderKanban class="size-4 text-muted-foreground" aria-hidden="true" />
                <span>{{ t(`${group.upstreams.length} 个`, `${group.upstreams.length}`) }}</span>
              </div>
            </TableCell>
            <TableCell>
              <span v-if="!group.auth_files.length" class="text-muted-foreground">—</span>
              <div v-else class="flex flex-wrap gap-1">
                <Badge v-for="name in group.auth_files.slice(0, 2)" :key="name" variant="secondary">{{ credentialTitle(name) }}</Badge>
                <Badge v-if="group.auth_files.length > 2" variant="outline">+{{ group.auth_files.length - 2 }}</Badge>
              </div>
            </TableCell>
            <TableCell class="text-sm text-muted-foreground">{{ formatDateTime(group.updated_at) }}</TableCell>
            <TableCell>
              <div class="flex justify-end gap-1">
                <Button variant="ghost" size="icon-sm" :aria-label="t(`编辑 ${group.name}`, `Edit ${group.name}`)" :title="t('编辑', 'Edit')" @click="openEdit(group)"><Pencil /></Button>
                <Button variant="ghost" size="icon-sm" :aria-label="t(`删除 ${group.name}`, `Delete ${group.name}`)" :title="t('删除', 'Delete')" @click="removeGroup(group)"><Trash2 /></Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <Dialog v-model:open="editorOpen">
      <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-[1120px]">
        <form class="flex flex-col gap-5" @submit.prevent="saveGroup">
          <DialogHeader>
            <DialogTitle class="text-xl">{{ editingID === null ? t('新增分组', 'New group') : t('编辑分组', 'Edit group') }}</DialogTitle>
            <DialogDescription>
              {{ t('填写分组信息，并选择允许访问的用户、上游和认证文件。', 'Enter group details and select the permitted users, upstreams and auth files.') }}
            </DialogDescription>
          </DialogHeader>

          <FieldGroup class="grid gap-3 rounded-xl border border-border bg-muted/25 p-4 sm:grid-cols-[minmax(0,0.85fr)_minmax(0,1.35fr)]">
            <Field>
              <FieldLabel for="group-name">{{ t('分组名称', 'Group name') }}</FieldLabel>
              <Input id="group-name" v-model="formName" maxlength="100" required :disabled="saving" />
            </Field>
            <Field>
              <FieldLabel for="group-description">{{ t('描述', 'Description') }}</FieldLabel>
              <Textarea id="group-description" v-model="formDescription" maxlength="500" rows="2" :disabled="saving" class="min-h-10 resize-none" />
            </Field>
          </FieldGroup>

          <div class="grid gap-3 lg:grid-cols-3">
            <section data-group-panel="users" class="flex min-w-0 flex-col overflow-hidden rounded-xl border border-border bg-card shadow-sm">
              <div class="flex items-center gap-2.5 border-b border-border bg-muted/30 px-3 py-2.5">
                <span class="flex size-7 items-center justify-center rounded-md bg-background text-primary shadow-sm"><Users class="size-4" /></span>
                <span class="text-sm font-semibold">{{ t('用户', 'Users') }}</span>
                <Badge variant="secondary" class="ml-auto tabular-nums">{{ selectedUsers.length }} / {{ resources.users.length }}</Badge>
              </div>
              <div class="p-2 pb-1">
                <Input v-model="userSearch" class="h-8 text-sm" :placeholder="t('搜索用户', 'Search users')" />
              </div>
              <div class="min-h-[220px] max-h-[320px] flex-1 space-y-1 overflow-y-auto p-2 pt-1">
                <div v-if="!filteredUsers.length" class="flex min-h-[190px] items-center justify-center text-sm text-muted-foreground">{{ t('没有匹配的用户', 'No matching users') }}</div>
                <label
                  v-for="user in filteredUsers"
                  :key="user.id"
                  class="flex cursor-pointer items-start gap-2.5 rounded-lg border px-2.5 py-2 transition-colors"
                  :class="selectedUsers.includes(user.id) ? 'border-primary/25 bg-primary/[0.06]' : 'border-transparent hover:bg-muted/50'"
                >
                  <Checkbox class="mt-0.5" :model-value="selectedUsers.includes(user.id)" @update:model-value="toggleValue(selectedUsers, user.id, $event)" />
                  <span class="flex size-7 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">{{ userLabel(user).slice(0, 1).toUpperCase() }}</span>
                  <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span class="truncate text-sm font-medium">{{ userLabel(user) }} <span class="font-normal text-muted-foreground">@{{ user.username }}</span></span>
                    <span class="truncate text-xs text-muted-foreground">{{ t(`${user.api_key_count} 个 API Key`, `${user.api_key_count} API keys`) }}<template v-if="user.is_admin"> · {{ t('管理员', 'Admin') }}</template><template v-if="user.disabled"> · {{ t('已禁用', 'Disabled') }}</template></span>
                  </span>
                </label>
              </div>
            </section>

            <section data-group-panel="upstreams" class="flex min-w-0 flex-col overflow-hidden rounded-xl border border-border bg-card shadow-sm">
              <div class="flex items-center gap-2.5 border-b border-border bg-muted/30 px-3 py-2.5">
                <span class="flex size-7 items-center justify-center rounded-md bg-background text-primary shadow-sm"><Network class="size-4" /></span>
                <span class="text-sm font-semibold">{{ t('上游', 'Upstreams') }}</span>
                <Badge variant="secondary" class="ml-auto tabular-nums">{{ selectedUpstreams.length }} / {{ upstreamChoices.length }}</Badge>
              </div>
              <div class="p-2 pb-1">
                <Input v-model="upstreamSearch" class="h-8 text-sm" :placeholder="t('搜索上游或地址', 'Search upstreams or URLs')" />
              </div>
              <div class="min-h-[220px] max-h-[320px] flex-1 space-y-1 overflow-y-auto p-2 pt-1">
                <div v-if="!filteredUpstreams.length" class="flex min-h-[190px] items-center justify-center text-sm text-muted-foreground">{{ t('没有匹配的上游', 'No matching upstreams') }}</div>
                <label
                  v-for="item in filteredUpstreams"
                  :key="item.key"
                  class="flex items-start gap-2.5 rounded-lg border px-2.5 py-2 transition-colors"
                  :class="[
                    selectedUpstreams.includes(item.key) ? 'border-primary/25 bg-primary/[0.06]' : 'border-transparent hover:bg-muted/50',
                    (!item.assignable && !item.unavailable) ? 'cursor-not-allowed opacity-55' : 'cursor-pointer',
                  ]"
                >
                  <Checkbox
                    class="mt-0.5"
                    :model-value="selectedUpstreams.includes(item.key)"
                    :disabled="!item.assignable && !item.unavailable && !selectedUpstreams.includes(item.key)"
                    @update:model-value="toggleValue(selectedUpstreams, item.key, $event)"
                  />
                  <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span class="truncate text-sm font-medium">{{ upstreamTitle(item) }}</span>
                    <span class="truncate text-xs text-muted-foreground" :title="upstreamDetail(item)">{{ upstreamDetail(item) }}</span>
                    <span v-if="item.credential_id" class="truncate font-mono text-[11px] text-muted-foreground/80">ID: {{ item.credential_id }}</span>
                  </span>
                </label>
              </div>
            </section>

            <section data-group-panel="credentials" class="flex min-w-0 flex-col overflow-hidden rounded-xl border border-border bg-card shadow-sm">
              <div class="flex items-center gap-2.5 border-b border-border bg-muted/30 px-3 py-2.5">
                <span class="flex size-7 items-center justify-center rounded-md bg-background text-primary shadow-sm"><KeyRound class="size-4" /></span>
                <span class="text-sm font-semibold">{{ t('认证文件', 'Auth files') }}</span>
                <Badge variant="secondary" class="ml-auto tabular-nums">{{ selectedAuthFiles.length }} / {{ credentialChoices.length }}</Badge>
              </div>
              <div class="p-2 pb-1">
                <Input v-model="credentialSearch" class="h-8 text-sm" :placeholder="t('搜索认证文件', 'Search auth files')" />
              </div>
              <div class="min-h-[220px] max-h-[320px] flex-1 space-y-1 overflow-y-auto p-2 pt-1">
                <div v-if="!filteredCredentials.length" class="flex min-h-[190px] items-center justify-center text-sm text-muted-foreground">{{ t('没有匹配的认证文件', 'No matching auth files') }}</div>
                <label
                  v-for="item in filteredCredentials"
                  :key="item.key"
                  class="flex cursor-pointer items-start gap-2.5 rounded-lg border px-2.5 py-2 transition-colors"
                  :class="selectedAuthFiles.includes(item.key) ? 'border-primary/25 bg-primary/[0.06]' : 'border-transparent hover:bg-muted/50'"
                >
                  <Checkbox class="mt-0.5" :model-value="selectedAuthFiles.includes(item.key)" @update:model-value="toggleValue(selectedAuthFiles, item.key, $event)" />
                  <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span class="truncate text-sm font-medium">{{ item.name }}</span>
                    <span class="truncate text-xs text-muted-foreground">{{ item.unavailable ? t('当前 CPA 凭证中不存在，保存后将从分组移除。', 'Not present in CPA credentials. Save to remove it from this group.') : credentialDetail(item) || '—' }}</span>
                  </span>
                </label>
              </div>
            </section>
          </div>

          <DialogFooter>
            <div class="mr-auto flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
              <span>{{ t('已选择', 'Selected') }} {{ selectedCount }}</span>
              <Badge variant="outline">{{ t(`用户 ${selectedUsers.length}`, `Users ${selectedUsers.length}`) }}</Badge>
              <Badge variant="outline">{{ t(`上游 ${selectedUpstreams.length}`, `Upstreams ${selectedUpstreams.length}`) }}</Badge>
              <Badge variant="outline">{{ t(`认证文件 ${selectedAuthFiles.length}`, `Auth files ${selectedAuthFiles.length}`) }}</Badge>
            </div>
            <Button type="button" variant="outline" :disabled="saving" @click="editorOpen = false">{{ t('取消', 'Cancel') }}</Button>
            <Button type="submit" :disabled="saving || !formName.trim()">
              <Spinner v-if="saving" data-icon="inline-start" />
              {{ t('保存并同步', 'Save and sync') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </section>
</template>
