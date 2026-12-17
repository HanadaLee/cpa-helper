<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Pencil, Plus, RefreshCw, ShieldCheck, Trash2 } from '@lucide/vue'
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
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableEmpty, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import {
  createAccessPolicy,
  deleteAccessPolicy,
  listAccessPolicies,
  listResourceTags,
  listUserTags,
  synchronizeAccess,
  updateAccessPolicy,
  type AccessPolicy,
  type AccessPolicyPayload,
  type AccessResourceTag,
  type AccessSyncMeta,
  type AccessUserTag,
} from '@/features/access/api/accessApi'
import { accessTagDescription, accessTagName, isSystemAccessTag, orderAccessTags } from '@/features/access/accessTags'
import { useI18n } from '@/shared/i18n'
import { useConfirmDialog } from '@/shared/ui/confirm-dialog'
import { formatDateTime } from '@/shared/utils/format'

const { errorText, t } = useI18n()
const confirm = useConfirmDialog()
const policies = ref<AccessPolicy[]>([])
const userTags = ref<AccessUserTag[]>([])
const resourceTags = ref<AccessResourceTag[]>([])
const sync = ref<AccessSyncMeta>({ last_success_at: null, last_error: '', updated_at: null })
const loading = ref(false)
const synchronizing = ref(false)
const saving = ref(false)
const togglingId = ref<number | null>(null)
const search = ref('')
const editorOpen = ref(false)
const editingId = ref<number | null>(null)
const formName = ref('')
const formDescription = ref('')
const formEffect = ref<'allow' | 'deny'>('allow')
const formEnabled = ref(true)
const selectedUserTagIds = ref<number[]>([])
const selectedResourceTagIds = ref<number[]>([])

const userTagById = computed(() => new Map(userTags.value.map(tag => [tag.id, tag])))
const resourceTagById = computed(() => new Map(resourceTags.value.map(tag => [tag.id, tag])))
const orderedUserTags = computed(() => orderAccessTags(userTags.value))
const orderedResourceTags = computed(() => orderAccessTags(resourceTags.value))
const filteredPolicies = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return policies.value
  return policies.value.filter(policy => `${policy.name} ${policy.description}`.toLowerCase().includes(query))
})

function policyEffect(policy: AccessPolicy): 'allow' | 'deny' {
  return policy.effect === 'deny' ? 'deny' : 'allow'
}

function policyPayload(policy: AccessPolicy, enabled = policy.enabled): AccessPolicyPayload {
  return {
    name: policy.name,
    description: policy.description,
    effect: policyEffect(policy),
    enabled,
    user_tag_ids: [...policy.user_tag_ids],
    resource_tag_ids: [...policy.resource_tag_ids],
  }
}

function tagNames(ids: number[], lookup: Map<number, AccessUserTag | AccessResourceTag>): string {
  const names = ids.map(id => {
    const tag = lookup.get(id)
    return tag ? accessTagName(tag, t) : undefined
  }).filter((name): name is string => Boolean(name))
  if (!names.length) return '—'
  return names.length <= 3 ? names.join('、') : `${names.slice(0, 3).join('、')} +${names.length - 3}`
}

async function load() {
  loading.value = true
  try {
    const [policyResponse, userTagResponse, resourceTagResponse] = await Promise.all([
      listAccessPolicies(), listUserTags(), listResourceTags(),
    ])
    policies.value = Array.isArray(policyResponse.items) ? policyResponse.items : []
    sync.value = policyResponse.sync
    userTags.value = Array.isArray(userTagResponse.items) ? userTagResponse.items : []
    resourceTags.value = Array.isArray(resourceTagResponse.items) ? resourceTagResponse.items : []
  } catch (error) {
    toast.error(errorText(error, '加载授权策略失败', 'Failed to load authorization policies'))
  } finally {
    loading.value = false
  }
}

async function syncPermissions() {
  if (synchronizing.value) return
  synchronizing.value = true
  try {
    const response = await synchronizeAccess()
    if (response.sync.last_error) {
      toast.error(t(`授权同步失败：${response.sync.last_error}`, `Authorization sync failed: ${response.sync.last_error}`))
    } else {
      toast.success(t('授权已同步', 'Authorization synchronized'))
    }
    await load()
  } catch (error) {
    toast.error(errorText(error, '授权同步失败', 'Failed to synchronize authorization'))
  } finally {
    synchronizing.value = false
  }
}

function openCreate() {
  editingId.value = null
  formName.value = ''
  formDescription.value = ''
  formEffect.value = 'allow'
  formEnabled.value = true
  selectedUserTagIds.value = []
  selectedResourceTagIds.value = []
  editorOpen.value = true
}

function openEdit(policy: AccessPolicy) {
  editingId.value = policy.id
  formName.value = policy.name
  formDescription.value = policy.description
  formEffect.value = policyEffect(policy)
  formEnabled.value = policy.enabled
  selectedUserTagIds.value = [...policy.user_tag_ids]
  selectedResourceTagIds.value = [...policy.resource_tag_ids]
  editorOpen.value = true
}

function toggleId(target: number[], id: number, checked: boolean | 'indeterminate') {
  if (checked === true) {
    if (!target.includes(id)) target.push(id)
  } else {
    const index = target.indexOf(id)
    if (index >= 0) target.splice(index, 1)
  }
}

async function savePolicy() {
  const name = formName.value.trim()
  if (!name) {
    toast.error(t('请输入策略名称', 'Policy name is required'))
    return
  }
  if (!selectedUserTagIds.value.length || !selectedResourceTagIds.value.length) {
    toast.error(t('请至少选择一个用户标签和一个资源标签', 'Select at least one user tag and one resource tag'))
    return
  }
  if (saving.value) return
  saving.value = true
  try {
    const payload: AccessPolicyPayload = {
      name,
      description: formDescription.value.trim(),
      effect: formEffect.value,
      enabled: formEnabled.value,
      user_tag_ids: [...selectedUserTagIds.value],
      resource_tag_ids: [...selectedResourceTagIds.value],
    }
    const response = editingId.value === null
      ? await createAccessPolicy(payload)
      : await updateAccessPolicy(editingId.value, payload)
    if (response.sync.last_error) {
      toast.error(t(`策略已保存，但授权同步失败：${response.sync.last_error}`, `Policy saved, but authorization sync failed: ${response.sync.last_error}`))
    } else {
      toast.success(editingId.value === null ? t('授权策略已创建', 'Authorization policy created') : t('授权策略已保存', 'Authorization policy saved'))
    }
    editorOpen.value = false
    await load()
  } catch (error) {
    toast.error(errorText(error, '保存授权策略失败', 'Failed to save authorization policy'))
  } finally {
    saving.value = false
  }
}

async function togglePolicy(policy: AccessPolicy, enabled: boolean) {
  if (togglingId.value !== null) return
  togglingId.value = policy.id
  try {
    const response = await updateAccessPolicy(policy.id, policyPayload(policy, enabled))
    policy.enabled = enabled
    sync.value = response.sync
    if (response.sync.last_error) {
      toast.error(t(`策略状态已更新，但授权同步失败：${response.sync.last_error}`, `Policy state updated, but authorization sync failed: ${response.sync.last_error}`))
    } else {
      toast.success(enabled ? t('策略已启用', 'Policy enabled') : t('策略已停用', 'Policy disabled'))
    }
  } catch (error) {
    toast.error(errorText(error, '更新策略状态失败', 'Failed to update policy state'))
    await load()
  } finally {
    togglingId.value = null
  }
}

function removePolicy(policy: AccessPolicy) {
  confirm.warning({
    title: t(`删除策略「${policy.name}」`, `Delete policy ${policy.name}`),
    content: t('删除后，该策略授予或拒绝的访问权限会立即从 CPA Core 同步更新。', 'Deleting this policy immediately updates permissions synchronized to CPA Core.'),
    positiveText: t('删除', 'Delete'),
    onPositiveClick: async () => {
      try {
        const response = await deleteAccessPolicy(policy.id)
        if (response.sync.last_error) {
          toast.error(t(`策略已删除，但授权同步失败：${response.sync.last_error}`, `Policy deleted, but authorization sync failed: ${response.sync.last_error}`))
        } else {
          toast.success(t('授权策略已删除', 'Authorization policy deleted'))
        }
        await load()
      } catch (error) {
        toast.error(errorText(error, '删除授权策略失败', 'Failed to delete authorization policy'))
      }
    },
  })
}

onMounted(load)
</script>

<template>
  <section class="page flex flex-col gap-5">
    <div class="page-toolbar">
      <h1 data-page-title class="page-title">{{ t('授权策略', 'Authorization Policies') }}</h1>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <Button variant="outline" :disabled="loading" @click="load">
          <Spinner v-if="loading" data-icon="inline-start" /><RefreshCw v-else data-icon="inline-start" />{{ t('刷新', 'Refresh') }}
        </Button>
        <Button variant="outline" :disabled="synchronizing || loading" @click="syncPermissions">
          <Spinner v-if="synchronizing" data-icon="inline-start" /><ShieldCheck v-else data-icon="inline-start" />{{ t('同步授权', 'Sync permissions') }}
        </Button>
        <Button @click="openCreate"><Plus data-icon="inline-start" />{{ t('新建策略', 'New policy') }}</Button>
      </div>
    </div>

    <Alert v-if="sync.last_error" variant="destructive">
      <AlertTitle>{{ t('授权同步异常', 'Authorization sync issue') }}</AlertTitle>
      <AlertDescription>{{ sync.last_error }}</AlertDescription>
    </Alert>

    <section class="panel overflow-hidden">
      <div class="flex flex-wrap items-center gap-2 border-b border-border px-4 py-3">
        <InputGroup class="w-full sm:w-72">
          <InputGroupAddon><ShieldCheck aria-hidden="true" /></InputGroupAddon>
          <InputGroupInput v-model="search" :placeholder="t('搜索授权策略', 'Search authorization policies')" />
        </InputGroup>
        <Badge variant="secondary" class="ml-auto tabular-nums">{{ policies.length }}</Badge>
      </div>
      <Table class="min-w-[940px]">
        <TableHeader>
          <TableRow>
            <TableHead class="w-[21%]">{{ t('策略', 'Policy') }}</TableHead>
            <TableHead class="w-[8%]">{{ t('效果', 'Effect') }}</TableHead>
            <TableHead class="w-[21%]">{{ t('用户标签', 'User tags') }}</TableHead>
            <TableHead class="w-[21%]">{{ t('资源标签', 'Resource tags') }}</TableHead>
            <TableHead class="w-[9%]">{{ t('状态', 'Status') }}</TableHead>
            <TableHead class="w-[12%]">{{ t('更新时间', 'Updated') }}</TableHead>
            <TableHead class="w-20"><span class="sr-only">{{ t('操作', 'Actions') }}</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="loading && !policies.length">
            <TableRow v-for="rowIndex in 4" :key="rowIndex">
              <TableCell v-for="columnIndex in 7" :key="columnIndex"><Skeleton class="h-4 w-full" /></TableCell>
            </TableRow>
          </template>
          <TableEmpty v-else-if="!filteredPolicies.length" :colspan="7">
            {{ search.trim() ? t('没有匹配的授权策略', 'No matching authorization policies') : t('暂无授权策略', 'No authorization policies yet') }}
          </TableEmpty>
          <TableRow v-for="policy in filteredPolicies" v-else :key="policy.id">
            <TableCell>
              <div class="flex min-w-0 flex-col gap-0.5">
                <span class="truncate font-medium" :title="policy.name">{{ policy.name }}</span>
                <span class="max-w-52 truncate text-xs text-muted-foreground" :title="policy.description">{{ policy.description || '—' }}</span>
              </div>
            </TableCell>
            <TableCell>
              <Badge :variant="policyEffect(policy) === 'deny' ? 'destructive' : 'secondary'">
                {{ policyEffect(policy) === 'deny' ? t('拒绝', 'Deny') : t('允许', 'Allow') }}
              </Badge>
            </TableCell>
            <TableCell><span class="block max-w-52 truncate text-muted-foreground" :title="tagNames(policy.user_tag_ids, userTagById)">{{ tagNames(policy.user_tag_ids, userTagById) }}</span></TableCell>
            <TableCell><span class="block max-w-52 truncate text-muted-foreground" :title="tagNames(policy.resource_tag_ids, resourceTagById)">{{ tagNames(policy.resource_tag_ids, resourceTagById) }}</span></TableCell>
            <TableCell>
              <Switch
                :model-value="policy.enabled"
                :disabled="togglingId !== null"
                :aria-busy="togglingId === policy.id"
                :aria-label="t(`${policy.enabled ? '停用' : '启用'} ${policy.name}`, `${policy.enabled ? 'Disable' : 'Enable'} ${policy.name}`)"
                @update:model-value="togglePolicy(policy, $event)"
              />
            </TableCell>
            <TableCell><span class="text-xs text-muted-foreground">{{ formatDateTime(policy.updated_at) }}</span></TableCell>
            <TableCell class="text-right">
              <Button variant="ghost" size="icon-sm" :aria-label="t(`编辑 ${policy.name}`, `Edit ${policy.name}`)" @click="openEdit(policy)"><Pencil /></Button>
              <Button variant="ghost" size="icon-sm" :aria-label="t(`删除 ${policy.name}`, `Delete ${policy.name}`)" @click="removePolicy(policy)"><Trash2 /></Button>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </section>

    <Dialog v-model:open="editorOpen">
      <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>{{ editingId === null ? t('新建授权策略', 'New authorization policy') : t('编辑授权策略', 'Edit authorization policy') }}</DialogTitle>
          <DialogDescription>{{ t('选择命中的用户标签与资源标签，并指定允许或拒绝访问。', 'Match user tags with resource tags and allow or deny access.') }}</DialogDescription>
        </DialogHeader>
        <form class="flex flex-col gap-4" @submit.prevent="savePolicy">
          <FieldGroup>
            <div class="grid gap-4 sm:grid-cols-2">
              <Field>
                <FieldLabel for="policy-name">{{ t('策略名称', 'Policy name') }}</FieldLabel>
                <Input id="policy-name" v-model="formName" maxlength="100" :disabled="saving" autocomplete="off" />
              </Field>
              <Field>
                <FieldLabel for="policy-effect">{{ t('效果', 'Effect') }}</FieldLabel>
                <Select v-model="formEffect" :disabled="saving">
                  <SelectTrigger id="policy-effect" class="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem value="allow">{{ t('允许访问', 'Allow access') }}</SelectItem>
                      <SelectItem value="deny">{{ t('拒绝访问', 'Deny access') }}</SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
            </div>
            <Field>
              <FieldLabel for="policy-description">{{ t('描述', 'Description') }}</FieldLabel>
              <Textarea id="policy-description" v-model="formDescription" maxlength="500" :disabled="saving" rows="2" />
            </Field>
            <Field orientation="horizontal" class="rounded-lg border border-border px-3 py-2.5">
              <FieldContent>
                <FieldLabel for="policy-enabled">{{ t('启用策略', 'Enable policy') }}</FieldLabel>
                <FieldDescription>{{ t('停用后保留配置，但不会参与资源授权判定。', 'Keep the configuration without applying it to access decisions.') }}</FieldDescription>
              </FieldContent>
              <Switch id="policy-enabled" v-model="formEnabled" :disabled="saving" />
            </Field>
          </FieldGroup>

          <div class="grid gap-3 md:grid-cols-2">
            <section class="flex min-w-0 flex-col overflow-hidden rounded-lg border border-border" data-access-panel="user-tags">
              <div class="flex items-center gap-2 border-b border-border bg-muted/30 px-3 py-2.5">
                <span class="text-sm font-medium">{{ t('用户标签', 'User tags') }}</span>
                <Badge variant="secondary" class="ml-auto tabular-nums">{{ selectedUserTagIds.length }} / {{ orderedUserTags.length }}</Badge>
              </div>
              <div class="h-52 space-y-1 overflow-y-auto p-2">
                <label v-for="tag in orderedUserTags" :key="tag.id" class="flex cursor-pointer items-start gap-2.5 rounded-md px-2 py-2 hover:bg-muted/60">
                  <Checkbox class="mt-0.5" :model-value="selectedUserTagIds.includes(tag.id)" :disabled="saving" @update:model-value="toggleId(selectedUserTagIds, tag.id, $event)" />
                  <span class="min-w-0 flex-1">
                    <span class="flex min-w-0 items-center gap-1.5">
                      <span class="truncate text-sm font-medium">{{ accessTagName(tag, t) }}</span>
                      <Badge v-if="isSystemAccessTag(tag)" variant="outline" class="shrink-0">{{ t('内置', 'Built-in') }}</Badge>
                    </span>
                    <span class="block truncate text-xs text-muted-foreground">{{ accessTagDescription(tag, t) || '—' }}</span>
                  </span>
                </label>
                <div v-if="!orderedUserTags.length" class="flex h-40 items-center justify-center px-3 text-center text-sm text-muted-foreground">{{ t('请先在「标签管理」中创建用户标签。', 'Create a user tag in Tag Management first.') }}</div>
              </div>
            </section>

            <section class="flex min-w-0 flex-col overflow-hidden rounded-lg border border-border" data-access-panel="resource-tags">
              <div class="flex items-center gap-2 border-b border-border bg-muted/30 px-3 py-2.5">
                <span class="text-sm font-medium">{{ t('资源标签', 'Resource tags') }}</span>
                <Badge variant="secondary" class="ml-auto tabular-nums">{{ selectedResourceTagIds.length }} / {{ orderedResourceTags.length }}</Badge>
              </div>
              <div class="h-52 space-y-1 overflow-y-auto p-2">
                <label v-for="tag in orderedResourceTags" :key="tag.id" class="flex cursor-pointer items-start gap-2.5 rounded-md px-2 py-2 hover:bg-muted/60">
                  <Checkbox class="mt-0.5" :model-value="selectedResourceTagIds.includes(tag.id)" :disabled="saving" @update:model-value="toggleId(selectedResourceTagIds, tag.id, $event)" />
                  <span class="min-w-0 flex-1">
                    <span class="flex min-w-0 items-center gap-1.5">
                      <span class="truncate text-sm font-medium">{{ accessTagName(tag, t) }}</span>
                      <Badge v-if="isSystemAccessTag(tag)" variant="outline" class="shrink-0">{{ t('内置', 'Built-in') }}</Badge>
                    </span>
                    <span class="block truncate text-xs text-muted-foreground">{{ accessTagDescription(tag, t) || '—' }}</span>
                  </span>
                </label>
                <div v-if="!orderedResourceTags.length" class="flex h-40 items-center justify-center px-3 text-center text-sm text-muted-foreground">{{ t('请先在「标签管理」中创建资源标签。', 'Create a resource tag in Tag Management first.') }}</div>
              </div>
            </section>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" :disabled="saving" @click="editorOpen = false">{{ t('取消', 'Cancel') }}</Button>
            <Button type="submit" :disabled="saving || !formName.trim() || !selectedUserTagIds.length || !selectedResourceTagIds.length">
              <Spinner v-if="saving" data-icon="inline-start" />{{ editingId === null ? t('创建', 'Create') : t('保存', 'Save') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </section>
</template>
