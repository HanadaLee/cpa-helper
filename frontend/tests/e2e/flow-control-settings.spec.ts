import { expect, test } from '@playwright/test'
import { parse } from 'yaml'

const initialConfig = `config-version: 8
server:
  host: ''
  port: 18316
access:
  api-keys: []
flow-control:
  version: 3
  enabled: false
  observation:
    realtime: false
    resources: false
    interval-ms: 2000
    max-observers: 4
  queue:
    max-waiting: 0
    max-waiting-per-key: 0
    max-wait-ms: 0
    max-bytes: 0
  max-buckets: 10000
  max-history: 200000
  custom-note: keep-me
  rules: []
plugins:
  enabled: false
  configs:
    untouched: true
`

function flowStatus(content: string) {
  const parsed = parse(content) as Record<string, unknown>
  const policy = parsed['flow-control'] as Record<string, unknown>
  return {
    'schema-version': 3,
    supported: true,
    'configured-enabled': policy.enabled === true,
    'configured-policy': policy,
    'configuration-error': false,
    'configuration-failure': null,
    policy,
    state: { enabled: policy.enabled === true, 'active-requests': 2, 'active-attempts': 1, waiting: 0 },
    keys: [{ ref: 'a'.repeat(64), label: 'API Key 1' }],
    accounts: [{ ref: 'b'.repeat(64), label: 'codex-a.json', provider: 'codex' }],
    models: ['gpt-6'],
    'model-options': [{ ref: 'codex::gpt-6', provider: 'codex', model: 'gpt-6', aliases: [], accounts: [] }],
    features: ['resolved-model-options'],
    'legacy-policy': false,
  }
}

test('flow control settings edit rules and merge only the flow-control key', async ({ page }) => {
  let content = initialConfig
  const writes: Array<Record<string, unknown>> = []
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-11-13T00:00:00+08:00', is_admin: true, cas_bound: false, can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/settings') return route.fulfill({ json: {
      cliaproxy_url: 'http://127.0.0.1:8317', management_key: 'synthetic-key', model_request_url: '', model_request_extra_endpoints: [],
      cpamc_url: '/cpamc', brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
      collector_enabled: false, batch_size: 100, poll_interval_seconds: 2, retry_interval_seconds: 10, usage_detail_retention_days: 90,
      new_user_quota_unlimited: false, new_user_quota_daily_usd: 0, new_user_quota_weekly_usd: 0,
    } })
    if (path === '/api/settings/cpa-config') {
      if (route.request().method() === 'PUT') {
        const payload = route.request().postDataJSON() as { content: string }
        writes.push(payload)
        content = payload.content
        return route.fulfill({ json: { content, api_version: 8, revision: `"${'b'.repeat(64)}"` } })
      }
      return route.fulfill({ json: { content, api_version: 8, revision: `"${'a'.repeat(64)}"` } })
    }
    if (path === '/api/settings/cpa-flow-control') return route.fulfill({ json: flowStatus(content) })
    if (path === '/api/settings/cpa-flow-control/migration-preview') return route.fulfill({ json: { ready: false, issues: [] } })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '流控配置', exact: true }).click()
  await expect(page.getByText('CPA 流控配置', { exact: true })).toBeVisible()
  await expect(page.getByRole('switch', { name: '启用流控执行', exact: true })).not.toBeChecked()

  await page.getByRole('switch', { name: '启用流控执行', exact: true }).click()
  await page.getByRole('button', { name: '添加规则', exact: true }).click()
  const rule = page.locator('.flow-rule')
  await expect(rule).toHaveCount(1)
  await rule.getByLabel('规则 ID', { exact: true }).fill('caller-limit')
  await rule.getByLabel('名称', { exact: true }).fill('限制并发')
  await rule.getByLabel('最大并发', { exact: true }).fill('2')
  await rule.getByRole('button', { name: '添加窗口', exact: true }).click()
  await rule.getByLabel('请求数', { exact: true }).fill('10')
  await rule.getByLabel('周期（毫秒）', { exact: true }).fill('60000')

  const savedRequest = page.waitForRequest(request => new URL(request.url()).pathname === '/api/settings/cpa-config' && request.method() === 'PUT')
  await page.getByRole('button', { name: '保存流控配置', exact: true }).click()
  await savedRequest
  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0]!.content as string) as Record<string, unknown>
  const flow = saved['flow-control'] as Record<string, unknown>
  expect(flow.enabled).toBe(true)
  expect(flow['custom-note']).toBe('keep-me')
  const rules = flow.rules as Array<Record<string, unknown>>
  expect(rules).toHaveLength(1)
  expect(rules[0]?.id).toBe('caller-limit')
  expect(rules[0]?.['max-concurrent']).toBe(2)
  expect(rules[0]?.windows).toEqual([{ requests: 10, 'period-ms': 60000 }])
  expect(saved.plugins).toEqual({ enabled: false, configs: { untouched: true } })
  expect(saved['config-version']).toBe(8)
  await expect(page.getByText('CPA 流控配置已保存', { exact: true })).toBeVisible()
})

test('unsupported CPA hides write controls in flow control settings', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-11-13T00:00:00+08:00', is_admin: true, cas_bound: false, can_change_password: true, must_change_password: false, can_view_account_status: true, can_view_usage_history: true } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/settings') return route.fulfill({ json: {
      cliaproxy_url: 'http://127.0.0.1:8317', management_key: 'synthetic-key', model_request_url: '', model_request_extra_endpoints: [],
      cpamc_url: '/cpamc', brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
      collector_enabled: false, batch_size: 100, poll_interval_seconds: 2, retry_interval_seconds: 10, usage_detail_retention_days: 90,
      new_user_quota_unlimited: false, new_user_quota_daily_usd: 0, new_user_quota_weekly_usd: 0,
    } })
    if (path === '/api/settings/cpa-config') return route.fulfill({ json: { content: initialConfig, api_version: 8, revision: `"${'a'.repeat(64)}"` } })
    if (path === '/api/settings/cpa-flow-control') return route.fulfill({ json: { 'schema-version': 0, supported: false, unavailable: true, 'legacy-policy': false } })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '流控配置', exact: true }).click()
  await expect(page.getByText('当前 CPA 不支持流控配置', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '保存流控配置', exact: true })).toBeDisabled()
})
