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

const realtimeTrends = Array.from({ length: 18 }, (_, index) => ({
  bucket: `2026-12-15 ${String(8 + Math.floor(index / 6)).padStart(2, '0')}:${String((index % 6) * 10).padStart(2, '0')}`,
  records: index === 17 ? 3 : 0,
  failed_records: index === 17 ? 1 : 0,
}))

const observabilityBucket = {
  latency: {
    times: [Date.parse('2026-12-15T10:00:00+08:00'), Date.parse('2026-12-15T11:00:00+08:00')],
    sample_counts: [2, 2],
    p50: [1000, 1500],
    p95: [2000, 3000],
    p99: [2500, 3500],
    average: [1250, 1750],
  },
  throughput: [
    {
      timestamp_ms: Date.parse('2026-12-15T10:00:00+08:00'), output_tokens: 300, decode_duration_ms: 3000,
      output_samples: 2, average_tokens: 300, average_duration_ms: 4000, average_samples: 2,
      visible_tokens: 280, visible_duration_ms: 4000, visible_samples: 2,
    },
    {
      timestamp_ms: Date.parse('2026-12-15T11:00:00+08:00'), output_tokens: 200, decode_duration_ms: 2000,
      output_samples: 2, average_tokens: 220, average_duration_ms: 3200, average_samples: 2,
      visible_tokens: 200, visible_duration_ms: 3200, visible_samples: 2,
    },
  ],
  cache: [
    {
      timestamp_ms: Date.parse('2026-12-15T10:00:00+08:00'), requests: 2, cached_requests: 1,
      input_tokens: 1000, cache_read_tokens: 200, cache_write_tokens: 100, cache_rate: 0.2,
    },
    {
      timestamp_ms: Date.parse('2026-12-15T11:00:00+08:00'), requests: 2, cached_requests: 2,
      input_tokens: 800, cache_read_tokens: 240, cache_write_tokens: 80, cache_rate: 0.3,
    },
  ],
}

const observability = {
  start: summary.start,
  end: summary.end,
  timings: {
    latency: { p50: 1250, p90: 2000, p95: 2500, p99: 3000, average: 1750, sample_count: 4 },
    ttft: { p50: 300, p90: 500, p95: 600, p99: 700, average: 400, sample_count: 3 },
    ttfa: { p50: 500, p90: 700, p95: 800, p99: 900, average: 600, sample_count: 3 },
    first_content: { p50: 300, p90: 500, p95: 600, p99: 700, average: 400, sample_count: 3 },
  },
  histogram: { edges_ms: [0, 1000, 2500, 5000, 10000, 30000], counts: [1, 2, 1, 0, 0, 0], sample_count: 4 },
  cache: {
    requests: 22, cached_requests: 10, cache_hit_request_ratio: 0.4545,
    input_tokens: 1800, cache_read_tokens: 440, cache_write_tokens: 180, cache_read_rate: 0.2444,
  },
  request_size: {
    edges: [0, 65536, 262144, 524288, 786432, 1048576, 2097152],
    requests: [2, 1, 1, 0, 1, 0, 0], failures: [0, 0, 0, 0, 1, 0, 0],
    websocket_requests: [0, 0, 1, 0, 1, 0, 0], websocket_failures: [0, 0, 0, 0, 1, 0, 0],
    sample_count: 5, unmeasured: 1,
  },
  hour: observabilityBucket,
  day: observabilityBucket,
}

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
    models: ['fixture-model'],
    sources: [{ key: 'fixture-source', label: 'Fixture source' }],
    endpoints: ['POST /v1/responses', 'GET /v1/models'],
    user_tags: [{ id: 7, name: 'VIP' }, { id: 8, name: 'Team' }],
    resource_tags: [{ id: 12, name: 'Production' }, { id: 13, name: 'Staging' }],
  },
  today_trends: trend,
  failed_summary: { ...summary, total_records: 5, failed_records: 5, success_records: 0 },
  failed_trends: trend.map((item) => ({ ...item, records: item.failed_records })),
  failed_endpoint_distribution: [{ key: '/v1/responses', label: '/v1/responses', records: 5, total_tokens: 0, estimated_cost_usd: 0 }],
  realtime_summary: summary,
  realtime_trends: realtimeTrends,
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
  tags: [],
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

const usageRecord = {
  id: 101,
  timestamp: '2026-12-15T10:30:00+08:00',
  api_key_description: 'Fixture key',
  user_id: 1,
  user_label: 'Alice',
  provider: 'fixture-provider',
  model: 'fixture-model',
  reasoning_effort: null,
  request_service_tier: null,
  endpoint: '/v1/responses',
  source: 'fixture',
  request_id: 'request-fixture-101',
  auth_index: null,
  auth: 'api_key',
  latency_ms: 1200,
  ttft_ms: 180,
  failed: false,
  input_tokens: 1200,
  output_tokens: 400,
  cached_tokens: 200,
  cache_read_tokens: 200,
  cache_creation_tokens: 0,
  reasoning_tokens: 120,
  total_tokens: 1600,
  estimated_cost_usd: 0.012,
  unpriced: false,
  cpa: null,
}

async function mockLayoutApis(page: Page) {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route((url) => url.pathname.startsWith('/api/'), (route) => {
    const { pathname, searchParams } = new URL(route.request().url())
    if (pathname === '/api/auth/me') {
      return route.fulfill({ json: {
        id: 1, username: 'admin', nickname: 'Alice', email: '', avatar: '', is_admin: true,
        created_at: '2026-12-01T00:00:00+08:00', cas_bound: false, oidc_bound: false,
        can_change_password: true, must_change_password: false, permissions: ['*'], denied_permissions: [],
      } })
    }
    if (pathname === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (pathname === '/api/usage/overview') return route.fulfill({ json: overview })
    if (pathname === '/api/usage/options') return route.fulfill({ json: overview.options })
    if (pathname === '/api/usage/records') return route.fulfill({ json: {
      items: [usageRecord],
      total: searchParams.get('source_key') === 'fixture-source' ? 55 : 1,
      page: Number(searchParams.get('page') ?? 1),
      page_size: 50,
      start: summary.start,
      end: summary.end,
    } })
    if (pathname === '/api/usage/billing') return route.fulfill({ json: {
      start: searchParams.get('start') ?? summary.start,
      end: searchParams.get('end') ?? summary.end,
      items: [{
        user_id: 1,
        username: 'admin',
        label: 'Alice',
        records: 34,
        total_tokens: 211800000,
        cost_usd: 1.2345,
        unpriced_records: 0,
      }],
      users: [{ user_id: 1, username: 'admin', label: 'Alice' }],
      active_users: 1,
      summary: { cost_usd: 1.2345, records: 34, total_tokens: 211800000, failed_records: 0, unpriced_records: 0 },
    } })
    if (pathname === '/api/usage/billing/export') {
      return route.fulfill({ status: 200, contentType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', body: 'xlsx' })
    }
    if (pathname === '/api/usage/observability') {
      return route.fulfill({ json: {
        ...observability,
        start: searchParams.get('start') ?? observability.start,
        end: searchParams.get('end') ?? observability.end,
      } })
    }
    if (pathname === '/api/account/quota') return route.fulfill({ json: quota })
    if (pathname === '/api/users') return route.fulfill({ json: [user] })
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

test('observability uses the active range to select its trend granularity', async ({ page }) => {
  await mockLayoutApis(page)
  await page.goto('/admin/usage')
  const section = page.getByTestId('usage-observability')
  await expect(section).toHaveAttribute('data-granularity', 'hour')
  await expect(section.getByText('12-15 10:00', { exact: true }).first()).toBeVisible()

  await page.getByRole('tab', { name: '近 7 日', exact: true }).click()
  await expect(section).toHaveAttribute('data-granularity', 'day')
  await expect(section.getByText('12-15', { exact: true }).first()).toBeVisible()
  await expect(section.getByRole('button', { name: '按小时', exact: true })).toHaveCount(0)
  await expect(section.getByRole('button', { name: '按天', exact: true })).toHaveCount(0)
})

test('usage requests cap an end time beyond now and the picker applies the capped range', async ({ page }) => {
  await mockLayoutApis(page)
  await page.clock.setFixedTime(new Date('2026-12-17T06:30:00Z'))
  const requestedEnds: string[] = []
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === '/api/usage/overview') requestedEnds.push(url.searchParams.get('end') ?? '')
  })
  const futureEnd = encodeURIComponent('2026-12-20T00:00:00+08:00')
  const start = encodeURIComponent('2026-12-17T00:00:00+08:00')
  await page.goto(`/admin/usage?start=${start}&end=${futureEnd}`)
  await expect.poll(() => requestedEnds.at(-1)).toBe('2026-12-17T14:30:00+08:00')
  await expect(page.locator('[data-slot="date-time-range-end"]')).toHaveText('2026-12-17 14:30')
  await expect(page).not.toHaveURL(/2026-12-20/)
})

test('usage analytics, billing and request records filter by user and resource tags without a provider filter', async ({ page }) => {
  await mockLayoutApis(page)
  const queries = new Map<string, URLSearchParams[]>()
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (!url.pathname.startsWith('/api/usage/')) return
    queries.set(url.pathname, [...(queries.get(url.pathname) ?? []), url.searchParams])
  })

  await page.goto('/admin/usage?provider=legacy&user_tag_id=7&resource_tag_id=12')
  await expect(page.locator('[data-page-title]')).toHaveText('用量分析')
  await expect(page.getByRole('combobox', { name: '服务商', exact: true })).toHaveCount(0)
  const userTag = page.getByRole('combobox', { name: '用户标签', exact: true })
  const resourceTag = page.getByRole('combobox', { name: '资源标签', exact: true })
  await expect(userTag).toHaveValue('VIP')
  await expect(resourceTag).toHaveValue('Production')
  await expect.poll(() => {
    const params = queries.get('/api/usage/overview')?.at(-1)
    return params ? [params.get('user_tag_id'), params.get('resource_tag_id'), params.get('provider')] : []
  }).toEqual(['7', '12', null])
  await expect(page).not.toHaveURL(/provider=/)

  await userTag.click()
  await userTag.locator('xpath=..').getByRole('button', { name: '清除选择', exact: true }).click()
  await expect(page).not.toHaveURL(/user_tag_id=/)
  await expect(page).toHaveURL(/resource_tag_id=12/)
  await expect.poll(() => queries.get('/api/usage/overview')?.at(-1)?.get('user_tag_id')).toBeNull()

  await page.goto('/admin/records?provider=legacy&user_tag_id=7&resource_tag_id=12')
  await expect(page.locator('[data-page-title]')).toHaveText('请求明细')
  await expect(page.getByRole('combobox', { name: '服务商', exact: true })).toHaveCount(0)
  await expect(page.getByRole('combobox', { name: '用户标签', exact: true })).toHaveValue('VIP')
  await expect(page.getByRole('combobox', { name: '资源标签', exact: true })).toHaveValue('Production')
  await expect.poll(() => {
    const params = queries.get('/api/usage/records')?.at(-1)
    return params ? [params.get('user_tag_id'), params.get('resource_tag_id'), params.get('provider')] : []
  }).toEqual(['7', '12', null])
})

test('admin usage, billing and records share filter order and preserve source filters', async ({ page }) => {
  await mockLayoutApis(page)
  const expectedLabels = ['用户昵称', '模型', '来源', '用户标签', '资源标签', '接口', '结果']
  const expectedKeys = ['user_id', 'model', 'source_key', 'user_tag_id', 'resource_tag_id', 'endpoint', 'failed']
  const requests = new Map<string, URL[]>()
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (!url.pathname.startsWith('/api/usage/')) return
    requests.set(url.pathname, [...(requests.get(url.pathname) ?? []), url])
  })

  for (const [path, dataPath] of [
    ['/admin/usage', '/api/usage/overview'],
    ['/admin/billing', '/api/usage/billing'],
    ['/admin/records', '/api/usage/records'],
  ] as const) {
    await page.goto(`${path}?source_key=fixture-source`)
    const filterBar = page.locator('.usage-filter-bar')
    await expect(filterBar).toBeVisible()
    await expect(filterBar.locator('.usage-filter-fields')).toHaveAttribute('data-filter-order', expectedKeys.join(','))
    expect(await filterBar.locator('.usage-filter-fields [role="combobox"]').evaluateAll(nodes =>
      nodes.map(node => node.getAttribute('aria-label')),
    )).toEqual(expectedLabels)

    const source = page.getByRole('combobox', { name: '来源', exact: true })
    const filterButton = filterBar.getByRole('button', { name: '筛选', exact: true })
    await expect(source).toHaveValue('Fixture source')
    await expect(filterButton).toBeEnabled()
    await expect.poll(() => requests.get(dataPath)?.at(-1)?.searchParams.get('source_key')).toBe('fixture-source')

    await source.click()
    await source.locator('xpath=..').getByRole('button', { name: '清除选择', exact: true }).click()
    await expect(page).not.toHaveURL(/source_key=/)
    await expect.poll(() => requests.get(dataPath)?.at(-1)?.searchParams.get('source_key')).toBeNull()

    await source.click()
    await page.getByRole('option', { name: 'Fixture source', exact: true }).click()
    await expect(page).toHaveURL(/source_key=fixture-source/)
    await expect.poll(() => requests.get(dataPath)?.at(-1)?.searchParams.get('source_key')).toBe('fixture-source')

    await expect(filterButton).toBeEnabled()
    const beforeFilter = requests.get(dataPath)?.length ?? 0
    await filterButton.click()
    await expect.poll(() => requests.get(dataPath)?.length ?? 0).toBeGreaterThan(beforeFilter)
    expect(requests.get(dataPath)?.at(-1)?.searchParams.get('source_key')).toBe('fixture-source')

    await page.reload()
    await expect(source).toHaveValue('Fixture source')
    await expect.poll(() => requests.get(dataPath)?.at(-1)?.searchParams.get('source_key')).toBe('fixture-source')

    if (path === '/admin/records') {
      const nextPageRequest = page.waitForRequest(request => {
        const url = new URL(request.url())
        return url.pathname === dataPath && url.searchParams.get('page') === '2'
      })
      await page.getByRole('button', { name: '下一页', exact: true }).click()
      expect(new URL((await nextPageRequest).url()).searchParams.get('source_key')).toBe('fixture-source')
      await expect(page).toHaveURL(/source_key=fixture-source/)
    }
  }

  await page.goto('/admin/usage?source_key=fixture-source')
  await expect(page.locator('.page-toolbar').getByRole('button', { name: '明细', exact: true })).toHaveCount(0)
  await page.locator('.area-primary-ranking .ranking-row').first().getByRole('button', { name: '明细', exact: true }).click()
  await expect(page).toHaveURL(/\/admin\/records\?/)
  expect(new URL(page.url()).searchParams.get('source_key')).toBe('fixture-source')
  await expect(page.getByRole('combobox', { name: '来源', exact: true })).toHaveValue('Fixture source')

  await page.goto('/admin/billing?source_key=fixture-source')
  const exportRequest = page.waitForRequest(request => new URL(request.url()).pathname === '/api/usage/billing/export')
  await page.getByRole('button', { name: '导出', exact: true }).click()
  expect(new URL((await exportRequest).url()).searchParams.get('source_key')).toBe('fixture-source')

  const billingRow = page.locator('[data-billing-row]').first()
  await expect(billingRow).toBeVisible()
  await billingRow.getByRole('button', { name: '明细', exact: true }).click()
  await expect(page).toHaveURL(/\/admin\/records\?/)
  expect(new URL(page.url()).searchParams.get('source_key')).toBe('fixture-source')
})

test('usage pages retain selected filters across related navigation', async ({ page }) => {
  await mockLayoutApis(page)
  const sidebar = page.locator('.app-sidebar')

  await page.goto('/admin/usage')
  const source = page.getByRole('combobox', { name: '来源', exact: true })
  await source.click()
  await page.getByRole('option', { name: 'Fixture source', exact: true }).click()
  await expect(page).toHaveURL(/source_key=fixture-source/)
  const userTag = page.getByRole('combobox', { name: '用户标签', exact: true })
  await userTag.click()
  await page.getByRole('option', { name: 'VIP', exact: true }).click()
  await expect(page).toHaveURL(/user_tag_id=7/)

  await sidebar.getByRole('button', { name: '费用核算', exact: true }).click()
  await expect(page.locator('[data-page-title]')).toHaveText('费用核算')
  await expect(page).toHaveURL(/\/admin\/billing\?/)
  expect(new URL(page.url()).searchParams.get('source_key')).toBe('fixture-source')
  expect(new URL(page.url()).searchParams.get('user_tag_id')).toBe('7')
  await expect(page.getByRole('combobox', { name: '来源', exact: true })).toHaveValue('Fixture source')
  await expect(page.getByRole('combobox', { name: '用户标签', exact: true })).toHaveValue('VIP')

  await sidebar.getByRole('button', { name: '请求明细', exact: true }).click()
  await expect(page.locator('[data-page-title]')).toHaveText('请求明细')
  await expect(page).toHaveURL(/\/admin\/records\?/)
  expect(new URL(page.url()).searchParams.get('source_key')).toBe('fixture-source')
  expect(new URL(page.url()).searchParams.get('user_tag_id')).toBe('7')
  await expect(page.getByRole('combobox', { name: '来源', exact: true })).toHaveValue('Fixture source')
  await expect(page.getByRole('combobox', { name: '用户标签', exact: true })).toHaveValue('VIP')

  await sidebar.getByRole('button', { name: '用量分析', exact: true }).click()
  await expect(page.locator('[data-page-title]')).toHaveText('用量分析')
  await expect(page).toHaveURL(/\/admin\/usage\?/)
  expect(new URL(page.url()).searchParams.get('source_key')).toBe('fixture-source')
  expect(new URL(page.url()).searchParams.get('user_tag_id')).toBe('7')

  await page.goto('/admin/records?source_key=fixture-source&range=all')
  await sidebar.getByRole('button', { name: '费用核算', exact: true }).click()
  await expect(page.locator('[data-page-title]')).toHaveText('费用核算')
  expect(new URL(page.url()).searchParams.get('source_key')).toBe('fixture-source')
  expect(new URL(page.url()).searchParams.get('range')).toBeNull()

  await page.goto('/admin/billing?source_key=fixture-source&quick_range=last30d')
  await sidebar.getByRole('button', { name: '请求明细', exact: true }).click()
  await expect(page.locator('[data-page-title]')).toHaveText('请求明细')
  const translatedRange = new URL(page.url()).searchParams
  expect(translatedRange.get('source_key')).toBe('fixture-source')
  expect(translatedRange.get('quick_range')).toBeNull()
  expect(translatedRange.get('start')).toBeTruthy()
  expect(translatedRange.get('end')).toBeTruthy()

  await page.goto('/account/usage')
  const model = page.getByRole('combobox', { name: '模型', exact: true })
  await model.click()
  await page.getByRole('option', { name: 'fixture-model', exact: true }).click()
  await expect(page).toHaveURL(/model=fixture-model/)

  await sidebar.getByRole('button', { name: '我的明细', exact: true }).click()
  await expect(page.locator('[data-page-title]')).toHaveText('我的明细')
  await expect(page).toHaveURL(/\/account\/records\?/)
  expect(new URL(page.url()).searchParams.get('model')).toBe('fixture-model')
  await expect(page.getByRole('combobox', { name: '模型', exact: true })).toHaveValue('fixture-model')

  await sidebar.getByRole('button', { name: '我的用量', exact: true }).click()
  await expect(page.locator('[data-page-title]')).toHaveText('我的用量')
  await expect(page).toHaveURL(/\/account\/usage\?/)
  expect(new URL(page.url()).searchParams.get('model')).toBe('fixture-model')
  await expect(page.getByRole('combobox', { name: '模型', exact: true })).toHaveValue('fixture-model')
})

test('filter dropdowns are editable, clearable inputs with gray placeholders', async ({ page }) => {
  await mockLayoutApis(page)
  await page.goto('/admin/usage')
  const result = page.getByRole('combobox', { name: '结果', exact: true })
  await expect(result).toHaveAttribute('placeholder', '结果')
  await expect(result).toHaveCSS('font-size', '13px')
  expect(await result.evaluate((input) => {
    const probe = document.createElement('span')
    probe.style.color = 'var(--muted-foreground)'
    input.parentElement?.appendChild(probe)
    const expected = getComputedStyle(probe).color
    const actual = getComputedStyle(input, '::placeholder').color
    probe.remove()
    return actual === expected
  })).toBe(true)

  await result.click()
  await result.fill('失败')
  await expect(page.getByRole('option', { name: '失败', exact: true })).toBeVisible()
  await expect(page.getByRole('option', { name: '成功', exact: true })).toHaveCount(0)
  const clear = page.getByRole('button', { name: '清除选择', exact: true })
  await expect(clear).toBeVisible()
  await clear.click()
  await expect(result).toHaveValue('')
  await expect(page.getByRole('option', { name: '失败', exact: true })).toBeVisible()
  await expect(page.getByRole('option', { name: '成功', exact: true })).toBeVisible()

  await result.fill('失败')
  await page.getByRole('option', { name: '失败', exact: true }).click()
  await expect(result).toHaveValue('失败')
  await expect(page).toHaveURL(/failed=true/)
  await expect(clear).toBeVisible()
  await clear.click()
  await expect(result).toHaveValue('')
  await expect(page).not.toHaveURL(/failed=/)

  await page.keyboard.press('Escape')
})

test('endpoint filters hide HTTP methods while preserving the original filter value', async ({ page }) => {
  await mockLayoutApis(page)
  for (const path of ['/admin/usage', '/admin/billing', '/admin/records']) {
    await page.goto(path)
    const endpoint = page.getByRole('combobox', { name: '接口', exact: true })
    await endpoint.click()
    const options = page.locator('[data-slot="combobox-content"]').getByRole('option')
    await expect(options).toHaveText(['/v1/responses', '/v1/models'])
    await expect(page.locator('[data-slot="combobox-content"]')).not.toContainText(/POST|GET/)
    await options.first().click()
    await expect(endpoint).toHaveValue('/v1/responses')
    expect(new URL(page.url()).searchParams.get('endpoint')).toBe('POST /v1/responses')
  }
})

test('filter dropdowns render the full option list in a scrollable viewport', async ({ page }) => {
  await mockLayoutApis(page)
  const models = Array.from({ length: 120 }, (_, index) => `fixture-model-${String(index).padStart(3, '0')}`)
  await page.route('**/api/usage/options*', route => route.fulfill({
    json: {
      users: [{ user_id: 1, label: 'Alice' }],
      api_key_descriptions: [],
      models,
      sources: [{ key: 'fixture-source', label: 'Fixture source' }],
      endpoints: ['POST /v1/responses'],
      user_tags: [{ id: 7, name: 'VIP' }],
      resource_tags: [{ id: 12, name: 'Production' }],
    },
  }))
  await page.goto('/admin/usage')
  await page.getByRole('combobox', { name: '模型', exact: true }).click()
  const options = page.locator('[data-slot="combobox-content"]').getByRole('option')
  await expect(options).toHaveCount(120)
  const viewport = page.locator('[data-slot="combobox-viewport"]')
  expect(await viewport.evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true)
  await expect(viewport).toHaveCSS('overflow-y', 'auto')
  await expect(viewport).toHaveCSS('overscroll-behavior', 'contain')
  await expect(viewport).not.toHaveClass(/no-scrollbar/)
  expect(await viewport.evaluate(element => getComputedStyle(element, '::-webkit-scrollbar').width)).toBe('8px')
  await expect(options.first()).toHaveCSS('font-size', '13px')
  await expect(options.first()).toHaveCSS('line-height', '20px')
  await expect(options.first()).toHaveCSS('padding-top', '6px')
  await expect(options.first()).toHaveCSS('padding-bottom', '6px')
  await options.last().scrollIntoViewIfNeeded()
  await expect(options.last()).toBeVisible()
})

test('billing and record lists defer vertical scrolling to the page', async ({ page }) => {
  await mockLayoutApis(page)
  const manyRecords = Array.from({ length: 40 }, (_, index) => ({
    ...usageRecord,
    id: 101 + index,
    request_id: `request-fixture-${101 + index}`,
  }))
  const manyUsers = Array.from({ length: 40 }, (_, index) => ({
    user_id: index + 1,
    username: `user-${index + 1}`,
    label: `用户 ${index + 1}`,
  }))
  const manyBilling = manyUsers.map((user) => ({
    ...user,
    records: 10,
    total_tokens: 100000,
    cost_usd: 1,
    unpriced_records: 0,
    failed_records: 0,
  }))
  await page.route(url => url.pathname === '/api/usage/records', route => route.fulfill({ json: {
    items: manyRecords,
    total: manyRecords.length,
    page: 1,
    page_size: 50,
    start: summary.start,
    end: summary.end,
  } }))
  await page.route(url => url.pathname === '/api/usage/billing', route => route.fulfill({ json: {
    start: summary.start,
    end: summary.end,
    items: manyBilling,
    users: manyUsers,
    active_users: manyUsers.length,
    summary: { cost_usd: 40, records: 400, total_tokens: 4000000, failed_records: 0, unpriced_records: 0 },
  } }))

  await page.setViewportSize({ width: 1440, height: 760 })
  const filterWidths: number[] = []
  for (const [path, title, tableSelector, measure] of [
    ['/admin/billing', '费用核算', '.billing-table', true],
    ['/admin/records', '请求明细', '.records-table', true],
    ['/account/records', '我的明细', '.records-table', false],
    ['/admin/usage', '用量分析', '', true],
  ] as const) {
    await page.goto(path)
    await expect(page.locator('[data-page-title]')).toHaveText(title)
    const filterBar = page.locator('.usage-filter-bar')
    await expect(filterBar).toBeVisible()
    if (measure) {
      const box = await filterBar.boundingBox()
      expect(box).not.toBeNull()
      filterWidths.push(box!.width)
    }
    const pageScroll = page.locator('.content-scroll')
    const scrollMetrics = await pageScroll.evaluate(element => {
      const style = getComputedStyle(element)
      return {
        overflowY: style.overflowY,
        scrollbarWidth: style.scrollbarWidth,
        scrollbarGutter: style.scrollbarGutter,
        scrollable: element.scrollHeight > element.clientHeight + 1,
      }
    })
    expect(scrollMetrics.overflowY).toBe('auto')
    expect(scrollMetrics.scrollbarWidth).toBe('thin')
    expect(scrollMetrics.scrollbarGutter).toBe('stable')
    if (tableSelector) {
      const tableScroll = page.locator(`${tableSelector} [data-slot="table-container"]`)
      const tableMetrics = await tableScroll.evaluate(element => ({
        maxHeight: getComputedStyle(element).maxHeight,
        verticalOverflow: element.scrollHeight > element.clientHeight + 1,
      }))
      expect(tableMetrics.maxHeight).toBe('none')
      expect(tableMetrics.verticalOverflow).toBe(false)
      expect(scrollMetrics.scrollable).toBe(true)
      await pageScroll.evaluate(element => { element.scrollTop = 200 })
      await expect.poll(() => pageScroll.evaluate(element => element.scrollTop)).toBeGreaterThan(0)
    }
  }
  expect(Math.max(...filterWidths) - Math.min(...filterWidths)).toBeLessThanOrEqual(1)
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
  await expect(page.getByText('服务商分布', { exact: true })).toHaveCount(0)
  await expect(page.getByText('接口分布', { exact: true })).toHaveCount(0)
  await expect(page.locator('.area-realtime')).toContainText('实时流量')
  const trendPanel = page.locator('.area-trend')
  const leftAxisLabels = trendPanel.locator('svg g[axis-type="y"] text:not(:empty)')
  const rightAxisLabels = trendPanel.locator('.trend-right-axis-label')
  await expect(leftAxisLabels).toHaveText(['0', '5', '10', '15', '20'])
  await expect(rightAxisLabels).toHaveText(['0', '50M', '100M', '150M', '200M'])
  const trendBounds = await trendPanel.evaluate((panel) => {
    const panelRect = panel.getBoundingClientRect()
    const rects = (selector: string) => [...panel.querySelectorAll(selector)].map((element) => {
      const rect = element.getBoundingClientRect()
      return { left: rect.left, right: rect.right, top: rect.top, bottom: rect.bottom }
    })
    return {
      panel: { left: panelRect.left, right: panelRect.right },
      left: rects('svg g[axis-type="y"] text:not(:empty)'),
      right: rects('.trend-right-axis-label'),
    }
  })
  for (const label of trendBounds.left) {
    expect(label.left).toBeGreaterThanOrEqual(trendBounds.panel.left)
  }
  for (const label of trendBounds.right) {
    expect(label.right).toBeLessThanOrEqual(trendBounds.panel.right)
  }
  const observabilitySection = page.getByTestId('usage-observability')
  await expect(observabilitySection).not.toContainText('可观测性')
  await expect(observabilitySection).not.toContainText('按当前筛选范围分析延迟、吞吐、缓存效率与请求体积。')
  await expect(observabilitySection.getByRole('button', { name: '按小时', exact: true })).toHaveCount(0)
  await expect(observabilitySection.getByRole('button', { name: '按天', exact: true })).toHaveCount(0)
  await expect(observabilitySection).toHaveAttribute('data-granularity', 'hour')
  await expect(observabilitySection).toContainText('延迟趋势')
  await expect(observabilitySection).toContainText('吞吐趋势')
  await expect(observabilitySection).toContainText('缓存效率')
  await expect(observabilitySection).toContainText('延迟分布')
  await expect(observabilitySection).toContainText('请求体积分布')
  const latencyCard = observabilitySection.locator('.observability-distribution-panel')
  for (const label of ['0–1s', '1–2.5s', '2.5–5s', '5–10s', '10–30s', '≥30s']) {
    await expect(latencyCard).toContainText(label)
  }
  await expect(latencyCard).not.toContainText('≥10s')
  const requestSizeCard = observabilitySection.locator('.request-size-panel')
  await expect(requestSizeCard.locator('thead')).toContainText('占比')
  await expect(requestSizeCard.locator('tbody tr').first()).toContainText('40%')
  await expect(requestSizeCard.locator('.table-wrapper')).toHaveCSS('border-top-width', '0px')
  await expect(requestSizeCard.locator('.table-wrapper')).toHaveCSS('border-top-left-radius', '0px')
  await requestSizeCard.screenshot({ path: 'test-results/usage-request-size-single-card.png', animations: 'disabled' })
  await observabilitySection.screenshot({ path: 'test-results/usage-observability.png', animations: 'disabled' })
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
  await expect(page.locator('.user-table-toolbar')).toBeVisible()
  await expect(page.locator('.user-metrics')).toHaveCount(0)
  const userCostCell = page.locator('[data-slot="table-row"]').filter({ hasText: 'Alice' }).locator('td').nth(7)
  await expect(userCostCell).toContainText('$1.2345')
  await expect(userCostCell).not.toContainText('¥')
  const quotaCell = page.locator('[data-slot="table-row"]').filter({ hasText: 'Alice' }).locator('td').nth(3)
  await expect(quotaCell.locator('.quota-amount').nth(0)).toContainText('$1.2345 / $2.0000')
  await expect(quotaCell.locator('.quota-amount').nth(0)).not.toContainText('¥')
  await page.getByTestId('currency-toggle').click()
  await expect(userCostCell).toContainText('¥8.9501')
  await expect(userCostCell).not.toContainText('$')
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

test('model ranking shows only the model name in admin and account usage', async ({ page }) => {
  await mockLayoutApis(page)
  await page.route('**/api/usage/overview**', route => route.fulfill({ json: {
    ...overview,
    model_ranking: {
      group_by: 'model',
      items: [{ ...ranking('openai / gpt-6', 34), key: 'openai::gpt-6' }],
    },
  } }))

  for (const [path, recordsPath] of [
    ['/admin/usage', '/admin/records'],
    ['/account/usage', '/account/records'],
  ] as const) {
    await page.goto(path)
    const rankingPanel = page.locator('.area-model-ranking')
    await expect(rankingPanel.locator('.ranking-label-line strong').first()).toHaveText('gpt-6')
    await expect(rankingPanel).not.toContainText('openai')

    const recordsRequest = page.waitForRequest(request => new URL(request.url()).pathname === '/api/usage/records')
    await rankingPanel.getByRole('button', { name: '明细', exact: true }).first().click()
    expect(new URL((await recordsRequest).url()).searchParams.get('model')).toBe('gpt-6')
    await expect.poll(() => new URL(page.url()).pathname).toBe(recordsPath)
  }
})

test('request and account records use one card surface without nested table cards', async ({ page }) => {
  await mockLayoutApis(page)
  for (const [path, title] of [['/admin/records', '请求明细'], ['/account/records', '我的明细']] as const) {
    await page.goto(path)
    await expect(page.locator('[data-page-title]')).toHaveText(title)
    await expect(page.locator('[data-slot="table-body"] [data-slot="table-row"]')).toHaveCount(1)
    const panel = page.locator('.records-table-panel')
    await expect(panel).toHaveCSS('border-top-width', '1px')
    await expect(panel).toHaveCSS('padding-top', '0px')
    const table = panel.locator('.records-table')
    await expect(table).toHaveCSS('border-top-width', '0px')
    await expect(table).toHaveCSS('border-top-left-radius', '0px')
    await expect(table).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
    const footer = panel.locator('[data-slot="table-pagination-footer"]')
    await expect(footer).toHaveCSS('border-left-width', '0px')
    await expect(footer).toHaveCSS('border-bottom-left-radius', '0px')
    await expect(footer).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  }
  await page.screenshot({ path: 'test-results/usage-records-single-card.png', fullPage: true, animations: 'disabled' })

  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.locator('[data-page-title]')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  await page.screenshot({ path: 'test-results/usage-records-single-card-mobile.png', fullPage: true, animations: 'disabled' })
})
