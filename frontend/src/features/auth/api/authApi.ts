import { apiClient } from '@/shared/api/apiClient'
import { localize } from '@/shared/i18n'
import type {
  AuthUser,
  ChangeCredentialsPayload,
  FirstAdminSetupPayload,
  LoginPayload,
  RoleSummary,
  SetupState,
} from '@/shared/types/api'

function normalizeRole(value: unknown): RoleSummary | null {
  if (!value || typeof value !== 'object') return null
  const record = value as Record<string, unknown>
  if (
    typeof record.id !== 'number'
    || typeof record.key !== 'string'
    || typeof record.name !== 'string'
    || typeof record.is_system !== 'boolean'
  ) {
    return null
  }
  return { id: record.id, key: record.key, name: record.name, is_system: record.is_system }
}

export function normalizeAuthUser(value: unknown): AuthUser | null {
  if (!value || typeof value !== 'object') {
    return null
  }
  const record = value as Record<string, unknown>
  if (!(
    typeof record.id === 'number' &&
    typeof record.username === 'string' &&
    typeof record.nickname === 'string' &&
    typeof record.email === 'string' &&
    typeof record.avatar === 'string' &&
    typeof record.created_at === 'string' &&
    typeof record.is_admin === 'boolean' &&
    typeof record.cas_bound === 'boolean' &&
    typeof record.can_change_password === 'boolean' &&
    typeof record.must_change_password === 'boolean' &&
    typeof record.can_view_account_status === 'boolean' &&
    typeof record.can_view_usage_history === 'boolean'
  )) {
    return null
  }
  const legacyAdmin = record.is_admin === true
  const hasRoles = Array.isArray(record.roles)
  const roles = hasRoles
    ? (record.roles as unknown[]).map(normalizeRole).filter((role): role is RoleSummary => role !== null)
    : legacyAdmin
      ? [{ id: 0, key: 'administrator', name: '管理员', is_system: true }]
      : [{ id: 0, key: 'member', name: '普通用户', is_system: true }]
  const permissions = Array.isArray(record.permissions)
    ? record.permissions.filter((permission): permission is string => typeof permission === 'string')
    : legacyAdmin
      ? ['*']
      : []
  const isAdmin = legacyAdmin
    || permissions.includes('*')
    || roles.some(role => role.key === 'administrator')
  return {
    id: record.id,
    username: record.username,
    nickname: record.nickname,
    email: record.email,
    avatar: record.avatar,
    created_at: record.created_at,
    is_admin: isAdmin,
    cas_bound: record.cas_bound,
    oidc_bound: typeof record.oidc_bound === 'boolean' ? record.oidc_bound : false,
    can_change_password: record.can_change_password,
    must_change_password: record.must_change_password,
    can_view_account_status: record.can_view_account_status,
    can_view_usage_history: record.can_view_usage_history,
    roles,
    permissions,
  }
}

export function isAuthUser(value: unknown): value is AuthUser {
  return normalizeAuthUser(value) !== null
}

function toAuthUser(value: unknown): AuthUser {
  const user = normalizeAuthUser(value)
  if (!user) {
    throw new Error(localize('登录状态缺少角色信息，请重启后端服务后重新登录', 'Your session is missing role information. Restart the backend and sign in again.'))
  }
  return user
}

export function login(payload: LoginPayload): Promise<AuthUser> {
  return apiClient.post<unknown>('/auth/login', payload).then(toAuthUser)
}

export function getMe(): Promise<AuthUser> {
  return apiClient.get<unknown>('/auth/me').then(toAuthUser)
}

export function getSetupState(): Promise<SetupState> {
  return apiClient.get<SetupState>('/auth/setup')
}

export function setupFirstAdmin(payload: FirstAdminSetupPayload): Promise<AuthUser> {
  return apiClient.post<unknown>('/auth/setup', payload).then(toAuthUser)
}

export function changeCredentials(payload: ChangeCredentialsPayload): Promise<AuthUser> {
  return apiClient.post<unknown>('/auth/change-credentials', payload).then(toAuthUser)
}

export function logout(): Promise<{ ok: boolean, logout_url?: string, cas_logout_url?: string }> {
  return apiClient.post<{ ok: boolean, logout_url?: string, cas_logout_url?: string }>('/auth/logout')
}
