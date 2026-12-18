<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Lock, Pencil, Plus, RefreshCw, Tags, Trash2, Users } from '@lucide/vue'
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
  createUserTag,
  deleteUserTag,
  listAccessUsers,
  listUserTags,
  updateUserTag,
  type AccessSyncMeta,
  type AccessUserRow,
  type AccessUserTag,
} from '@/features/access/api/accessApi'
import { accessTagDescription, accessTagName, isSystemAccessTag, orderAccessTags } from '@/features/access/accessTags'
import { useI18n } from '@/shared/i18n'
import type { PermissionDefinition } from '@/shared/types/api'
import { useConfirmDialog } from '@/shared/ui/confirm-dialog'
import { formatDateTime } from '@/shared/utils/format'

const PERMISSION_GROUP_ORDER = ['insights', 'credentials', 'access', 'resources', 'system'] as const
const PERMISSION_GROUP_LABELS: Record<string, [string, string]> = {
  insights: ['洞察', 'Insights'],
  credentials: ['凭证与资源分配', 'Credentials and assignment'],
  access: ['访问控制', 'Access control'],
  resources: ['网关资源', 'Gateway resources'],
  system: ['系统', 'System'],
}

const emit = defineEmits<{ changed: [] }>()
const { errorText, t } = useI18n()
const confirm = useConfirmDialog()
const tags = ref<AccessUserTag[]>([])
const users = ref<AccessUserRow[]>([])
const sync = ref<AccessSyncMeta>({ last_success_at: null, last_error: '', updated_at: null })
const loading = ref(false)
const saving = ref(false)
const search = ref('')
const editorOpen = ref(false)
const editingId = ref<number | null>(null)
const formName = ref('')
const formDescription = ref('')
const selectedUserIds = ref<number[]>([])
const selectedPermissions = ref<string[]>([])
const permissionCatalog = ref<PermissionDefinition[]>([])
const memberSearch = ref('')

const userById = computed(() => new Map(users.value.map(user => [user.id, user])))
const filteredTags = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return tags.value
  return tags.value.filter(tag => `${accessTagName(tag, t)} ${accessTagDescription(tag, t)}`.toLowerCase().includes(query))
})
const filteredUsers = computed(() => {
  const query = memberSearch.value.trim().toLowerCase()
  if (!query) return users.value
  return users.value.filter(user => `${user.username} ${user.nickname}`.toLowerCase().includes(query))
})
const permissionGroups = computed(() => {
  const grouped = new Map<string, PermissionDefinition[]>()
  for (const permission of permissionCatalog.value) {
    const group = grouped.get(permission.group) ?? []
    group.push(permission)
    grouped.set(permission.group, group)
  }
  const ordered = [...PERMISSION_GROUP_ORDER, ...grouped.keys()].filter((group, index, values) => values.indexOf(group) === index)
  return ordered.flatMap((group) => {
    const items = grouped.get(group)
    return items?.length ? [{ key: group, items }] : []
  })
})
const allPermissionsSelected = computed(() => (
  permissionCatalog.value.length > 0
  && permissionCatalog.value.every(item => selectedPermissions.value.includes(item.key))
))

function userLabel(user: AccessUserRow): string {
  return user.nickname.trim() || user.username
}

function tagMembers(tag: AccessUserTag): string {
  const names = tag.user_ids.map(id => userById.value.get(id)).filter((user): user is AccessUserRow => Boolean(user)).map(userLabel)
  if (!names.length) return t('暂无用户', 'No users')
  return names.length <= 3 ? names.join('、') : `${names.slice(0, 3).join('、')} +${names.length - 3}`
}

function permissionSummary(tag: AccessUserTag): string {
  if (tag.permissions.includes('*')) return t('全部权限', 'All permissions')
  if (!tag.permissions.length) return t('无管理权限', 'No management access')
  return t(`${tag.permissions.length} 项权限`, `${tag.permissions.length} permissions`)
}

function permissionLabel(permission: PermissionDefinition): string {
  return t(permission.label, permission.label_en)
}

function permissionDescription(permission: PermissionDefinition): string {
  return t(permission.description, permission.description_en)
}

function permissionGroupLabel(group: string): string {
  const label = PERMISSION_GROUP_LABELS[group]
  return label ? t(label[0], label[1]) : group
}

async function load() {
  loading.value = true
  try {
    const [tagResponse, userResponse] = await Promise.all([listUserTags(), listAccessUsers()])
    tags.value = Array.isArray(tagResponse.items) ? orderAccessTags(tagResponse.items) : []
    sync.value = tagResponse.sync
    permissionCatalog.value = Array.isArray(tagResponse.permission_catalog) ? tagResponse.permission_catalog : []
    users.value = Array.isArray(userResponse.items) ? userResponse.items : []
  } catch (error) {
    toast.error(errorText(error, '加载用户标签失败', 'Failed to load user tags'))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingId.value = null
  formName.value = ''
  formDescription.value = ''
  selectedUserIds.value = []
  selectedPermissions.value = []
  memberSearch.value = ''
  editorOpen.value = true
  void listAccessUsers().then(response => { users.value = response.items }).catch(() => undefined)
}

function openEdit(tag: AccessUserTag) {
  if (isSystemAccessTag(tag)) return
  editingId.value = tag.id
  formName.value = tag.name
  formDescription.value = tag.description
  selectedUserIds.value = [...tag.user_ids]
  selectedPermissions.value = tag.permissions.filter(permission => permission !== '*')
  memberSearch.value = ''
  editorOpen.value = true
}

function toggleUser(userId: number, checked: boolean | 'indeterminate') {
  if (checked === true) {
    if (!selectedUserIds.value.includes(userId)) selectedUserIds.value.push(userId)
  } else {
    selectedUserIds.value = selectedUserIds.value.filter(id => id !== userId)
  }
}

function togglePermission(key: string, checked: boolean | 'indeterminate') {
  if (checked === true) {
    if (!selectedPermissions.value.includes(key)) selectedPermissions.value.push(key)
  } else {
    selectedPermissions.value = selectedPermissions.value.filter(item => item !== key)
  }
}

function toggleAllPermissions(checked: boolean | 'indeterminate') {
  selectedPermissions.value = checked === true ? permissionCatalog.value.map(item => item.key) : []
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
      user_ids: [...selectedUserIds.value],
      permissions: [...selectedPermissions.value],
    }
    const response = editingId.value === null
      ? await createUserTag(payload)
      : await updateUserTag(editingId.value, payload)
    if (response.sync.last_error) {
      toast.error(t(`标签已保存，但授权同步失败：${response.sync.last_error}`, `Tag saved, but authorization sync failed: ${response.sync.last_error}`))
    } else {
      toast.success(editingId.value === null ? t('用户标签已创建', 'User tag created') : t('用户标签已保存', 'User tag saved'))
    }
    editorOpen.value = false
    await load()
    emit('changed')
  } catch (error) {
    toast.error(errorText(error, '保存用户标签失败', 'Failed to save user tag'))
  } finally {
    saving.value = false
  }
}

function remove(tag: AccessUserTag) {
  if (isSystemAccessTag(tag)) return
  confirm.warning({
    title: t(`删除标签「${tag.name}」`, `Delete tag ${tag.name}`),
    content: t('系统会自动解除关联，并删除不再包含用户标签的策略。不会删除用户账号。', 'The tag will be unlinked automatically. Policies left without user tags will be deleted. User accounts will be kept.'),
    positiveText: t('删除', 'Delete'),
    onPositiveClick: async () => {
      try {
        const response = await deleteUserTag(tag.id)
        if (response.sync.last_error) {
          toast.error(t(`标签已删除，但授权同步失败：${response.sync.last_error}`, `Tag deleted, but authorization sync failed: ${response.sync.last_error}`))
        } else {
          toast.success(t('用户标签已删除', 'User tag deleted'))
        }
        await load()
        emit('changed')
      } catch (error) {
        toast.error(errorText(error, '删除用户标签失败', 'Failed to delete user tag'))
      }
    },
  })
}

onMounted(load)
</script>

<template>
  <div class="flex flex-col gap-3">
    <Alert v-if="sync.last_error" variant="destructive">
      <AlertTitle>{{ t('授权同步异常', 'Authorization sync issue') }}</AlertTitle>
      <AlertDescription>{{ sync.last_error }}</AlertDescription>
    </Alert>

    <section class="panel overflow-hidden">
      <div class="flex flex-wrap items-center gap-2 border-b border-border px-4 py-3">
        <InputGroup class="w-full sm:w-72">
          <InputGroupAddon><Tags aria-hidden="true" /></InputGroupAddon>
          <InputGroupInput v-model="search" :placeholder="t('搜索用户标签', 'Search user tags')" />
        </InputGroup>
        <Badge variant="secondary" class="ml-auto tabular-nums">{{ tags.length }}</Badge>
        <Button variant="outline" :disabled="loading" @click="load">
          <Spinner v-if="loading" data-icon="inline-start" /><RefreshCw v-else data-icon="inline-start" />{{ t('刷新', 'Refresh') }}
        </Button>
        <Button @click="openCreate"><Plus data-icon="inline-start" />{{ t('新增用户标签', 'New user tag') }}</Button>
      </div>
      <Table class="tag-table table-fixed">
        <TableHeader>
          <TableRow>
            <TableHead class="w-[20%]">{{ t('标签', 'Tag') }}</TableHead>
            <TableHead>{{ t('描述', 'Description') }}</TableHead>
            <TableHead class="w-32">{{ t('管理权限', 'Management access') }}</TableHead>
            <TableHead>{{ t('用户', 'Users') }}</TableHead>
            <TableHead class="w-40">{{ t('更新时间', 'Updated') }}</TableHead>
            <TableHead class="w-20"><span class="sr-only">{{ t('操作', 'Actions') }}</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="loading && !tags.length">
            <TableRow v-for="rowIndex in 4" :key="rowIndex">
              <TableCell v-for="columnIndex in 6" :key="columnIndex"><Skeleton class="h-4 w-full" /></TableCell>
            </TableRow>
          </template>
          <TableEmpty v-else-if="!filteredTags.length" :colspan="6">
            {{ search.trim() ? t('没有匹配的用户标签', 'No matching user tags') : t('暂无用户标签', 'No user tags yet') }}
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
            <TableCell><Badge variant="secondary">{{ permissionSummary(tag) }}</Badge></TableCell>
            <TableCell><span class="block max-w-xs truncate text-muted-foreground" :title="tagMembers(tag)">{{ tagMembers(tag) }}</span></TableCell>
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
      <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{{ editingId === null ? t('新增用户标签', 'New user tag') : t('编辑用户标签', 'Edit user tag') }}</DialogTitle>
          <DialogDescription>{{ t('标签同时决定用户的平台管理权限，并可通过授权策略控制其可访问的网关资源。', 'A tag grants platform management permissions and can also control gateway resource access through authorization policies.') }}</DialogDescription>
        </DialogHeader>
        <form class="flex flex-col gap-4" @submit.prevent="save">
          <FieldGroup>
            <Field>
              <FieldLabel for="user-tag-name">{{ t('标签名称', 'Tag name') }}</FieldLabel>
              <Input id="user-tag-name" v-model="formName" maxlength="100" :disabled="saving" autocomplete="off" />
            </Field>
            <Field>
              <FieldLabel for="user-tag-description">{{ t('描述', 'Description') }}</FieldLabel>
              <Textarea id="user-tag-description" v-model="formDescription" maxlength="500" :disabled="saving" rows="2" />
            </Field>
            <Field>
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <FieldLabel>{{ t('平台管理权限', 'Platform management permissions') }}</FieldLabel>
                  <p class="mt-1 text-xs text-muted-foreground">{{ t('多个标签的权限取并集；不选择权限时仍可参与资源授权。', 'Permissions combine across a user’s tags. A tag without permissions can still participate in resource authorization.') }}</p>
                </div>
                <label class="inline-flex cursor-pointer items-center gap-2 text-xs text-muted-foreground">
                  <Checkbox
                    :model-value="allPermissionsSelected"
                    :disabled="saving || !permissionCatalog.length"
                    :aria-label="t('选择全部管理权限', 'Select all management permissions')"
                    @update:model-value="toggleAllPermissions"
                  />
                  {{ t('全选', 'Select all') }}
                </label>
              </div>
              <div v-if="permissionGroups.length" class="permission-groups">
                <section v-for="group in permissionGroups" :key="group.key" class="permission-group">
                  <h3>{{ permissionGroupLabel(group.key) }}</h3>
                  <div class="grid gap-2">
                    <label v-for="permission in group.items" :key="permission.key" class="permission-row">
                      <Checkbox
                        :model-value="selectedPermissions.includes(permission.key)"
                        :disabled="saving"
                        :aria-label="permissionLabel(permission)"
                        @update:model-value="togglePermission(permission.key, $event)"
                      />
                      <span class="min-w-0 flex-1">
                        <strong>{{ permissionLabel(permission) }}</strong>
                        <small>{{ permissionDescription(permission) }}</small>
                      </span>
                    </label>
                  </div>
                </section>
              </div>
              <p v-else class="text-sm text-muted-foreground">{{ t('没有可配置的管理权限。', 'No management permissions are available.') }}</p>
            </Field>
            <Field>
              <FieldLabel>{{ t('关联用户', 'Users') }}</FieldLabel>
              <InputGroup>
                <InputGroupAddon><Users aria-hidden="true" /></InputGroupAddon>
                <InputGroupInput v-model="memberSearch" :placeholder="t('搜索用户', 'Search users')" :disabled="saving" />
              </InputGroup>
              <div class="grid max-h-56 gap-1 overflow-y-auto rounded-lg border border-border p-2 sm:grid-cols-2">
                <label v-for="user in filteredUsers" :key="user.id" class="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 hover:bg-muted/60">
                  <Checkbox :model-value="selectedUserIds.includes(user.id)" :disabled="saving" @update:model-value="toggleUser(user.id, $event)" />
                  <span class="min-w-0 flex-1 truncate text-sm">{{ userLabel(user) }}</span>
                  <span class="truncate text-xs text-muted-foreground">{{ user.username }}</span>
                </label>
                <span v-if="!filteredUsers.length" class="col-span-full px-2 py-5 text-center text-sm text-muted-foreground">{{ t('没有匹配的用户', 'No matching users') }}</span>
              </div>
            </Field>
          </FieldGroup>
          <DialogFooter>
            <span class="mr-auto text-xs text-muted-foreground">{{ t(`已选择 ${selectedUserIds.length} 位用户`, `${selectedUserIds.length} users selected`) }}</span>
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

<style scoped>
.permission-groups {
  display: grid;
  gap: 12px;
}

.permission-group {
  display: grid;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: color-mix(in oklch, var(--muted) 25%, transparent);
}

.permission-group h3 {
  margin: 0;
  color: var(--muted-foreground);
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.02em;
}

.permission-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: calc(var(--radius) - 2px);
  background: var(--background);
  cursor: pointer;
}

.permission-row strong,
.permission-row small {
  display: block;
}

.permission-row strong {
  font-size: 13px;
  font-weight: 600;
}

.permission-row small {
  margin-top: 2px;
  color: var(--muted-foreground);
  font-size: 12px;
  line-height: 1.45;
}
</style>
