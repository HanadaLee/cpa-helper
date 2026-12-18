<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Lock, Pencil, Plus, RefreshCw, ShieldCheck, Trash2, Users } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Alert, AlertDescription } from '@/components/ui/alert'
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
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableEmpty, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { roleDisplayDescription, roleDisplayName } from '@/features/auth/permissions'
import { createRbacRole, deleteRbacRole, listRbacRoles, updateRbacRole } from '@/features/rbac/api/rbacApi'
import { useI18n } from '@/shared/i18n'
import type { RbacPermissionDefinition, RbacRole } from '@/shared/types/api'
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

const { errorText, t } = useI18n()
const confirm = useConfirmDialog()
const roles = ref<RbacRole[]>([])
const permissions = ref<RbacPermissionDefinition[]>([])
const loading = ref(false)
const saving = ref(false)
const editorOpen = ref(false)
const editingId = ref<number | null>(null)
const formName = ref('')
const formDescription = ref('')
const selectedPermissions = ref<string[]>([])

const editingRole = computed(() => roles.value.find(role => role.id === editingId.value) ?? null)
const editingIsAdministrator = computed(() => editingRole.value?.key === 'administrator')
const editingIsSystem = computed(() => editingRole.value?.is_system === true)
const allPermissionsSelected = computed(() => permissions.value.length > 0 && permissions.value.every(item => selectedPermissions.value.includes(item.key)))

const permissionGroups = computed(() => {
  const grouped = new Map<string, RbacPermissionDefinition[]>()
  for (const permission of permissions.value) {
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

function permissionLabel(permission: RbacPermissionDefinition): string {
  return t(permission.label, permission.label_en)
}

function permissionDescription(permission: RbacPermissionDefinition): string {
  return t(permission.description, permission.description_en)
}

function groupLabel(group: string): string {
  const label = PERMISSION_GROUP_LABELS[group]
  return label ? t(label[0], label[1]) : group
}

function roleName(role: RbacRole): string {
  return roleDisplayName(role, t)
}

function roleDescription(role: RbacRole): string {
  return roleDisplayDescription(role, t)
}

function permissionSummary(role: RbacRole): string {
  if (role.permissions.includes('*')) return t('全部权限', 'All permissions')
  if (!role.permissions.length) return t('仅个人网关', 'Personal gateway only')
  return t(`${role.permissions.length} 项权限`, `${role.permissions.length} permissions`)
}

async function load() {
  loading.value = true
  try {
    const response = await listRbacRoles()
    roles.value = Array.isArray(response.items) ? response.items : []
    permissions.value = Array.isArray(response.permissions) ? response.permissions : []
  } catch (error) {
    toast.error(errorText(error, '加载角色失败', 'Failed to load roles'))
  } finally {
    loading.value = false
  }
}

function resetEditor() {
  editingId.value = null
  formName.value = ''
  formDescription.value = ''
  selectedPermissions.value = []
}

function openCreate() {
  resetEditor()
  editorOpen.value = true
}

function openEdit(role: RbacRole) {
  editingId.value = role.id
  formName.value = role.name
  formDescription.value = role.description
  selectedPermissions.value = role.permissions.includes('*')
    ? permissions.value.map(item => item.key)
    : [...role.permissions]
  editorOpen.value = true
}

function updateRoleName(value: string | number) {
  if (editingIsSystem.value) return
  formName.value = String(value)
}

function togglePermission(key: string, checked: boolean | 'indeterminate') {
  if (editingIsAdministrator.value) return
  if (checked === true) {
    if (!selectedPermissions.value.includes(key)) selectedPermissions.value.push(key)
  } else {
    selectedPermissions.value = selectedPermissions.value.filter(item => item !== key)
  }
}

function toggleAllPermissions(checked: boolean | 'indeterminate') {
  if (editingIsAdministrator.value) return
  selectedPermissions.value = checked === true ? permissions.value.map(item => item.key) : []
}

async function saveRole() {
  const name = formName.value.trim()
  if (!name) {
    toast.error(t('角色名称不能为空', 'Role name is required'))
    return
  }
  if (saving.value || editingIsAdministrator.value) return
  saving.value = true
  try {
    const payload = {
      name,
      description: formDescription.value.trim(),
      permissions: [...selectedPermissions.value],
    }
    if (editingId.value === null) {
      await createRbacRole(payload)
      toast.success(t('角色已创建', 'Role created'))
    } else {
      await updateRbacRole(editingId.value, payload)
      toast.success(t('角色已保存', 'Role saved'))
    }
    editorOpen.value = false
    resetEditor()
    await load()
  } catch (error) {
    toast.error(errorText(error, '保存角色失败', 'Failed to save role'))
  } finally {
    saving.value = false
  }
}

function removeRole(role: RbacRole) {
  if (role.is_system) return
  confirm.warning({
    title: t(`删除角色「${roleName(role)}」`, `Delete role "${roleName(role)}"`),
    content: t('角色删除后，其已分配用户会立即失去该角色提供的权限。', 'Users assigned to this role will immediately lose the permissions it grants.'),
    positiveText: t('删除', 'Delete'),
    onPositiveClick: async () => {
      try {
        await deleteRbacRole(role.id)
        toast.success(t('角色已删除', 'Role deleted'))
        await load()
      } catch (error) {
        toast.error(errorText(error, '删除角色失败', 'Failed to delete role'))
      }
    },
  })
}

onMounted(load)
</script>

<template>
  <section class="page">
    <div class="page-toolbar">
      <h1 data-page-title class="page-title">{{ t('角色管理', 'Role Management') }}</h1>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <Button variant="outline" :disabled="loading" @click="load">
          <Spinner v-if="loading" data-icon="inline-start" /><RefreshCw v-else data-icon="inline-start" />
          {{ t('刷新', 'Refresh') }}
        </Button>
        <Button @click="openCreate">
          <Plus data-icon="inline-start" />
          {{ t('新建角色', 'New role') }}
        </Button>
      </div>
    </div>

    <Alert>
      <ShieldCheck />
      <AlertDescription>
        {{ t('角色由一组平台权限组成；一个用户可以分配多个角色，最终权限取并集。', 'A role is a set of platform permissions. A user may have multiple roles, and effective permissions are the union.') }}
      </AlertDescription>
    </Alert>

    <section class="panel role-table-panel">
      <Table class="role-table">
        <TableHeader>
          <TableRow>
            <TableHead class="w-[20%]">{{ t('角色', 'Role') }}</TableHead>
            <TableHead class="w-[30%]">{{ t('描述', 'Description') }}</TableHead>
            <TableHead class="w-[18%]">{{ t('权限', 'Permissions') }}</TableHead>
            <TableHead class="w-[10%]">{{ t('用户数', 'Users') }}</TableHead>
            <TableHead class="w-[14%]">{{ t('更新时间', 'Updated') }}</TableHead>
            <TableHead class="w-[8%] text-right"><span class="sr-only">{{ t('操作', 'Actions') }}</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <template v-if="loading && roles.length === 0">
            <TableRow v-for="index in 4" :key="`role-skeleton-${index}`">
              <TableCell v-for="cell in 6" :key="cell"><Skeleton class="h-4 w-full" /></TableCell>
            </TableRow>
          </template>
          <TableEmpty v-else-if="roles.length === 0" :colspan="6">{{ t('暂无角色', 'No roles') }}</TableEmpty>
          <TableRow v-for="role in roles" v-else :key="role.id">
            <TableCell>
              <div class="metric-stack">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="metric-primary">{{ roleName(role) }}</span>
                  <Badge v-if="role.is_system" variant="outline">{{ t('内置', 'Built-in') }}</Badge>
                </div>
                <span class="metric-muted">{{ role.key || t('自定义角色', 'Custom role') }}</span>
              </div>
            </TableCell>
            <TableCell><span class="line-clamp-2 text-sm text-muted-foreground" :title="roleDescription(role)">{{ roleDescription(role) }}</span></TableCell>
            <TableCell><Badge variant="secondary">{{ permissionSummary(role) }}</Badge></TableCell>
            <TableCell><span class="inline-flex items-center gap-1.5 tabular-nums"><Users class="size-3.5 text-muted-foreground" aria-hidden="true" />{{ role.user_count }}</span></TableCell>
            <TableCell><span class="text-xs text-muted-foreground">{{ formatDateTime(role.updated_at) }}</span></TableCell>
            <TableCell class="text-right">
              <span v-if="role.key === 'administrator'" class="inline-flex items-center gap-1 text-xs text-muted-foreground">
                <Lock class="size-3" aria-hidden="true" />{{ t('只读', 'Read-only') }}
              </span>
              <template v-else>
                <Button variant="ghost" size="icon-sm" :aria-label="t(`编辑 ${roleName(role)}`, `Edit ${roleName(role)}`)" :title="t('编辑', 'Edit')" @click="openEdit(role)"><Pencil /></Button>
                <Button v-if="!role.is_system" variant="ghost" size="icon-sm" class="text-destructive" :aria-label="t(`删除 ${roleName(role)}`, `Delete ${roleName(role)}`)" :title="t('删除', 'Delete')" @click="removeRole(role)"><Trash2 /></Button>
              </template>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </section>

    <Dialog v-model:open="editorOpen">
      <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>
            {{ editingId === null ? t('新建角色', 'New role') : editingIsAdministrator ? t('查看管理员角色', 'Administrator role') : t('编辑角色', 'Edit role') }}
          </DialogTitle>
          <DialogDescription>
            {{ editingIsAdministrator ? t('管理员角色固定拥有全部权限，不能修改。', 'The administrator role always has every permission and cannot be changed.') : t('选择该角色包含的平台权限。', 'Choose the platform permissions granted by this role.') }}
          </DialogDescription>
        </DialogHeader>
        <form class="flex flex-col gap-4" @submit.prevent="saveRole">
          <FieldGroup>
            <Field :data-disabled="editingIsSystem || undefined">
              <FieldLabel for="role-name">{{ t('角色名称', 'Role name') }}</FieldLabel>
              <Input
                id="role-name"
                :model-value="editingIsSystem && editingRole ? roleName(editingRole) : formName"
                maxlength="80"
                :disabled="saving || editingIsSystem"
                autocomplete="off"
                @update:model-value="updateRoleName"
              />
              <FieldDescription v-if="editingIsSystem">{{ t('内置角色名称不可修改。', 'Built-in role names cannot be changed.') }}</FieldDescription>
            </Field>
            <Field>
              <FieldLabel for="role-description">{{ t('描述', 'Description') }}</FieldLabel>
              <Textarea id="role-description" v-model="formDescription" maxlength="300" :disabled="saving || editingIsAdministrator" rows="2" />
            </Field>
            <Field>
              <div class="flex flex-wrap items-center justify-between gap-2">
                <FieldLabel>{{ t('权限', 'Permissions') }}</FieldLabel>
                <label v-if="!editingIsAdministrator" class="inline-flex cursor-pointer items-center gap-2 text-xs text-muted-foreground">
                  <Checkbox
                    :model-value="allPermissionsSelected"
                    :disabled="saving"
                    :aria-label="t('选择全部权限', 'Select all permissions')"
                    @update:model-value="toggleAllPermissions"
                  />
                  {{ t('全选', 'Select all') }}
                </label>
              </div>
              <div class="role-permission-groups">
                <section v-for="group in permissionGroups" :key="group.key" class="role-permission-group">
                  <h3>{{ groupLabel(group.key) }}</h3>
                  <div class="grid gap-2">
                    <label v-for="permission in group.items" :key="permission.key" class="role-permission-row">
                      <Checkbox
                        :model-value="selectedPermissions.includes(permission.key)"
                        :disabled="saving || editingIsAdministrator"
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
            </Field>
          </FieldGroup>
          <DialogFooter>
            <Button type="button" variant="outline" :disabled="saving" @click="editorOpen = false">
              {{ editingIsAdministrator ? t('关闭', 'Close') : t('取消', 'Cancel') }}
            </Button>
            <Button v-if="!editingIsAdministrator" type="submit" :disabled="saving || !formName.trim()">
              <Spinner v-if="saving" data-icon="inline-start" />
              {{ editingId === null ? t('创建', 'Create') : t('保存', 'Save') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </section>
</template>

<style scoped>
.role-table-panel {
  min-width: 0;
  overflow: hidden;
}

.metric-stack {
  display: grid;
  min-width: 0;
  gap: 3px;
  line-height: 1.28;
}

.metric-primary {
  font-weight: 600;
}

.metric-muted {
  overflow: hidden;
  color: var(--muted-foreground);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.role-permission-groups {
  display: grid;
  gap: 12px;
}

.role-permission-group {
  display: grid;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: color-mix(in oklch, var(--muted) 25%, transparent);
}

.role-permission-group h3 {
  margin: 0;
  color: var(--muted-foreground);
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.02em;
}

.role-permission-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: calc(var(--radius) - 2px);
  background: var(--background);
  cursor: pointer;
}

.role-permission-row strong,
.role-permission-row small {
  display: block;
}

.role-permission-row strong {
  font-size: 13px;
  font-weight: 600;
}

.role-permission-row small {
  margin-top: 2px;
  color: var(--muted-foreground);
  font-size: 12px;
  line-height: 1.45;
}
</style>
