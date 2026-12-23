import { expect, test } from '@playwright/test'
import { exchangeRate } from './helpers/exchange-rate'

test('request records show concrete HTTP failure status codes with a legacy fallback', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  const baseRecord = {
    timestamp: '2026-12-20T09:00:00+08:00', provider: 'codex', endpoint: '/v1/responses',
    user_label: 'Admin', auth: 'api_key', input_tokens: 10, output_tokens: 2, total_tokens: 12,
    estimated_cost_usd: 0, unpriced: false, raw_json: {},
  }
  const records = [
    { ...baseRecord, id: 1, model: 'model-503', failed: true, failure_status_code: 503, cpa: { fail: { status_code: 503 } } },
    { ...baseRecord, id: 2, model: 'model-429', failed: true, cpa: { fail: { status_code: '429' } } },
    { ...baseRecord, id: 3, model: 'model-no-code', failed: true, cpa: null },
    { ...baseRecord, id: 4, model: 'model-success', failed: false, cpa: { fail: { status_code: 200 } } },
  ]
  await page.route(url => url.pathname.startsWith('/api/'), route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-12-20T00:00:00+08:00', is_admin: true, cas_bound: false, oidc_bound: false, can_change_password: true, must_change_password: false, tags: [], permissions: ['*'], denied_permissions: [] } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (path === '/api/usage/options') return route.fulfill({ json: { users: [], api_key_descriptions: [], models: [], sources: [], endpoints: [], user_tags: [], resource_tags: [] } })
    if (path === '/api/usage/records') return route.fulfill({ json: { items: records, total: records.length, page: 1, page_size: 50, start: '2026-12-20T00:00:00+08:00', end: '2026-12-21T00:00:00+08:00' } })
    const detail = path.match(/^\/api\/usage\/records\/(\d+)$/)
    if (detail) return route.fulfill({ json: records.find(record => record.id === Number(detail[1])) })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/records')
  const row503 = page.locator('tbody tr').filter({ hasText: 'model-503' })
  const row429 = page.locator('tbody tr').filter({ hasText: 'model-429' })
  const rowWithoutCode = page.locator('tbody tr').filter({ hasText: 'model-no-code' })
  const successRow = page.locator('tbody tr').filter({ hasText: 'model-success' })
  await expect(row503).toContainText('HTTP 503')
  await expect(row429).toContainText('HTTP 429')
  await expect(rowWithoutCode).toContainText('失败')
  await expect(successRow).toContainText('成功')
  await expect(successRow).not.toContainText('HTTP 200')

  await row503.getByRole('button', { name: '详情', exact: true }).click()
  const detail = page.locator('[data-slot="sheet-content"]')
  await expect(detail.getByText('结果', { exact: true }).locator('..')).toContainText('HTTP 503')
  await expect(detail.getByText('失败详情', { exact: true })).toBeVisible()
})
