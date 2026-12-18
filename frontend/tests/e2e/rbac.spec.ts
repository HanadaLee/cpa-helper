import { expect, test, type Page, type Route } from '@playwright/test'

const adminRole = { id: 1, key: 'administrator', name: '管理员', is_system: true }
const operatorRole = { id: 2, key: 'credential_operator', name: '凭证运维', is_system: true }
const memberRole = { id: 3, key: 'member', name: '普通用户', is_system: true }

const operatorPermissions = [
  'credentials.manage',
  'insights.billing.read',
  'insights.records.read',
  'insights.usage.read',
  'proxies.use',
]

const operatorUser = {
  id: 2, username: 'operator', nickname: 'Credential Operator', email: 'operator@example.invalid', avatar: '',
  created_at: '2026-12-17T00:00:00+08:00', is_admin: false, cas_bound: false, oidc_bound: false,
  can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true,
  roles: [operatorRole], permissions: operatorPermissions,
}

const adminUser = {
  id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '',
  created_at: '2026-12-17T00:00:00+08:00', is_admin: true, cas_bound: false, oidc_bound: false,
  can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true,
  roles: [adminRole], permissions: ['*'],
}

const credentialAccount = {
  name: 'operator.json', provider: 'codex', email: 'fixture@example.invalid', auth_index: 'fixture-index',
  usage_source_key: 'fixture-account-source', v8_supported: true, requires_sign_in: true,
  renewal_state: 'sign_in_required', recovery_stage: 'sign_in_required', disabled: false,
  unavailable: false, runtime_only: false, priority: 3, status: 'active', success: 0, failed: 0,
  primary_used_percent: null, secondary_used_percent: null, primary_window_seconds: null, secondary_window_seconds: null,
  primary_reset_at: null, secondary_reset_at: null, primary_window_usage: null, secondary_window_usage: null,
}

const permissionCatalog = [
  { key: 'insights.usage.read', group: 'insights', label: '查看用量分析', label_en: 'View usage analytics', description: '查看全站用量分析', description_en: 'View site-wide usage analytics' },
  { key: 'credentials.manage', group: 'credentials', label: '管理凭证', label_en: 'Manage credentials', description: '管理凭证与巡检', description_en: 'Manage credentials and inspection' },
  { key: 'upstreams.manage', group: 'resources', label: '管理上游', label_en: 'Manage upstreams', description: '管理上游配置', description_en: 'Manage upstream configurations' },
  { key: 'users.manage', group: 'access', label: '管理用户与配额', label_en: 'Manage users and quotas', description: '管理用户与配额', description_en: 'Manage users and quotas' },
  { key: 'rbac.manage', group: 'access', label: '管理角色与授权', label_en: 'Manage roles and assignments', description: '管理角色', description_en: 'Manage roles' },
]

async function mockBase(page: Page, user: Record<string, unknown>, routes: Record<string, (route: Route) => Promise<void> | void> = {}) {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    const key = `${request.method()} ${path}`
    if (routes[key]) return routes[key]!(route)
    if (routes[path]) return routes[path]!(route)
    if (path === '/api/auth/me') return route.fulfill({ json: user })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/exchange-rate') return route.fulfill({ json: { currency: 'USD', rate: 1, source: 'fixture', updated_at: '2026-12-17T00:00:00+08:00' } })
    return route.fulfill({ json: {} })
  })
}

test('credential operator sees only granted navigation and opens insight pages with locked credential source', async ({ page }) => {
  await mockBase(page, operatorUser, {
    'GET /api/codex-keeper/accounts': route => route.fulfill({ json: { items: [credentialAccount], priority_rules: [], degraded: false } }),
    'GET /api/codex-keeper/status': route => route.fulfill({ json: { running: false, running_modes: [], daemon_running: false, state: 'idle', detail: '', mode: null, stats: {}, logs: [] } }),
    'GET /api/access/resource-tags': route => route.fulfill({ json: { items: [], sync: { last_success_at: null, last_error: '', updated_at: null } } }),
  })

  await page.goto('/admin/credential-mgmt')
  const sidebar = page.locator('.app-sidebar')
  await expect(sidebar.getByRole('button', { name: '凭证管理', exact: true })).toBeVisible()
  await expect(sidebar.getByRole('button', { name: '用量分析', exact: true })).toBeVisible()
  await expect(sidebar.getByRole('button', { name: '费用核算', exact: true })).toBeVisible()
  await expect(sidebar.getByRole('button', { name: '请求明细', exact: true })).toBeVisible()
  for (const hidden of ['用户管理', '角色管理', '标签管理', '系统设置', '模型管理', '上游管理']) {
    await expect(sidebar.getByRole('button', { name: hidden, exact: true })).toHaveCount(0)
  }

  const shortcuts = [
    ['用量分析', '/admin/usage'],
    ['费用核算', '/admin/billing'],
    ['请求明细', '/admin/records'],
  ] as const
  for (const [label, path] of shortcuts) {
    await page.goto('/admin/credential-mgmt')
    await page.getByRole('button', { name: '打开 fixture@example.invalid 的操作菜单', exact: true }).click()
    const item = page.getByRole('menuitem', { name: label, exact: true })
    await expect(item).toBeVisible()
    await Promise.all([page.waitForURL(url => url.pathname === path), item.click()])
    const destination = new URL(page.url())
    expect(destination.searchParams.get('source_key')).toBe('fixture-account-source')
    expect(destination.searchParams.get('source_label')).toBe('fixture@example.invalid')
  }
})

test('role management protects built-in roles and saves custom permission sets', async ({ page }) => {
  let roles = [
    { ...adminRole, description: '拥有全部平台管理权限', permissions: ['*'], user_count: 1, created_at: '', updated_at: '' },
    { ...operatorRole, description: '管理凭证、OAuth 登录与 Codex 巡检，并查看全站洞察数据', permissions: ['credentials.manage', 'insights.usage.read'], user_count: 2, created_at: '', updated_at: '' },
    { ...memberRole, description: '仅使用我的网关能力', permissions: [], user_count: 5, created_at: '', updated_at: '' },
  ]
  let updatedPayload: Record<string, unknown> | null = null
  let createdPayload: Record<string, unknown> | null = null
  let deletedId = 0
  await mockBase(page, adminUser, {
    'GET /api/rbac/roles': route => route.fulfill({ json: { items: roles, permissions: permissionCatalog } }),
    'POST /api/rbac/roles': route => {
      createdPayload = route.request().postDataJSON() as Record<string, unknown>
      const created = { id: 9, key: '', name: String(createdPayload.name), description: String(createdPayload.description), is_system: false, permissions: createdPayload.permissions as string[], user_count: 0, created_at: '', updated_at: '' }
      roles = [...roles, created]
      return route.fulfill({ status: 201, json: created })
    },
    'PUT /api/rbac/roles/2': route => {
      updatedPayload = route.request().postDataJSON() as Record<string, unknown>
      roles = roles.map(role => role.id === 2 ? { ...role, ...updatedPayload } : role)
      return route.fulfill({ json: roles.find(role => role.id === 2) })
    },
    'DELETE /api/rbac/roles/9': route => {
      deletedId = 9
      roles = roles.filter(role => role.id !== 9)
      return route.fulfill({ status: 204 })
    },
  })

  await page.goto('/admin/roles')
  await expect(page.getByRole('heading', { name: '角色管理', exact: true })).toBeVisible()
  await expect(page.locator('tbody tr').filter({ hasText: '管理员' })).toContainText('只读')
  await expect(page.getByRole('button', { name: '删除 管理员', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '删除 凭证运维', exact: true })).toHaveCount(0)

  await page.getByRole('button', { name: '编辑 凭证运维', exact: true }).click()
  const editDialog = page.getByRole('dialog')
  await expect(editDialog.getByLabel('角色名称')).toBeDisabled()
  await expect(editDialog.getByLabel('角色名称')).toHaveValue('凭证运维')
  await editDialog.getByRole('checkbox', { name: '管理上游', exact: true }).check()
  await editDialog.getByLabel('描述').fill('更新后的凭证运维角色')
  await editDialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => updatedPayload).not.toBeNull()
  expect(updatedPayload).toMatchObject({ name: '凭证运维', description: '更新后的凭证运维角色' })
  expect(updatedPayload?.permissions).toEqual(expect.arrayContaining(['credentials.manage', 'upstreams.manage']))

  await page.getByRole('button', { name: '新建角色', exact: true }).click()
  const createDialog = page.getByRole('dialog')
  await createDialog.getByLabel('角色名称').fill('审计员')
  await createDialog.getByRole('checkbox', { name: '查看用量分析', exact: true }).check()
  await createDialog.getByLabel('描述').fill('只读审计角色')
  await createDialog.getByRole('button', { name: '创建', exact: true }).click()
  await expect.poll(() => createdPayload).not.toBeNull()
  expect(createdPayload).toMatchObject({ name: '审计员', description: '只读审计角色', permissions: ['insights.usage.read'] })
  await expect(page.locator('tbody tr').filter({ hasText: '审计员' })).toBeVisible()

  await page.getByRole('button', { name: '删除 审计员', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: '删除', exact: true }).click()
  await expect.poll(() => deletedId).toBe(9)
  await expect(page.locator('tbody tr').filter({ hasText: '审计员' })).toHaveCount(0)
})

test('user editor assigns multiple roles through role_ids without the legacy admin flag', async ({ page }) => {
  let updatedPayload: Record<string, unknown> | null = null
  const quota = {
    unlimited: false, cards_remaining_usd: 0, cards_total_usd: 0, limits_remaining_usd: 100, available_usd: 100,
    daily_quota_usd: 100, weekly_quota_usd: 100, daily_used_usd: 0, weekly_used_usd: 0,
    daily_remaining_usd: 100, weekly_remaining_usd: 100, daily_resets_at: '', weekly_resets_at: '',
    paused: false, pause_reason: null, sync_error: null, unpriced_records: 0,
  }
  const user = {
    id: 2, username: 'alice', is_admin: false, roles: [memberRole], nickname: 'Alice', disabled_at: null, password_set: true,
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
    api_keys: [], key_count: 0, records: 0, success_records: 0, failed_records: 0, total_tokens: 0,
    today_records: 0, today_success_records: 0, today_failed_records: 0, today_input_tokens: 0,
    today_output_tokens: 0, today_cached_tokens: 0, today_reasoning_tokens: 0, today_total_tokens: 0,
    today_estimated_cost_usd: 0, today_unpriced_records: 0, first_seen_at: null, last_seen_at: null,
    last_provider: null, last_model: null, providers: [], models: [], tags: [], quota,
  }
  await mockBase(page, adminUser, {
    'GET /api/users': route => route.fulfill({ json: [user] }),
    'GET /api/access/user-tags': route => route.fulfill({ json: { items: [], sync: { last_success_at: null, last_error: '', updated_at: null } } }),
    'GET /api/rbac/roles': route => route.fulfill({ json: { permissions: permissionCatalog, items: [
      { ...adminRole, description: '', permissions: ['*'], user_count: 1, created_at: '', updated_at: '' },
      { ...operatorRole, description: '', permissions: ['credentials.manage'], user_count: 1, created_at: '', updated_at: '' },
      { ...memberRole, description: '', permissions: [], user_count: 3, created_at: '', updated_at: '' },
    ] } }),
    'PUT /api/users/2': route => {
      updatedPayload = route.request().postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { ...user, ...updatedPayload } })
    },
    'PUT /api/users/2/quota': route => route.fulfill({ json: quota }),
  })

  await page.goto('/admin/users')
  await page.getByRole('button', { name: '编辑 Alice', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('checkbox', { name: '为用户分配 普通用户 角色', exact: true })).toBeChecked()
  await dialog.getByRole('checkbox', { name: '为用户分配 凭证运维 角色', exact: true }).check()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => updatedPayload).not.toBeNull()
  expect([...(updatedPayload?.role_ids as number[])].sort()).toEqual([2, 3])
  expect(updatedPayload).not.toHaveProperty('is_admin')
})

test('locked source label stays visible when usage options do not contain the source key', async ({ page }) => {
  const emptyOptions = { users: [], api_key_descriptions: [], models: [], sources: [], endpoints: [], user_tags: [], resource_tags: [] }
  await mockBase(page, adminUser, {
    'GET /api/usage/options': route => route.fulfill({ json: emptyOptions }),
    'GET /api/usage/billing': route => route.fulfill({ json: {
      start: '', end: '', items: [], users: [], active_users: 0,
      summary: { cost_usd: 0, records: 0, failed_records: 0, total_tokens: 0, unpriced_records: 0 },
    } }),
    'GET /api/usage/records': route => route.fulfill({ json: { items: [], total: 0, page: 1, page_size: 50, start: '', end: '' } }),
  })

  await page.goto('/admin/billing?source_key=locked-source&source_label=Fixture%20credential')
  await expect(page.getByRole('combobox', { name: '来源', exact: true })).toContainText('Fixture credential')

  await page.goto('/admin/records?source_key=locked-source&source_label=Fixture%20credential')
  await expect(page.getByRole('combobox', { name: '来源', exact: true })).toContainText('Fixture credential')
})

test('upstream row menus open insight pages with the upstream source locked', async ({ page }) => {
  const revision = `"${'a'.repeat(64)}"`
  const usageRow = {
    source_key: 'upstream-source-key', records: 3, failed_records: 0, input_tokens: 10, output_tokens: 5,
    cached_tokens: 0, reasoning_tokens: 0, total_tokens: 15, base_cost_usd: 0, unpriced_records: 0,
    ambiguous: false, trends: [], models: [],
  }
  await mockBase(page, adminUser, {
    'GET /api/upstreams': route => route.fulfill({ json: {
      sections: { 'codex-api-key': [{ 'api-key': 'fixture-upstream-key', 'base-url': 'https://upstream.example/v1', priority: 3, _cpa_v8: { group: 0, key: 0 } }] },
      api_version: 8, revision,
    } }),
    'GET /api/upstreams/usage': route => route.fulfill({ json: {
      revision, start: '', end: '', partial: false,
      sections: { 'codex-api-key': [usageRow] },
    } }),
    'GET /api/access/resource-tags': route => route.fulfill({ json: { items: [], sync: { last_success_at: null, last_error: '', updated_at: null } } }),
    'GET /api/access/resources': route => route.fulfill({ json: { upstreams: [], credentials: [], core_error: '', sync: { last_success_at: null, last_error: '', updated_at: null } } }),
  })

  await page.goto('/admin/upstreams')
  await expect(page.locator('.upstream-workbench tbody tr').filter({ hasText: '配置 #1' })).toBeVisible()
  await page.getByRole('button', { name: '打开 配置 #1 的操作菜单', exact: true }).click()
  for (const label of ['用量分析', '费用核算', '请求明细']) {
    await expect(page.getByRole('menuitem', { name: label, exact: true })).toBeVisible()
  }
  await Promise.all([
    page.waitForURL(url => url.pathname === '/admin/billing'),
    page.getByRole('menuitem', { name: '费用核算', exact: true }).click(),
  ])
  const destination = new URL(page.url())
  expect(destination.searchParams.get('source_key')).toBe('upstream-source-key')
  expect(destination.searchParams.get('source_label')).toBe('配置 #1')
})
