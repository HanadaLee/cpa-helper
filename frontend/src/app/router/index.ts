import { createRouter, createWebHistory } from 'vue-router'

import { getMe, getSetupState } from '@/features/auth/api/authApi'
import { getCurrentUser, setCurrentUser } from '@/features/auth/state/currentUser'
import { isUnauthorizedApiError } from '@/shared/api/apiClient'
import type { AuthUser } from '@/shared/types/api'

let skipNextBackgroundAuthRefresh = false

function homePath(user: AuthUser): string {
  return user.is_admin ? '/admin/usage' : '/account/usage'
}

function stringMeta(to: { meta: Record<string, unknown> }, key: string): string | null {
  const value = to.meta[key]
  return typeof value === 'string' ? value : null
}

function ssoLoginPath(method: 'cas' | 'oidc', redirect: unknown): string {
  const returnTo = typeof redirect === 'string'
    && redirect.startsWith('/')
    && !redirect.startsWith('//')
    && !redirect.includes('\\')
    ? redirect
    : '/'
  return `/${method}/login?returnTo=${encodeURIComponent(returnTo)}`
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/features/auth/views/LoginView.vue'),
      meta: { public: true },
    },
    {
      path: '/change-credentials',
      name: 'change-credentials',
      component: () => import('@/features/auth/views/ChangeCredentialsView.vue'),
    },
    {
      path: '/',
      component: () => import('@/app/layout/AppShell.vue'),
      children: [
        {
          path: '',
          redirect: '/usage',
        },
        {
          path: 'admin/usage',
          name: 'admin-usage',
          component: () => import('@/features/usage/views/UsageHistoryView.vue'),
          props: { scope: 'admin' },
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/billing',
          name: 'admin-billing',
          component: () => import('@/features/usage/views/UsageBillingView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/records',
          name: 'admin-records',
          component: () => import('@/features/usage/views/UsageRecordsView.vue'),
          props: { scope: 'admin' },
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/cpamc',
          name: 'admin-cpamc',
          component: () => import('@/features/cpamc/views/CpamcView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/users',
          name: 'admin-users',
          component: () => import('@/features/users/views/UserManagementView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/tags',
          name: 'admin-tags',
          component: () => import('@/features/access/views/AccessTagsView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/access-policies',
          name: 'admin-access-policies',
          component: () => import('@/features/access/views/AccessPoliciesView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/groups',
          redirect: to => ({ name: 'admin-tags', query: to.query }),
        },
        {
          path: 'admin/credential-mgmt',
          name: 'admin-credential-mgmt',
          component: () => import('@/features/codex-keeper/views/CodexKeeperStatusView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/proxies',
          name: 'admin-proxies',
          component: () => import('@/features/proxies/ProxyManagementView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/upstreams',
          name: 'admin-upstreams',
          component: () => import('@/features/upstreams/views/UpstreamManagementView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/models',
          name: 'admin-models',
          component: () => import('@/features/pricing/views/ModelManagementView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'admin/pricing',
          redirect: { name: 'admin-models' },
        },
        {
          path: 'admin/settings',
          name: 'admin-settings',
          component: () => import('@/features/settings/views/SettingsView.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'account/usage',
          name: 'account-usage',
          component: () => import('@/features/usage/views/UsageHistoryView.vue'),
          props: { scope: 'account' },
        },
        {
          path: 'account/history',
          name: 'account-usage-history',
          component: () => import('@/features/usage/views/UsageHistoryView.vue'),
          props: { scope: 'shared' },
          meta: { requiresUsageHistory: true },
        },
        {
          path: 'account/records',
          name: 'account-records',
          component: () => import('@/features/usage/views/UsageRecordsView.vue'),
          props: { scope: 'account' },
        },
        {
          path: 'account/keys',
          name: 'account-api-keys',
          component: () => import('@/features/api-keys/views/ApiKeysView.vue'),
        },
        {
          path: 'account/quota',
          name: 'account-quota',
          component: () => import('@/features/quota/views/MyQuotaView.vue'),
        },
        {
          path: 'account/models',
          name: 'account-models',
          component: () => import('@/features/models/views/AvailableModelsView.vue'),
        },
        {
          path: 'account/credential-status',
          name: 'account-credential-status',
          component: () => import('@/features/codex-keeper/views/CodexKeeperStatusView.vue'),
          meta: { requiresAccountStatus: true },
        },
        {
          path: 'account/profile',
          name: 'account-profile',
          component: () => import('@/features/profile/views/ProfileView.vue'),
        },
      ],
    },
    {
      path: '/usage',
      name: 'legacy-usage',
      component: () => import('@/app/layout/AppShell.vue'),
      meta: { adminTarget: '/admin/usage', accountTarget: '/account/usage' },
    },
    {
      path: '/records',
      name: 'legacy-records',
      component: () => import('@/app/layout/AppShell.vue'),
      meta: { adminTarget: '/admin/records', accountTarget: '/account/records' },
    },
    {
      path: '/users',
      name: 'legacy-users',
      component: () => import('@/app/layout/AppShell.vue'),
      meta: { adminTarget: '/admin/users', accountTarget: '/account/usage' },
    },
    {
      path: '/keys',
      name: 'legacy-keys',
      component: () => import('@/app/layout/AppShell.vue'),
      meta: { adminTarget: '/account/keys', accountTarget: '/account/keys' },
    },
    {
      path: '/pricing',
      name: 'legacy-pricing',
      component: () => import('@/app/layout/AppShell.vue'),
      meta: { adminTarget: '/admin/models', accountTarget: '/account/usage' },
    },
    {
      path: '/settings',
      name: 'legacy-settings',
      component: () => import('@/app/layout/AppShell.vue'),
      meta: { adminTarget: '/admin/settings', accountTarget: '/account/usage' },
    },
  ],
})

router.beforeEach(async (to) => {
  if (to.name === 'login') {
    if (to.query.skipsso === 'true') {
      return true
    }
    try {
      const state = await getSetupState()
      const method = state.sso_default_login ?? (state.cas_enabled && state.cas_default_login ? 'cas' : '')
      if (method && !state.setup_required && (method === 'cas' ? state.cas_enabled : state.oidc_enabled)) {
        window.location.replace(ssoLoginPath(method, to.query.redirect))
        return false
      }
    } catch {
      // Let the login page surface setup-state errors when the public endpoint is unavailable.
    }
    return true
  }
  try {
    let user = getCurrentUser()
    if (!user) {
      user = await getMe()
      setCurrentUser(user)
      skipNextBackgroundAuthRefresh = true
    }
    if (user.must_change_password && to.name !== 'change-credentials') {
      return { name: 'change-credentials' }
    }
    if (!user.must_change_password && to.name === 'change-credentials') {
      return homePath(user)
    }
    const target = user.is_admin ? stringMeta(to, 'adminTarget') : stringMeta(to, 'accountTarget')
    if (target) {
      return { path: target, query: to.query }
    }
    if (to.meta.requiresAdmin && !user.is_admin) {
      return { path: '/account/usage' }
    }
    if (to.meta.requiresAccountStatus && !user.can_view_account_status) {
      return { path: '/account/usage' }
    }
    if (to.meta.requiresUsageHistory && !user.can_view_usage_history) {
      return { path: '/account/usage' }
    }
    return true
  } catch (error) {
    if (isUnauthorizedApiError(error)) {
      setCurrentUser(null)
      return { name: 'login', query: { redirect: to.fullPath } }
    }
    // A transient /auth/me failure must not invalidate a still-valid session.
    // The destination can render while afterEach/AppShell retries the identity request.
    return true
  }
})

router.afterEach((to) => {
  if (to.name === 'login' || to.meta.public) {
    return
  }
  if (skipNextBackgroundAuthRefresh) {
    skipNextBackgroundAuthRefresh = false
    return
  }

  void getMe().then((user) => {
    setCurrentUser(user)
    if (router.currentRoute.value.fullPath !== to.fullPath) {
      return
    }
    if (user.must_change_password && to.name !== 'change-credentials') {
      void router.replace({ name: 'change-credentials' })
      return
    }
    if (!user.must_change_password && to.name === 'change-credentials') {
      void router.replace(homePath(user))
      return
    }
    if (to.meta.requiresAdmin && !user.is_admin) {
      void router.replace('/account/usage')
      return
    }
    if (to.meta.requiresAccountStatus && !user.can_view_account_status) {
      void router.replace('/account/usage')
      return
    }
    if (to.meta.requiresUsageHistory && !user.can_view_usage_history) {
      void router.replace('/account/usage')
    }
  }).catch((error) => {
    if (!isUnauthorizedApiError(error)) {
      return
    }
    setCurrentUser(null)
    if (router.currentRoute.value.fullPath === to.fullPath) {
      void router.replace({ name: 'login', query: { redirect: to.fullPath } })
    }
  })
})
