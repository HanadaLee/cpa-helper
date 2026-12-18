export const PERMISSIONS = {
  insightsUsageRead: 'insights.usage.read',
  insightsBillingRead: 'insights.billing.read',
  insightsRecordsRead: 'insights.records.read',
  insightsBillingReprice: 'insights.billing.reprice',
  credentialsView: 'credentials.view',
  credentialsManage: 'credentials.manage',
  credentialsInspectionManage: 'credentials.inspection.manage',
  proxiesUse: 'proxies.use',
  accessUsersView: 'access.users.view',
  accessUsersManage: 'access.users.manage',
  accessQuotasManage: 'access.quotas.manage',
  accessUserTagsManage: 'access.user_tags.manage',
  accessResourceTagsManage: 'access.resource_tags.manage',
  accessPoliciesManage: 'access.policies.manage',
  modelsView: 'models.view',
  modelsManage: 'models.manage',
  modelsSyncManage: 'models.sync.manage',
  modelsRepricingManage: 'models.repricing.manage',
  upstreamsView: 'upstreams.view',
  upstreamsManage: 'upstreams.manage',
  proxiesView: 'proxies.view',
  proxiesManage: 'proxies.manage',
  settingsManage: 'settings.manage',
  cpaConfigManage: 'cpa.config.manage',
  cpaFlowControlManage: 'cpa.flow_control.manage',
  tutorialsManage: 'tutorials.manage',
} as const

export type PermissionCode = typeof PERMISSIONS[keyof typeof PERMISSIONS]

export interface PermissionCarrier {
  is_admin: boolean
  permissions: readonly string[]
  denied_permissions?: readonly string[]
}

const IMPLIED_PERMISSIONS: Record<string, string[]> = {
  [PERMISSIONS.credentialsManage]: [PERMISSIONS.credentialsView],
  [PERMISSIONS.credentialsInspectionManage]: [PERMISSIONS.credentialsView],
  [PERMISSIONS.accessUsersManage]: [PERMISSIONS.accessUsersView],
  [PERMISSIONS.accessQuotasManage]: [PERMISSIONS.accessUsersView],
  [PERMISSIONS.accessUserTagsManage]: [PERMISSIONS.accessUsersView],
  [PERMISSIONS.modelsManage]: [PERMISSIONS.modelsView],
  [PERMISSIONS.modelsSyncManage]: [PERMISSIONS.modelsView],
  [PERMISSIONS.modelsRepricingManage]: [PERMISSIONS.modelsView],
  [PERMISSIONS.upstreamsManage]: [PERMISSIONS.upstreamsView],
  [PERMISSIONS.proxiesManage]: [PERMISSIONS.proxiesView],
  [PERMISSIONS.insightsBillingReprice]: [PERMISSIONS.insightsBillingRead],
}

export function hasPermission(user: PermissionCarrier | null | undefined, permission: string): boolean {
  if (!user) return false
  if (user.is_admin) return true
  const denied = new Set(user.denied_permissions ?? [])
  if (denied.has('*') || denied.has(permission)) return false
  if (user.permissions.includes('*') && !denied.has('*')) return true
  if (user.permissions.includes(permission)) return true
  return user.permissions.some(granted => !denied.has(granted) && IMPLIED_PERMISSIONS[granted]?.includes(permission))
}

export function hasAnyPermission(user: PermissionCarrier | null | undefined, permissions: readonly string[]): boolean {
  return permissions.some(permission => hasPermission(user, permission))
}

export function homePathForUser(user: PermissionCarrier): string {
  if (hasPermission(user, PERMISSIONS.insightsUsageRead)) return '/admin/usage'
  if (hasPermission(user, PERMISSIONS.insightsBillingRead)) return '/admin/billing'
  if (hasPermission(user, PERMISSIONS.insightsRecordsRead)) return '/admin/records'
  if (hasPermission(user, PERMISSIONS.credentialsView)) return '/admin/credential-mgmt'
  if (hasPermission(user, PERMISSIONS.modelsView)) return '/admin/models'
  if (hasPermission(user, PERMISSIONS.upstreamsView)) return '/admin/upstreams'
  if (hasPermission(user, PERMISSIONS.proxiesView)) return '/admin/proxies'
  if (hasPermission(user, PERMISSIONS.accessUsersView)) return '/admin/users'
  if (hasPermission(user, PERMISSIONS.accessUserTagsManage) || hasPermission(user, PERMISSIONS.accessResourceTagsManage)) return '/admin/tags'
  if (hasPermission(user, PERMISSIONS.accessPoliciesManage)) return '/admin/access-policies'
  if (
    hasPermission(user, PERMISSIONS.settingsManage) ||
    hasPermission(user, PERMISSIONS.cpaConfigManage) ||
    hasPermission(user, PERMISSIONS.cpaFlowControlManage) ||
    hasPermission(user, PERMISSIONS.tutorialsManage) ||
    hasPermission(user, PERMISSIONS.credentialsInspectionManage)
  ) return '/admin/settings'
  return '/account/usage'
}
