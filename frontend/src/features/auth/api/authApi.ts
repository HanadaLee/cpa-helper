import { apiClient } from '@/shared/api/apiClient'
import { localize } from '@/shared/i18n'
import type {
  AuthUser,
  ChangeCredentialsPayload,
  FirstAdminSetupPayload,
  LoginPayload,
  SetupState,
  UserTagSummary,
} from '@/shared/types/api'

function normalizeUserTag(value: unknown): UserTagSummary | null {
  if (!value || typeof value !== 'object') return null
  const record = value as Record<string, unknown>
  if (
    typeof record.id !== 'number'
    || typeof record.name !== 'string'
    || typeof record.is_system !== 'boolean'
  ) {
    return null
  }
  return {
    id: record.id,
    name: record.name,
    description: typeof record.description === 'string' ? record.description : '',
    system_key: typeof record.system_key === 'string' ? record.system_key : '',
    is_system: record.is_system,
    permissions: Array.isArray(record.permissions)
      ? record.permissions.filter((permission): permission is string => typeof permission === 'string')
      : [],
  }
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
  const tags = Array.isArray(record.tags)
    ? (record.tags as unknown[]).map(normalizeUserTag).filter((tag): tag is UserTagSummary => tag !== null)
    : legacyAdmin
      ? [{
          id: -3,
          name: '管理员',
          description: '拥有全部平台管理权限',
          system_key: 'administrator',
          is_system: true,
          permissions: ['*'],
        }]
      : []
  const permissions = Array.isArray(record.permissions)
    ? record.permissions.filter((permission): permission is string => typeof permission === 'string')
    : legacyAdmin
      ? ['*']
      : tags.flatMap(tag => tag.permissions)
  const isAdmin = legacyAdmin
    || permissions.includes('*')
    || tags.some(tag => tag.permissions.includes('*') || tag.system_key === 'administrator')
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
    tags,
    permissions,
  }
}

export function isAuthUser(value: unknown): value is AuthUser {
  return normalizeAuthUser(value) !== null
}

function toAuthUser(value: unknown): AuthUser {
  const user = normalizeAuthUser(value)
  if (!user) {
    throw new Error(localize('登录状态缺少标签权限信息，请重启后端服务后重新登录', 'Your session is missing tag-permission information. Restart the backend and sign in again.'))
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
