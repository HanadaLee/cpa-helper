import type { SSODefaultLogin, SetupState } from '@/shared/types/api'

type SSOState = Pick<SetupState, 'cas_enabled' | 'cas_default_login' | 'oidc_enabled' | 'sso_default_login'>

export function forcedSSOLoginMethod(state: SSOState): SSODefaultLogin {
  const method = state.sso_default_login || (state.cas_enabled && state.cas_default_login ? 'cas' : '')
  if (method === 'cas' && state.cas_enabled) return 'cas'
  if (method === 'oidc' && state.oidc_enabled) return 'oidc'
  return ''
}

export function ssoLoginPath(method: Exclude<SSODefaultLogin, ''>, redirect: unknown): string {
  const returnTo = typeof redirect === 'string'
    && redirect.startsWith('/')
    && !redirect.startsWith('//')
    && !redirect.includes('\\')
    ? redirect
    : '/'
  return `/${method}/login?returnTo=${encodeURIComponent(returnTo)}`
}
