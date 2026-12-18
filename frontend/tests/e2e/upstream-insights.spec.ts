import { expect, test, type Page } from '@playwright/test'

const emptySync = { last_success_at: null, last_error: '', updated_at: null }

const admin = {
  id: 1,
  username: 'admin',
  nickname: 'Admin',
  email: '',
  avatar: '',
  created_at: '2026-12-18T00:00:00+08:00',
  is_admin: true,
  cas_bound: false,
  oidc_bound: false,
  can_change_password: true,
  must_change_password: false,
  denied_permissions: [],
  tags: [{
    id: -3,
    name: '全局管理员',
    description: '拥有全部平台管理权限',
    system_key: 'administrator',
    is_system: true,
  }],
  permissions: ['*'],
}

async function mockAdmin(page: Page) {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: admin })
    if (path === '/api/branding') {
      return route.fulfill({
        json: {
          brand_name_zh: 'Gateway',
          brand_name_en: 'Gateway',
          brand_subtitle_zh: '测试',
          brand_subtitle_en: 'Test',
        },
      })
    }
    if (path === '/api/exchange-rate') {
      return route.fulfill({
        json: { currency: 'USD', rate: 1, source: 'fixture', updated_at: '2026-12-18T00:00:00+08:00' },
      })
    }
    if (path === '/api/upstreams') {
      return route.fulfill({
        json: {
          sections: {
            'openai-compatibility': [{
              name: 'Team Relay',
              'base-url': 'https://relay.example/v1',
              'api-key-entries': [
                { 'api-key': 'compat-secret-one' },
                { 'api-key': 'compat-secret-two' },
              ],
              _cpa_v8: { group: 0, key: -1 },
            }],
          },
          api_version: 8,
          revision: 'fixture-revision',
          usage_source_keys: {
            'openai-compatibility': [['source-a', 'source-b']],
          },
        },
      })
    }
    if (path === '/api/upstreams/usage') {
      return route.fulfill({
        status: 503,
        json: { detail: { code: 'unavailable', message: 'usage unavailable' } },
      })
    }
    if (path === '/api/access/resource-tags') return route.fulfill({ json: { items: [], sync: emptySync } })
    if (path === '/api/access/resources') {
      return route.fulfill({ json: { upstreams: [], credentials: [], core_error: '', sync: emptySync } })
    }
    return route.fulfill({ json: {} })
  })
}

test('upstream row menus lock multi-key sources across all insight pages even when usage is unavailable', async ({ page }) => {
  await mockAdmin(page)
  const targets = [
    ['用量分析', '/admin/usage'],
    ['费用核算', '/admin/billing'],
    ['请求明细', '/admin/records'],
  ] as const

  for (const [label, path] of targets) {
    await page.goto('/admin/upstreams')
    await expect(page.locator('.upstream-workbench tbody tr').filter({ hasText: 'Team Relay' })).toBeVisible()
    await page.getByRole('button', { name: '打开 Team Relay 的操作菜单', exact: true }).click()
    const item = page.getByRole('menuitem', { name: label, exact: true })
    await expect(item).toBeVisible()
    await Promise.all([
      page.waitForURL(url => url.pathname === path),
      item.click(),
    ])
    const destination = new URL(page.url())
    expect(destination.searchParams.get('source_key')).toBe('source-a,source-b')
    expect(destination.searchParams.get('source_label')).toBe('Team Relay')
    await expect(page.getByRole('combobox', { name: '来源', exact: true })).toContainText('Team Relay')
  }
})
