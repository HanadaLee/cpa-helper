import { expect, test, type Page, type Route } from '@playwright/test'

const emptySync = { last_success_at: null, last_error: '', updated_at: null }
const operatorPermissions = [
  'credentials.inspection.manage',
  'credentials.manage',
  'credentials.view',
  'insights.billing.read',
  'insights.records.read',
  'insights.usage.read',
  'proxies.use',
]

const allUsersTag = {
  id: -1, name: '所有用户', description: '系统中的全部用户', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
  user_ids: [1, 2], system_key: 'all_users', is_system: true, permissions: [],
}
const ungroupedUsersTag = {
  id: -2, name: '未分组用户', description: '未加入任何普通用户标签的用户', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
  user_ids: [1], system_key: 'ungrouped_users', is_system: true, permissions: [],
}
const adminTag = {
  id: -3, name: '管理员', description: '拥有全部平台管理权限', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
  user_ids: [1], system_key: 'administrator', is_system: true, permissions: ['*'],
}
const operatorTag = {
  id: -4, name: '凭证运维', description: '管理凭证并查看全站洞察数据', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
  user_ids: [2], system_key: 'credential_operator', is_system: true, permissions: operatorPermissions,
}
const vipTag = {
  id: 7, name: 'VIP', description: 'Priority users', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
  user_ids: [2], system_key: '', is_system: false, permissions: ['insights.usage.read'],
}
const opsTag = {
  id: 8, name: 'Ops', description: 'Operations', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
  user_ids: [2], system_key: '', is_system: false, permissions: [],
}

const operatorUser = {
  id: 2, username: 'operator', nickname: 'Credential Operator', email: 'operator@example.invalid', avatar: '',
  created_at: '2026-12-17T00:00:00+08:00', is_admin: false, cas_bound: false, oidc_bound: false,
  can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true,
  tags: [operatorTag], permissions: operatorPermissions,
}

const adminUser = {
  id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '',
  created_at: '2026-12-17T00:00:00+08:00', is_admin: true, cas_bound: false, oidc_bound: false,
  can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true,
  tags: [adminTag], permissions: ['*'],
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
  { key: 'insights.billing.read', group: 'insights', label: '查看费用核算', label_en: 'View cost accounting', description: '查看全站费用核算', description_en: 'View site-wide cost accounting' },
  { key: 'insights.records.read', group: 'insights', label: '查看请求明细', label_en: 'View request records', description: '查看全站请求明细', description_en: 'View site-wide request records' },
  { key: 'insights.billing.reprice', group: 'insights', label: '历史费用重算', label_en: 'Reprice historical usage', description: '重算历史费用', description_en: 'Reprice historical usage' },
  { key: 'credentials.view', group: 'credentials', label: '查看凭证管理', label_en: 'View credential management', description: '查看全站凭证', description_en: 'View site-wide credentials' },
  { key: 'credentials.manage', group: 'credentials', label: '管理凭证', label_en: 'Manage credentials', description: '管理凭证与巡检', description_en: 'Manage credentials and inspection' },
  { key: 'credentials.inspection.manage', group: 'credentials', label: '管理 Codex 巡检', label_en: 'Manage Codex inspection', description: '管理巡检调度与日志', description_en: 'Manage inspection schedules and logs' },
  { key: 'proxies.use', group: 'credentials', label: '在资源表单中使用代理', label_en: 'Use proxies in resource forms', description: '在凭证或上游表单中使用代理', description_en: 'Use proxies in credential and upstream forms' },
  { key: 'access.users.view', group: 'access', label: '查看用户管理', label_en: 'View user management', description: '查看用户列表', description_en: 'View user lists' },
  { key: 'access.users.manage', group: 'access', label: '管理用户账号', label_en: 'Manage user accounts', description: '管理用户账号', description_en: 'Manage user accounts' },
  { key: 'access.quotas.manage', group: 'access', label: '管理用户配额', label_en: 'Manage user quotas', description: '管理用户配额', description_en: 'Manage user quotas' },
  { key: 'access.user_tags.manage', group: 'access', label: '管理用户标签', label_en: 'Manage user tags', description: '管理用户标签', description_en: 'Manage user tags' },
  { key: 'access.resource_tags.manage', group: 'access', label: '管理资源标签', label_en: 'Manage resource tags', description: '管理资源标签', description_en: 'Manage resource tags' },
  { key: 'access.policies.manage', group: 'access', label: '管理授权策略', label_en: 'Manage authorization policies', description: '管理授权策略', description_en: 'Manage authorization policies' },
  { key: 'models.view', group: 'resources', label: '查看模型管理', label_en: 'View model management', description: '查看模型管理', description_en: 'View model management' },
  { key: 'models.manage', group: 'resources', label: '管理模型与价格', label_en: 'Manage models and pricing', description: '管理模型与价格', description_en: 'Manage models and pricing' },
  { key: 'models.sync.manage', group: 'resources', label: '管理模型同步', label_en: 'Manage model synchronization', description: '管理模型同步', description_en: 'Manage model synchronization' },
  { key: 'models.repricing.manage', group: 'resources', label: '历史倍率覆盖', label_en: 'Reprice historical multipliers', description: '覆盖历史倍率', description_en: 'Override historical multipliers' },
  { key: 'upstreams.view', group: 'resources', label: '查看上游管理', label_en: 'View upstream management', description: '查看上游配置', description_en: 'View upstream configurations' },
  { key: 'upstreams.manage', group: 'resources', label: '管理上游', label_en: 'Manage upstreams', description: '管理上游配置', description_en: 'Manage upstream configurations' },
  { key: 'proxies.view', group: 'resources', label: '查看代理管理', label_en: 'View proxy management', description: '查看代理列表', description_en: 'View proxy lists' },
  { key: 'proxies.manage', group: 'resources', label: '管理代理服务器', label_en: 'Manage proxy servers', description: '管理代理服务器', description_en: 'Manage proxy servers' },
  { key: 'settings.manage', group: 'system', label: '管理系统设置', label_en: 'Manage system settings', description: '管理系统设置', description_en: 'Manage system settings' },
  { key: 'cpa.config.manage', group: 'system', label: '管理 CPA 配置', label_en: 'Manage CPA configuration', description: '管理 CPA 配置', description_en: 'Manage CPA configuration' },
  { key: 'cpa.flow_control.manage', group: 'system', label: '管理 CPA 流控', label_en: 'Manage CPA flow control', description: '管理 CPA 流控', description_en: 'Manage CPA flow control' },
  { key: 'tutorials.manage', group: 'system', label: '管理接入教程', label_en: 'Manage tutorials', description: '管理接入教程', description_en: 'Manage tutorials' },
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

test('credential operator gets access from the built-in tag and opens source-locked insights', async ({ page }) => {
  await mockBase(page, operatorUser, {
    'GET /api/codex-keeper/accounts': route => route.fulfill({ json: { items: [credentialAccount], priority_rules: [], degraded: false } }),
    'GET /api/codex-keeper/status': route => route.fulfill({ json: { running: false, running_modes: [], daemon_running: false, state: 'idle', detail: '', mode: null, stats: {}, logs: [] } }),
    'GET /api/access/resource-tags': route => route.fulfill({ json: { items: [], sync: emptySync } }),
  })

  await page.goto('/admin/credential-mgmt')
  const sidebar = page.locator('.app-sidebar')
  await expect(sidebar.getByRole('button', { name: '凭证管理', exact: true })).toBeVisible()
  await expect(sidebar.getByRole('button', { name: '用量分析', exact: true })).toBeVisible()
  await expect(sidebar.getByRole('button', { name: '费用核算', exact: true })).toBeVisible()
  await expect(sidebar.getByRole('button', { name: '请求明细', exact: true })).toBeVisible()
  for (const hidden of ['用户管理', '角色管理', '标签管理', '模型管理', '上游管理', 'CPAMC']) {
    await expect(sidebar.getByRole('button', { name: hidden, exact: true })).toHaveCount(0)
  }
  await expect(sidebar.getByRole('button', { name: '系统设置', exact: true })).toBeVisible()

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

test('user tags carry management permissions while built-in tags stay read-only', async ({ page }) => {
  let tags = [allUsersTag, ungroupedUsersTag, adminTag, operatorTag, vipTag]
  let updatedPayload: Record<string, unknown> | null = null
  let createdPayload: Record<string, unknown> | null = null
  let deletedId = 0
  await mockBase(page, adminUser, {
    'GET /api/access/user-tags': route => route.fulfill({ json: { items: tags, sync: emptySync, permission_catalog: permissionCatalog } }),
    'GET /api/access/users': route => route.fulfill({ json: { items: [
      { id: 1, username: 'admin', nickname: 'Admin', is_admin: true, disabled: false, api_key_count: 0, tag_ids: [-3] },
      { id: 2, username: 'alice', nickname: 'Alice', is_admin: false, disabled: false, api_key_count: 1, tag_ids: [7, -4] },
    ], tags, sync: emptySync } }),
    'PUT /api/access/user-tags/7': route => {
      updatedPayload = route.request().postDataJSON() as Record<string, unknown>
      tags = tags.map(tag => tag.id === 7 ? { ...tag, ...updatedPayload } : tag)
      return route.fulfill({ json: { item: tags.find(tag => tag.id === 7), sync: emptySync } })
    },
    'POST /api/access/user-tags': route => {
      createdPayload = route.request().postDataJSON() as Record<string, unknown>
      const created = { ...vipTag, id: 8, name: String(createdPayload.name), description: String(createdPayload.description), permissions: createdPayload.permissions as string[], user_ids: [] }
      tags = [...tags, created]
      return route.fulfill({ status: 201, json: { item: created, sync: emptySync } })
    },
    'DELETE /api/access/user-tags/8': route => {
      deletedId = 8
      tags = tags.filter(tag => tag.id !== 8)
      return route.fulfill({ json: { sync: emptySync } })
    },
  })

  await page.goto('/admin/tags')
  const builtInRows = page.locator('tr[data-system-tag="true"]')
  await expect(builtInRows).toHaveCount(4)
  const adminRow = builtInRows.filter({ hasText: '管理员' })
  await expect(adminRow).toContainText('全部权限')
  await expect(adminRow.getByRole('button')).toHaveCount(0)
  const operatorRow = builtInRows.filter({ hasText: '凭证运维' })
  await expect(operatorRow).toContainText('7 项权限')
  await expect(operatorRow.getByRole('button')).toHaveCount(0)
  const vipRow = page.locator('tbody tr').filter({ hasText: 'VIP' })
  await expect(vipRow).toContainText('1 项权限')

  await page.getByRole('button', { name: '编辑 VIP', exact: true }).click()
  const editDialog = page.getByRole('dialog')
  await expect(editDialog.getByRole('checkbox', { name: '查看用量分析', exact: true })).toBeChecked()
  await editDialog.getByRole('checkbox', { name: '管理上游', exact: true }).check()
  await editDialog.getByRole('checkbox', { name: '管理资源标签', exact: true }).check()
  await editDialog.getByLabel('描述').fill('更新后的 VIP 标签')
  await editDialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => updatedPayload).not.toBeNull()
  expect(updatedPayload).toMatchObject({ name: 'VIP', description: '更新后的 VIP 标签' })
  expect(updatedPayload?.permissions).toEqual(expect.arrayContaining(['insights.usage.read', 'upstreams.manage', 'access.resource_tags.manage']))
  expect(updatedPayload?.permissions).not.toContain('*')

  await page.getByRole('button', { name: '新增用户标签', exact: true }).click()
  const createDialog = page.getByRole('dialog')
  await createDialog.getByLabel('标签名称').fill('审计员')
  await createDialog.getByLabel('描述').fill('只读审计标签')
  await createDialog.getByRole('checkbox', { name: '查看用量分析', exact: true }).check()
  await createDialog.getByRole('button', { name: '创建', exact: true }).click()
  await expect.poll(() => createdPayload).not.toBeNull()
  expect(createdPayload).toMatchObject({ name: '审计员', description: '只读审计标签', permissions: ['insights.usage.read'] })
  await expect(page.locator('tbody tr').filter({ hasText: '审计员' })).toBeVisible()

  await page.getByRole('button', { name: '删除 审计员', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: '删除', exact: true }).click()
  await expect.poll(() => deletedId).toBe(8)

  await page.goto('/admin/roles')
  await expect(page).toHaveURL(/\/admin\/tags$/)
})

test('user editor assigns built-in administrator and credential-operator tags through tag_ids', async ({ page }) => {
  let updatedPayload: Record<string, unknown> | null = null
  const quota = {
    unlimited: false, cards_remaining_usd: 0, cards_total_usd: 0, limits_remaining_usd: 0, available_usd: 0,
    daily_quota_usd: 0, weekly_quota_usd: 0, daily_used_usd: 0, weekly_used_usd: 0,
    daily_remaining_usd: 0, weekly_remaining_usd: 0, daily_resets_at: '', weekly_resets_at: '',
    paused: false, pause_reason: null, sync_error: null, unpriced_records: 0,
  }
  const user = {
    id: 2, username: 'alice', is_admin: false, nickname: 'Alice', disabled_at: null, password_set: true,
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
    api_keys: [], key_count: 1, records: 0, success_records: 0, failed_records: 0, total_tokens: 0,
    today_records: 0, today_success_records: 0, today_failed_records: 0, today_input_tokens: 0,
    today_output_tokens: 0, today_cached_tokens: 0, today_reasoning_tokens: 0, today_total_tokens: 0,
    today_estimated_cost_usd: 0, today_unpriced_records: 0, first_seen_at: null, last_seen_at: null,
    last_provider: null, last_model: null, providers: [], models: [], tags: [{ id: 7, name: 'VIP' }], quota,
  }
  await mockBase(page, adminUser, {
    'GET /api/users': route => route.fulfill({ json: [user] }),
    'GET /api/access/user-tags': route => route.fulfill({ json: { items: [allUsersTag, ungroupedUsersTag, adminTag, operatorTag, vipTag], sync: emptySync, permission_catalog: permissionCatalog } }),
    'PUT /api/users/2': route => {
      updatedPayload = route.request().postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { ...user, ...updatedPayload } })
    },
    'PUT /api/users/2/quota': route => route.fulfill({ json: quota }),
  })

  await page.goto('/admin/users')
  await expect(page.getByRole('columnheader', { name: '标签 / 状态', exact: true })).toBeVisible()
  await expect(page.getByRole('columnheader', { name: /角色/ })).toHaveCount(0)
  await page.getByRole('button', { name: '编辑 Alice', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('平台角色', { exact: true })).toHaveCount(0)
  await expect(dialog.getByRole('checkbox', { name: '为用户分配 VIP 标签', exact: true })).toBeChecked()
  await dialog.getByRole('checkbox', { name: '为用户分配 管理员 标签', exact: true }).check()
  await dialog.getByRole('checkbox', { name: '为用户分配 凭证运维 标签', exact: true }).check()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => updatedPayload).not.toBeNull()
  expect([...(updatedPayload?.tag_ids as number[])].sort((left, right) => left - right)).toEqual([-4, -3, 7])
  expect(updatedPayload).not.toHaveProperty('role_ids')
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
    'GET /api/access/resource-tags': route => route.fulfill({ json: { items: [], sync: emptySync } }),
    'GET /api/access/resources': route => route.fulfill({ json: { upstreams: [], credentials: [], core_error: '', sync: emptySync } }),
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

const readOnlyInsightPermissions = [
  'insights.billing.read',
  'insights.records.read',
  'insights.usage.read',
]

function viewerUser(permissions: string[]) {
  return {
    id: 3, username: 'viewer', nickname: 'Viewer', email: 'viewer@example.invalid', avatar: '',
    created_at: '2026-12-17T00:00:00+08:00', is_admin: false, cas_bound: false, oidc_bound: false,
    can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true,
    tags: [{
      id: 9, name: '只读账号标签', description: '', created_at: '2026-12-17T00:00:00+08:00',
      updated_at: '2026-12-17T00:00:00+08:00', user_ids: [3], system_key: '', is_system: false,
      permissions,
    }],
    permissions,
  }
}

test('credential view permission shows the full list read-only with insight shortcuts', async ({ page }) => {
  const permissions = ['credentials.view', ...readOnlyInsightPermissions]
  await mockBase(page, viewerUser(permissions), {
    'GET /api/codex-keeper/accounts': route => route.fulfill({ json: { items: [credentialAccount], priority_rules: [], degraded: false } }),
    'GET /api/codex-keeper/status': route => route.fulfill({ json: { running: false, running_modes: [], daemon_running: false, state: 'idle', detail: '', mode: null, stats: {}, logs: [] } }),
  })

  await page.goto('/admin/credential-mgmt')
  await expect(page.locator('[data-page-title]')).toHaveText('凭证管理')
  await expect(page.getByRole('button', { name: '上传文件', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'OAuth 登录', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Codex 巡检', exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: '打开 fixture@example.invalid 的操作菜单', exact: true }).click()
  for (const visible of ['详情', '用量分析', '费用核算', '请求明细']) {
    await expect(page.getByRole('menuitem', { name: visible, exact: true })).toBeVisible()
  }
  for (const hidden of ['认证文件管理', '修改优先级', '启用', '禁用', '删除']) {
    await expect(page.getByRole('menuitem', { name: hidden, exact: true })).toHaveCount(0)
  }
})

test('user tag manager can update only tag membership without calling the user editor endpoint', async ({ page }) => {
  const permissions = ['access.user_tags.manage']
  let userUpdateCalls = 0
  let quotaUpdateCalls = 0
  let tagPayload: Record<string, unknown> | null = null
  const quota = {
    unlimited: false, cards_remaining_usd: 0, cards_total_usd: 0, limits_remaining_usd: 100, available_usd: 100,
    daily_quota_usd: 100, weekly_quota_usd: 100, daily_used_usd: 0, weekly_used_usd: 0,
    daily_remaining_usd: 100, weekly_remaining_usd: 100, daily_resets_at: '', weekly_resets_at: '',
    paused: false, pause_reason: null, sync_error: null, unpriced_records: 0,
  }
  const user = {
    id: 2, username: 'alice', is_admin: false, nickname: 'Alice', disabled_at: null, password_set: true,
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
    api_keys: [], key_count: 1, records: 0, success_records: 0, failed_records: 0, total_tokens: 0,
    today_records: 0, today_success_records: 0, today_failed_records: 0, today_input_tokens: 0,
    today_output_tokens: 0, today_cached_tokens: 0, today_reasoning_tokens: 0, today_total_tokens: 0,
    today_estimated_cost_usd: 0, today_unpriced_records: 0, first_seen_at: null, last_seen_at: null,
    last_provider: null, last_model: null, providers: [], models: [], tags: [{ id: 7, name: 'VIP' }], quota,
  }
  await mockBase(page, viewerUser(permissions), {
    'GET /api/users': route => route.fulfill({ json: [user] }),
    'GET /api/access/user-tags': route => route.fulfill({ json: { items: [allUsersTag, ungroupedUsersTag, adminTag, operatorTag, vipTag, opsTag], sync: emptySync, permission_catalog: permissionCatalog } }),
    'PUT /api/access/users/2': route => {
      tagPayload = route.request().postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { id: 2, tag_ids: [7, 8], sync: emptySync } })
    },
    'PUT /api/users/2': route => {
      userUpdateCalls += 1
      return route.fulfill({ json: user })
    },
    'PUT /api/users/2/quota': route => {
      quotaUpdateCalls += 1
      return route.fulfill({ json: quota })
    },
  })

  await page.goto('/admin/users')
  await page.getByRole('button', { name: '编辑 Alice', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.locator('#user-nickname')).toHaveCount(0)
  await expect(dialog.locator('#quota-daily')).toHaveCount(0)
  await dialog.getByRole('checkbox', { name: '为用户分配 Ops 标签', exact: true }).check()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => tagPayload).not.toBeNull()
  expect(tagPayload).toEqual({ tag_ids: [7, 8] })
  expect(userUpdateCalls).toBe(0)
  expect(quotaUpdateCalls).toBe(0)
})

test('settings page skips system settings requests when only a granular tab is permitted', async ({ page }) => {
  let settingsRequested = false
  let collectorRequested = false
  await mockBase(page, viewerUser(['tutorials.manage']), {
    'GET /api/settings': route => {
      settingsRequested = true
      return route.fulfill({ json: {} })
    },
    'GET /api/collector/status': route => {
      collectorRequested = true
      return route.fulfill({ json: {} })
    },
    'GET /api/settings/tutorials': route => route.fulfill({ json: [] }),
  })

  await page.goto('/admin/settings')
  await expect(page.getByRole('tab', { name: '教程管理', exact: true })).toBeVisible()
  for (const hidden of ['通用配置', '采集与保留', '凭证巡检', '认证配置', 'CPA 配置', '流控配置']) {
    await expect(page.getByRole('tab', { name: hidden, exact: true })).toHaveCount(0)
  }
  await expect(page.getByRole('button', { name: '保存设置', exact: true })).toHaveCount(0)
  expect(settingsRequested).toBe(false)
  expect(collectorRequested).toBe(false)
})

test('upstream view permission keeps the page and insight links read-only', async ({ page }) => {
  const revision = `"${'b'.repeat(64)}"`
  const usageRow = {
    source_key: 'upstream-readonly-source', records: 2, failed_records: 0, input_tokens: 5, output_tokens: 5,
    cached_tokens: 0, reasoning_tokens: 0, total_tokens: 10, base_cost_usd: 0, unpriced_records: 0,
    ambiguous: false, trends: [], models: [],
  }
  await mockBase(page, viewerUser(['upstreams.view', ...readOnlyInsightPermissions]), {
    'GET /api/upstreams': route => route.fulfill({ json: {
      sections: { 'codex-api-key': [{ 'api-key': 'viewer-upstream-key', 'base-url': 'https://upstream.example/v1', priority: 3, _cpa_v8: { group: 0, key: 0 } }] },
      api_version: 8, revision,
    } }),
    'GET /api/upstreams/usage': route => route.fulfill({ json: {
      revision, start: '', end: '', partial: false,
      sections: { 'codex-api-key': [usageRow] },
    } }),
    'GET /api/access/resource-tags': route => route.fulfill({ json: { items: [], sync: emptySync } }),
    'GET /api/access/resources': route => route.fulfill({ json: { upstreams: [], credentials: [], core_error: '', sync: emptySync } }),
  })

  await page.goto('/admin/upstreams')
  await expect(page.locator('.upstream-workbench tbody tr').filter({ hasText: '配置 #1' })).toBeVisible()
  await expect(page.getByRole('button', { name: '新建', exact: true })).toHaveCount(0)
  await expect(page.getByRole('switch', { name: '切换上游状态', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: '打开 配置 #1 的操作菜单', exact: true }).click()
  await expect(page.getByRole('menuitem', { name: '详情', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '用量分析', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '编辑', exact: true })).toHaveCount(0)
  await expect(page.getByRole('menuitem', { name: '删除', exact: true })).toHaveCount(0)
})

test('proxy view permission reads the global proxy without exposing write actions', async ({ page }) => {
  const url = 'https://proxy.example:8888'
  await mockBase(page, viewerUser(['proxies.view']), {
    'GET /api/proxies': route => route.fulfill({ json: { items: [{ id: 1, name: 'Tokyo', url }] } }),
    'GET /api/proxies/global': route => route.fulfill({ json: { url } }),
  })

  await page.goto('/admin/proxies')
  await expect(page.getByText('Tokyo', { exact: true })).toBeVisible()
  const globalSwitch = page.getByRole('switch', { name: /设为全局代理/ })
  await expect(globalSwitch).toBeChecked()
  await expect(globalSwitch).toBeDisabled()
  await expect(page.getByRole('button', { name: '新增代理', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^编辑 / })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^删除 / })).toHaveCount(0)
})
