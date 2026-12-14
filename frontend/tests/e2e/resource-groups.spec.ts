import { expect, test, type Page } from '@playwright/test'

const emptySync = { last_success_at: null, last_error: '', updated_at: null }

async function mockAdmin(page: Page) {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-12-15T00:00:00+08:00', is_admin: true, cas_bound: false, oidc_bound: false, can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    return route.fulfill({ json: {} })
  })
}

test('resource groups create dialog submits users, upstreams and auth files', async ({ page }) => {
  await mockAdmin(page)
  let saved: Record<string, unknown> | null = null
  const groups = [{ id: 7, name: 'VIP', description: 'Priority users', created_at: '2026-12-15T00:00:00+08:00', updated_at: '2026-12-15T00:00:00+08:00', user_ids: [2], upstreams: [{ credential_id: 'cpa-helper-123', fingerprint: 'abc', key: 'cpa-helper-123' }], auth_files: ['fixture.json'] }]
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-12-15T00:00:00+08:00', is_admin: true, cas_bound: false, oidc_bound: false, can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/groups' && route.request().method() === 'GET') return route.fulfill({ json: { items: groups, sync: emptySync } })
    if (path === '/api/groups' && route.request().method() === 'POST') {
      saved = route.request().postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { item: { ...groups[0], ...saved, id: 8 }, sync: emptySync } })
    }
    if (path === '/api/groups/resources') {
      return route.fulfill({
        json: {
          users: [
            { id: 1, username: 'admin', nickname: 'Admin', is_admin: true, disabled: false, api_key_count: 1 },
            { id: 2, username: 'alice', nickname: 'Alice', is_admin: false, disabled: false, api_key_count: 2 },
          ],
          upstreams: [
            { section: 'codex-api-key', family: 'codex', group_index: 0, key_index: 0, group_name: 'team', credential_id: 'cpa-helper-123', key: 'cpa-helper-123', fingerprint: 'abc', base_url: 'https://upstream.example/v1', key_hint: 'upst••••-one', assignable: true },
          ],
          credentials: [
            { name: 'fixture.json', key: 'fixture.json', provider: 'codex', email: 'fixture@example.invalid', label: 'Fixture' },
          ],
          core_error: '',
          sync: emptySync,
        },
      })
    }
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/groups')
  await expect(page.locator('[data-page-title]')).toContainText('分组管理')
  await expect(page.getByText('VIP').first()).toBeVisible()
  await page.getByRole('button', { name: '新增分组' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.locator('#group-name').fill('Engineering')
  await dialog.locator('#group-description').fill('Engineering team')
  const usersPanel = dialog.locator('[data-group-panel="users"]')
  const upstreamsPanel = dialog.locator('[data-group-panel="upstreams"]')
  const credentialsPanel = dialog.locator('[data-group-panel="credentials"]')
  const panelBoxes = await Promise.all([usersPanel.boundingBox(), upstreamsPanel.boundingBox(), credentialsPanel.boundingBox()])
  expect(panelBoxes.every(Boolean)).toBe(true)
  expect(Math.abs((panelBoxes[1]?.y ?? 0) - (panelBoxes[0]?.y ?? 0))).toBeLessThan(2)
  expect((panelBoxes[1]?.x ?? 0)).toBeGreaterThan((panelBoxes[0]?.x ?? 0) + 100)
  expect((panelBoxes[2]?.x ?? 0)).toBeGreaterThan((panelBoxes[1]?.x ?? 0) + 100)
  await expect(dialog.getByText(/同一用户名下的所有 API Key/)).toHaveCount(0)
  await expect(dialog.getByText(/组内用户全部移除后/)).toHaveCount(0)

  await usersPanel.getByRole('checkbox').nth(1).click()
  await upstreamsPanel.getByRole('checkbox').first().click()
  await credentialsPanel.getByRole('checkbox').first().click()
  await dialog.getByRole('button', { name: '保存并同步' }).click()

  await expect.poll(() => saved).not.toBeNull()
  expect(saved).toMatchObject({
    name: 'Engineering',
    description: 'Engineering team',
    user_ids: [2],
    upstreams: ['cpa-helper-123'],
    auth_files: ['fixture.json'],
  })
})

test('user editor saves resource group membership through group_ids', async ({ page }) => {
  await mockAdmin(page)
  let updatedPayload: Record<string, unknown> | null = null
  const user = {
    id: 2, username: 'alice', is_admin: false, nickname: 'Alice', disabled_at: null, password_set: true,
    created_at: '2026-12-15T00:00:00+08:00', updated_at: '2026-12-15T00:00:00+08:00',
    api_keys: [], key_count: 1, records: 0, success_records: 0, failed_records: 0, total_tokens: 0,
    today_records: 0, today_success_records: 0, today_failed_records: 0, today_input_tokens: 0,
    today_output_tokens: 0, today_cached_tokens: 0, today_reasoning_tokens: 0, today_total_tokens: 0,
    today_estimated_cost_usd: 0, today_unpriced_records: 0, first_seen_at: null, last_seen_at: null,
    last_provider: null, last_model: null, providers: [], models: [], groups: [{ id: 7, name: 'VIP' }],
    quota: { unlimited: false, cards_remaining_usd: 0, cards_total_usd: 0, limits_remaining_usd: 100, available_usd: 100, daily_quota_usd: 100, weekly_quota_usd: 100, daily_used_usd: 0, weekly_used_usd: 0, daily_remaining_usd: 100, weekly_remaining_usd: 100, daily_resets_at: '', weekly_resets_at: '', paused: false, pause_reason: null, sync_error: null, unpriced_records: 0 },
  }
  const groups = [
    { id: 7, name: 'VIP', description: 'Priority users' },
    { id: 8, name: 'Ops', description: 'Operations' },
  ]
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-12-15T00:00:00+08:00', is_admin: true, cas_bound: false, oidc_bound: false, can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/users' && route.request().method() === 'GET') return route.fulfill({ json: [user] })
    if (path === '/api/groups') return route.fulfill({ json: { items: groups, sync: emptySync } })
    if (path === '/api/users/2' && route.request().method() === 'PUT') {
      updatedPayload = route.request().postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { ...user, ...updatedPayload, groups: groups.filter(group => (updatedPayload?.group_ids as number[] | undefined)?.includes(group.id)) } })
    }
    if (path === '/api/users/2/quota' && route.request().method() === 'PUT') return route.fulfill({ json: user.quota })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/users')
  await expect(page.getByText('VIP').first()).toBeVisible()
  await page.getByRole('button', { name: '编辑 Alice' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('资源分组')).toBeVisible()
  await dialog.getByRole('checkbox', { name: '将用户加入 Ops' }).click()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()

  await expect.poll(() => updatedPayload).not.toBeNull()
  expect(updatedPayload?.group_ids).toEqual([7, 8])
})
