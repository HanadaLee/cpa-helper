import { expect, test, type Page } from '@playwright/test'
import { exchangeRate } from './helpers/exchange-rate'

const account = {
  name: 'fixture.json', provider: 'codex', email: 'fixture@example.invalid', auth_index: 'fixture-index', usage_source_key: 'fixture-account-source',
  v8_supported: true, requires_sign_in: true, renewal_state: 'sign_in_required', recovery_stage: 'sign_in_required',
  siwc_bind_supported: true, siwc_status: 'off', disabled: false, unavailable: false, runtime_only: false,
  priority: 3, status: 'active', success: 0, failed: 0,
  primary_used_percent: null, secondary_used_percent: null, primary_window_seconds: null, secondary_window_seconds: null,
  primary_reset_at: null, secondary_reset_at: null, primary_window_usage: null, secondary_window_usage: null,
}

async function mockCore(
  page: Page,
  windowStatus?: { pending: boolean; updated_at: string | null },
  accounts: Record<string, unknown>[] = [account],
  isAdmin = true,
  onAccountAction?: (name: string, action: string) => void,
) {
  const actions: string[] = []
  const oauthRequests: Record<string, unknown>[] = []
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: isAdmin ? 1 : 2, username: isAdmin ? 'admin' : 'reader', nickname: isAdmin ? 'Admin' : 'Reader', email: '', avatar: '', created_at: '2026-11-13T00:00:00+08:00', is_admin: isAdmin, cas_bound: false, can_change_password: true, must_change_password: false, tags: [], permissions: isAdmin ? ['*'] : ['credentials.view'], denied_permissions: [] } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (path === '/api/codex-keeper/accounts') return route.fulfill({ json: { items: accounts, priority_rules: [], degraded: false, window_usage_status: windowStatus } })
    if (path === '/api/codex-keeper/status') return route.fulfill({ json: { running: false, running_modes: [], daemon_running: false, state: 'idle', detail: '', mode: null, stats: {}, logs: [] } })
    if (/\/accounts\/[^/]+\/(core-refresh|core-verify|siwc-bind|enable|disable)$/.test(path)) {
      const action = path.split('/').at(-1)!
      const accountName = decodeURIComponent(path.split('/').at(-2) ?? '')
      actions.push(action)
      onAccountAction?.(accountName, action)
      return route.fulfill({ json: path.endsWith('siwc-bind') ? { url: 'https://auth.example.invalid/authorize', state: 'fixture-state' } : { ok: true } })
    }
    if (path === '/api/codex-keeper/oauth/start') {
      oauthRequests.push(route.request().postDataJSON())
      return route.fulfill({ json: { url: 'https://auth.example.invalid/authorize', state: 'fixture-state' } })
    }
    if (path === '/api/codex-keeper/oauth/status') return route.fulfill({ json: { status: 'wait' } })
    if (path === '/api/codex-keeper/oauth/session') return route.fulfill({ status: 204 })
    if (path === '/api/access/resource-tags') return route.fulfill({ json: { items: [{ id: 7, name: 'VIP', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [] }], sync: { last_success_at: null, last_error: '', updated_at: null } } })
    return route.fulfill({ json: {} })
  })
  return { actions, oauthRequests }
}

test('admin credential row menus navigate to usage pages', async ({ page }) => {
  await mockCore(page)
  await page.goto('/admin/credential-mgmt')
  const headerShortcuts = page.locator('.account-page-header .header-actions')
  const actionsButton = page.getByRole('button', { name: '打开 fixture@example.invalid 的操作菜单', exact: true })
  const items = [
    ['用量分析', '/admin/usage'],
    ['费用核算', '/admin/billing'],
    ['请求明细', '/admin/records'],
  ] as const
  for (const [label] of items) {
    await expect(headerShortcuts.getByRole('button', { name: label, exact: true })).toHaveCount(0)
  }
  for (const [label, path] of items) {
    await page.goto('/admin/credential-mgmt')
    await actionsButton.click()
    const item = page.getByRole('menuitem', { name: label, exact: true })
    await expect(item).toBeVisible()
    await Promise.all([
      page.waitForURL(url => url.pathname === path),
      item.click(),
    ])
    const destination = new URL(page.url())
    expect(destination.searchParams.get('source_key')).toBe('fixture-account-source')
    expect(destination.searchParams.get('source_label')).toBe('fixture@example.invalid')
  }
})

test('credential table renders twenty recent request health buckets', async ({ page }) => {
  await mockCore(page, undefined, [{
    ...account,
    recent_requests: [
      { time: '11:00-11:10', success: 6, failed: 1 },
      { time: '11:10-11:20', success: 2, failed: 1 },
    ],
  }])
  await page.goto('/admin/credential-mgmt')

  await expect(page.getByRole('columnheader', { name: '健康状态', exact: true })).toBeVisible()
  const headers = (await page.locator('.account-table thead th').allTextContents()).map(text => text.trim())
  expect(headers.indexOf('窗口用量')).toBeLessThan(headers.indexOf('健康状态'))
  expect(headers).not.toContain('最近活动')
  expect(headers).not.toContain('最近操作')
  await expect(page.locator('.account-table thead th').filter({ hasText: '窗口用量' })).toHaveCSS('width', '304px')
  const row = page.locator('.account-table tbody tr').filter({ hasText: 'fixture.json' })
  await expect(row.locator('.health-status-segment')).toHaveCount(20)
  await expect(row.locator('.health-status-segment').nth(18)).toHaveClass(/is-mixed/)
  await expect(row.locator('.health-status-segment').nth(19)).toHaveClass(/is-mixed/)
  await expect(row.locator('.health-status-rate')).toHaveText('80%')
  await expect(row.locator('.health-status-segment').nth(19)).toHaveAttribute('aria-label', /成功 2 · 失败 1 · 成功率 67%/)
  await row.locator('.health-status-segment').nth(19).hover()
  const tooltip = page.locator('[data-slot="tooltip-content"]')
  await expect(tooltip).toContainText('11:10-11:20')
  await expect(tooltip).toContainText('成功 2 · 失败 1 · 67%')
})

test('credential columns sort from their headers and bulk actions sit above the filters', async ({ page }) => {
  await mockCore(page, undefined, [
    { ...account, name: 'beta.json', email: 'beta@example.invalid', provider: 'codex', priority: 3 },
    { ...account, name: 'alpha.json', email: 'alpha@example.invalid', provider: 'anthropic', priority: 1 },
  ])
  await page.goto('/admin/credential-mgmt')

  const toolbar = page.locator('.status-toolbar')
  const actions = toolbar.locator('.toolbar-heading .account-section-actions')
  const filters = toolbar.locator('.filter-grid')
  await expect(actions).toBeVisible()
  await expect(page.locator('.account-section-actions-row')).toHaveCount(0)
  await expect(page.getByText('排序', { exact: true })).toHaveCount(0)
  const actionsBox = await actions.boundingBox()
  const filtersBox = await filters.boundingBox()
  expect(actionsBox).not.toBeNull()
  expect(filtersBox).not.toBeNull()
  expect(actionsBox!.y + actionsBox!.height).toBeLessThanOrEqual(filtersBox!.y + 1)

  const rowNames = async () => page.locator('.account-table tbody tr .account-table-name').allTextContents()
  await page.getByRole('columnheader', { name: '优先级', exact: true }).getByRole('button').click()
  expect(await rowNames()).toEqual(['beta.json', 'alpha.json'])
  await page.getByRole('columnheader', { name: '优先级', exact: true }).getByRole('button').click()
  expect(await rowNames()).toEqual(['alpha.json', 'beta.json'])
  await page.getByRole('columnheader', { name: '提供商', exact: true }).getByRole('button').click()
  expect(await rowNames()).toEqual(['alpha.json', 'beta.json'])
})

test('projected quota reserves room for five integer digits', async ({ page }) => {
  const resetAt = '2030-01-01T18:00:00+08:00'
  await mockCore(page, undefined, [{
    ...account,
    primary_used_percent: 50,
    primary_reset_at: resetAt,
    primary_window_seconds: 18000,
    primary_window_usage: {
      window_start: '2030-01-01T13:00:00+08:00',
      window_end: resetAt,
      reset_at: resetAt,
      window_seconds: 18000,
      records: 1,
      success_records: 1,
      failed_records: 0,
      input_tokens: 100,
      output_tokens: 50,
      cached_tokens: 0,
      reasoning_tokens: 0,
      total_tokens: 150,
      estimated_cost_usd: 49_999.995,
      unpriced_records: 0,
      stale: false,
      window_source: 'codex',
    },
  }])
  await page.goto('/admin/credential-mgmt')

  const projectionChip = page.locator('.account-table tbody tr').filter({ hasText: 'fixture.json' })
    .locator('.quota-usage-chip')
    .filter({ hasText: '预测额度' })
  await expect(projectionChip.locator('.quota-usage-chip-value')).toHaveText('$99,999.99')
  expect(await projectionChip.locator('.quota-usage-chip-value').evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true)
})

test('read-only credential permission redirects the legacy status path without exposing actions', async ({ page }) => {
  await mockCore(page, undefined, [account], false)
  await page.goto('/account/credential-status')
  await expect(page).toHaveURL(/\/admin\/credential-mgmt$/)
  await expect(page.getByRole('heading', { name: '凭证管理', exact: true })).toBeVisible()
  const shortcuts = page.locator('.account-page-header .header-actions')
  await expect(shortcuts.getByRole('button', { name: '重新加载', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '打开 fixture@example.invalid 的操作菜单', exact: true })).toHaveCount(0)
  for (const label of ['用量分析', '费用核算', '请求明细']) {
    await expect(shortcuts.getByRole('button', { name: label, exact: true })).toHaveCount(0)
  }
})

test('disabled credential row keeps its last quota window usage and projection', async ({ page }) => {
  const resetAt = '2020-01-01T18:00:00+08:00'
  await mockCore(page, undefined, [{
    ...account,
    name: 'disabled.json',
    email: 'disabled@example.invalid',
    account_type: 'plus',
    plan_type: 'plus',
    disabled: true,
    requires_sign_in: false,
    primary_used_percent: 42,
    primary_reset_at: resetAt,
    primary_window_seconds: 18000,
    primary_window_usage: {
      window_start: '2020-01-01T13:00:00+08:00',
      window_end: resetAt,
      reset_at: resetAt,
      window_seconds: 18000,
      records: 3,
      success_records: 3,
      failed_records: 0,
      input_tokens: 100,
      output_tokens: 50,
      cached_tokens: 0,
      reasoning_tokens: 0,
      total_tokens: 150,
      estimated_cost_usd: 481.071066,
      unpriced_records: 0,
      stale: true,
      window_source: 'codex',
    },
  }])
  await page.goto('/admin/credential-mgmt')
  const row = page.locator('[data-slot="table-row"]').filter({ hasText: 'disabled.json' })
  await expect(page.getByRole('columnheader', { name: '窗口预测', exact: true })).toHaveCount(0)
  await expect(row.locator('.quota-window-cell')).toContainText('58%')
  await expect(row.locator('.quota-reset-cell')).not.toHaveText('-')
  await expect(row.locator('.quota-usage-cell')).toHaveCount(1)
  const usageCell = row.locator('.quota-usage-cell')
  await expect(usageCell.locator('.quota-usage-chip')).toHaveCount(4)
  await expect(usageCell).toContainText('3')
  await expect(usageCell).toContainText('150')
  await expect(usageCell).not.toContainText('需刷新')
  const projectionChip = usageCell.locator('.quota-usage-chip').filter({ hasText: '预测额度' })
  const projectionValue = projectionChip.locator('.quota-usage-chip-value')
  const costChip = usageCell.locator('.quota-usage-chip').filter({ hasText: '费用' })
  await expect(costChip.locator('.quota-usage-chip-value')).toHaveText('$481.07')
  await expect(costChip).toHaveAttribute('title', '$481.0711')
  await expect(projectionValue).toHaveText('$1,145.41')
  await expect(projectionChip).toHaveAttribute('title', /\$1,145\.4073/)
  await expect(projectionValue).toHaveCSS('white-space', 'nowrap')
  expect(await projectionValue.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true)
  await expect(projectionChip).not.toContainText('需刷新')
})

test('credential identity tooltip carries note and the former activity columns', async ({ page }) => {
  await mockCore(page, undefined, [{
    ...account,
    note: '备用账号备注',
    last_checked_at: '2026-12-22T10:20:30+08:00',
    latest_action: '巡检保持健康',
    requires_sign_in: false,
  }])
  await page.goto('/admin/credential-mgmt')
  const identity = page.locator('.account-table tbody tr').filter({ hasText: 'fixture.json' }).locator('.account-table-identity')
  await expect(identity).toHaveAttribute('title', /备注 备用账号备注/)
  await expect(identity).toHaveAttribute('title', /最近活动 2026-12-22 10:20:30/)
  await expect(identity).toHaveAttribute('title', /最近操作 巡检保持健康/)
})

test('auth file editor and resource tag management synchronize regular tag memberships', async ({ page }) => {
  await mockCore(page)
  const sync = { last_success_at: null, last_error: '', updated_at: null }
  const upstreamRef = { credential_id: 'legacy-a', fingerprint: 'fp-legacy', key: 'legacy-a' }
  let resourceTags = [
    { id: 12, name: 'Production', description: 'Production resources', created_at: '', updated_at: '', upstreams: [upstreamRef], auth_files: ['fixture.json'], system_key: '', is_system: false },
    { id: 13, name: 'Staging', description: 'Staging resources', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: '', is_system: false },
    { id: 0, name: '所有凭证', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: 'all_credentials', is_system: true },
    { id: -1, name: '负 ID 内置标签', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: '', is_system: false },
    { id: 21, name: 'System key 标签', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: 'future_system', is_system: false },
    { id: 22, name: 'Future system 标签', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: '', is_system: true },
  ]
  const accessResources = {
    upstreams: [],
    credentials: [{ name: 'fixture.json', key: 'fixture.json', provider: 'codex', email: 'fixture@example.invalid', label: 'Fixture' }],
    core_error: '', sync,
  }
  const tagWrites: Array<{ id: number; payload: { upstreams: string[]; auth_files: string[] } }> = []
  let authFileWrites = 0
  await page.route('**/api/codex-keeper/auth-files/fixture.json', route => {
    if (route.request().method() === 'GET') {
      return route.fulfill({ json: { json: { type: 'codex', note: 'fixture note' } } })
    }
    authFileWrites += 1
    return route.fulfill({ json: {} })
  })
  await page.route(url => url.pathname.startsWith('/api/access/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/access/resource-tags' && request.method() === 'GET') return route.fulfill({ json: { items: resourceTags, sync } })
    if (path === '/api/access/resources') return route.fulfill({ json: accessResources })
    if (path === '/api/access/user-tags') return route.fulfill({ json: { items: [], sync } })
    const scopedTagMatch = path.match(/^\/api\/access\/resource-tags\/(\d+)\/auth-files$/)
    if (scopedTagMatch && request.method() === 'PUT') {
      const id = Number(scopedTagMatch[1])
      const payload = request.postDataJSON() as { auth_files: string[] }
      const current = resourceTags.find(tag => tag.id === id)
      if (!current) return route.fulfill({ status: 404, json: {} })
      const upstreams = current.upstreams.map(ref => ref.key)
      tagWrites.push({ id, payload: { upstreams, auth_files: payload.auth_files } })
      resourceTags = resourceTags.map((tag) => tag.id === id
        ? { ...tag, auth_files: [...payload.auth_files] }
        : tag)
      return route.fulfill({ json: { item: resourceTags.find((tag) => tag.id === id), sync } })
    }
    if (path.startsWith('/api/access/resource-tags/') && request.method() === 'PUT') {
      const id = Number(path.split('/').at(-1))
      const payload = request.postDataJSON() as { name: string; description: string; upstreams: string[]; auth_files: string[] }
      tagWrites.push({ id, payload: { upstreams: payload.upstreams, auth_files: payload.auth_files } })
      resourceTags = resourceTags.map((tag) => tag.id === id
        ? { ...tag, ...payload, auth_files: [...payload.auth_files] }
        : tag)
      return route.fulfill({ json: { item: resourceTags.find((tag) => tag.id === id), sync } })
    }
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/credential-mgmt')
  await openActions(page)
  await page.getByRole('menuitem', { name: '认证文件管理', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '认证文件管理 - fixture.json', exact: true })
  const picker = dialog.getByTestId('auth-file-resource-tags')
  await expect(picker).toBeVisible()
  for (const hidden of ['所有凭证', '负 ID 内置标签', 'System key 标签', 'Future system 标签']) {
    await expect(picker).not.toContainText(hidden)
  }
  const production = picker.locator('label').filter({ hasText: 'Production' }).getByRole('checkbox')
  const staging = picker.locator('label').filter({ hasText: 'Staging' }).getByRole('checkbox')
  await expect(production).toBeChecked()
  await expect(staging).not.toBeChecked()
  await production.click()
  await staging.click()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(dialog).toBeHidden()

  await expect.poll(() => tagWrites.length).toBe(2)
  expect(authFileWrites).toBe(0)
  expect(tagWrites).toEqual([
    { id: 12, payload: { upstreams: ['legacy-a'], auth_files: [] } },
    { id: 13, payload: { upstreams: [], auth_files: ['fixture.json'] } },
  ])
  const row = page.locator('[data-slot="table-row"]').filter({ hasText: 'fixture.json' })
  await expect(row).toContainText('Staging')
  await expect(row).not.toContainText('Production')

  await page.goto('/admin/tags')
  await page.getByRole('tab', { name: '资源标签', exact: true }).click()
  await page.getByRole('button', { name: '编辑 Staging', exact: true }).click()
  const stagingDialog = page.getByRole('dialog')
  const fixtureChoice = stagingDialog.locator('[data-access-panel="credentials"] label').first().getByRole('checkbox')
  await expect(fixtureChoice).toBeChecked()
  await fixtureChoice.click()
  await stagingDialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(stagingDialog).toBeHidden()
  await expect.poll(() => tagWrites.length).toBe(3)

  await page.goto('/admin/credential-mgmt')
  await openActions(page)
  await page.getByRole('menuitem', { name: '认证文件管理', exact: true }).click()
  const reopened = page.getByRole('dialog', { name: '认证文件管理 - fixture.json', exact: true })
    .getByTestId('auth-file-resource-tags')
  await expect(reopened.locator('label').filter({ hasText: 'Production' }).getByRole('checkbox')).not.toBeChecked()
  await expect(reopened.locator('label').filter({ hasText: 'Staging' }).getByRole('checkbox')).not.toBeChecked()
})

test('header currency symbol matches adjacent icons and routine verification stages stay out of credentials', async ({ page }) => {
  await mockCore(page, undefined, [
    { ...account, name: 'loaded.json', email: 'loaded@example.invalid', recovery_stage: 'loaded', requires_sign_in: false },
    { ...account, name: 'verified.json', email: 'verified@example.invalid', recovery_stage: 'inference_verified', inference_verified: true, requires_sign_in: false },
  ])
  await page.goto('/admin/credential-mgmt')
  const headerButtons = page.locator('.app-header .header-actions button')
  await expect(headerButtons).toHaveCount(3)
  const colors = await headerButtons.evaluateAll((buttons) => buttons.map((button) => getComputedStyle(button).color))
  expect(new Set(colors).size).toBe(1)
  await expect(page.locator('body')).not.toContainText('已加载，待验证')
  await expect(page.locator('body')).not.toContainText('推理已验证')
  await expect(page.locator('[data-slot="table-body"] .account-table-meta .account-table-chip.is-type')).toHaveCount(0)
})

test('credential status tags distinguish primary states while keeping 401 and SIWC independent', async ({ page }) => {
  const { actions } = await mockCore(page, undefined, [
    {
      ...account,
      name: 'normal.json',
      email: 'normal@example.invalid',
      requires_sign_in: false,
      recovery_stage: 'credential_saved',
      renewal_state: 'renewal_verified',
      runtime_only: true,
      status: 'pending',
      use_siwc: true,
      siwc_status: 'valid',
    },
    {
      ...account,
      name: 'signin.json',
      email: 'signin@example.invalid',
      requires_sign_in: true,
      recovery_stage: 'sign_in_required',
      renewal_state: 'sign_in_required',
      status: 'error',
      last_status_code: 401,
      status_message: 'unauthorized (refresh token invalid)',
    },
    {
      ...account,
      name: 'quota.json',
      email: 'quota@example.invalid',
      requires_sign_in: false,
      priority: -1,
      unavailable: true,
      recovery_stage: 'quota_blocked',
      renewal_state: 'renewal_verified',
      status: 'error',
      status_message: 'quota exhausted',
    },
    {
      ...account,
      name: 'busy.json',
      email: 'busy@example.invalid',
      requires_sign_in: false,
      unavailable: true,
      recovery_stage: 'loaded',
      renewal_state: 'renewal_verified',
      status: 'error',
      status_message: '{"error":{"type":"service_unavailable_error","code":"server_is_overloaded"}}',
    },
    {
      ...account,
      name: 'unavailable.json',
      email: 'unavailable@example.invalid',
      requires_sign_in: false,
      unavailable: true,
      recovery_stage: 'renewal_verified',
      renewal_state: 'renewal_verified',
      status: 'error',
      status_message: 'payment_required',
      use_siwc: true,
      siwc_status: 'invalid',
    },
    {
      ...account,
      name: 'disabled.json',
      email: 'disabled@example.invalid',
      disabled: true,
      disabled_source: 'manual',
      requires_sign_in: true,
      priority: -1,
      unavailable: true,
      recovery_stage: 'quota_blocked',
      status: 'error',
      last_status_code: 401,
      status_message: 'unauthorized',
      use_siwc: true,
      siwc_status: 'invalid',
      cooldown_until: new Date(Date.now() - 60 * 60 * 1000).toISOString(),
    },
    {
      ...account,
      name: 'automatic.json',
      email: 'automatic@example.invalid',
      disabled: true,
      disabled_source: 'automatic',
      requires_sign_in: true,
      priority: -1,
      status: 'error',
      last_status_code: 401,
      status_message: 'unauthorized',
    },
    {
      ...account,
      name: 'cooling.json',
      email: 'cooling@example.invalid',
      requires_sign_in: false,
      disabled: true,
      disabled_source: 'cooldown',
      unavailable: true,
      status: 'error',
      cooldown_until: new Date(Date.now() + 60 * 60 * 1000).toISOString(),
      cooldown_reason: '服务不可用',
      cooldown_status_code: 503,
      cooldown_keyword: 'maintenance',
    },
  ])
  await page.goto('/admin/credential-mgmt')
  const credentialTable = page.locator('.account-table')
  const row = (name: string) => credentialTable.locator('tbody tr').filter({ hasText: name })
  const tags = (name: string) => row(name).locator('.account-table-meta .account-table-chip')

  await expect(row('normal.json').locator('.account-table-meta')).toHaveCount(0)
  await expect(tags('signin.json')).toHaveText(['需要重新登录', '401'])
  await expect(tags('quota.json')).toHaveText(['配额受限'])
  await expect(tags('busy.json')).toHaveText(['上游繁忙'])
  await expect(tags('unavailable.json')).toHaveText(['暂不可用', 'SIWC 异常'])
  await expect(tags('disabled.json')).toHaveText(['手动禁用'])
  await expect(tags('automatic.json')).toHaveText(['自动禁用', '401'])
  await expect(tags('cooling.json')).toHaveText(['冷却中'])
  await expect(page.locator('body')).not.toContainText('启用中')
  await expect(page.locator('body')).not.toContainText('额度耗尽')
  await expect(page.locator('body')).not.toContainText('状态警告')
  await expect(page.locator('body')).not.toContainText('401报错')
  await expect(page.locator('body')).not.toContainText('续期已验证')

  await row('disabled.json').getByRole('button', { name: '打开 disabled@example.invalid 的操作菜单', exact: true }).click()
  await expect(page.getByRole('menuitem', { name: '启用', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '禁用', exact: true })).toHaveCount(0)
  await page.keyboard.press('Escape')

  await row('automatic.json').getByRole('button', { name: '打开 automatic@example.invalid 的操作菜单', exact: true }).click()
  await expect(page.getByRole('menuitem', { name: '启用', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '禁用', exact: true })).toBeVisible()
  await page.keyboard.press('Escape')

  const coolingRow = row('cooling.json')
  const coolingActions = coolingRow.getByRole('button', { name: '打开 cooling@example.invalid 的操作菜单', exact: true })
  await coolingActions.click()
  const actionMenu = page.getByRole('menu')
  await expect(actionMenu.getByRole('menuitem', { name: '详情', exact: true })).toBeVisible()
  await actionMenu.getByRole('menuitem', { name: '详情', exact: true }).click()
  const coolingDetail = page.locator('[data-slot="sheet-content"]')
  await expect(coolingDetail.getByRole('button', { name: '取消冷却', exact: true })).toBeVisible()
  await expect(coolingDetail.getByRole('button', { name: '禁用', exact: true })).toBeVisible()
  await coolingDetail.getByRole('button', { name: '返回', exact: true }).click()
  await expect(coolingDetail).toBeHidden()

  await coolingActions.click()
  await expect(actionMenu.getByRole('menuitem', { name: '取消冷却', exact: true })).toBeVisible()
  await expect(actionMenu.getByRole('menuitem', { name: '禁用', exact: true })).toBeVisible()
  await actionMenu.getByRole('menuitem', { name: '禁用', exact: true }).click()
  const disableDialog = page.getByRole('dialog', { name: '禁用凭证', exact: true })
  await expect(disableDialog).toContainText('cooling.json')
  await disableDialog.getByRole('button', { name: '确认禁用', exact: true }).click()
  await expect.poll(() => actions).toEqual(['disable'])
  await expect(coolingDetail).toBeVisible()
  await coolingDetail.getByRole('button', { name: '返回', exact: true }).click()
  await expect(coolingDetail).toBeHidden()

  await coolingRow.getByRole('checkbox', { name: '选择 cooling@example.invalid', exact: true }).click()
  const bulkDisableButton = page.locator('.account-section-actions').getByRole('button', { name: '禁用', exact: true })
  await expect(bulkDisableButton).toBeEnabled()
  await bulkDisableButton.click()
  const bulkDisableDialog = page.getByRole('dialog', { name: '批量禁用凭证', exact: true })
  await expect(bulkDisableDialog).toContainText('确认禁用已选的 1 份凭证？')
  await bulkDisableDialog.getByRole('button', { name: '确认禁用', exact: true }).click()
  await expect.poll(() => actions).toEqual(['disable', 'disable'])

  const coolingCard = page.locator('.account-metrics .metric-action').filter({ hasText: '冷却中' })
  await expect(coolingCard).toContainText('1')
  await coolingCard.click()
  await expect(credentialTable.locator('tbody tr')).toHaveCount(1)
  await expect(credentialTable.locator('tbody tr')).toContainText('cooling.json')
  await coolingCard.click()
  await expect(credentialTable.locator('tbody tr')).toHaveCount(8)

  const signInCard = page.locator('.account-metrics .metric-action').filter({ hasText: '需要重新登录' })
  await expect(signInCard).toContainText('1')
  await signInCard.click()
  await expect(credentialTable.locator('tbody tr')).toHaveCount(1)
  await expect(credentialTable.locator('tbody tr')).toContainText('signin.json')
})

test('auto-disabled credentials can be manually disabled and drop secondary status tags', async ({ page }) => {
  const accounts = [
    {
      ...account,
      name: 'auto-disabled.json',
      email: 'auto-disabled@example.invalid',
      disabled: true,
      disabled_source: 'automatic',
      requires_sign_in: true,
      unavailable: true,
      status: 'error',
      last_status_code: 401,
      status_message: 'unauthorized',
    },
    {
      ...account,
      name: 'manual-disabled.json',
      email: 'manual-disabled@example.invalid',
      disabled: true,
      disabled_source: 'manual',
      requires_sign_in: true,
      unavailable: true,
      status: 'error',
      last_status_code: 401,
      status_message: 'unauthorized',
    },
  ]
  const { actions } = await mockCore(page, undefined, accounts, true, (name, action) => {
    const target = accounts.find(item => item.name === name)
    if (!target) return
    if (action === 'disable') {
      target.disabled = true
      target.disabled_source = 'manual'
    } else if (action === 'enable') {
      target.disabled = false
      target.disabled_source = ''
    }
  })
  await page.goto('/admin/credential-mgmt')
  const table = page.locator('.account-table')
  const row = (name: string) => table.locator('tbody tr').filter({ hasText: name })
  const tags = (name: string) => row(name).locator('.account-table-meta .account-table-chip')
  const openMenu = (email: string) => page.getByRole('button', { name: `打开 ${email} 的操作菜单`, exact: true })

  await expect(tags('manual-disabled.json')).toHaveText(['手动禁用'])
  await expect(tags('auto-disabled.json')).toHaveText(['自动禁用', '401'])

  await openMenu('manual-disabled@example.invalid').click()
  await expect(page.getByRole('menuitem', { name: '启用', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '禁用', exact: true })).toHaveCount(0)
  await page.keyboard.press('Escape')

  await openMenu('auto-disabled@example.invalid').click()
  await expect(page.getByRole('menuitem', { name: '启用', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '禁用', exact: true })).toBeVisible()
  await page.getByRole('menuitem', { name: '详情', exact: true }).click()
  const detail = page.locator('[data-slot="sheet-content"]')
  await expect(detail.getByRole('button', { name: '启用', exact: true })).toBeVisible()
  await expect(detail.getByRole('button', { name: '禁用', exact: true })).toBeVisible()
  await detail.getByRole('button', { name: '返回', exact: true }).click()
  await expect(detail).toBeHidden()

  await row('auto-disabled.json').getByRole('checkbox', { name: '选择 auto-disabled@example.invalid', exact: true }).click()
  const bulkDisable = page.locator('.account-section-actions').getByRole('button', { name: '禁用', exact: true })
  await expect(bulkDisable).toBeEnabled()
  await row('auto-disabled.json').getByRole('checkbox', { name: '选择 auto-disabled@example.invalid', exact: true }).click()

  await openMenu('auto-disabled@example.invalid').click()
  await page.getByRole('menuitem', { name: '禁用', exact: true }).click()
  const confirm = page.getByRole('dialog', { name: '禁用凭证', exact: true })
  await expect(confirm).toContainText('auto-disabled.json')
  await confirm.getByRole('button', { name: '确认禁用', exact: true }).click()
  await expect.poll(() => actions).toEqual(['disable'])
  await expect(tags('auto-disabled.json')).toHaveText(['手动禁用'])
  await expect(detail).toBeVisible()
  await expect(detail.getByRole('button', { name: '启用', exact: true })).toBeVisible()
  await expect(detail.getByRole('button', { name: '禁用', exact: true })).toHaveCount(0)
  await detail.getByRole('button', { name: '返回', exact: true }).click()
  await expect(detail).toBeHidden()

  await openMenu('auto-disabled@example.invalid').click()
  await expect(page.getByRole('menuitem', { name: '启用', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '禁用', exact: true })).toHaveCount(0)
})

test('PAT provider labels, Google AI Ultra OAuth and HTTP-to-WebSockets editing are available', async ({ page }) => {
  const accounts = [
    ['fixture.json', 'codex'],
    ['qoder.json', 'qoder'],
    ['codebuddy.json', 'codebuddy'],
    ['copilot.json', 'copilot'],
    ['ollama.json', 'ollama-cloud'],
    ['coding-plan.json', 'zcode-coding-plan'],
    ['google-ultra.json', 'google-ultra'],
  ].map(([name, provider]) => ({
    ...account, name, provider,
    email: name === 'fixture.json' ? 'fixture@example.invalid' : `${provider}@example.invalid`, requires_sign_in: false,
  }))
  const { oauthRequests } = await mockCore(page, undefined, accounts)
  const updates: Record<string, unknown>[] = []
  await page.route('**/api/codex-keeper/auth-files/fixture.json', route => {
    if (route.request().method() === 'PATCH') updates.push(route.request().postDataJSON() as Record<string, unknown>)
    return route.fulfill({ json: { json: { type: 'codex', http_to_websockets: false } } })
  })
  await page.goto('/admin/credential-mgmt')
  for (const [name, label] of [
    ['qoder.json', 'Qoder'], ['codebuddy.json', 'CodeBuddy'], ['copilot.json', 'GitHub Copilot'],
    ['ollama.json', 'Ollama Cloud'], ['coding-plan.json', 'Coding Plan'], ['google-ultra.json', 'Google AI Ultra'],
  ]) {
    const row = page.locator('[data-slot="table-row"]').filter({ hasText: name })
    await expect(row.locator('.credential-provider-cell')).toContainText(label)
  }

  await page.getByRole('button', { name: 'OAuth 登录', exact: true }).click()
  const oauthDialog = page.getByRole('dialog', { name: 'OAuth 登录', exact: true })
  await oauthDialog.getByRole('combobox').click()
  await page.getByRole('option', { name: 'Google AI Ultra', exact: true }).click()
  await oauthDialog.getByRole('button', { name: '开始 Google AI Ultra 登录', exact: true }).click()
  await expect.poll(() => oauthRequests[0]?.provider).toBe('google-ultra')
  await oauthDialog.getByRole('button', { name: '关闭', exact: true }).click()

  await openActions(page)
  await page.getByRole('menuitem', { name: '认证文件管理', exact: true }).click()
  const editor = page.getByRole('dialog', { name: /认证文件管理 - fixture.json/ })
  await expect(editor.locator('#credential-http-to-websockets')).not.toBeChecked()
  await editor.locator('#credential-http-to-websockets').click()
  await editor.getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => updates).toEqual([{ http_to_websockets: true }])
})

async function openActions(page: Page) {
  await page.getByRole('button', { name: '打开 fixture@example.invalid 的操作菜单', exact: true }).click()
}

test('proxy catalog sets the global proxy through the dedicated endpoint', async ({ page }) => {
  await mockCore(page)
  const url = 'https://proxy.example:8888'
  let globalURL = ''
  let updatePayload: Record<string, unknown> | null = null
  await page.route('**/api/proxies', route => route.fulfill({ json: { items: [{ id: 1, name: 'Tokyo', url }] } }))
  await page.route('**/api/proxies/global', route => {
    if (route.request().method() === 'PUT') {
      updatePayload = route.request().postDataJSON() as Record<string, unknown>
      globalURL = String(updatePayload.url ?? '')
    }
    return route.fulfill({ json: { url: globalURL } })
  })
  await page.goto('/admin/proxies')
  const globalSwitch = page.getByRole('switch').first()
  await globalSwitch.click()
  await expect(globalSwitch).toBeChecked()
  expect(updatePayload).toEqual({ url, expected_url: '' })
})

test('proxy catalog shows protocol, authentication, associations, creation time and latency test', async ({ page }) => {
  await mockCore(page)
  let testedPath = ''
  await page.route('**/api/proxies', route => route.fulfill({
    json: {
      items: [{
        id: 1, name: 'Tokyo', url: 'socks5://user:pass@127.0.0.1:1080',
        created_at: '2026-12-15T00:00:00+08:00',
        accounts: [{ name: 'fixture.json', detail: 'codex · fixture@example.invalid' }],
        upstreams: [{ name: 'production', detail: 'codex-api-key · example' }],
      }],
    },
  }))
  await page.route('**/api/proxies/1/test', route => {
    testedPath = new URL(route.request().url()).pathname
    return route.fulfill({ json: { latency_ms: 123, target: 'https://www.gstatic.com/generate_204' } })
  })
  await page.route('**/api/proxies/global', route => route.fulfill({ json: { url: '' } }))
  await page.goto('/admin/proxies')
  await expect(page.getByText('SOCKS5', { exact: true })).toBeVisible()
  await expect(page.getByText('127.0.0.1:1080', { exact: true })).toBeVisible()
  await expect(page.getByText('user · ••••••', { exact: true })).toBeVisible()
  await expect(page.getByText('账号 1 · 上游 1', { exact: true })).toBeVisible()
  await expect(page.getByText('2026-12-15 00:00:00', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '测试 Tokyo 延迟' }).click()
  await expect(page.getByText('123 ms', { exact: true })).toBeVisible()
  expect(testedPath).toBe('/api/proxies/1/test')

  await page.getByRole('button', { name: '新增代理' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.locator('#proxy-name').fill('Local')
  await dialog.locator('#proxy-host').fill('127.0.0.1')
  await dialog.locator('#proxy-port').fill('1081')
  await dialog.locator('#proxy-username').fill('alice')
  await expect(dialog.getByText('socks5://alice@127.0.0.1:1081', { exact: true })).toBeVisible()
})

test('upload and OAuth select a saved proxy from the dropdown', async ({ page }) => {
  const { oauthRequests } = await mockCore(page)
  const url = 'socks5://proxy.example:1080'
  await page.route('**/api/proxies', route => route.fulfill({ json: { items: [{ id: 1, name: 'Tokyo', url }] } }))
  await page.route('**/api/codex-keeper/auth-files', route => route.fulfill({ json: { uploaded: 1, files: ['new.json'], failed: [] } }))
  await page.goto('/admin/credential-mgmt')
  await page.getByRole('button', { name: '上传文件' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: '选择代理' }).click()
  await page.getByRole('menuitem', { name: /Tokyo/ }).click()
  await expect(dialog.locator('#upload-proxy')).toContainText(url)
  await dialog.locator('#upload-note').fill('override')
  await dialog.getByRole('checkbox').first().click()
  const upload = page.waitForRequest(req => req.url().endsWith('/codex-keeper/auth-files'))
  await dialog.locator('input[type=file]').setInputFiles({ name: 'new.json', mimeType: 'application/json', buffer: Buffer.from('{}') })
  const body = (await upload).postDataBuffer()?.toString()
  expect(body).toContain(url)
  expect(body).toContain('override')
  expect(body).toContain('tag_ids')
  expect(body).toContain('[7]')
  await page.getByRole('button', { name: 'OAuth 登录' }).click()
  await dialog.locator('#oauth-proxy').click()
  await page.getByRole('menuitem', { name: /Tokyo/ }).click()
  await dialog.getByRole('checkbox').first().click()
  await dialog.getByRole('button', { name: /开始 .* 登录/ }).click()
  await expect.poll(() => oauthRequests[0]?.proxy_url).toBe(url)
  await expect.poll(() => oauthRequests[0]?.tag_ids).toEqual([7])
})

test('proxy dropdown offers clear, create and no manual input', async ({ page }) => {
  await mockCore(page)
  const url = 'https://proxy.example:8888'
  const proxies = [{ id: 1, name: 'Tokyo', url }]
  await page.route('**/api/proxies', route => {
    if (route.request().method() === 'POST') {
      const created = route.request().postDataJSON() as { name: string; url: string }
      proxies.push({ id: 2, ...created })
      return route.fulfill({ status: 204 })
    }
    return route.fulfill({ json: { items: proxies } })
  })
  const updates: unknown[] = []
  await page.route('**/api/codex-keeper/auth-files/fixture.json', route => {
    if (route.request().method() === 'PATCH') updates.push(route.request().postDataJSON())
    return route.fulfill({ json: { json: { type: 'codex', note: '原备注' } } })
  })
  await page.goto('/admin/credential-mgmt')
  await openActions(page)
  await page.getByRole('menuitem', { name: '认证文件管理', exact: true }).click()
  const dialog = page.getByRole('dialog')
  const trigger = dialog.locator('#credential-proxy')
  await expect(trigger).toHaveJSProperty('tagName', 'BUTTON')
  await trigger.click()
  const menuItems = page.getByRole('menuitem')
  await expect(menuItems.nth(0)).toContainText('清空选择')
  await expect(menuItems.nth(1)).toContainText('创建新代理')
  await menuItems.nth(1).click()
  const createDialog = page.getByRole('dialog').filter({ has: page.locator('#proxy-name') })
  await createDialog.locator('#proxy-name').fill('Local')
  await createDialog.locator('#proxy-host').fill('127.0.0.1')
  await createDialog.locator('#proxy-port').fill('1080')
  await createDialog.locator('#proxy-username').fill('alice')
  await createDialog.locator('#proxy-password').fill('secret')
  await createDialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(trigger).toContainText('socks5://alice@127.0.0.1:1080')
  await dialog.getByRole('button', { name: '保存' }).click()
  await expect.poll(() => updates).toEqual([{ proxy_url: 'socks5://alice:secret@127.0.0.1:1080' }])
})

test('credential actions open file management and submit priority directly from the list', async ({ page }) => {
  await mockCore(page)
  await page.route('**/api/codex-keeper/auth-files/fixture.json', route => route.fulfill({ json: { json: { type: 'codex', note: '原备注' } } }))
  await page.route('**/api/codex-keeper/accounts/fixture.json/priority', route => route.fulfill({ json: { ok: true } }))
  await page.goto('/admin/credential-mgmt')

  await openActions(page)
  await page.getByRole('menuitem', { name: '认证文件管理', exact: true }).click()
  const fileDialog = page.getByRole('dialog', { name: '认证文件管理 - fixture.json', exact: true })
  const noteField = fileDialog.locator('.auth-file-editor-wide-field').filter({ hasText: '备注（note）' })
  await expect(noteField.getByRole('textbox')).toHaveValue('原备注')
  await expect(fileDialog.getByText('认证文件 JSON（预览）', { exact: true })).toHaveCount(0)
  const readonlyFields = fileDialog.locator('textarea[readonly]')
  await expect(readonlyFields).toHaveCount(1)
  await expect(readonlyFields).toHaveValue(/"name": "fixture.json"/)
  await fileDialog.getByRole('button', { name: '关闭', exact: true }).click()

  await openActions(page)
  await page.getByRole('menuitem', { name: '修改优先级', exact: true }).click()
  const priorityDialog = page.getByRole('dialog', { name: '修改优先级', exact: true })
  await priorityDialog.getByRole('spinbutton').fill('-4')
  const patch = page.waitForRequest(request => request.method() === 'PATCH' && request.url().endsWith('/accounts/fixture.json/priority'))
  await priorityDialog.getByRole('button', { name: '确认', exact: true }).click()
  expect((await patch).postDataJSON()).toEqual({ priority: -4 })
  await expect(priorityDialog).toBeHidden()
})

test('quota catch-up shows its latest snapshot time without blocking credential actions', async ({ page }) => {
  await mockCore(page, { pending: true, updated_at: '2026-12-11T11:40:28+08:00' })
  await page.goto('/admin/credential-mgmt')
  const notice = page.getByRole('alert').filter({ hasText: /配额用量统计正在后台更新/ })
  await expect(notice).toBeVisible()
  await expect(notice).toContainText('最近汇总')
  await expect(notice).toContainText('11:40:28')
  await openActions(page)
  await expect(page.getByRole('menuitem', { name: 'Core 刷新令牌', exact: true })).toBeVisible()
})

test('native token refresh and inference verification remain distinct and verification requires confirmation', async ({ page }) => {
  const { actions } = await mockCore(page)
  await page.goto('/admin/credential-mgmt')
  await openActions(page)
  await page.getByRole('menuitem', { name: 'Core 刷新令牌', exact: true }).click()
  await expect.poll(() => actions).toEqual(['core-refresh'])
  await openActions(page)
  await page.getByRole('menuitem', { name: '推理验证', exact: true }).click()
  const confirmation = page.getByRole('dialog', { name: '推理验证', exact: true })
  await expect(confirmation.getByText(/最小真实请求/)).toBeVisible()
  expect(actions).toEqual(['core-refresh'])
  await confirmation.getByRole('button', { name: '验证', exact: true }).click()
  await expect.poll(() => actions).toEqual(['core-refresh', 'core-verify'])
})

test('credential reauthorization is targeted and never requests automatic inference verification', async ({ page }) => {
  const { actions, oauthRequests } = await mockCore(page)
  await page.goto('/admin/credential-mgmt')
  await openActions(page)
  await page.getByRole('menuitem', { name: '重新授权此凭证', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'OAuth 登录', exact: true })
  await expect(dialog.getByText(/fixture.json/)).toBeVisible()
  await expect(dialog.getByRole('combobox')).toBeDisabled()
  await dialog.getByRole('button', { name: '开始 Codex 登录', exact: true }).click()
  await expect.poll(() => oauthRequests.length).toBe(1)
  expect(oauthRequests[0]).toMatchObject({ provider: 'codex', name: 'fixture.json', auth_index: 'fixture-index' })
  expect(oauthRequests[0]).not.toHaveProperty('verify')
  expect(actions).toEqual([])
})

test('SIWC binding uses its native operation on the selected credential', async ({ page }) => {
  const { actions, oauthRequests } = await mockCore(page)
  await page.goto('/admin/credential-mgmt')
  await openActions(page)
  await page.getByRole('menuitem', { name: '绑定 SIWC', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'OAuth 登录', exact: true })
  await dialog.getByRole('button', { name: '开始 SIWC 绑定', exact: true }).click()
  await expect.poll(() => actions).toEqual(['siwc-bind'])
  expect(oauthRequests).toEqual([])
})

test('request details render actual tier and canonical accounting without confusing reasoning with extra output', async ({ page }) => {
  await mockCore(page)
  await page.route('**/api/exchange-rate', route => route.fulfill({ json: exchangeRate }))
  const record = {
    id: 1, timestamp: '2026-11-13T09:00:00+08:00', provider: 'claude', model: 'fixture-model', failed: false,
    input_tokens: 10, cached_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0, output_tokens: 5,
    reasoning_tokens: 15, total_tokens: 30, estimated_cost_usd: 0.00005, unpriced: false,
    request_service_tier: 'ultrafast', effective_service_tier: 'default', service_tier_evidence: 'response', billing_service_tier: 'ultrafast',
    cpa: { upstream_model: 'upstream-fixture', executor_type: 'claude', execution_id: 'execution-fixture',
      diagnostics_id: 'diag-fixture', diagnostics_instance_id: 'instance-fixture', cache_observation: {version: 1, read: {state: 'present', value: 0}, write: {state: 'absent'}},
      ttfb_ms: 5, ttfa_ms: 10, token_breakdown: { schema_version: 2, quality: 'complete', output: { total_tokens: 20 } } },
    raw_json: {},
  }
  await page.route('**/api/usage/options*', route => route.fulfill({ json: { users: [], api_key_descriptions: [], models: [], sources: [], endpoints: [], user_tags: [], resource_tags: [] } }))
  await page.route('**/api/usage/records?*', route => route.fulfill({ json: { items: [record], total: 1, page: 1, page_size: 50, start: '2026-11-13T00:00:00+08:00', end: '2026-11-14T00:00:00+08:00' } }))
  await page.route('**/api/usage/records/1*', route => route.fulfill({ json: record }))
  await page.goto('/admin/records')
  await expect(page.getByRole('cell', { name: '$0.0001', exact: true })).toBeVisible()
  await expect(page.locator('body')).not.toContainText('¥0.0004')
  await expect(page.getByTestId('currency-toggle')).toBeEnabled()
  await page.getByTestId('currency-toggle').click()
  await expect(page.getByRole('cell', { name: '¥0.0004', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '详情', exact: true }).click()
  const detail = page.locator('[data-slot="sheet-content"]')
  await expect(detail).toContainText('¥0.0004')
  await expect(detail).not.toContainText('$0.0001')
  await expect(detail.getByText('default (response)', { exact: true })).toBeVisible()
  await expect(detail.getByText('计费档位', { exact: true }).locator('..')).toContainText('ultrafast')
  await expect(detail.getByText('execution-fixture', { exact: true })).toBeVisible()
  await expect(detail.getByText('计费输出 Token（含推理）', { exact: true })).toBeVisible()
  await expect(detail.getByText('20', { exact: true })).toBeVisible()
  await expect(detail.getByText('diag-fixture', {exact: true})).toBeVisible()
  await expect(detail.getByText('instance-fixture', {exact: true})).toBeVisible()
  await expect(detail.getByText('上游缓存读取 Token', {exact: true}).locator('..')).toContainText('0')
  await expect(detail.getByText('上游缓存写入 Token', {exact: true}).locator('..')).toContainText('未返回')
  await expect(detail.getByText('请求类型', { exact: true })).toHaveCount(0)
  await page.screenshot({ path: 'test-results/cpa-core-020-request-details.png', fullPage: true })
})

test('Core 0.2.18 request execution metadata renders in request details', async ({ page }) => {
  await mockCore(page)
  const record = {
    id: 2, timestamp: '2026-11-13T09:05:00+08:00', provider: 'codex', model: 'gpt-6-codex', endpoint: '/v1/responses', failed: false,
    input_tokens: 12, cached_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0, output_tokens: 4,
    reasoning_tokens: 0, total_tokens: 16, estimated_cost_usd: 0.00001, unpriced: false,
    cpa: {
      execution: {
        request_kind: 'compaction',
        client_transport: 'websocket',
        compaction_mode: 'cpa',
        summary_model: 'summary-fixture',
        planning_requests: 2,
        inference_requests: 0,
      },
    },
    raw_json: {},
  }
  await page.route('**/api/usage/options*', route => route.fulfill({ json: { users: [], api_key_descriptions: [], models: [], sources: [], endpoints: [], user_tags: [], resource_tags: [] } }))
  await page.route('**/api/usage/records?*', route => route.fulfill({ json: { items: [record], total: 1, page: 1, page_size: 50, start: '2026-11-13T00:00:00+08:00', end: '2026-11-14T00:00:00+08:00' } }))
  await page.route('**/api/usage/records/2*', route => route.fulfill({ json: record }))
  await page.goto('/admin/records')
  await page.getByRole('button', { name: '详情', exact: true }).click()
  const detail = page.locator('[data-slot="sheet-content"]')
  await expect(detail.getByText('请求类型', { exact: true }).locator('..')).toContainText('上下文压缩')
  await expect(detail.getByText('客户端入站', { exact: true }).locator('..')).toContainText('WebSocket')
  await expect(detail.getByText('压缩方式', { exact: true }).locator('..')).toContainText('CPA 摘要')
  await expect(detail.getByText('摘要模型', { exact: true }).locator('..')).toContainText('summary-fixture')
  await expect(detail.getByText('规划请求次数', { exact: true }).locator('..')).toContainText('2')
  await expect(detail.getByText('推理请求次数', { exact: true }).locator('..')).toContainText('0')
})
