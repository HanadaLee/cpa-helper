import { expect, test, type Page } from '@playwright/test'
import { setTime } from './helpers/date-time'
import { exchangeRate, missingExchangeRate } from './helpers/exchange-rate'

test.use({ timezoneId: 'America/Los_Angeles' })

const users = Array.from({ length: 55 }, (_, index) => ({
  user_id: index + 1, username: `user-${index + 1}`, label: `用户 ${index + 1}`,
}))
const items = users.map((user, index) => ({
  ...user, cost_usd: index === 54 ? 0 : 100 - index, records: index === 54 ? 0 : 1000,
  failed_records: 0, total_tokens: index === 54 ? 0 : 1200000, unpriced_records: index === 0 ? 1 : 0,
}))

async function mockAPI(page: Page, admin = true, language = 'zh', currency?: 'USD' | 'CNY') {
  await page.addInitScript(lang => localStorage.setItem('cpa-helper-language', lang), language)
  if (currency) await page.addInitScript(value => localStorage.setItem('cpa-helper-currency', value), currency)
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const url = new URL(route.request().url())
    if (url.pathname === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (url.pathname === '/api/auth/me') return route.fulfill({ json: {
      id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-10-01T00:00:00+08:00',
      is_admin: admin, cas_bound: false, oidc_bound: false, can_change_password: true,
      must_change_password: false, permissions: admin ? ['*'] : [], denied_permissions: [],
    } })
    if (url.pathname === '/api/branding') return route.fulfill({ json: {
      brand_name_zh: 'AI Gateway', brand_name_en: 'AI Gateway', brand_subtitle_zh: '边缘 AI 平台', brand_subtitle_en: 'Edge AI Platform',
    } })
    if (url.pathname === '/api/usage/options') return route.fulfill({ json: {
      users: [], api_key_descriptions: [], models: ['gpt-model'], sources: [{ key: 'fixture-source', label: 'Fixture source' }], endpoints: ['/v1/responses'],
      user_tags: [{ id: 7, name: 'VIP' }, { id: 8, name: 'Team' }],
      resource_tags: [{ id: 12, name: 'Production' }, { id: 13, name: 'Staging' }],
    } })
    if (url.pathname === '/api/usage/billing') {
      const selected = url.searchParams.get('user_id')
      const filtered = selected ? items.filter(item => String(item.user_id) === selected) : items
      return route.fulfill({ json: {
        start: url.searchParams.get('start'), end: url.searchParams.get('end'), items: filtered, users,
        active_users: filtered.filter(item => item.records > 0).length,
        summary: {
          cost_usd: filtered.reduce((sum, item) => sum + item.cost_usd, 0), records: filtered.reduce((sum, item) => sum + item.records, 0),
          total_tokens: filtered.reduce((sum, item) => sum + item.total_tokens, 0), failed_records: 0,
          unpriced_records: filtered.reduce((sum, item) => sum + item.unpriced_records, 0),
        },
      } })
    }
    return route.fulfill({ status: 200, json: {} })
  })
}

test('historical settlement pins billing filters and only confirms explicitly selected groups', async ({ page }) => {
  await mockAPI(page)
  const writes: unknown[] = []
  const queries: string[] = []
  await page.route('**/api/usage/billing/reprice?*', route => {
    const url = new URL(route.request().url())
    queries.push(url.search)
    if (route.request().method() === 'POST') {
      writes.push(route.request().postDataJSON())
      if (writes.length === 1) return route.fulfill({ status: 409, json: { detail: { code: 'conflict', message: '待补计记录、价格或配额已变化，请重新预览' } } })
      return route.fulfill({ status: 204 })
    }
    return route.fulfill({ json: { skipped: 1, more: false, items: [
      { username: 'user-1', model: 'test-chat', records: 2, cost_usd: 0.00000008, deducted_usd: 0.00000008, revision: 'group-1' },
      { username: 'user-1', model: 'test-image', records: 1, cost_usd: 1, deducted_usd: 1, revision: 'group-2' },
    ] } })
  })
  await page.goto('/admin/billing?user_id=1&provider=legacy&source_key=fixture-source&user_tag_id=7&resource_tag_id=12&quick_range=last7d')
  await page.getByRole('button', { name: '补计费用' }).click()
  const dialog = page.getByRole('dialog', { name: '补计费用' })
  const save = dialog.getByRole('button', { name: '确认补计' })
  await expect(dialog.getByRole('cell', { name: '<$0.0001', exact: true })).toHaveCount(2)
  await dialog.getByRole('checkbox', { name: 'user-1 / test-chat' }).check()
  await expect(dialog).toContainText('已选 2 条 · 补计 <$0.0001 · 扣减 <$0.0001')
  await page.screenshot({ path: 'test-results/billing-preview.png', animations: 'disabled' })
  await save.click()
  await expect(dialog.getByRole('alert')).toContainText('请重新预览')
  await expect(save).toBeDisabled()
  await dialog.getByRole('button', { name: '刷新预览' }).click()
  await dialog.getByRole('checkbox', { name: 'user-1 / test-image' }).check()
  await expect(dialog).toContainText('已选 1 条 · 补计 $1.0000 · 扣减 $1.0000')
  await save.click()
  await expect(dialog).toBeHidden()
  expect(writes).toEqual([{ revisions: ['group-1'] }, { revisions: ['group-2'] }])
  expect(new Set(queries).size).toBe(1)
  const params = new URLSearchParams(queries[0])
  expect([
    params.get('user_id'), params.get('user_tag_id'), params.get('resource_tag_id'), params.get('source_key'), params.get('provider'), params.get('scope'),
  ]).toEqual(['1', '7', '12', 'fixture-source', null, 'admin'])
  expect(Date.parse(params.get('end')!) - Date.parse(params.get('start')!)).toBe(7 * 86_400_000)
})

test('billing shows all users with pagination, zero costs, filters, ranges and detail links', async ({ page }) => {
  await mockAPI(page)
  await page.clock.setFixedTime(new Date('2026-12-17T06:30:00Z'))
  await page.goto('/admin/billing')
  await expect(page.getByRole('heading', { name: '费用核算', exact: true })).toBeVisible()
  expect(await page.locator('.usage-filter-bar [role="combobox"]').evaluateAll(nodes =>
    nodes.map(node => node.getAttribute('aria-label')),
  )).toEqual(['用户昵称', '模型', '来源', '用户标签', '资源标签', '接口', '结果'])
  await expect(page.locator('.usage-filter-bar').getByRole('button', { name: '筛选', exact: true })).toBeEnabled()
  await expect(page.locator('[data-billing-row]')).toHaveCount(50)
  await expect(page.getByText('存在未定价用量', { exact: true })).toBeVisible()
  await expect(page.getByText(/中行折算价/)).toHaveCount(0)
  await expect(page.getByText('$3,969.0000', { exact: true })).toBeVisible()
  await expect(page.getByText('54 / 55', { exact: true })).toBeVisible()
  await expect(page.getByText('用户费用', { exact: true })).toHaveCount(0)
  await expect(page.getByText(/有用量用户/)).toHaveCount(0)
  await expect(page.locator('[data-billing-row]').first().getByRole('cell', { name: '$100.0000', exact: true })).toBeVisible()
  await page.getByTestId('currency-toggle').click()
  await expect(page.getByText('¥28,775.2500', { exact: true })).toBeVisible()
  await expect(page.locator('[data-billing-row]').first().getByRole('cell', { name: '¥725.0000', exact: true })).toBeVisible()
  expect(await page.evaluate(() => localStorage.getItem('cpa-helper-currency'))).toBe('CNY')
  await page.reload()
  await expect(page.getByText('¥28,775.2500', { exact: true })).toBeVisible()
  await page.getByTestId('currency-toggle').click()
  await expect(page.getByText('$3,969.0000', { exact: true })).toBeVisible()
  await expect(page.locator('[data-billing-row]').first()).toContainText('1.2M')
  await page.getByRole('button', { name: '下一页', exact: true }).click()
  await expect(page.locator('[data-billing-row]')).toHaveCount(5)
  await expect(page.locator('[data-billing-row]').last().getByRole('cell', { name: '$0.0000', exact: true })).toBeVisible()
  const userFilter = page.getByRole('combobox', { name: '用户昵称', exact: true })
  await userFilter.click()
  await userFilter.fill('user-55')
  await page.getByRole('option', { name: '用户 55 (user-55)', exact: true }).click()
  await expect(page.locator('[data-billing-row]')).toHaveCount(1)
  await expect(page).toHaveURL(/user_id=55/)
  await expect(userFilter).toHaveValue('用户 55 (user-55)')
  await page.getByRole('button', { name: '清除选择', exact: true }).click()
  await expect(userFilter).toHaveValue('')
  await expect(page.locator('[data-billing-row]')).toHaveCount(50)
  await expect(page.getByRole('combobox', { name: '服务商', exact: true })).toHaveCount(0)
  const source = page.getByRole('combobox', { name: '来源', exact: true })
  const sourceRequest = page.waitForRequest(request => {
    const url = new URL(request.url())
    return url.pathname === '/api/usage/billing' && url.searchParams.get('source_key') === 'fixture-source'
  })
  await source.click()
  await page.getByRole('option', { name: 'Fixture source', exact: true }).click()
  await sourceRequest
  await expect(page).toHaveURL(/source_key=fixture-source/)

  const filterRequest = page.waitForRequest(request => {
    const url = new URL(request.url())
    return url.pathname === '/api/usage/billing' && url.searchParams.get('source_key') === 'fixture-source'
  })
  await page.locator('.usage-filter-bar').getByRole('button', { name: '筛选', exact: true }).click()
  await filterRequest
  await expect(page).toHaveURL(/source_key=fixture-source/)

  await page.getByRole('button', { name: '下一页', exact: true }).click()
  await expect(page.locator('[data-billing-row]')).toHaveCount(5)
  await expect(page).toHaveURL(/source_key=fixture-source/)
  await page.getByRole('button', { name: '上一页', exact: true }).click()
  await expect(page.locator('[data-billing-row]')).toHaveCount(50)

  await page.getByRole('combobox', { name: '用户标签', exact: true }).click()
  await page.getByRole('option', { name: 'VIP', exact: true }).click()
  await expect(page).toHaveURL(/user_tag_id=7/)
  const taggedBillingRequest = page.waitForRequest(request => {
    const url = new URL(request.url())
    return url.pathname === '/api/usage/billing' && url.searchParams.get('user_tag_id') === '7' && url.searchParams.get('resource_tag_id') === '12'
  })
  await page.getByRole('combobox', { name: '资源标签', exact: true }).click()
  await page.getByRole('option', { name: 'Production', exact: true }).click()
  await expect(page).toHaveURL(/resource_tag_id=12/)
  const taggedBillingParams = new URL((await taggedBillingRequest).url()).searchParams
  expect([
    taggedBillingParams.get('user_tag_id'),
    taggedBillingParams.get('resource_tag_id'),
    taggedBillingParams.get('source_key'),
    taggedBillingParams.get('provider'),
  ]).toEqual(['7', '12', 'fixture-source', null])
  for (const [name, key] of [['昨日', 'yesterday'], ['近 24 小时', 'last24h'], ['近 3 日', 'last3d'], ['近 7 日', 'last7d'], ['近 30 日', 'last30d'], ['今日', 'today']]) {
    const request = page.waitForRequest(req => new URL(req.url()).pathname === '/api/usage/billing')
    await page.getByRole('tab', { name, exact: true }).click()
    const params = new URL((await request).url()).searchParams
    expect(params.get('source_key')).toBe('fixture-source')
    const start = params.get('start')!
    const end = params.get('end')!
    if (key === 'yesterday') {
      expect(start).toBe('2026-12-16T00:00:00+08:00')
      expect(end).toBe('2026-12-17T00:00:00+08:00')
    } else if (key === 'today') {
      expect(start).toBe('2026-12-17T00:00:00+08:00')
      expect(end).toBe('2026-12-17T14:30:00+08:00')
    } else {
      const days = { last24h: 1, last3d: 3, last7d: 7, last30d: 30 }[key]!
      expect(new Date(end).getTime() - new Date(start).getTime()).toBe(days * 86400000)
    }
    await expect(page).toHaveURL(new RegExp(`quick_range=${key}`))
    await expect(page.locator('.billing-page')).toHaveAttribute('aria-busy', 'false')
  }
  await page.locator('[data-slot="date-time-range-trigger"]').click()
  await setTime(page.getByRole('group', { name: '开始时间', exact: true }), '00:15')
  await page.getByRole('button', { name: '应用', exact: true }).click()
  await expect(page).not.toHaveURL(/quick_range/)
  await expect(page.locator('[data-slot="date-time-range-trigger"]')).toContainText('00:15')
  await page.getByRole('combobox', { name: '模型', exact: true }).click()
  await page.getByRole('option', { name: 'gpt-model', exact: true }).click()
  await expect(page).toHaveURL(/model=gpt-model/)
  await expect(page).toHaveURL(/source_key=fixture-source/)
  await expect(page.locator('.billing-page')).toHaveAttribute('aria-busy', 'false')
  const exportRequest = page.waitForRequest(request => {
    const url = new URL(request.url())
    return url.pathname === '/api/usage/billing/export' && url.searchParams.get('source_key') === 'fixture-source'
  })
  await page.getByRole('button', { name: '导出', exact: true }).click()
  await exportRequest
  await page.screenshot({ path: 'test-results/billing-desktop.png', fullPage: true })
  await page.locator('[data-billing-row]').first().getByRole('button', { name: '明细', exact: true }).click()
  await expect(page).toHaveURL(/\/admin\/records\?/)
  const detail = new URL(page.url())
  expect(detail.searchParams.get('user_id')).toBe('1')
  expect(detail.searchParams.get('model')).toBe('gpt-model')
  expect(detail.searchParams.get('source_key')).toBe('fixture-source')
  expect(detail.searchParams.get('start')).toContain('00:15:00')
})

test('currency preference falls back to USD without a quote and refreshes after the next quote', async ({ page }) => {
  await page.clock.install({ time: new Date('2026-12-15T23:59:00+08:00') })
  await mockAPI(page, true, 'zh', 'CNY')
  await page.route('**/api/exchange-rate', route => route.fulfill({ json: missingExchangeRate }), { times: 1 })
  const quote = page.waitForResponse('**/api/exchange-rate')
  await page.goto('/admin/billing?quick_range=yesterday')
  expect((await quote).request().method()).toBe('GET')
  await expect(page.locator('[data-billing-row]').first().getByRole('cell', { name: '$100.0000', exact: true })).toBeVisible()
  await expect(page.getByText('$3,969.0000', { exact: true })).toBeVisible()
  await expect(page.locator('.billing-page')).not.toContainText(/¥725|NaN/)
  await expect(page.getByText(/中行折算价/)).toHaveCount(0)
  await expect(page.getByRole('button', { name: '导出', exact: true })).toBeEnabled()
  await page.clock.fastForward(61_000)
  await expect(page.locator('[data-billing-row]').first()).toContainText('¥725.0000')

  // The midnight response was still yesterday's quote. Refresh the open
  // historical view after the next morning's sync, without a navigation.
  await page.route('**/api/exchange-rate', route => route.fulfill({ json: {
    usd_cny: 7.123456, published_at: '2026-12-16T09:45:00+08:00', fetched_at: '2026-12-16T10:00:00+08:00',
  } }))
  await page.clock.fastForward('09:59:00')
  await page.clock.fastForward('07:00')
  await expect(page.locator('[data-billing-row]').first()).toContainText('¥712.3456')
})

test('a temporary network failure keeps the last quote and retries without reloading billing', async ({ page }) => {
  await page.clock.install({ time: new Date('2026-12-15T23:59:00+08:00') })
  await mockAPI(page)
  await page.goto('/admin/billing')
  const row = page.locator('[data-billing-row]').first()
  await expect(row).toContainText('$100.0000')
  await page.getByTestId('currency-toggle').click()
  await expect(row).toContainText('¥725.0000')

  await page.route('**/api/exchange-rate', route => route.abort('internetdisconnected'), { times: 1 })
  const failure = page.waitForEvent('requestfailed', request => request.url().endsWith('/api/exchange-rate'))
  await page.clock.fastForward(61_000)
  await failure
  await page.clock.fastForward('01:00')
  await expect(row).toContainText('¥725.0000')

  await page.route('**/api/exchange-rate', route => route.fulfill({ json: {
    usd_cny: 7.2, published_at: '2026-12-15T18:30:00+08:00', fetched_at: '2026-12-16T00:10:00+08:00',
  } }))
  await page.clock.fastForward('15:00')
  await expect(row).toContainText('¥720.0000')

  // A successful early retry must not suppress the morning check.
  await page.route('**/api/exchange-rate', route => route.fulfill({ json: {
    usd_cny: 7.3, published_at: '2026-12-16T09:30:00+08:00', fetched_at: '2026-12-16T10:00:00+08:00',
  } }))
  await page.clock.fastForward('09:50:00')
  await expect(row).toContainText('¥730.0000')
})

test('billing has English labels and an empty state', async ({ page }) => {
  await mockAPI(page, true, 'en')
  await page.route('**/api/usage/billing**', route => route.fulfill({ json: {
    items: [], users: [], active_users: 0, start: '', end: '',
    summary: { cost_usd: 0, records: 0, total_tokens: 0, failed_records: 0, unpriced_records: 0 },
  } }))
  await page.goto('/admin/billing')
  await expect(page.getByRole('heading', { name: 'Cost Accounting', exact: true })).toBeVisible()
  await expect(page.getByText('$0.0000', { exact: true })).toBeVisible()
  await expect(page.getByText(/BOC conversion rate/)).toHaveCount(0)
  await expect(page.getByText('No matching users', { exact: true })).toBeVisible()
  await expect(page.getByRole('tab', { name: 'Last 30 days', exact: true })).toBeVisible()
})

test('billing uses skeletons, rejects stale responses and surfaces load failure', async ({ page }) => {
  await mockAPI(page)
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  let held = true
  await page.route('**/api/usage/billing**', async route => {
    if (held) { held = false; await gate }
    await route.fallback()
  })
  await page.goto('/admin/billing')
  await expect(page.locator('.billing-page [data-slot="skeleton"]').first()).toBeVisible()
  await expect(page.getByRole('button', { name: '导出', exact: true })).toBeDisabled()
  await page.getByRole('tab', { name: '昨日', exact: true }).click()
  await expect(page.locator('[data-billing-row]')).toHaveCount(50)
  release()
  await expect(page.getByRole('tab', { name: '昨日', exact: true })).toHaveAttribute('data-state', 'active')
  await page.route('**/api/usage/billing**', route => route.fulfill({ status: 503, json: { detail: { message: '暂时不可用' } } }))
  await page.getByRole('button', { name: '刷新', exact: true }).click()
  await expect(page.getByText('加载失败', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '导出', exact: true })).toBeDisabled()
  await expect(page.locator('[data-billing-row]')).toHaveCount(0)
})

test('billing is responsive and regular users cannot navigate to it', async ({ page }) => {
  await mockAPI(page)
  await page.goto('/admin/billing')
  const billingTable = page.locator('.billing-table')
  const billingCard = page.locator('[data-slot="card"]').filter({ has: billingTable })
  await expect(billingCard).toHaveCount(1)
  expect(await billingCard.evaluate(element => getComputedStyle(element).backgroundColor)).not.toBe('rgba(0, 0, 0, 0)')
  await expect(billingTable.locator('[data-slot="card"]')).toHaveCount(0)
  await expect(page.locator('[data-slot="card-header"]').filter({ hasText: '用户费用' })).toHaveCount(0)
  await expect(billingTable).toHaveCSS('border-top-width', '0px')
  await expect(billingTable).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  await expect(billingTable.locator('[data-slot="table-container"]')).toHaveCSS('border-top-width', '0px')
  await page.screenshot({ path: 'test-results/billing-single-card.png', fullPage: true, animations: 'disabled' })
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.locator('[data-billing-row]')).toHaveCount(50)
  await page.getByTestId('currency-toggle').click()
  const total = page.getByText('¥28,775.2500', { exact: true })
  await expect(total).toBeVisible()
  expect(await total.evaluate(el => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  await page.screenshot({ path: 'test-results/billing-mobile.png', fullPage: true })
  await page.unrouteAll()
  await mockAPI(page, false)
  await page.goto('/admin/billing')
  await expect(page).toHaveURL(/\/account\/usage/)
  await expect(page.getByRole('button', { name: '费用核算', exact: true })).toHaveCount(0)
})
