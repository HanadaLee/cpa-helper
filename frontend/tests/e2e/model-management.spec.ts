import { expect, test } from '@playwright/test'
import { exchangeRate, missingExchangeRate } from './helpers/exchange-rate'

test('user multiplier changes member rates, while history requires a fresh confirmed preview', async ({ page }) => {
  let price = { id: 9, provider: 'test', model: 'test-image', request_usd: 2, billing_unit: 'request', fast_enabled: true, fast_multiplier: 3 }
  const saves: unknown[] = []
  const confirmations: unknown[] = []
  let reads = 0
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname
    if (path === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', is_admin: true,
      email: '', avatar: '', created_at: '2026-12-01', cas_bound: false, can_change_password: true,
      can_view_account_status: true, can_view_usage_history: true, must_change_password: false } })
    if (path === '/api/model-prices') return route.fulfill({ json: [price] })
    if (path === '/api/model-prices/catalog' || path === '/api/account/models') return route.fulfill({ json: {
      has_api_keys: true, api_key_count: 1, queryable_api_key_count: 1, errors: [],
      models: [{ id: price.model, name: price.model, price, sources: [], metadata: {} }] } })
    if (path === '/api/model-prices/9' && req.method() === 'PUT') {
      saves.push(req.postDataJSON())
      price = { ...price, ...req.postDataJSON() }
      return route.fulfill({ json: price })
    }
    if (path === '/api/model-prices/9/quota-multiplier') {
      if (req.method() === 'GET') reads++
      else {
        confirmations.push(req.postDataJSON())
        if (confirmations.length === 1) return route.fulfill({ status: 409, json: { detail: { message: '请刷新预览' } } })
      }
      return route.fulfill({ json: { model: price.model, multiplier: 1.5, records: 3, old_cost_usd: 6, new_cost_usd: 9,
        debit_usd: 3, refund_usd: 0, revision: `preview-${reads}` } })
    }
    return route.fulfill({ json: {} })
  })
  await page.goto('/admin/models')
  await expect(page.getByTestId('currency-toggle')).toBeVisible()
  const menu = page.getByRole('button', { name: '打开 test-image 的操作菜单' })
  await menu.click()
  await page.getByRole('menuitem', { name: '编辑' }).click()
  const editor = page.getByRole('dialog', { name: '编辑价格' })
  const multiplier = editor.locator('#price-quota-multiplier')
  await expect(multiplier).toHaveValue('1')
  await multiplier.fill('')
  await editor.getByRole('button', { name: '保存' }).click()
  await expect(editor).toBeVisible()
  await multiplier.fill('1.5')
  await editor.getByRole('button', { name: '保存' }).click()
  await expect(editor).toBeHidden()
  expect(saves).toEqual([expect.objectContaining({ quota_multiplier: 1.5, request_usd: 2, fast_multiplier: 3 })])
  await expect(page.getByText('用户 ×1.5')).toBeVisible()
  expect(reads).toBe(0)
  const history = page.getByRole('dialog', { name: '覆盖历史倍率' })
  const confirm = history.getByRole('button', { name: '确认覆盖' })
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 760 })
    await menu.click()
    await page.getByRole('menuitem', { name: '覆盖历史倍率' }).click()
    await expect(history).toContainText('$9.0000')
    await expect(history).not.toContainText('¥')
    await expect(confirm).toBeInViewport()
    expect(await history.evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true)
    if (width === 1280) await history.getByRole('button', { name: '取消' }).click()
  }
  expect(confirmations).toEqual([])
  await confirm.click()
  await expect(confirm).toBeDisabled()
  await expect(history).toContainText('请重新核对')
  await history.getByRole('button', { name: '刷新预览' }).click()
  await confirm.click()
  await expect(history).toBeHidden()
  expect(confirmations).toEqual([{ revision: 'preview-2' }, { revision: 'preview-3' }])
  await page.setViewportSize({ width: 1280, height: 800 })
  await expect(page.getByTestId('currency-toggle')).toBeEnabled()
  await page.getByTestId('currency-toggle').click()
  await page.goto('/account/models')
  await expect(page.locator('.model-table-panel')).toHaveCSS('border-top-width', '1px')
  const availableTableCard = page.locator('.available-models-table')
  for (const side of ['top', 'right', 'bottom', 'left']) {
    await expect(availableTableCard).toHaveCSS(`border-${side}-width`, '0px')
  }
  const member = page.getByRole('row').filter({ hasText: price.model })
  await expect(member).toContainText('¥21.7500')
  await expect(member).toContainText('¥65.2500')
  await expect(member).not.toContainText('$')
})

test('model lists delegate vertical scrolling to the page instead of the table container', async ({ page }) => {
  const models = Array.from({ length: 80 }, (_, index) => ({
    id: `scroll-model-${index}`,
    name: `Scroll model ${index}`,
    price: {
      id: index + 1,
      provider: 'openai',
      model: `scroll-model-${index}`,
      input_usd_per_million: 1,
      output_usd_per_million: 2,
      cache_read_usd_per_million: 0.1,
      cache_creation_usd_per_million: 0.2,
      auto_synced: true,
      source: 'models.dev',
    },
    sources: [],
    metadata: {},
  }))
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const { pathname } = new URL(route.request().url())
    if (pathname === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (pathname === '/api/auth/me') return route.fulfill({ json: {
      id: 1, username: 'admin', nickname: 'Admin', is_admin: true, email: '', avatar: '',
      created_at: '2026-12-01', cas_bound: false, can_change_password: true,
      can_view_account_status: true, can_view_usage_history: true, must_change_password: false,
    } })
    if (pathname === '/api/model-prices') return route.fulfill({ json: models.map(model => model.price) })
    if (pathname === '/api/model-prices/catalog' || pathname === '/api/account/models') {
      return route.fulfill({ json: {
        has_api_keys: true, api_key_count: 1, queryable_api_key_count: 1, errors: [], models,
      } })
    }
    return route.fulfill({ json: {} })
  })

  await page.setViewportSize({ width: 1280, height: 640 })
  for (const [path, panel] of [['/admin/models', '.price-page'], ['/account/models', '.models-page']] as const) {
    await page.goto(path)
    const tableContainer = page.locator(`${panel} [data-slot="table-container"]`).first()
    await expect(tableContainer).toBeVisible()
    const metrics = await tableContainer.evaluate((element) => {
      const styles = getComputedStyle(element)
      return {
        maxHeight: styles.maxHeight,
        overflowY: styles.overflowY,
        clientHeight: element.clientHeight,
        scrollHeight: element.scrollHeight,
      }
    })
    expect(metrics.maxHeight).toBe('none')
    expect(metrics.scrollHeight).toBeLessThanOrEqual(metrics.clientHeight + 1)
    expect(metrics.overflowY).not.toBe('scroll')
    const pageMetrics = await page.locator('.content-scroll').evaluate((element) => ({
      clientHeight: element.clientHeight,
      scrollHeight: element.scrollHeight,
    }))
    expect(pageMetrics.scrollHeight).toBeGreaterThan(pageMetrics.clientHeight)
  }
})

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
  await expect(page.locator('.price-table-panel')).toHaveCSS('border-top-width', '1px')
  await expect(page.locator('.price-table-panel')).toHaveCSS('padding-top', '0px')
  const priceTable = page.locator('.price-table')
  for (const side of ['top', 'right', 'bottom', 'left']) {
    await expect(priceTable).toHaveCSS(`border-${side}-width`, '0px')
  }
  await expect(page.locator('.table-toolbar')).toHaveCSS('border-top-width', '0px')
  const embeddedPagination = page.locator('.price-table-panel [data-slot="table-pagination-footer"]')
  for (const side of ['top', 'right', 'bottom', 'left']) {
    await expect(embeddedPagination).toHaveCSS(`border-${side}-width`, '0px')
  }
  const borderColors = await page.evaluate(() => {
    const probe = document.createElement('div')
    probe.className = 'border'
    const reference = document.createElement('div')
    reference.style.borderColor = 'var(--border)'
    document.body.append(probe, reference)
    const result = {
      actual: getComputedStyle(probe).borderTopColor,
      expected: getComputedStyle(reference).borderTopColor,
    }
    probe.remove()
    reference.remove()
    return result
  })
  expect(borderColors.actual).toBe(borderColors.expected)
  expect(borderColors.actual).not.toBe('rgb(0, 0, 0)')
  await expect(page.locator('body')).not.toContainText(/中国银行|中行折算价|人民币按当前牌价折算/)
  const status = page.getByRole('combobox', { name: '状态', exact: true })
  await expect(status).toContainText('CPA 可用模型')
  await expect(page.getByText('pending', { exact: true })).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'pending' })).not.toContainText('¥')
  const priced = page.getByRole('row').filter({ hasText: 'test-chat' })
  await expect(priced).toContainText('$8.0000')
  await expect(priced.getByText('<$0.0001', { exact: true })).toBeVisible()
  await expect(priced).not.toContainText('¥')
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
  await expect(review).toContainText('扣减 $1.1235')
  await expect(review).not.toContainText('¥')
  await review.getByRole('button', { name: '取消' }).click()
  expect(writes).toEqual([])

  await page.route('**/api/exchange-rate', route => route.fulfill({ json: missingExchangeRate }))
  await page.reload()
  await expect(priced.getByText('$8.0000', { exact: true })).toBeVisible()
  await expect(priced.getByText('<$0.0001', { exact: true })).toBeVisible()
  await expect(priced).not.toContainText('¥')
})
