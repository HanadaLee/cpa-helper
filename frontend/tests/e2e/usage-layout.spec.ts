import { expect, test, type Page } from '@playwright/test'
import { exchangeRate, missingExchangeRate } from './helpers/exchange-rate'

const quota = {
  unlimited: false,
  cards_remaining_usd: 3.25,
  cards_total_usd: 5,
  limits_remaining_usd: 4.48454,
  available_usd: 4.48454,
  daily_resets_at: '2026-12-16T00:00:00+08:00',
  weekly_resets_at: '2026-12-21T00:00:00+08:00',
  weekly_quota_usd: 5,
  weekly_used_usd: 0.75,
  weekly_remaining_usd: 4.25,
  quota_week: '2026-W51',
  daily_quota_usd: 2,
  daily_used_usd: 0.76546,
  daily_remaining_usd: 1.23454,
  quota_day: '2026-12-15',
  paused: false,
  paused_at: null,
  pause_reason: null,
  sync_error: null,
  unpriced_records: 1,
  can_create_keys: true,
  started_at: null,
}

const summary = {
  start: '2026-12-15T00:00:00+08:00',
  end: '2026-12-16T00:00:00+08:00',
  total_records: 22,
  failed_records: 5,
  success_records: 17,
  input_tokens: 100000000,
  output_tokens: 50000000,
  cached_tokens: 10000000,
  cache_hit_tokens: 10000000,
  reasoning_tokens: 5000000,
  total_tokens: 211800000,
  zero_token_records: 0,
  average_ttft_ms: 120,
  estimated_cost_usd: 1.2345,
  unpriced_records: 1,
}

const trend = [
  { bucket: '2026-12-15 10:00', records: 10, failed_records: 2, total_tokens: 100000000, estimated_cost_usd: 0.5 },
  { bucket: '2026-12-15 11:00', records: 12, failed_records: 3, total_tokens: 111800000, estimated_cost_usd: 0.7345 },
]

const ranking = (label: string, records: number, totalTokens = 211800000) => ({
  key: label,
  label,
  records,
  failed_records: 2,
  total_tokens: totalTokens,
  estimated_cost_usd: 1.2345,
  user_id: 1,
  api_key_description: null,
})

const overview = {
  summary,
  trends: trend,
  user_ranking: { group_by: 'user', items: [ranking('Alice', 34)] },
  api_key_description_ranking: { group_by: 'api_key_description', items: [ranking('Fixture key', 34)] },
  model_ranking: { group_by: 'model', items: [ranking('fixture-model', 34)] },
  distributions: {
    providers: [{ key: 'fixture-provider', label: 'fixture-provider', records: 22, total_tokens: 211800000, estimated_cost_usd: 1.2345 }],
    models: [{ key: 'fixture-model', label: 'fixture-model', records: 22, total_tokens: 211800000, estimated_cost_usd: 1.2345 }],
    endpoints: [{ key: '/v1/responses', label: '/v1/responses', records: 22, total_tokens: 211800000, estimated_cost_usd: 1.2345 }],
  },
  options: {
    users: [ranking('Alice', 34)],
    api_key_descriptions: [],
    providers: ['fixture-provider'],
    models: ['fixture-model'],
    sources: [],
    endpoints: ['/v1/responses'],
  },
  today_trends: trend,
  failed_summary: { ...summary, total_records: 5, failed_records: 5, success_records: 0 },
  failed_trends: trend.map((item) => ({ ...item, records: item.failed_records })),
  failed_endpoint_distribution: [{ key: '/v1/responses', label: '/v1/responses', records: 5, total_tokens: 0, estimated_cost_usd: 0 }],
  realtime_summary: summary,
}

const user = {
  id: 1,
  username: 'admin',
  nickname: 'Alice',
  is_admin: true,
  disabled_at: null,
  password_set: true,
  created_at: '2026-12-01T00:00:00+08:00',
  updated_at: '2026-12-15T00:00:00+08:00',
  api_keys: [],
  key_count: 1,
  records: 34,
  success_records: 32,
  failed_records: 2,
  total_tokens: 211800000,
  today_records: 22,
  today_success_records: 17,
  today_failed_records: 5,
  today_input_tokens: 100000000,
  today_output_tokens: 50000000,
  today_cached_tokens: 10000000,
  today_reasoning_tokens: 5000000,
  today_total_tokens: 211800000,
  today_estimated_cost_usd: 1.2345,
  today_unpriced_records: 0,
  first_seen_at: '2026-12-15T09:00:00+08:00',
  last_seen_at: '2026-12-15T11:00:00+08:00',
  last_provider: 'fixture-provider',
  last_model: 'fixture-model',
  providers: ['fixture-provider'],
  models: ['fixture-model'],
  quota,
  groups: [],
}

const apiKey = {
  api_key_hash: 'fixture-key',
  api_key: 'sk-fixture-key',
  description: 'Fixture key',
  disabled: false,
  user_id: 1,
  user_name: 'Alice',
  created_at: '2026-12-01T00:00:00+08:00',
  updated_at: '2026-12-15T00:00:00+08:00',
  records: 34,
  success_records: 32,
  failed_records: 2,
  total_tokens: 211800000,
  today_records: 22,
  today_success_records: 17,
  today_failed_records: 5,
  today_input_tokens: 100000000,
  today_output_tokens: 50000000,
  today_cached_tokens: 10000000,
  today_reasoning_tokens: 5000000,
  today_total_tokens: 211800000,
  today_estimated_cost_usd: 1.2345,
  today_unpriced_records: 0,
  first_seen_at: '2026-12-15T09:00:00+08:00',
  last_seen_at: '2026-12-15T11:00:00+08:00',
  last_provider: 'fixture-provider',
  last_model: 'fixture-model',
  providers: ['fixture-provider'],
  models: ['fixture-model'],
}

async function mockLayoutApis(page: Page) {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route((url) => url.pathname.startsWith('/api/'), (route) => {
    const { pathname } = new URL(route.request().url())
    if (pathname === '/api/auth/me') {
      return route.fulfill({ json: {
        id: 1, username: 'admin', nickname: 'Alice', email: '', avatar: '', is_admin: true,
        created_at: '2026-12-01T00:00:00+08:00', cas_bound: false, oidc_bound: false,
        can_change_password: true, must_change_password: false, can_view_account_status: true,
        can_view_usage_history: true,
      } })
    }
    if (pathname === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (pathname === '/api/usage/overview') return route.fulfill({ json: overview })
    if (pathname === '/api/account/quota') return route.fulfill({ json: quota })
    if (pathname === '/api/users') return route.fulfill({ json: [user] })
    if (pathname === '/api/groups') return route.fulfill({ json: { items: [], sync: { last_success_at: null, last_error: '', updated_at: null } } })
    if (pathname === '/api/api-keys') return route.fulfill({ json: [apiKey] })
    if (pathname === '/api/account/model-request') return route.fulfill({ json: {
      model_request_url: 'https://fixture.example.test',
      openai_base_url: 'https://fixture.example.test/v1',
      chat_completions_url: 'https://fixture.example.test/v1/chat/completions',
      responses_url: 'https://fixture.example.test/v1/responses',
      claude_messages_url: 'https://fixture.example.test/v1/messages',
      extra_endpoints: [],
    } })
    if (pathname === '/api/settings') return route.fulfill({ json: {
      new_user_quota_unlimited: false,
      new_user_quota_daily_usd: 2,
      new_user_quota_weekly_usd: 5,
    } })
    return route.fulfill({ json: {} })
  })
}

test('currency is a persisted display preference and the rate only appears in the header tooltip', async ({ page }) => {
  await mockLayoutApis(page)
  await page.goto('/admin/usage')
  const toggle = page.getByTestId('currency-toggle')
  const cost = page.locator('[data-metric="cost"]')
  const tooltip = page.locator('[data-slot="tooltip-content"]')
  await expect(toggle).toHaveText('$')
  await expect(cost).toContainText('$1.2345')
  await expect(page.locator('body')).not.toContainText('中行折算价')
  await toggle.hover()
  await expect(tooltip).toContainText('$1 = ¥7.2500')
  await page.mouse.move(0, 0)
  await expect(tooltip).toBeHidden()
  await toggle.click()
  await expect(toggle).toHaveText('¥')
  await expect(cost).toContainText('¥8.9501')
  await expect(page.locator('main.content')).not.toContainText('$')
  await page.getByRole('button', { name: '切换语言' }).click()
  await expect(page.getByRole('button', { name: 'Switch currency' })).toHaveText('¥')
  await expect(cost).toContainText('¥8.9501')
  await page.reload()
  await expect(cost).toContainText('¥8.9501')

  await page.route('**/api/exchange-rate', (route) => route.fulfill({ json: missingExchangeRate }))
  await page.reload()
  await expect(toggle).toBeDisabled()
  await expect(toggle).toHaveText('$')
  await expect(cost).toContainText('$1.2345')
  await toggle.hover()
  await expect(tooltip).toContainText('汇率暂不可用')
  await page.unroute('**/api/exchange-rate')
  await page.reload()
  await expect(cost).toContainText('¥8.9501')
})

test('usage, user and API-key monetary layouts stay readable across sorting and narrow screens', async ({ page }) => {
  await mockLayoutApis(page)

  await page.goto('/admin/usage')
  await expect(page.locator('[data-page-title]')).toHaveText('用量分析')
  await expect(page.locator('.area-primary-ranking .ranking-label-line span').first()).toHaveText('34 次 211.8M')
  await expect(page.locator('.area-model-ranking .ranking-label-line span').first()).toHaveText('34 次 211.8M')
  const primaryRanking = page.locator('.area-primary-ranking')
  await primaryRanking.locator('.ranking-sort-select').click()
  await page.getByRole('option', { name: '按 Token', exact: true }).click()
  await expect(primaryRanking.locator('.ranking-label-line span').first()).toHaveText('34 次 211.8M')
  const modelRanking = page.locator('.area-model-ranking')
  await modelRanking.locator('.ranking-sort-select').click()
  await page.getByRole('option', { name: '按 Token', exact: true }).click()
  await expect(modelRanking.locator('.ranking-label-line span').first()).toHaveText('34 次 211.8M')
  await expect(page.locator('.trend-legend')).toContainText('成功请求')
  await expect(page.locator('.trend-legend')).toContainText('失败请求')
  const cost = page.locator('[data-metric="cost"]')
  await expect(cost.locator('.metric-value')).toHaveText('$1.2345')
  await expect(cost).not.toContainText('¥')
  await expect(page.locator('.area-anomaly')).toContainText('未计价')
  await page.screenshot({ path: 'test-results/usage-layout-admin.png', fullPage: true, animations: 'disabled' })
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  await page.screenshot({ path: 'test-results/usage-layout-admin-mobile.png', fullPage: true, animations: 'disabled' })
  await page.setViewportSize({ width: 1440, height: 1000 })

  await page.goto('/admin/users')
  const userCostCard = page.locator('.user-metrics .user-metric-card').filter({ hasText: '今日费用' })
  await expect(userCostCard).toContainText('$1.2345')
  await expect(userCostCard).not.toContainText('¥')
  await expect(page.locator('.user-metric-card').filter({ hasText: '今日费用' })).not.toContainText('按现价估算')
  const userCostCell = page.locator('[data-slot="table-row"]').filter({ hasText: 'Alice' }).locator('td').nth(8)
  await expect(userCostCell).toContainText('$1.2345')
  await expect(userCostCell).not.toContainText('¥')
  const quotaCell = page.locator('[data-slot="table-row"]').filter({ hasText: 'Alice' }).locator('td').nth(4)
  await expect(quotaCell.locator('.quota-amount').nth(0)).toContainText('$1.2345 / $2.0000')
  await expect(quotaCell.locator('.quota-amount').nth(0)).not.toContainText('¥')
  await page.getByTestId('currency-toggle').click()
  await expect(userCostCard).toContainText('¥8.9501')
  await expect(userCostCard).not.toContainText('$')
  await expect(quotaCell.locator('.quota-amount').nth(0)).toContainText('¥8.9504 / ¥14.5000')
  await page.getByRole('button', { name: '编辑 Alice', exact: true }).click()
  const userEditor = page.getByRole('dialog', { name: '编辑用户', exact: true })
  await expect(userEditor.getByLabel('日配额 $', { exact: true })).toHaveValue('2')
  await userEditor.getByRole('button', { name: '取消', exact: true }).click()
  await page.getByTestId('currency-toggle').click()
  await page.screenshot({ path: 'test-results/usage-layout-users.png', fullPage: true, animations: 'disabled' })
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  await page.screenshot({ path: 'test-results/usage-layout-users-mobile.png', fullPage: true, animations: 'disabled' })
  await page.setViewportSize({ width: 1440, height: 1000 })

  await page.goto('/account/usage')
  await expect(page.locator('[data-page-title]')).toHaveText('我的用量')
  await expect(page.locator('.area-primary-ranking')).toContainText('Fixture key')
  await expect(page.locator('.area-primary-ranking .ranking-label-line span').first()).toHaveText('34 次 211.8M')
  const accountBalance = page.getByTestId('usage-balance')
  await expect(accountBalance).not.toHaveClass(/is-warning/)
  await expect(accountBalance).not.toHaveAttribute('title', /未定价/)
  await expect(page.locator('main.content')).not.toContainText(/未计价|未定价/)

  await page.goto('/account/keys')
  const costMetric = page.locator('.api-key-metric').filter({ hasText: '今日费用' })
  const balanceMetric = page.locator('.api-key-metric').filter({ hasText: '可用余额' })
  await expect(costMetric).toContainText('$1.2345')
  await expect(costMetric).not.toContainText('¥')
  await expect(balanceMetric).toContainText('$4.4845')
  await expect(balanceMetric).not.toContainText('¥')
  await expect(balanceMetric).toContainText('日配额 $1.2345 / $2.0000')
  await expect(balanceMetric).not.toContainText(/未定价|未计价/)
  await expect(page.locator('.api-key-panel')).not.toContainText(/未定价|未计价/)
  await page.getByTestId('currency-toggle').click()
  await expect(costMetric).toContainText('¥8.9501')
  await expect(costMetric).not.toContainText('$')
  await expect(balanceMetric).toContainText('¥32.5129')
  await expect(balanceMetric).toContainText('日配额 ¥8.9504 / ¥14.5000')
  await page.getByTestId('currency-toggle').click()

  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.locator('[data-page-title]')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  await page.screenshot({ path: 'test-results/usage-layout-mobile.png', fullPage: true, animations: 'disabled' })
})
