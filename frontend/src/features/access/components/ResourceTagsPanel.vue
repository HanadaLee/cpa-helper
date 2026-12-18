<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { KeyRound, Lock, Network, Pencil, Plus, RefreshCw, Tags, Trash2 } from '@lucide/vue'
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
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableEmpty, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import {
  createResourceTag,
  deleteResourceTag,
  getAccessResources,
  listResourceTags,
  updateResourceTag,
  type AccessCredentialOption,
  type AccessResourceTag,
  type AccessResources,
  type AccessSyncMeta,
  type AccessUpstreamOption,
} from '@/features/access/api/accessApi'
import { accessTagDescription, accessTagName, isSystemAccessTag, orderAccessTags } from '@/features/access/accessTags'
import { useI18n } from '@/shared/i18n'
import { useConfirmDialog } from '@/shared/ui/confirm-dialog'
import { formatDateTime } from '@/shared/utils/format'

interface UpstreamChoice extends AccessUpstreamOption {
  unavailable?: boolean
}

interface CredentialChoice extends AccessCredentialOption {
  unavailable?: boolean
}

const emit = defineEmits<{ changed: [] }>()
const { errorText, t } = useI18n()
const confirm = useConfirmDialog()
const tags = ref<AccessResourceTag[]>([])
const resources = ref<AccessResources>({
  upstreams: [],
  credentials: [],
  core_error: '',
  sync: { last_success_at: null, last_error: '', updated_at: null },
})
const sync = ref<AccessSyncMeta>({ last_success_at: null, last_error: '', updated_at: null })
const loading = ref(false)
const saving = ref(false)
const search = ref('')
const editorOpen = ref(false)
const editingId = ref<number | null>(null)
const editingOriginal = ref<AccessResourceTag | null>(null)
const formName = ref('')
const formDescription = ref('')
const selectedUpstreams = ref<string[]>([])
const selectedAuthFiles = ref<string[]>([])
const upstreamSearch = ref('')
const credentialSearch = ref('')

const sectionLabels: Record<string, string> = {
  'gemini-api-key': 'Gemini',
  'interactions-api-key': 'Interactions',
  'codex-api-key': 'Codex',
  'xai-api-key': 'xAI',
  'meta-api-key': 'Meta',
  'claude-api-key': 'Claude',
  'vertex-api-key': 'Vertex',
  'openai-compatibility': 'OpenAI Compatible',
}

const upstreamByKey = computed(() => new Map(resources.value.upstreams.map(item => [item.key, item])))
const filteredTags = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return tags.value
  return tags.value.filter(tag => `${accessTagName(tag, t)} ${accessTagDescription(tag, t)}`.toLowerCase().includes(query))
})
const upstreamChoices = computed<UpstreamChoice[]>(() => {
  const choices: UpstreamChoice[] = resources.value.upstreams.filter(item => item.assignable).map(item => ({ ...item }))
  const known = new Set(choices.map(item => item.key))
  for (const ref of editingOriginal.value?.upstreams ?? []) {
    if (known.has(ref.key)) continue
    known.add(ref.key)
    choices.push({
      section: '', family: '', group_index: 0, key_index: 0, group_name: '',
      credential_id: ref.credential_id, key: ref.key, fingerprint: ref.fingerprint,
      base_url: '', key_hint: '', assignable: false, unavailable: true,
    })
  }
  return choices
})
const credentialChoices = computed<CredentialChoice[]>(() => {
  const choices: CredentialChoice[] = resources.value.credentials.map(item => ({ ...item }))
  const known = new Set(choices.map(item => item.key))
  for (const name of editingOriginal.value?.auth_files ?? []) {
    if (known.has(name)) continue
    known.add(name)
    choices.push({ name, key: name, provider: '', email: '', label: '', unavailable: true })
  }
  return choices
})
const filteredUpstreams = computed(() => {
  const query = upstreamSearch.value.trim().toLowerCase()
  return upstreamChoices.value.filter(item => !query || `${upstreamTitle(item)} ${upstreamDetail(item)}`.toLowerCase().includes(query))
})
const filteredCredentials = computed(() => {
  const query = credentialSearch.value.trim().toLowerCase()
  return credentialChoices.value.filter(item => !query || `${item.name} ${item.provider} ${item.email} ${item.label}`.toLowerCase().includes(query))
})

function upstreamTitle(item: UpstreamChoice): string {
  if (item.unavailable) return t(`已移除的上游 ${item.credential_id || item.key}`, `Removed upstream ${item.credential_id || item.key}`)
  const section = sectionLabels[item.section] || item.section
  const group = item.group_name || t(`配置 #${item.group_index + 1}`, `Config #${item.group_index + 1}`)
  return `${section} · ${group}`
}

function upstreamDetail(item: UpstreamChoice): string {
  if (item.unavailable) return t('当前 CPA 配置中不存在', 'Not present in current CPA configuration')
  return [item.base_url || t('继承默认地址', 'Inherited endpoint'), item.key_hint].filter(Boolean).join(' · ')
}

function compactUpstreamName(item: AccessUpstreamOption): string {
  const group = item.group_name || sectionLabels[item.section] || t('上游', 'Upstream')
  return item.key_hint ? `${group} · ${item.key_hint}` : group
}

function normalizedIdentity(value: string | null | undefined): string {
  return (value ?? '').trim().toLowerCase()
}

function upstreamMatchesTag(item: AccessUpstreamOption, tag: AccessResourceTag): boolean {
  return tag.upstreams.some((ref) => {
    const credentialID = normalizedIdentity(item.credential_id)
    const key = normalizedIdentity(item.key)
    const fingerprint = normalizedIdentity(item.fingerprint)
    return (credentialID !== '' && credentialID === normalizedIdentity(ref.credential_id))
      || (key !== '' && key === normalizedIdentity(ref.key))
      || (fingerprint !== '' && fingerprint === normalizedIdentity(ref.fingerprint))
  })
}

function credentialMatchesTag(item: AccessCredentialOption, tag: AccessResourceTag): boolean {
  const name = normalizedIdentity(item.name)
  const key = normalizedIdentity(item.key)
  return tag.auth_files.some((file) => {
    const normalized = normalizedIdentity(file)
    return normalized !== '' && (normalized === name || (key !== '' && normalized === key))
  })
}

const resourceMembershipCounts = computed(() => {
  const upstreams = resources.value.upstreams.filter(item => item.assignable)
  const credentials = resources.value.credentials
  const ordinaryTags = tags.value.filter(tag => !isSystemAccessTag(tag))
  return {
    allUpstreams: upstreams.length,
    allCredentials: credentials.length,
    ungroupedUpstreams: upstreams.filter(item => !ordinaryTags.some(tag => upstreamMatchesTag(item, tag))).length,
    ungroupedCredentials: credentials.filter(item => !ordinaryTags.some(tag => credentialMatchesTag(item, tag))).length,
  }
})

function credentialDetail(item: CredentialChoice): string {
  if (item.unavailable) return t('当前 CPA 凭证中不存在', 'Not present in current CPA credentials')
  return [item.provider, item.email, item.label].filter(Boolean).join(' · ')
}

function upstreamNames(tag: AccessResourceTag): string {
  const names = tag.upstreams.map((ref) => {
    const upstream = upstreamByKey.value.get(ref.key)
    return upstream
      ? compactUpstreamName(upstream)
      : resources.value.core_error
        ? t('上游信息不可用', 'Upstream information unavailable')
        : t('已移除的上游', 'Removed upstream')
  })
  if (!names.length) return ''
  return names.length <= 2 ? names.join('、') : `${names.slice(0, 2).join('、')} +${names.length - 2}`
}

function resourceSummary(tag: AccessResourceTag): string {
  if (isSystemAccessTag(tag)) {
    if (resources.value.core_error) return t('当前资源信息不可用', 'Resource information unavailable')
    const counts = resourceMembershipCounts.value
    const all = tag.system_key === 'all_credentials'
    const upstreamCount = all ? counts.allUpstreams : counts.ungroupedUpstreams
    const credentialCount = all ? counts.allCredentials : counts.ungroupedCredentials
    return t(
      `${upstreamCount + credentialCount} 项资源（${upstreamCount} 个上游 · ${credentialCount} 份凭证）`,
      `${upstreamCount + credentialCount} resources (${upstreamCount} upstreams · ${credentialCount} credentials)`,
    )
  }
  const parts = [upstreamNames(tag), tag.auth_files.length ? t(`${tag.auth_files.length} 份凭证`, `${tag.auth_files.length} credentials`) : ''].filter(Boolean)
  return parts.join(' · ') || '—'
}

async function load() {
  loading.value = true
  try {
    const [tagResponse, resourceResponse] = await Promise.all([listResourceTags(), getAccessResources()])
    tags.value = Array.isArray(tagResponse.items) ? orderAccessTags(tagResponse.items) : []
    sync.value = tagResponse.sync
    resources.value = {
      upstreams: Array.isArray(resourceResponse.upstreams) ? resourceResponse.upstreams : [],
      credentials: Array.isArray(resourceResponse.credentials) ? resourceResponse.credentials : [],
      core_error: resourceResponse.core_error || '',
      sync: resourceResponse.sync,
    }
  } catch (error) {
    toast.error(errorText(error, '加载资源标签失败', 'Failed to load resource tags'))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingId.value = null
  editingOriginal.value = null
  formName.value = ''
  formDescription.value = ''
  selectedUpstreams.value = []
  selectedAuthFiles.value = []
  upstreamSearch.value = ''
  credentialSearch.value = ''
  editorOpen.value = true
  void getAccessResources().then(response => { resources.value = response }).catch(() => undefined)
}

function openEdit(tag: AccessResourceTag) {
  if (isSystemAccessTag(tag)) return
  editingId.value = tag.id
  editingOriginal.value = tag
  formName.value = tag.name
  formDescription.value = tag.description
  selectedUpstreams.value = tag.upstreams.map(ref => ref.key)
  selectedAuthFiles.value = [...tag.auth_files]
  upstreamSearch.value = ''
  credentialSearch.value = ''
  editorOpen.value = true
}

function toggleValue(target: string[], value: string, checked: boolean | 'indeterminate') {
  if (checked === true) {
    if (!target.includes(value)) target.push(value)
  } else {
    const index = target.indexOf(value)
    if (index >= 0) target.splice(index, 1)
  }
}

async function save() {
  const name = formName.value.trim()
  if (!name) {
    toast.error(t('请输入标签名称', 'Tag name is required'))
    return
  }
  if (saving.value) return
  saving.value = true
  try {
    const payload = {
      name,
      description: formDescription.value.trim(),
      upstreams: [...selectedUpstreams.value],
      auth_files: [...selectedAuthFiles.value],
    }
    const response = editingId.value === null
      ? await createResourceTag(payload)
      : await updateResourceTag(editingId.value, payload)
    if (response.sync.last_error) {
      toast.error(t(`标签已保存，但授权同步失败：${response.sync.last_error}`, `Tag saved, but authorization sync failed: ${response.sync.last_error}`))
    } else {
      toast.success(editingId.value === null ? t('资源标签已创建', 'Resource tag created') : t('资源标签已保存', 'Resource tag saved'))
    }
    editorOpen.value = false
    await load()
    emit('changed')
  } catch (error) {
    toast.error(errorText(error, '保存资源标签失败', 'Failed to save resource tag'))
  } finally {
    saving.value = false
  }
}

function remove(tag: AccessResourceTag) {
  if (isSystemAccessTag(tag)) return
  confirm.warning({
    title: t(`删除标签「${tag.name}」`, `Delete tag ${tag.name}`),
    content: t('系统会自动解除关联；失去最后一个资源标签且没有权限类型的策略会被删除，仅保留权限类型的策略继续生效。不再匹配允许策略的资源会继续保持无访问权限。', 'The tag will be unlinked automatically. Policies that lose their last resource tag and have no permission types are deleted; permission-only policies remain active. Resources that no longer match an allow policy remain denied.'),
    positiveText: t('删除', 'Delete'),
    onPositiveClick: async () => {
      try {
        const response = await deleteResourceTag(tag.id)
        if (response.sync.last_error) {
          toast.error(t(`标签已删除，但授权同步失败：${response.sync.last_error}`, `Tag deleted, but authorization sync failed: ${response.sync.last_error}`))
        } else {
          toast.success(t('资源标签已删除', 'Resource tag deleted'))
        }
        await load()
        emit('changed')
      } catch (error) {
        toast.error(errorText(error, '删除资源标签失败', 'Failed to delete resource tag'))
      }
    },
  })
}

onMounted(load)
</script>

<template>
  <div class="flex flex-col gap-3">
    <Alert v-if="sync.last_error || resources.core_error" variant="destructive">
      <AlertTitle>{{ t('资源标签同步异常', 'Resource tag synchronization issue') }}</AlertTitle>
      <AlertDescription>{{ resources.core_error || sync.last_error }}</AlertDescription>
    </Alert>

    <section class="panel overflow-hidden">
      <div class="flex flex-wrap items-center gap-2 border-b border-border px-4 py-3">
        <InputGroup class="w-full sm:w-72">
          <InputGroupAddon><Tags aria-hidden="true" /></InputGroupAddon>
          <InputGroupInput v-model="search" :placeholder="t('搜索资源标签', 'Search resource tags')" />
        </InputGroup>
        <Badge variant="secondary" class="ml-auto tabular-nums">{{ tags.length }}</Badge>
        <Button variant="outline" :disabled="loading" @click="load">
          <Spinner v-if="loading" data-icon="inline-start" /><RefreshCw v-else data-icon="inline-start" />{{ t('刷新', 'Refresh') }}
        </Button>
        <Button @click="openCreate"><Plus data-icon="inline-start" />{{ t('新增资源标签', 'New resource tag') }}</Button>
      </div>
      <Table class="tag-table table-fixed">
        <TableHeader>
          <TableRow>
            <TableHead class="w-[24%]">{{ t('标签', 'Tag') }}</TableHead>
            <TableHead>{{ t('描述', 'Description') }}</TableHead>
            <TableHead>{{ t('关联资源', 'Resources') }}</TableHead>
            <TableHead class="w-40">{{ t('更新时间', 'Updated') }}</TableHead>
            <TableHead class="w-20"><span class="sr-only">{{ t('操作', 'Actions') }}</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="loading && !tags.length">
            <TableRow v-for="rowIndex in 4" :key="rowIndex">
              <TableCell v-for="columnIndex in 5" :key="columnIndex"><Skeleton class="h-4 w-full" /></TableCell>
            </TableRow>
          </template>
          <TableEmpty v-else-if="!filteredTags.length" :colspan="5">
            {{ search.trim() ? t('没有匹配的资源标签', 'No matching resource tags') : t('暂无资源标签', 'No resource tags yet') }}
          </TableEmpty>
          <TableRow
            v-for="tag in filteredTags"
            v-else
            :key="tag.id"
            class="tag-row"
            :data-system-tag="isSystemAccessTag(tag) ? 'true' : undefined"
          >
            <TableCell>
              <div class="flex min-w-0 items-center gap-1.5">
                <Badge variant="secondary" class="max-w-full min-w-0" :title="accessTagName(tag, t)">
                  <span class="min-w-0 truncate">{{ accessTagName(tag, t) }}</span>
                </Badge>
                <Badge v-if="isSystemAccessTag(tag)" variant="outline" class="shrink-0">{{ t('内置', 'Built-in') }}</Badge>
              </div>
            </TableCell>
            <TableCell><span class="block max-w-xs truncate text-muted-foreground" :title="accessTagDescription(tag, t)">{{ accessTagDescription(tag, t) || '—' }}</span></TableCell>
            <TableCell><span class="block max-w-xs truncate text-muted-foreground" :title="resourceSummary(tag)">{{ resourceSummary(tag) }}</span></TableCell>
            <TableCell><span class="text-xs text-muted-foreground">{{ formatDateTime(tag.updated_at) }}</span></TableCell>
            <TableCell class="tag-actions text-right">
              <span v-if="isSystemAccessTag(tag)" class="inline-flex items-center gap-1 text-xs text-muted-foreground">
                <Lock class="size-3" aria-hidden="true" />{{ t('只读', 'Read-only') }}
              </span>
              <template v-else>
                <Button variant="ghost" size="icon-sm" :aria-label="t(`编辑 ${tag.name}`, `Edit ${tag.name}`)" @click="openEdit(tag)"><Pencil /></Button>
                <Button variant="ghost" size="icon-sm" :aria-label="t(`删除 ${tag.name}`, `Delete ${tag.name}`)" @click="remove(tag)"><Trash2 /></Button>
              </template>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </section>

    <Dialog v-model:open="editorOpen">
      <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>{{ editingId === null ? t('新增资源标签', 'New resource tag') : t('编辑资源标签', 'Edit resource tag') }}</DialogTitle>
          <DialogDescription>{{ t('为上游和认证凭证建立资源标签，授权策略可统一控制这些资源的用户访问范围。', 'Tag upstreams and credentials so authorization policies can control which users may access them.') }}</DialogDescription>
        </DialogHeader>
        <form class="flex flex-col gap-4" @submit.prevent="save">
          <FieldGroup>
            <Field>
              <FieldLabel for="resource-tag-name">{{ t('标签名称', 'Tag name') }}</FieldLabel>
              <Input id="resource-tag-name" v-model="formName" maxlength="100" :disabled="saving" autocomplete="off" />
            </Field>
            <Field>
              <FieldLabel for="resource-tag-description">{{ t('描述', 'Description') }}</FieldLabel>
              <Textarea id="resource-tag-description" v-model="formDescription" maxlength="500" :disabled="saving" rows="2" />
            </Field>
          </FieldGroup>

          <div class="grid gap-3 md:grid-cols-2">
            <section class="flex min-w-0 flex-col overflow-hidden rounded-lg border border-border" data-access-panel="upstreams">
              <div class="flex items-center gap-2 border-b border-border bg-muted/30 px-3 py-2.5">
                <Network class="size-4 text-muted-foreground" aria-hidden="true" />
                <span class="text-sm font-medium">{{ t('上游', 'Upstreams') }}</span>
                <Badge variant="secondary" class="ml-auto tabular-nums">{{ selectedUpstreams.length }} / {{ upstreamChoices.length }}</Badge>
              </div>
              <div class="p-2">
                <Input v-model="upstreamSearch" :placeholder="t('搜索上游', 'Search upstreams')" :disabled="saving" />
              </div>
              <div class="h-60 space-y-1 overflow-y-auto p-2 pt-0">
                <label v-for="item in filteredUpstreams" :key="item.key" class="flex cursor-pointer items-start gap-2.5 rounded-md px-2 py-2 hover:bg-muted/60">
                  <Checkbox
                    class="mt-0.5"
                    :model-value="selectedUpstreams.includes(item.key)"
                    :disabled="saving"
                    @update:model-value="toggleValue(selectedUpstreams, item.key, $event)"
                  />
                  <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span class="truncate text-sm font-medium">{{ upstreamTitle(item) }}</span>
                    <span class="truncate text-xs text-muted-foreground" :title="upstreamDetail(item)">{{ upstreamDetail(item) }}</span>
                  </span>
                </label>
                <div v-if="!filteredUpstreams.length" class="flex h-48 items-center justify-center text-sm text-muted-foreground">{{ t('没有匹配的上游', 'No matching upstreams') }}</div>
              </div>
            </section>

            <section class="flex min-w-0 flex-col overflow-hidden rounded-lg border border-border" data-access-panel="credentials">
              <div class="flex items-center gap-2 border-b border-border bg-muted/30 px-3 py-2.5">
                <KeyRound class="size-4 text-muted-foreground" aria-hidden="true" />
                <span class="text-sm font-medium">{{ t('认证凭证', 'Credentials') }}</span>
                <Badge variant="secondary" class="ml-auto tabular-nums">{{ selectedAuthFiles.length }} / {{ credentialChoices.length }}</Badge>
              </div>
              <div class="p-2">
                <Input v-model="credentialSearch" :placeholder="t('搜索认证凭证', 'Search credentials')" :disabled="saving" />
              </div>
              <div class="h-60 space-y-1 overflow-y-auto p-2 pt-0">
                <label v-for="item in filteredCredentials" :key="item.key" class="flex cursor-pointer items-start gap-2.5 rounded-md px-2 py-2 hover:bg-muted/60">
                  <Checkbox
                    class="mt-0.5"
                    :model-value="selectedAuthFiles.includes(item.key)"
                    :disabled="saving"
                    @update:model-value="toggleValue(selectedAuthFiles, item.key, $event)"
                  />
                  <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span class="truncate text-sm font-medium">{{ item.name }}</span>
                    <span class="truncate text-xs text-muted-foreground" :title="credentialDetail(item)">{{ credentialDetail(item) || '—' }}</span>
                  </span>
                </label>
                <div v-if="!filteredCredentials.length" class="flex h-48 items-center justify-center text-sm text-muted-foreground">{{ t('没有匹配的认证凭证', 'No matching credentials') }}</div>
              </div>
            </section>
          </div>

          <DialogFooter>
            <span class="mr-auto text-xs text-muted-foreground">{{ t(`上游 ${selectedUpstreams.length} · 凭证 ${selectedAuthFiles.length}`, `${selectedUpstreams.length} upstreams · ${selectedAuthFiles.length} credentials`) }}</span>
            <Button type="button" variant="outline" :disabled="saving" @click="editorOpen = false">{{ t('取消', 'Cancel') }}</Button>
            <Button type="submit" :disabled="saving || !formName.trim()">
              <Spinner v-if="saving" data-icon="inline-start" />{{ editingId === null ? t('创建', 'Create') : t('保存', 'Save') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </div>
</template>
