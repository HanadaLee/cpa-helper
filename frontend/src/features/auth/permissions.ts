import type { RoleSummary } from '@/shared/types/api'

export const PERMISSIONS = {
  insightsUsageRead: 'insights.usage.read',
  insightsBillingRead: 'insights.billing.read',
  insightsRecordsRead: 'insights.records.read',
  insightsBillingReprice: 'insights.billing.reprice',
  credentialsManage: 'credentials.manage',
  proxiesUse: 'proxies.use',
  resourceTagsAssign: 'resource_tags.assign',
  usersManage: 'users.manage',
  rbacManage: 'rbac.manage',
  accessManage: 'access.manage',
  modelsManage: 'models.manage',
  upstreamsManage: 'upstreams.manage',
  proxiesManage: 'proxies.manage',
  cpamcAccess: 'cpamc.access',
  settingsManage: 'settings.manage',
} as const

export type PermissionCode = typeof PERMISSIONS[keyof typeof PERMISSIONS]

export interface PermissionCarrier {
  is_admin: boolean
  permissions: readonly string[]
}

export function hasPermission(user: PermissionCarrier | null | undefined, permission: string): boolean {
  if (!user) return false
  if (user.is_admin || user.permissions.includes('*')) return true
  return user.permissions.includes(permission)
}

export function homePathForUser(user: PermissionCarrier): string {
  if (hasPermission(user, PERMISSIONS.insightsUsageRead)) return '/admin/usage'
  if (hasPermission(user, PERMISSIONS.credentialsManage)) return '/admin/credential-mgmt'
  return '/account/usage'
}

const ROLE_ORDER: Record<string, number> = {
  administrator: 0,
  credential_operator: 1,
  member: 2,
}

export function orderRoles(roles: readonly RoleSummary[] | undefined): RoleSummary[] {
  return [...(roles ?? [])].sort((left, right) => {
    const leftOrder = ROLE_ORDER[left.key] ?? 10
    const rightOrder = ROLE_ORDER[right.key] ?? 10
    return leftOrder - rightOrder || left.id - right.id || left.name.localeCompare(right.name)
  })
}

export function roleDisplayName(
  role: Pick<RoleSummary, 'key' | 'name'>,
  t: (zh: string, en: string) => string,
): string {
  if (role.key === 'administrator') return t('管理员', 'Administrator')
  if (role.key === 'credential_operator') return t('凭证运维', 'Credential Operator')
  if (role.key === 'member') return t('普通用户', 'Standard User')
  return role.name
}

export function roleDisplayDescription(
  role: Pick<RoleSummary, 'key' | 'name'> & { description?: string },
  t: (zh: string, en: string) => string,
): string {
  const builtinDescriptions: Record<string, string> = {
    administrator: '拥有全部平台管理权限',
    credential_operator: '管理凭证、OAuth 登录与 Codex 巡检，并查看全站洞察数据',
    member: '仅使用我的网关能力',
  }
  if (role.description?.trim() && role.description.trim() !== builtinDescriptions[role.key]) {
    return role.description.trim()
  }
  if (role.key === 'administrator') return t('拥有全部平台管理权限', 'Full access to all platform management permissions')
  if (role.key === 'credential_operator') return t('管理凭证、OAuth 登录与 Codex 巡检，并查看全站洞察数据', 'Manage credentials, OAuth sign-in and Codex inspection, and view site-wide insights')
  if (role.key === 'member') return t('仅使用我的网关能力', 'Personal gateway features only')
  return role.name
}
