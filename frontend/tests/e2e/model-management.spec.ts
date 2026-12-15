import { expect, test } from '@playwright/test'
import { exchangeRate, missingExchangeRate } from './helpers/exchange-rate'

test('model management defaults to CPA, compares tiers and opens a read-only settlement preview', async ({ page }) => {
  const price = { id: 1, provider: 'openai', model: 'test-chat', input_usd_per_million: 8, output_usd_per_million: 40,
    cache_read_usd_per_million: 0.00004, cache_creation_usd_per_million: 10, fast_enabled: true, fast_multiplier: 2,
    ultrafast_enabled: true, ultrafast_multiplier: 6, auto_synced: true, source: 'models.dev' }
  const writes: unknown[] = []
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const req = route.request()
    const { pathname, searchParams } = new URL(req.url())
    if (pathname === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (req.method() === 'POST' || req.method() === 'PUT') writes.push(req.postDataJSON())
    if (pathname === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', is_admin: true,
      email: '', avatar: '', created_at: '2026-12-01', cas_bound: false, can_change_password: true,
      can_view_account_status: true, can_view_usage_history: true, must_change_password: false } })
    if (pathname === '/api/model-prices') return route.fulfill({ json: [price, { ...price, id: 2, model: 'only-local' }] })
    if (pathname === '/api/model-prices/catalog') return route.fulfill({ json: { has_api_keys: true, api_key_count: 1,
      queryable_api_key_count: 1, errors: [], models: [{ id: price.model, price }, { id: 'pending', price: null, suggested_provider: 'openai' }] } })
    if (pathname === '/api/usage/billing/reprice') {
      expect(searchParams.get('model')).toBe(price.model)
      return route.fulfill({ json: { items: [{ username: 'alice', model: 'test-chat', records: 2, cost_usd: 1.12345678, deducted_usd: 1.12345678, revision: 'draft' }] } })
    }
    return route.fulfill({ json: {} })
  })
  await page.goto('/pricing')
  await expect(page).toHaveURL(/\/admin\/models$/)
  await expect(page.locator('[data-page-title]')).toHaveText('模型管理')
  const status = page.getByRole('combobox', { name: '状态', exact: true })
  await expect(status).toContainText('CPA 可用模型')
  await expect(page.getByText('pending', { exact: true })).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'pending' })).not.toContainText('¥')
  const priced = page.getByRole('row').filter({ hasText: 'test-chat' })
  await expect(priced).toContainText('$8.0000 ¥58.0000')
  await expect(priced.getByText('<$0.0001 ¥0.0003', { exact: true })).toBeVisible()
  await expect(page.getByText('only-local', { exact: true })).toHaveCount(0)
  await status.click()
  await page.getByRole('option', { name: '清除筛选' }).click()
  await expect(page.getByText('only-local', { exact: true })).toBeVisible()
  const menu = page.getByRole('button', { name: '打开 test-chat 的操作菜单' })
  await menu.click()
  await page.getByRole('menuitem', { name: '编辑' }).click()
  const editor = page.getByRole('dialog', { name: '编辑价格' })
  await editor.locator('#price-off-peak-enabled').check()
  await editor.locator('#price-peak_input_usd_per_million').fill('9')
  await editor.locator('#price-long-context-enabled').check()
  await editor.locator('#price-long-context-threshold').fill('272000')
  await expect(editor.locator('#price-long_context_peak_input_usd_per_million')).toHaveValue('9')
  await editor.locator('#price-long-context-cache-read').fill('0')
  await editor.locator('#price-long-context-enabled').uncheck()
  await editor.locator('#price-long-context-enabled').check()
  await expect(editor.locator('#price-long-context-cache-read')).toHaveValue('0')
  await expect(editor.locator('.rate-row')).toHaveCount(4)
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 760 })
    await expect(editor.getByRole('button', { name: '保存' })).toBeInViewport()
    await expect(editor.locator('#price-input')).toBeVisible()
    await expect(editor.locator('#price-input')).toHaveValue('8')
    expect(await editor.locator('[data-editor-body]').evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true)
    await page.screenshot({ path: `test-results/model-editor-${width}.png`, animations: 'disabled' })
  }
  await page.setViewportSize({ width: 1280, height: 800 })
  await editor.getByRole('button', { name: '取消' }).click()
  await menu.click()
  await page.getByRole('menuitem', { name: '补计费用' }).click()
  const review = page.getByRole('dialog', { name: '补计费用' })
  await expect(review.getByRole('button', { name: '确认补计' })).toBeDisabled()
  await review.getByRole('checkbox', { name: 'alice / test-chat' }).check()
  await expect(review).toContainText('扣减 $1.1235 ¥8.1451')
  await review.getByRole('button', { name: '取消' }).click()
  expect(writes).toEqual([])

  await page.route('**/api/exchange-rate', route => route.fulfill({ json: missingExchangeRate }))
  await page.reload()
  await expect(priced.getByText('$8.0000', { exact: true })).toBeVisible()
  await expect(priced.getByText('<$0.0001', { exact: true })).toBeVisible()
  await expect(priced).not.toContainText('¥')
})
