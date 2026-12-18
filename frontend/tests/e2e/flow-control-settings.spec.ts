import { expect, test } from '@playwright/test'

const revision = `"${'a'.repeat(64)}"`
const initialPolicy = {
  version: 3,
  enabled: false,
  observation: {
    realtime: false,
    resources: false,
    'interval-ms': 2000,
    'max-observers': 4,
  },
  queue: {
    'max-waiting': 0,
    'max-waiting-per-key': 0,
    'max-wait-ms': 0,
    'max-bytes': 0,
  },
  'max-buckets': 10000,
  'max-history': 200000,
  'custom-note': 'keep-me',
  rules: [],
}

function flowStatus(policy: Record<string, unknown>) {
  return {
    'schema-version': 3,
    supported: true,
    'write-supported': true,
    policy_revision: revision,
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

test('flow control settings send only the isolated policy with its revision', async ({ page }) => {
  let policy = structuredClone(initialPolicy)
  const writes: Array<{ policy: Record<string, unknown>, revision: string }> = []
  let cpaConfigCalls = 0
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-11-13T00:00:00+08:00', is_admin: true, cas_bound: false, can_change_password: true, must_change_password: false, tags: [], permissions: ['*'], denied_permissions: [] } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/settings') return route.fulfill({ json: {
      cliaproxy_url: 'http://127.0.0.1:8317', management_key: 'synthetic-key', model_request_url: '', model_request_extra_endpoints: [],
      cpamc_url: '/cpamc', brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
      collector_enabled: false, batch_size: 100, poll_interval_seconds: 2, retry_interval_seconds: 10, usage_detail_retention_days: 90,
      new_user_quota_unlimited: false, new_user_quota_daily_usd: 0, new_user_quota_weekly_usd: 0,
    } })
    if (path === '/api/settings/cpa-config') {
      cpaConfigCalls += 1
      return route.fulfill({ status: 500, json: { error: 'flow control must not use the full CPA config endpoint' } })
    }
    if (path === '/api/settings/cpa-flow-control') {
      if (route.request().method() === 'PUT') {
        const payload = route.request().postDataJSON() as { policy: Record<string, unknown>, revision: string }
        writes.push(payload)
        policy = payload.policy
        return route.fulfill({ json: { saved: true } })
      }
      return route.fulfill({ json: flowStatus(policy) })
    }
    if (path === '/api/settings/cpa-flow-control/migration-preview') return route.fulfill({ json: { ready: false, issues: [] } })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/settings')
  await expect(page.getByText('访问配置', { exact: true })).toHaveCount(0)
  await expect(page.getByText('允许普通用户查看凭证状态', { exact: true })).toHaveCount(0)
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

  const savedRequest = page.waitForRequest(request => new URL(request.url()).pathname === '/api/settings/cpa-flow-control' && request.method() === 'PUT')
  await page.getByRole('button', { name: '保存流控配置', exact: true }).click()
  await savedRequest
  await expect.poll(() => writes.length).toBe(1)
  const saved = writes[0]!
  expect(saved.revision).toBe(revision)
  expect(saved.policy['custom-note']).toBe('keep-me')
  expect(saved.policy.enabled).toBe(true)
  const rules = saved.policy.rules as Array<Record<string, unknown>>
  expect(rules).toHaveLength(1)
  expect(rules[0]?.id).toBe('caller-limit')
  expect(rules[0]?.['max-concurrent']).toBe(2)
  expect(rules[0]?.windows).toEqual([{ requests: 10, 'period-ms': 60000 }])
  expect(cpaConfigCalls).toBe(0)
  await expect(page.getByText('CPA 流控配置已保存', { exact: true })).toBeVisible()
})

test('unsupported CPA hides write controls in flow control settings', async ({ page }) => {
  let cpaConfigCalls = 0
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: { id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-11-13T00:00:00+08:00', is_admin: true, cas_bound: false, can_change_password: true, must_change_password: false, tags: [], permissions: ['*'], denied_permissions: [] } })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/settings') return route.fulfill({ json: {
      cliaproxy_url: 'http://127.0.0.1:8317', management_key: 'synthetic-key', model_request_url: '', model_request_extra_endpoints: [],
      cpamc_url: '/cpamc', brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
      collector_enabled: false, batch_size: 100, poll_interval_seconds: 2, retry_interval_seconds: 10, usage_detail_retention_days: 90,
      new_user_quota_unlimited: false, new_user_quota_daily_usd: 0, new_user_quota_weekly_usd: 0,
    } })
    if (path === '/api/settings/cpa-config') {
      cpaConfigCalls += 1
      return route.fulfill({ json: {} })
    }
    if (path === '/api/settings/cpa-flow-control') return route.fulfill({ json: { 'schema-version': 0, supported: false, unavailable: true, 'legacy-policy': false, 'write-supported': false } })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '流控配置', exact: true }).click()
  await expect(page.getByText('当前 CPA 不支持流控配置', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '保存流控配置', exact: true })).toBeDisabled()
  expect(cpaConfigCalls).toBe(0)
})

test('flow control managers do not call system settings or full CPA config APIs', async ({ page }) => {
  const permissions = ['cpa.flow_control.manage']
  const user = {
    id: 3, username: 'flow-operator', nickname: 'Flow Operator', email: '', avatar: '',
    created_at: '2026-12-17T00:00:00+08:00', is_admin: false, cas_bound: false, oidc_bound: false,
    can_change_password: true, must_change_password: false,
    tags: [{ id: 9, name: '流控管理员', description: '', system_key: '', is_system: false }],
    permissions, denied_permissions: [],
  }
  let systemSettingsCalls = 0
  let cpaConfigCalls = 0
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: user })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/settings') {
      systemSettingsCalls += 1
      return route.fulfill({ status: 403, json: { error: 'forbidden' } })
    }
    if (path === '/api/settings/cpa-config') {
      cpaConfigCalls += 1
      return route.fulfill({ status: 403, json: { error: 'forbidden' } })
    }
    if (path === '/api/settings/cpa-flow-control') return route.fulfill({ json: flowStatus(initialPolicy) })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/settings')
  await expect(page.getByRole('tab', { name: '流控配置', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '保存流控配置', exact: true })).toBeEnabled()
  expect(systemSettingsCalls).toBe(0)
  expect(cpaConfigCalls).toBe(0)
})
