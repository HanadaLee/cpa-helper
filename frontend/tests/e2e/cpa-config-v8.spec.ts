import { expect, test, type Page } from '@playwright/test'
import { parse } from 'yaml'
import { cpaConfigFields, cpaConfigSections } from '../../src/features/settings/components/cpaConfigFields'
import { cpaConfigPath } from '../../src/features/settings/components/cpaConfigPaths'
import { setTime } from './helpers/date-time'

const nativeYAML = `# retained comment
config-version: 8
server: {host: '', port: 18316}
access: {api-keys: []}
api-keys:
  codex:
    - name: production
      base-url: https://example.invalid/v1
      keys: [{api-key: upstream-secret, request-retry: null}]
observability: {logs: {debug: false}, usage: {usage-statistics-enabled: true}}
routing: {retry: {request-retry: 0}}
plugins: {enabled: false, configs: {custom: {untouched: true}}}
`

const nativeYAML0215 = `config-version: 8
server:
  host: ''
  port: 18316
  kv-store: {disabled: false, path: '', sync-mode: batch, sync-interval: 10s, ttl-refresh-threshold: 0.25}
access: {api-keys: []}
api-keys: {codex: []}
client: {codex: {compaction: {prompt-profile: legacy, summary-prompt: 'Keep the task state.'}}}
oauth:
  providers:
    google-ultra: {client-id: synthetic-client-id, client-secret: synthetic-client-secret, client-version: '1.2.3'}
upstream:
  meta: {connection-pool: {enabled: false, idle-conn-timeout: 60s, max-idle-conns-per-host: 2}}
  claude: {upstream-request-compression: true, cloak: {caller-system-as-reminder: true}}
observability: {logs: {debug: false}, usage: {usage-statistics-enabled: true}}
plugins:
  enabled: true
  dir: /opt/cpa-pat-plugins
  configs:
    cpa-provider-qoder: {enabled: true, permissions: {auth-read: true}}
    custom: {untouched: true}
`

const nativeYAML0218 = `config-version: 8
server: {host: '', port: 18316}
access: {api-keys: []}
api-keys: {codex: []}
routing: {cooldown: {status-code: 429, save-cooldown-status: true}}
multimedia: {codex-video: false}
client:
  codex:
    compaction: {prompt-profile: legacy}
    extra-user-agents: [legacy-client]
plugins: {enabled: true}
`

async function mockConfig(page: Page, version = 8, fail = false, initialContent?: string, language = 'zh') {
  let content = initialContent ?? (version === 8 ? nativeYAML : 'host: ""\nport: 18316\napi-keys: [legacy-client]\n')
  const writes: { content: string, api_version: number, revision: string }[] = []
  await page.addInitScript(language => localStorage.setItem('cpa-helper-language', language), language)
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
    if (path === '/api/codex-keeper/settings') return route.fulfill({ json: {
      schedule_cron: '*/30 * * * *', quota_threshold: 100, usage_timeout_seconds: 30, cpa_timeout_seconds: 30, max_retries: 2,
      reset_credit_lead_minutes: 60, worker_threads: 8, conditional_refresh_interval_seconds: 30, account_refresh_cache_minutes: 10, dry_run: true,
      enable_credential_websockets: false, auto_start_daemon: false, priority_rules: [], cooldown_rules: [], next_run_times: [],
    } })
    if (path === '/api/settings/cpa-config') {
      if (route.request().method() === 'PUT') {
        writes.push(route.request().postDataJSON())
        if (fail) return route.fulfill({ status: 409, json: { detail: { message: 'CPA 配置已被修改，请重新加载并核对后再保存' } } })
        content = writes.at(-1)!.content
      }
      return route.fulfill({ json: { content, api_version: version, revision: version === 8 ? `"${(writes.length ? 'b' : 'a').repeat(64)}"` : '' } })
    }
    return route.fulfill({ json: {} })
  })
  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: language === 'zh' ? 'CPA 配置' : 'CPA Configuration', exact: true }).click()
  await expect(page.locator('#cpa-config-port')).toHaveValue('18316')
  return writes
}

const upstreamUsageRevision = `"${'a'.repeat(64)}"`
const upstreamConfigItems = [
  {
    'api-key': 'gemini-alpha-key', 'base-url': 'https://alpha.invalid/v1', prefix: 'alpha',
    models: [{ name: 'gemini-2.5-pro' }], _cpa_v8: { group: 0, key: 0 },
  },
  {
    'api-key': 'gemini-beta-key', 'base-url': 'https://beta.invalid/v1', prefix: 'beta',
    models: [], _cpa_v8: { group: 0, key: 1 },
  },
]
const baseUpstreamUsageRow = {
  records: 1203,
  failed_records: 7,
  input_tokens: 1_000_000,
  uncached_input_tokens: 800_000,
  output_tokens: 250_000,
  cached_tokens: 200_000,
  reasoning_tokens: 50_000,
  total_tokens: 1_250_000,
  cache_hit_rate: 200_000 / 1_000_000,
  success_rate: 1196 / 1203,
  average_tokens_per_request: 1_250_000 / 1203,
  base_cost_usd: 12.3456,
  unpriced_records: 2,
  ambiguous: false,
  trends: [
    { bucket: '2026-12-16 08:00', records: 600, failed_records: 3, total_tokens: 600_000, base_cost_usd: 5.1234 },
    { bucket: '2026-12-16 09:00', records: 603, failed_records: 4, total_tokens: 650_000, base_cost_usd: 7.2222 },
  ],
  models: [
    { model: 'gemini-2.5-pro', records: 1000, total_tokens: 1_000_000, base_cost_usd: 10.5, unpriced_records: 1 },
    { model: 'gemini-2.5-flash', records: 203, total_tokens: 250_000, base_cost_usd: 1.8456, unpriced_records: 1 },
  ],
}

function upstreamUsageRow(overrides: Partial<typeof baseUpstreamUsageRow> = {}) {
  return { ...baseUpstreamUsageRow, ...overrides }
}

const ambiguousUpstreamUsageRow = upstreamUsageRow({
  records: 0,
  failed_records: 0,
  input_tokens: 0,
  output_tokens: 0,
  cached_tokens: 0,
  reasoning_tokens: 0,
  total_tokens: 0,
  base_cost_usd: 0,
  unpriced_records: 0,
  ambiguous: true,
  trends: [],
  models: [],
})

function upstreamUsagePayload(
  url: URL,
  revision: string,
  rows: ReturnType<typeof upstreamUsageRow>[],
  partial = false,
) {
  return {
    revision,
    start: url.searchParams.get('start') ?? '',
    end: url.searchParams.get('end') ?? '',
    partial,
    sections: { 'gemini-api-key': rows },
  }
}

async function chooseConfigSection(page: Page, name: string) {
  await page.locator('.cpa-config-nav-item').filter({ hasText: name }).click()
}

async function openAdvancedConfig(page: Page, key: string) {
  const details = page.locator(`#cpa-config-field-${key} details`)
  if (await details.count()) {
    const input = page.locator(`#cpa-config-${key}`)
    if (!(await input.isVisible())) await details.locator('summary').click()
  }
  await expect(page.locator(`#cpa-config-${key}`)).toBeVisible()
}

async function replaceStringList(page: Page, key: string, values: string[]) {
  const field = page.locator(`#cpa-config-field-${key}`)
  for (const remove of await field.locator('.cpa-list-remove').all()) await remove.click()
  for (const value of values) {
    await field.getByRole('button', { name: '添加一项', exact: true }).click()
    await field.locator('input').last().fill(value)
  }
}

test('Core usage detail cap round-trips without changing the collection queue', async ({ page }) => {
  const writes = await mockConfig(page, 8, false, nativeYAML.replace('usage-statistics-enabled: true', 'usage-statistics-enabled: true, redis-usage-queue-retention-seconds: 180'))
  await chooseConfigSection(page, '用量明细')
  const cap = page.getByLabel('内存用量明细上限（条）')
  const save = page.getByRole('button', { name: '保存设置', exact: true })
  await cap.fill('-1'); await save.click()
  await expect(page.getByText('内存用量明细上限不能为负数').first()).toBeVisible()
  expect(writes).toHaveLength(0)
  for (const [i, value] of [10000, 0].entries()) {
    await cap.fill(String(value)); await save.click()
    await expect.poll(() => writes.length).toBe(i + 1)
    expect(parse(writes[i].content).observability.usage).toEqual({ 'usage-statistics-enabled': true, 'redis-usage-queue-retention-seconds': 180, 'usage-detail-max-records': value })
  }
})

test('upstream credit countdown loads and saves in credential inspection settings', async ({ page }) => {
  await mockConfig(page)
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()
  const lead = page.getByLabel('到期前自动使用（分钟）')
  await expect(lead).toHaveValue('60')
  await lead.fill('15')
  const save = page.waitForRequest(req => new URL(req.url()).pathname === '/api/codex-keeper/settings' && req.method() === 'PUT')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  expect((await save).postDataJSON().reset_credit_lead_minutes).toBe(15)
})

test('credential cooldown rules support templates, reordering and account-level payloads', async ({ page }) => {
  await mockConfig(page)
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()
  await page.getByRole('button', { name: /529.*过载/ }).click()
  await page.getByRole('button', { name: /503.*维护/ }).click()
  const cards = page.getByTestId('cooldown-rule-card')
  await expect(cards).toHaveCount(2)
  await expect(cards.nth(0).getByLabel('错误码')).toHaveValue('529')
  await expect(cards.nth(0).getByLabel('持续时间（分钟）')).toHaveValue('30')
  await expect(cards.nth(0).getByLabel('关键词')).toHaveValue('overloaded, unavailable, capacity')
  await cards.nth(1).getByRole('button', { name: '上移规则 #2' }).click()
  await expect(cards.nth(0).getByLabel('错误码')).toHaveValue('503')
  await expect(cards.nth(1).getByLabel('错误码')).toHaveValue('529')

  const save = page.waitForRequest(request => new URL(request.url()).pathname === '/api/codex-keeper/settings' && request.method() === 'PUT')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  const payload = (await save).postDataJSON()
  expect(payload.cooldown_rules).toEqual([
    {
      status_code: 503,
      keywords: ['unavailable', 'maintenance', 'overloaded'],
      duration_minutes: 30,
      description: '服务不可用 - 暂停 30 分钟',
    },
    {
      status_code: 529,
      keywords: ['overloaded', 'unavailable', 'capacity'],
      duration_minutes: 30,
      description: '上游过载 - 暂停 30 分钟',
    },
  ])
})

test('Core 0.2 advanced settings preserve structured configuration and reject non-object policies', async ({ page }) => {
  const content = nativeYAML.replace('server: {host: \'\', port: 18316}', 'server: {host: \'\', port: 18316, response-compression: {enabled: true, future-option: keep}}')
  const writes = await mockConfig(page, 8, false, content)
  await chooseConfigSection(page, 'KV 与响应压缩')
  await page.locator('#cpa-config-kv-path').fill('/data/core-kv.db')
  await openAdvancedConfig(page, 'response-compression')
  await page.locator('#cpa-config-response-compression').fill('[invalid-object]')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  expect(writes).toHaveLength(0)
  await page.locator('#cpa-config-response-compression').fill('enabled: true\nfuture-option: keep\nmin-bytes: 512')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0].content)
  expect(saved.server['kv-store'].path).toBe('/data/core-kv.db')
  expect(saved.server['response-compression']).toEqual({ enabled: true, 'future-option': 'keep', 'min-bytes': 512 })
  expect(saved.plugins).toEqual(parse(nativeYAML).plugins)
  expect(saved['api-keys']).toEqual(parse(nativeYAML)['api-keys'])
})

test('Core 0.2.10 preserves deny-all rules, auto model order and replacement rules', async ({ page }) => {
  const writes = await mockConfig(page)
  await chooseConfigSection(page, '资源授权')
  await openAdvancedConfig(page, 'resource-allowlists')
  const allow = page.locator('#cpa-config-resource-allowlists')
  await allow.fill('models: {private: []}')
  await chooseConfigSection(page, '自动选模与冷却状态')
  await replaceStringList(page, 'auto-model-candidates', ['second', 'first'])
  await chooseConfigSection(page, '高级请求处理')
  await openAdvancedConfig(page, 'payload-replace')
  await page.locator('#cpa-config-payload-replace').fill('- {models: [{name: "*"}], target: {role: user, all: true}, replacements: [{old: new}]}')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0].content)
  expect(saved.access).toEqual({ 'api-keys': [], 'resource-allowlists': { models: {private: []} } })
  expect(saved.routing['auto-model']).toEqual({ candidates: ['second', 'first'] })
  expect(saved.requests.payload.replace[0].replacements).toEqual([{old: 'new'}])
  expect(saved.oauth).toBeUndefined()
  expect(saved['api-keys']).toEqual(parse(nativeYAML)['api-keys'])
})

test('legacy Core does not expose native V8 advanced settings', async ({ page }) => {
  await mockConfig(page, 0)
  await expect(page.locator('.cpa-config-nav-item').filter({ hasText: '用量明细' })).toHaveCount(0)
  await expect(page.locator('.cpa-config-nav-item').filter({ hasText: 'KV 与响应压缩' })).toHaveCount(0)
})

test('V8 visual settings keep provider groups separate from client keys and preserve unknown fields', async ({ page }) => {
  const writes = await mockConfig(page)
  await chooseConfigSection(page, '客户端与认证')
  await page.locator('#cpa-config-api-keys-editor').getByRole('button', { name: '添加密钥', exact: true }).click()
  await page.locator('#cpa-config-api-keys').fill('new-client')
  await chooseConfigSection(page, '服务监听')
  await page.locator('#cpa-config-port').fill('18320')
  await chooseConfigSection(page, '重试与冷却')
  await expect(page.locator('#cpa-config-request-retry')).toHaveValue('0')
  await chooseConfigSection(page, '兼容入口与签名')
  await expect(page.getByText('启用 Gemini CLI 入口', { exact: true })).toHaveCount(0)
  await chooseConfigSection(page, '日志与调试')
  await page.locator('.cpa-config-switch').filter({ hasText: '调试模式' }).getByRole('switch').click()
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0].content)
  expect(writes[0]).toMatchObject({ api_version: 8, revision: `"${'a'.repeat(64)}"` })
  expect(saved.server.port).toBe(18320)
  expect(saved.access['api-keys']).toEqual(['new-client'])
  expect(saved['api-keys']).toEqual(parse(nativeYAML)['api-keys'])
  expect(saved.plugins).toEqual(parse(nativeYAML).plugins)
  expect(saved.observability.logs.debug).toBe(true)
  expect(saved).not.toHaveProperty('port')
  expect(saved).not.toHaveProperty('debug')
  expect(writes[0].content).toContain('# retained comment')
  await page.screenshot({ path: 'test-results/cpa-config-v8.png', fullPage: true })
})

test('V8 conflict keeps the draft and never replaces its revision automatically', async ({ page }) => {
  const writes = await mockConfig(page, 8, true)
  await page.locator('#cpa-config-port').fill('18320')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect(page.getByText('CPA 配置已被修改，请重新加载并核对后再保存', { exact: true })).toBeVisible()
  await expect(page.locator('#cpa-config-port')).toHaveValue('18320')
  await expect(page.getByText('未保存', { exact: true })).toBeVisible()
  expect(writes).toHaveLength(1)
  expect(writes[0].revision).toBe(`"${'a'.repeat(64)}"`)
})

test('legacy Core keeps its original field paths during staged upgrades', async ({ page }) => {
  const writes = await mockConfig(page, 0)
  await chooseConfigSection(page, '客户端与认证')
  await expect(page.locator('#cpa-config-api-keys')).toHaveValue('legacy-client')
  await chooseConfigSection(page, '服务监听')
  await page.locator('#cpa-config-port').fill('18320')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0].content)
  expect(saved.port).toBe(18320)
  expect(saved['api-keys']).toEqual(['legacy-client'])
  expect(saved).not.toHaveProperty('server')
})

test('V8 configuration path mapping separates shared Codex, OAuth headers and payload', () => {
  for (const [key, expected] of Object.entries({
    'codex-identity-confuse': 'upstream.codex.identity-confuse',
    'codex-retry-action': 'upstream.codex.abnormal-reasoning-retry.action',
    'codex-user-agent': 'oauth.providers.codex.header-defaults.user-agent',
    'claude-user-agent': 'upstream.claude.header-defaults.user-agent',
    'quota-antigravity': 'oauth.providers.antigravity.antigravity-credits',
    'payload-override': 'requests.payload.override',
    'api-keys': 'access.api-keys',
    'max-request-body-bytes': 'server.max-request-body-bytes',
    'cooldown-status-code': 'routing.cooldown.status-code',
    'codex-video': 'multimedia.codex-video',
    'codex-extra-user-agents': 'client.codex.extra-user-agents',
    'github-token': 'server.github-token',
    'tls-handshake-timeout-seconds': 'requests.tls-handshake-timeout-seconds',
    'rm-secret-key': 'management.secret-key',
    'plugin-dir': 'plugins.dir',
    'plugin-configs': 'plugins.configs',
    'codex-compaction': 'client.codex.compaction',
    'kv-sync-mode': 'server.kv-store.sync-mode',
    'google-ultra-client-id': 'oauth.providers.google-ultra.client-id',
    'meta-connection-pool': 'upstream.meta.connection-pool',
    'claude-upstream-compression': 'upstream.claude.upstream-request-compression',
    'claude-caller-reminder': 'upstream.claude.cloak.caller-system-as-reminder',
    'claude-cloak-cache-ttl': 'upstream.claude.cloak.cache-ttl',
    'codex-cache-affinity-strategy': 'upstream.codex.cache-affinity.strategy',
    'codex-outbound-transport': 'upstream.codex.outbound.transport',
    'codex-outbound-websocket-threshold-bytes': 'upstream.codex.outbound.websocket-threshold-bytes',
    'antigravity-sensitive-words': 'oauth.providers.antigravity.sensitive-words',
    'devin-sensitive-words': 'oauth.providers.devin.sensitive-words',
    'models-catalog': 'models.catalog',
  })) {
    const field = cpaConfigFields.find(item => item.key === key)!
    expect(cpaConfigPath(field, 8).join('.')).toBe(expected)
    expect(cpaConfigPath(field, 0)).toEqual(field.path)
  }
})

test('CPA settings navigation assigns every visual field exactly once', () => {
  const assigned = cpaConfigSections.flatMap(section => section.fields.map(field => field.key))
  expect(new Set(assigned).size).toBe(assigned.length)
  expect(new Set(assigned)).toEqual(new Set(cpaConfigFields.map(field => field.key)))
})

test('CPA settings search jumps across grouped pages and writes new CPAMC-aligned fields', async ({ page }) => {
  const writes = await mockConfig(page, 8)
  const search = page.getByLabel('搜索 CPA 设置项', { exact: true })
  await search.fill('最大请求体')
  await expect(page.locator('#cpa-config-max-request-body-bytes')).toBeVisible()
  await page.locator('#cpa-config-max-request-body-bytes').fill('1048576')

  await search.fill('出站传输方式')
  await expect(page.locator('#cpa-config-codex-outbound-transport')).toBeVisible()
  await page.locator('#cpa-config-codex-outbound-transport').click()
  await page.getByRole('option', { name: 'WebSocket', exact: true }).click()
  await page.getByRole('button', { name: '保存设置', exact: true }).click()

  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0].content)
  expect(saved.server['max-request-body-bytes']).toBe(1048576)
  expect(saved.upstream.codex.outbound.transport).toBe('websocket')
})

test('Core 0.2.15 settings round-trip typed compaction, KV, plugin and provider values', async ({ page }) => {
  const writes = await mockConfig(page, 8, false, nativeYAML0215)
  await chooseConfigSection(page, '插件运行时')
  await page.locator('#cpa-config-plugin-dir').fill('/opt/cpa-pat-plugins-test')
  await chooseConfigSection(page, 'Codex 客户端与出站')
  await openAdvancedConfig(page, 'codex-compaction')
  await expect(page.locator('#cpa-config-codex-compaction')).toHaveValue(/prompt-profile: legacy/)
  await chooseConfigSection(page, 'OAuth 客户端')
  await expect(page.locator('#cpa-config-google-ultra-client-secret')).toHaveValue('synthetic-client-secret')
  await page.locator('#cpa-config-google-ultra-client-version').fill('1.2.4')
  await chooseConfigSection(page, '其他上游策略')
  await openAdvancedConfig(page, 'meta-connection-pool')
  await expect(page.locator('#cpa-config-meta-connection-pool')).toHaveValue(/enabled: false/)
  await chooseConfigSection(page, 'KV 与响应压缩')
  await expect(page.locator('#cpa-config-kv-sync-mode')).toContainText('批量同步')
  await expect(page.locator('#cpa-config-kv-sync-interval')).toHaveValue('10s')
  await page.locator('#cpa-config-kv-ttl-refresh-threshold').fill('1')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect(page.getByText('KV 刷新阈值必须大于等于 0 且小于 1', { exact: true })).toBeVisible()
  expect(writes).toHaveLength(0)
  await page.locator('#cpa-config-kv-ttl-refresh-threshold').fill('0.5')
  await page.locator('#cpa-config-kv-sync-mode').click()
  await page.getByRole('option', { name: '定时同步（可能丢失近期写入）', exact: true }).click()
  await page.locator('#cpa-config-kv-sync-interval').fill('15s')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0].content)
  expect(saved.plugins).toMatchObject({
    enabled: true,
    dir: '/opt/cpa-pat-plugins-test',
    configs: {
      'cpa-provider-qoder': { enabled: true, permissions: { 'auth-read': true } },
      custom: { untouched: true },
    },
  })
  expect(saved.server['kv-store']).toMatchObject({ 'sync-mode': 'periodic', 'sync-interval': '15s', 'ttl-refresh-threshold': 0.5 })
  expect(saved.oauth.providers['google-ultra']).toMatchObject({ 'client-id': 'synthetic-client-id', 'client-secret': 'synthetic-client-secret', 'client-version': '1.2.4' })
  expect(saved.client.codex.compaction).toEqual({ 'prompt-profile': 'legacy', 'summary-prompt': 'Keep the task state.' })
  expect(saved.upstream.meta['connection-pool']).toMatchObject({ enabled: false, 'max-idle-conns-per-host': 2 })
  expect(saved.upstream.claude).toMatchObject({ 'upstream-request-compression': true, cloak: { 'caller-system-as-reminder': true } })
})

test('Core 0.2.18 settings round-trip cooldown response, Codex video and extra clients', async ({ page }) => {
  const writes = await mockConfig(page, 8, false, nativeYAML0218)

  await chooseConfigSection(page, '自动选模与冷却状态')
  await expect(page.locator('#cpa-config-cooldown-status-code')).toHaveValue('429')
  await page.locator('#cpa-config-cooldown-status-code').fill('529')

  await chooseConfigSection(page, 'Codex 客户端与出站')
  const videoSwitch = page.locator('.cpa-config-switch').filter({ hasText: 'Codex 视频读取' }).getByRole('switch')
  await expect(videoSwitch).toHaveAttribute('data-state', 'unchecked')
  await videoSwitch.click()
  await replaceStringList(page, 'codex-extra-user-agents', ['orca_desktop', 'T3 Code/'])

  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  const saved = parse(writes[0].content)
  expect(saved.routing.cooldown).toMatchObject({ 'status-code': 529, 'save-cooldown-status': true })
  expect(saved.multimedia['codex-video']).toBe(true)
  expect(saved.client.codex).toMatchObject({
    compaction: { 'prompt-profile': 'legacy' },
    'extra-user-agents': ['orca_desktop', 'T3 Code/'],
  })
  expect(saved.plugins.enabled).toBe(true)
})

test('upstream display names and notes stay local, searchable and clearable', async ({ page }) => {
  await mockConfig(page)
  const revision = upstreamUsageRevision
  const labels: Record<string, { display_name: string, remark: string }> = {}
  const writes: string[] = []
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: {
      'codex-api-key': [{ 'api-key': 'synthetic-key', 'base-url': 'https://example.invalid', _helper: labels.codex }],
      'openai-compatibility': [{ name: 'wire-name', 'base-url': 'https://example.invalid', 'api-key-entries': [{ 'api-key': 'a' }], _helper: labels.openai }],
    }, api_version: 8, revision,
  } }))
  await page.route(url => /^\/api\/upstreams\/(codex-api-key|openai-compatibility)$/.test(url.pathname), async route => {
    const req = route.request()
    const id = req.url().includes('codex-api-key') ? 'codex' : 'openai'
    const data = req.postDataJSON()
    writes.push(req.method())
    expect(data).toEqual({ revision, index: 0, previous: labels[id] ?? { display_name: '', remark: '' }, value: expect.any(Object) })
    labels[id] = data.value
    return route.fulfill({ json: data.value })
  })
  await page.goto('/admin/upstreams')
  const editor = page.locator('[data-slot="sheet-content"]')
  const open = async (name: string) => {
    await page.getByRole('button', { name: `打开 ${name} 的操作菜单`, exact: true }).click()
    await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  }
  const save = async () => {
    await editor.getByRole('button', { name: '保存', exact: true }).click()
    await expect(editor).toBeHidden()
  }
  await open('配置 #1')
  await editor.locator('#upstream-display-name').fill(' 自定义 Codex ')
  await editor.locator('#upstream-remark').fill('第一行\n备用渠道')
  await save()
  await expect(page.getByRole('button', { name: '打开 自定义 Codex 的操作菜单' })).toBeVisible()
  await page.reload()
  const search = page.getByPlaceholder('搜索名称、备注、密钥或地址')
  await search.fill('备用渠道')
  await expect(page.locator('.upstream-workbench tbody tr')).toHaveCount(1)
  await open('自定义 Codex')
  await expect(editor.locator('#upstream-remark')).toHaveValue('第一行\n备用渠道')
  await editor.locator('#upstream-display-name').clear()
  await editor.locator('#upstream-remark').clear()
  await save()
  await search.clear()
  await expect(page.getByRole('button', { name: '打开 配置 #1 的操作菜单' })).toBeVisible()
  await open('wire-name')
  await editor.locator('#upstream-display-name').fill('北京')
  await expect(editor.locator('#upstream-name')).toHaveValue('wire-name')
  await save()
  await expect(page.getByRole('button', { name: '打开 北京 的操作菜单' })).toBeVisible()
  expect(writes).toEqual(['PATCH', 'PATCH', 'PATCH'])
})

test('new Codex upstream accepts a display name and notes without a routing prefix', async ({ page }) => {
  await mockConfig(page)
  const items: Record<string, unknown>[] = []
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'codex-api-key': items }, api_version: 8, revision: upstreamUsageRevision,
  } }))
  await page.route('**/api/upstreams/codex-api-key', route => {
    const row = route.request().postDataJSON().items[0]
    expect(row._helper_edit).toEqual({ display_name: '主渠道', remark: '自建节点' })
    expect(row).not.toHaveProperty('name')
    expect(row).not.toHaveProperty('prefix')
    items.push({ ...row, _helper: row._helper_edit })
    return route.fulfill({ json: { status: 'updated' } })
  })
  await page.goto('/admin/upstreams')
  await page.getByRole('button', { name: '新建', exact: true }).click()
  await page.locator('.upstream-type-option').filter({ hasText: 'Codex' }).click()
  const editor = page.locator('[data-slot="sheet-content"]')
  await editor.locator('#upstream-display-name').fill('主渠道')
  await editor.locator('#upstream-remark').fill('自建节点')
  await editor.locator('#upstream-api-key').fill('synthetic-only')
  await editor.locator('#upstream-base-url').fill('https://example.invalid/v1')
  await editor.getByRole('button', { name: '创建', exact: true }).click()
  await expect(page.getByRole('button', { name: '打开 主渠道 的操作菜单' })).toBeVisible()
  await expect(page.locator('.upstream-remark')).toHaveText('自建节点')
})

test('V8 upstream editing preserves untouched empty overrides and refreshes the revision after saving', async ({ page }) => {
  await mockConfig(page)
  let revision = `"${'a'.repeat(64)}"`
  let items = [{ 'api-key': 'synthetic-key', 'base-url': 'https://example.invalid/v1', priority: 3, weight: 5,
    'credential-id': 'codex-team', websockets: false, 'http-to-websockets': false, 'disable-image-generation': 'chat',
    'disable-cooling': false, models: [], headers: {}, 'excluded-models': [],
    'connection-pool': { enabled: false, 'max-idle-conns-per-host': 2 },
    _cpa_v8: { group: 0, key: 0 },
  }]
  const writes: { items: typeof items, revision: string, api_version: number }[] = []
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'codex-api-key': items }, api_version: 8, revision,
  } }))
  await page.route('**/api/upstreams/codex-api-key', route => {
    writes.push(route.request().postDataJSON())
    items = writes.at(-1)!.items
    revision = `"${'b'.repeat(64)}"`
    return route.fulfill({ json: { status: 'updated' } })
  })
  await page.goto('/admin/upstreams')
  await page.getByRole('button', { name: '打开 配置 #1 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  const editor = page.locator('[data-slot="sheet-content"]')
  const keyInput = editor.locator('#upstream-api-key')
  await expect(keyInput).toHaveAttribute('type', 'text')
  await expect(keyInput).toHaveValue('synt···-key')
  await keyInput.focus()
  await expect(keyInput).toHaveAttribute('type', 'text')
  await expect(keyInput).toHaveValue('synthetic-key')
  await editor.locator('#upstream-priority').focus()
  await expect(keyInput).toHaveAttribute('type', 'text')
  await expect(keyInput).toHaveValue('synt···-key')
  await editor.locator('#upstream-priority').fill('8')
  const weight = editor.getByLabel('轮询权重', { exact: true })
  await expect(weight).toHaveValue('5')
  for (const invalid of ['1.5', '1000001']) {
    await weight.fill(invalid)
    await expect(weight).toHaveAttribute('aria-invalid', 'true')
    await editor.getByRole('button', { name: '保存', exact: true }).click()
    await expect(editor).toBeVisible()
    expect(writes).toHaveLength(0)
  }
  await weight.fill('0')
  await expect(editor.locator('#upstream-credential-id')).toHaveValue('codex-team')
  await editor.locator('#upstream-api-key').fill('synthetic-rotated')
  await expect(editor.locator('#upstream-http-to-websockets')).not.toBeChecked()
  await editor.locator('#upstream-http-to-websockets').click()
  await editor.locator('#upstream-disable-image-generation').click()
  await page.getByRole('option', { name: '仅禁用透传入口', exact: true }).click()
  expect(JSON.parse(await editor.locator('#upstream-connection-pool').inputValue())).toEqual({ enabled: false, 'max-idle-conns-per-host': 2 })
  await editor.getByRole('button', { name: '保存', exact: true }).click()
  await expect(editor).toBeHidden()
  expect(writes).toHaveLength(1)
  expect(writes[0]).toMatchObject({ api_version: 8, revision: `"${'a'.repeat(64)}"` })
  expect(writes[0].items[0]).toMatchObject({
    priority: 8, weight: 0, 'credential-id': 'codex-team', 'api-key': 'synthetic-rotated', websockets: false, 'http-to-websockets': true,
    'disable-image-generation': 'passthrough', 'disable-cooling': false, models: [], headers: {}, 'excluded-models': [],
    'connection-pool': { enabled: false, 'max-idle-conns-per-host': 2 },
    _cpa_v8: { group: 0, key: 0 },
  })
  await page.getByRole('switch', { name: '切换上游状态', exact: true }).click()
  await expect.poll(() => writes.length).toBe(2)
  expect(writes[1].revision).toBe(`"${'b'.repeat(64)}"`)
  expect(writes[1].items[0].weight).toBe(0)
  await page.getByRole('button', { name: '打开 配置 #1 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  await expect(weight).toHaveValue('0')
  await weight.clear()
  await editor.getByRole('button', { name: '保存', exact: true }).click()
  await expect(editor).toBeHidden()
  expect(writes[2].items[0]).not.toHaveProperty('weight')
})

test('OpenAI-compatible key rotation keeps sibling IDs and per-key policy', async ({ page }) => {
  await mockConfig(page)
  const group = { name: 'team', 'base-url': 'https://example.invalid/v1', _cpa_v8: { group: 0, key: -1 },
    'api-key-entries': [{ 'api-key': 'old-key', 'credential-id': 'team-1', weight: 2 }, { 'api-key': 'sibling', 'credential-id': 'team-2' }] }
  await page.route('**/api/upstreams', route => route.fulfill({ json: { sections: { 'openai-compatibility': [group] }, api_version: 8, revision: '"' + 'a'.repeat(64) + '"' } }))
  const writes: {items: typeof group[]}[] = []
  await page.route('**/api/upstreams/openai-compatibility', route => { writes.push(route.request().postDataJSON()); return route.fulfill({ json: { status: 'updated' } }) })
  await page.goto('/admin/upstreams')
  await page.getByRole('button', { name: '打开 team 的操作菜单' }).click()
  await page.getByRole('menuitem', { name: '编辑' }).click()
  await page.getByPlaceholder('API 密钥 #1', { exact: true }).fill('new-key')
  await expect(page.getByLabel('轮询权重 #1', { exact: true })).toHaveValue('2')
  await expect(page.getByLabel('轮询权重 #2', { exact: true })).toHaveValue('')
  await page.getByLabel('上游凭证 ID #2', { exact: true }).fill('team-renamed')
  await page.locator('[data-slot="sheet-content"]').getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  expect(writes[0].items[0]['api-key-entries']).toEqual([{ 'api-key': 'new-key', 'credential-id': 'team-1', weight: 2 }, { 'api-key': 'sibling', 'credential-id': 'team-renamed' }])
})

test('OpenAI-compatible routing weights are per key and preserve sibling policies', async ({ page }) => {
  await mockConfig(page)
  const group = { name: 'relay', 'base-url': 'https://relay.invalid/v1', priority: 3, _cpa_v8: { group: 0, key: -1 },
    'api-key-entries': [
      { 'api-key': 'first', weight: 10, 'credential-id': 'one', 'proxy-url': 'direct' },
      { 'api-key': 'second', weight: 5, 'credential-id': 'two', 'proxy-url': null },
      { 'api-key': 'third', 'credential-id': 'three', 'request-retry': 0 },
    ] }
  const writes: { items: typeof group[] }[] = []
  await page.route('**/api/upstreams', route => route.fulfill({ json: { sections: { 'openai-compatibility': [group] }, api_version: 8, revision: '"' + 'a'.repeat(64) + '"' } }))
  await page.route('**/api/upstreams/openai-compatibility', route => {
    writes.push(route.request().postDataJSON())
    return route.fulfill({ json: { status: 'updated' } })
  })
  await page.goto('/admin/upstreams')
  await page.getByRole('button', { name: '打开 relay 的操作菜单' }).click()
  await page.getByRole('menuitem', { name: '详情', exact: true }).click()
  const editor = page.locator('[data-slot="sheet-content"]')
  await expect(editor.getByText('#1: 10 · #2: 5 · #3: 1')).toBeVisible()
  await editor.getByRole('button', { name: '编辑', exact: true }).click()
  await expect(editor.locator('#upstream-weight')).toHaveCount(0)
  await editor.getByLabel('轮询权重 #1', { exact: true }).clear()
  await editor.getByLabel('轮询权重 #2', { exact: true }).fill('0')
  await editor.getByRole('button', { name: '添加密钥' }).click()
  await editor.getByPlaceholder('API 密钥 #4').fill('fourth')
  await editor.getByLabel('轮询权重 #4', { exact: true }).fill('1000000')
  await editor.getByRole('button', { name: '保存', exact: true }).click()
  await expect(editor).toBeHidden()
  expect(writes[0].items[0]).not.toHaveProperty('weight')
  expect(writes[0].items[0]['api-key-entries']).toEqual([
    { 'api-key': 'first', 'credential-id': 'one', 'proxy-url': 'direct' },
    { 'api-key': 'second', weight: 0, 'credential-id': 'two', 'proxy-url': null },
    group['api-key-entries'][2],
    { 'api-key': 'fourth', weight: 1000000 },
  ])
})

test('upstream editor and resource tag management share regular tags bidirectionally', async ({ page }) => {
  await mockConfig(page)
  const sync = { last_success_at: null, last_error: '', updated_at: null }
  const reference = (key: string) => ({ credential_id: key, fingerprint: key === 'legacy-a' ? 'fp-legacy' : `fp-${key}`, key })
  let resourceTags = [
    { id: 12, name: 'Production', description: 'Production resources', created_at: '', updated_at: '', upstreams: [reference('legacy-a')], auth_files: ['fixture.json'], system_key: '', is_system: false },
    { id: 13, name: 'Staging', description: 'Staging resources', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: '', is_system: false },
    { id: 0, name: '所有凭证', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: 'all_credentials', is_system: true },
    { id: -1, name: '负 ID 内置标签', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: '', is_system: false },
    { id: 21, name: 'System key 标签', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: 'future_system', is_system: false },
    { id: 22, name: 'Future system 标签', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: '', is_system: true },
  ]
  const accessResources = {
    upstreams: [{
      section: 'codex-api-key', family: 'codex', group_index: 0, key_index: 0, group_name: 'team',
      credential_id: 'legacy-a', key: 'legacy-a', fingerprint: 'fp-legacy',
      base_url: 'https://upstream.example/v1', key_hint: 'synt••••-key', assignable: true,
    }],
    credentials: [], core_error: '', sync,
  }
  const tagWrites: Array<{ id: number; payload: { upstreams: string[]; auth_files: string[] } }> = []
  const events: string[] = []
  await page.route(url => url.pathname.startsWith('/api/access/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/access/resource-tags' && request.method() === 'GET') {
      return route.fulfill({ json: { items: resourceTags, sync } })
    }
    if (path === '/api/access/resources') return route.fulfill({ json: accessResources })
    if (path === '/api/access/user-tags') return route.fulfill({ json: { items: [], sync } })
    const scopedTagMatch = path.match(/^\/api\/access\/resource-tags\/(\d+)\/(upstreams|auth-files)$/)
    if (scopedTagMatch && request.method() === 'PUT') {
      const id = Number(scopedTagMatch[1])
      const scope = scopedTagMatch[2]
      const payload = request.postDataJSON() as Partial<{ upstreams: string[]; auth_files: string[] }>
      const current = resourceTags.find(tag => tag.id === id)
      if (!current) return route.fulfill({ status: 404, json: {} })
      const nextUpstreams = scope === 'upstreams' ? (payload.upstreams ?? []) : current.upstreams.map(ref => ref.key)
      const nextAuthFiles = scope === 'auth-files' ? (payload.auth_files ?? []) : current.auth_files
      tagWrites.push({ id, payload: { upstreams: nextUpstreams, auth_files: nextAuthFiles } })
      events.push(`tag:${id}`)
      resourceTags = resourceTags.map((tag) => tag.id === id
        ? { ...tag, upstreams: nextUpstreams.map(reference), auth_files: [...nextAuthFiles] }
        : tag)
      return route.fulfill({ json: { item: resourceTags.find((tag) => tag.id === id), sync } })
    }
    if (path.startsWith('/api/access/resource-tags/') && request.method() === 'PUT') {
      const id = Number(path.split('/').at(-1))
      const payload = request.postDataJSON() as { name: string; description: string; upstreams: string[]; auth_files: string[] }
      tagWrites.push({ id, payload: { upstreams: payload.upstreams, auth_files: payload.auth_files } })
      events.push(`tag:${id}`)
      resourceTags = resourceTags.map((tag) => tag.id === id
        ? { ...tag, ...payload, upstreams: payload.upstreams.map(reference), auth_files: [...payload.auth_files] }
        : tag)
      return route.fulfill({ json: { item: resourceTags.find((tag) => tag.id === id), sync } })
    }
    return route.fulfill({ json: {} })
  })

  let revision = upstreamUsageRevision
  let upstreamItems = [{
    'api-key': 'synthetic-key', 'base-url': 'https://upstream.example/v1', 'credential-id': 'legacy-a',
    priority: 3, _cpa_v8: { group: 0, key: 0 },
  }]
  const upstreamWrites: Array<{ items: typeof upstreamItems }> = []
  await page.route('**/api/upstreams', route => route.fulfill({
    json: { sections: { 'codex-api-key': upstreamItems }, api_version: 8, revision },
  }))
  await page.route('**/api/upstreams/codex-api-key', route => {
    const payload = route.request().postDataJSON() as { items: typeof upstreamItems }
    upstreamWrites.push(payload)
    upstreamItems = payload.items
    revision = `"${'b'.repeat(64)}"`
    events.push('upstream')
    return route.fulfill({ json: { status: 'updated' } })
  })
  await page.route('**/api/upstreams/usage**', route => route.fulfill({
    json: { revision, start: '', end: '', partial: false, sections: {} },
  }))

  await page.goto('/admin/upstreams')
  const row = page.locator('.upstream-workbench tbody tr').filter({ hasText: '配置 #1' })
  await expect(row).toContainText('Production')
  await page.getByRole('button', { name: '打开 配置 #1 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  const editor = page.locator('[data-slot="sheet-content"]')
  const picker = editor.getByTestId('upstream-resource-tags')
  await expect(picker).toBeVisible()
  await expect(picker).not.toContainText('所有凭证')
  await expect(picker).not.toContainText('负 ID 内置标签')
  await expect(picker).not.toContainText('System key 标签')
  await expect(picker).not.toContainText('Future system 标签')
  const production = picker.locator('label').filter({ hasText: 'Production' }).getByRole('checkbox')
  const staging = picker.locator('label').filter({ hasText: 'Staging' }).getByRole('checkbox')
  await expect(production).toBeChecked()
  await expect(staging).not.toBeChecked()
  await production.click()
  await staging.click()
  await editor.getByRole('button', { name: '保存', exact: true }).click()
  await expect(editor).toBeHidden()

  await expect.poll(() => tagWrites.length).toBe(2)
  expect(upstreamWrites).toHaveLength(1)
  expect(events).toEqual(['upstream', 'tag:12', 'tag:13'])
  expect(tagWrites).toEqual([
    { id: 12, payload: { upstreams: [], auth_files: ['fixture.json'] } },
    { id: 13, payload: { upstreams: ['legacy-a'], auth_files: [] } },
  ])
  await expect(row).toContainText('Staging')
  await expect(row).not.toContainText('Production')

  await page.goto('/admin/tags')
  await page.getByRole('tab', { name: '资源标签', exact: true }).click()
  await page.getByRole('button', { name: '编辑 Production', exact: true }).click()
  const productionDialog = page.getByRole('dialog')
  const productionUpstream = productionDialog.locator('[data-access-panel="upstreams"] label').first().getByRole('checkbox')
  await expect(productionUpstream).not.toBeChecked()
  await productionUpstream.click()
  await productionDialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(productionDialog).toBeHidden()
  await expect.poll(() => tagWrites.length).toBe(3)

  await page.goto('/admin/upstreams')
  await page.getByRole('button', { name: '打开 配置 #1 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  const reopened = page.locator('[data-slot="sheet-content"]').getByTestId('upstream-resource-tags')
  await expect(reopened.locator('label').filter({ hasText: 'Production' }).getByRole('checkbox')).toBeChecked()
  await expect(reopened.locator('label').filter({ hasText: 'Staging' }).getByRole('checkbox')).toBeChecked()
})

test('OpenAI-compatible editor maps regular resource tags per credential id', async ({ page }) => {
  await mockConfig(page)
  const sync = { last_success_at: null, last_error: '', updated_at: null }
  const reference = (key: string) => ({ credential_id: key, fingerprint: `fp-${key}`, key })
  let resourceTags = [
    { id: 13, name: 'Staging', description: '', created_at: '', updated_at: '', upstreams: [reference('team-2')], auth_files: [], system_key: '', is_system: false },
    { id: 12, name: 'Production', description: '', created_at: '', updated_at: '', upstreams: [reference('team-1')], auth_files: [], system_key: '', is_system: false },
    { id: 0, name: '所有凭证', description: '', created_at: '', updated_at: '', upstreams: [], auth_files: [], system_key: 'all_credentials', is_system: true },
  ]
  const accessResources = {
    upstreams: [
      { section: 'openai-compatibility', family: 'openai-compatibility', group_index: 0, key_index: 0, group_name: 'relay', credential_id: 'team-1', key: 'team-1', fingerprint: 'fp-team-1', base_url: 'https://relay.invalid/v1', key_hint: 'firs••••', assignable: true },
      { section: 'openai-compatibility', family: 'openai-compatibility', group_index: 0, key_index: 1, group_name: 'relay', credential_id: 'team-2', key: 'team-2', fingerprint: 'fp-team-2', base_url: 'https://relay.invalid/v1', key_hint: 'seco••••', assignable: true },
    ],
    credentials: [], core_error: '', sync,
  }
  const tagWrites: Array<{ id: number; upstreams: string[] }> = []
  const events: string[] = []
  await page.route(url => url.pathname.startsWith('/api/access/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/access/resource-tags' && request.method() === 'GET') return route.fulfill({ json: { items: resourceTags, sync } })
    if (path === '/api/access/resources') return route.fulfill({ json: accessResources })
    const scopedTagMatch = path.match(/^\/api\/access\/resource-tags\/(\d+)\/upstreams$/)
    if (scopedTagMatch && request.method() === 'PUT') {
      const id = Number(scopedTagMatch[1])
      const payload = request.postDataJSON() as { upstreams: string[] }
      tagWrites.push({ id, upstreams: payload.upstreams })
      events.push(`tag:${id}`)
      resourceTags = resourceTags.map((tag) => tag.id === id
        ? { ...tag, upstreams: payload.upstreams.map(reference) }
        : tag)
      return route.fulfill({ json: { item: resourceTags.find((tag) => tag.id === id), sync } })
    }
    return route.fulfill({ json: {} })
  })

  let revision = upstreamUsageRevision
  let group = {
    name: 'relay', 'base-url': 'https://relay.invalid/v1', _cpa_v8: { group: 0, key: -1 },
    'api-key-entries': [
      { 'api-key': 'first', 'credential-id': 'team-1' },
      { 'api-key': 'second', 'credential-id': 'team-2' },
    ],
  }
  const upstreamWrites: Array<{ items: typeof group[] }> = []
  await page.route('**/api/upstreams', route => route.fulfill({
    json: { sections: { 'openai-compatibility': [group] }, api_version: 8, revision },
  }))
  await page.route('**/api/upstreams/openai-compatibility', route => {
    const payload = route.request().postDataJSON() as { items: typeof group[] }
    upstreamWrites.push(payload)
    group = payload.items[0]!
    revision = `"${'b'.repeat(64)}"`
    events.push('upstream')
    return route.fulfill({ json: { status: 'updated' } })
  })
  await page.route('**/api/upstreams/usage**', route => route.fulfill({
    json: { revision, start: '', end: '', partial: false, sections: {} },
  }))

  await page.goto('/admin/upstreams')
  await page.getByRole('button', { name: '打开 relay 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  const editor = page.locator('[data-slot="sheet-content"]')
  const firstKeyInput = editor.locator('#upstream-key-0')
  const secondKeyInput = editor.locator('#upstream-key-1')
  await expect(firstKeyInput).toHaveAttribute('type', 'text')
  await expect(firstKeyInput).toHaveValue('fi···st')
  await expect(secondKeyInput).toHaveAttribute('type', 'text')
  await expect(secondKeyInput).toHaveValue('se···nd')
  await secondKeyInput.focus()
  await expect(secondKeyInput).toHaveAttribute('type', 'text')
  await expect(secondKeyInput).toHaveValue('second')
  await editor.locator('#upstream-name').focus()
  await expect(secondKeyInput).toHaveAttribute('type', 'text')
  await expect(secondKeyInput).toHaveValue('se···nd')
  const firstPicker = editor.getByTestId('upstream-entry-resource-tags-0')
  const secondPicker = editor.getByTestId('upstream-entry-resource-tags-1')
  await expect(firstPicker.locator('label').filter({ hasText: 'Production' }).getByRole('checkbox')).toBeChecked()
  await expect(firstPicker.locator('label').filter({ hasText: 'Staging' }).getByRole('checkbox')).not.toBeChecked()
  await expect(secondPicker.locator('label').filter({ hasText: 'Production' }).getByRole('checkbox')).not.toBeChecked()
  await expect(secondPicker.locator('label').filter({ hasText: 'Staging' }).getByRole('checkbox')).toBeChecked()
  await expect(firstPicker).not.toContainText('所有凭证')
  await firstPicker.locator('label').filter({ hasText: 'Production' }).getByRole('checkbox').click()
  await firstPicker.locator('label').filter({ hasText: 'Staging' }).getByRole('checkbox').click()
  await firstKeyInput.fill('rotated-first')
  await editor.getByRole('button', { name: '保存', exact: true }).click()
  await expect(editor).toBeHidden()

  await expect.poll(() => tagWrites.length).toBe(2)
  expect(upstreamWrites).toHaveLength(1)
  expect(upstreamWrites[0]!.items[0]['api-key-entries']).toEqual([
    { 'api-key': 'rotated-first', 'credential-id': 'team-1' },
    { 'api-key': 'second', 'credential-id': 'team-2' },
  ])
  expect(events).toEqual(['upstream', 'tag:12', 'tag:13'])
  expect(tagWrites).toEqual([
    { id: 12, upstreams: [] },
    { id: 13, upstreams: ['team-1', 'team-2'] },
  ])
})

for (const language of ['zh', 'en']) {
  test(`upstream management shows one combined table and asks for type on create (${language})`, async ({ page }) => {
    await mockConfig(page, 8, false, undefined, language)
    await page.route('**/api/upstreams', route => route.fulfill({ json: {
      sections: {
        'gemini-api-key': [upstreamConfigItems[0]],
        'codex-api-key': [{ 'api-key': 'codex-secret', 'base-url': 'https://codex.invalid/v1', priority: 10 }],
        'openai-compatibility': [{
          name: 'Compatible Provider', 'base-url': 'https://compat.invalid/v1', disabled: true,
          'api-key-entries': [{ 'api-key': 'compat-secret' }],
        }],
      },
      api_version: 8,
      revision: upstreamUsageRevision,
    } }))
    await page.goto('/admin/upstreams')
    await expect(page.locator('.provider-tabs')).toHaveCount(0)
    const metrics = page.locator('.metric-grid [data-slot="card"]')
    await expect(metrics).toHaveCount(3)
    await expect(metrics.nth(0)).toContainText(language === 'zh' ? '上游总数' : 'Total Upstreams')
    await expect(metrics.nth(0)).toContainText('3')
    await expect(metrics.nth(1)).toContainText(language === 'zh' ? '启用中' : 'Enabled')
    await expect(metrics.nth(1)).toContainText('2')
    await expect(metrics.nth(2)).toContainText(language === 'zh' ? '已禁用' : 'Disabled')
    await expect(metrics.nth(2)).toContainText('1')
    const timeRowBox = await page.locator('.upstream-time-row').boundingBox()
    const metricGridBox = await page.locator('.metric-grid').boundingBox()
    expect((timeRowBox?.y ?? 0) + (timeRowBox?.height ?? 0)).toBeLessThanOrEqual((metricGridBox?.y ?? 0) + 1)

    await expect(page.getByRole('columnheader', { name: language === 'zh' ? '类型' : 'Type', exact: true })).toBeVisible()
    await expect(page.getByRole('columnheader', { name: language === 'zh' ? '用量' : 'Usage', exact: true })).toBeVisible()
    await expect(page.getByRole('columnheader', { name: language === 'zh' ? '前缀' : 'Prefix', exact: true })).toHaveCount(0)
    await expect(page.getByRole('columnheader', { name: language === 'zh' ? '模型 / 请求头' : 'Models / Headers', exact: true })).toHaveCount(0)
    const rows = page.locator('.upstream-workbench tbody tr')
    await expect(rows).toHaveCount(3)
    await expect(rows.nth(0)).toContainText(language === 'zh' ? 'Gemini' : 'Gemini')
    await expect(rows.nth(1)).toContainText('Codex')
    await expect(rows.nth(2)).toContainText(language === 'zh' ? 'OpenAI 兼容' : 'OpenAI Compatible')

    const createButton = page.getByRole('button', { name: language === 'zh' ? '新建' : 'New', exact: true })
    await expect(createButton).toBeVisible()
    await expect(page.locator('.provider-panel__toolbar').getByRole('button', { name: language === 'zh' ? '新建' : 'New', exact: true })).toHaveCount(0)
    await createButton.click()
    const typeDialog = page.getByRole('dialog', { name: language === 'zh' ? '选择上游类型' : 'Select Upstream Type', exact: true })
    await expect(typeDialog).toBeVisible()
    await expect(typeDialog.locator('.upstream-type-option')).toHaveCount(8)
    await typeDialog.locator('.upstream-type-option').filter({ hasText: 'Codex' }).click()
    const drawer = page.locator('[data-slot="sheet-content"]')
    await expect(drawer).toBeVisible()
    await expect(drawer.locator('#upstream-api-key')).toBeVisible()
  })
}

test('upstream key previews match CPA prefix and suffix masking', async ({ page }) => {
  await mockConfig(page)
  const secrets = ['123456789', '12345678', '12345', '1234', '123', '12', '1', '']
  const items = secrets.map((secret, index) => ({
    'api-key': secret,
    'base-url': `https://key-${index}.invalid/v1`,
    priority: index + 1,
  }))
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'codex-api-key': items },
    api_version: 8,
    revision: upstreamUsageRevision,
  } }))
  await page.goto('/admin/upstreams')
  const rows = page.locator('.upstream-workbench tbody tr')
  const expected = ['1234···6789', '12···78', '12···45', '1···4', '1···3', '12', '1', '-']
  await expect(rows).toHaveCount(expected.length)
  for (const [index, preview] of expected.entries()) {
    await expect(rows.nth(index).locator('.identity-cell code')).toHaveText(preview)
  }
  await page.getByRole('button', { name: '打开 配置 #1 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '详情', exact: true }).click()
  await expect(page.locator('[data-slot="sheet-content"]')).toContainText('1234···6789')
})

test('upstream table renders twenty recent request health buckets', async ({ page }) => {
  await mockConfig(page)
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'codex-api-key': [{ 'api-key': 'synthetic-health-key', 'base-url': 'https://health.invalid/v1', priority: 5 }] },
    api_version: 8,
    revision: upstreamUsageRevision,
    recent_requests: {
      'codex-api-key': [[
        { time: '11:00-11:10', success: 6, failed: 1 },
        { time: '11:10-11:20', success: 2, failed: 1 },
      ]],
    },
  } }))
  await page.goto('/admin/upstreams')

  await expect(page.getByRole('columnheader', { name: '健康状态', exact: true })).toBeVisible()
  const headers = (await page.locator('.upstream-workbench thead th').allTextContents()).map(text => text.trim())
  expect(headers.indexOf('用量')).toBeLessThan(headers.indexOf('健康状态'))
  const row = page.locator('.upstream-workbench tbody tr').filter({ hasText: '配置 #1' })
  await expect(row.locator('.health-status-segment')).toHaveCount(20)
  await expect(row.locator('.health-status-segment').nth(18)).toHaveClass(/is-mixed/)
  await expect(row.locator('.health-status-segment').nth(19)).toHaveClass(/is-mixed/)
  await expect(row.locator('.health-status-rate')).toHaveText('80%')
  await row.locator('.health-status-segment').nth(19).hover()
  const tooltip = page.locator('[data-slot="tooltip-content"]')
  await expect(tooltip).toContainText('11:10-11:20')
  await expect(tooltip).toContainText('成功 2 · 失败 1 · 67%')
})

test('upstream usage list shows requests, tokens, estimated cost, unpriced usage and ambiguity', async ({ page }) => {
  await mockConfig(page)
  await page.clock.setFixedTime(new Date('2026-12-17T06:30:00Z'))
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': upstreamConfigItems }, api_version: 8, revision: upstreamUsageRevision,
  } }))
  const usageRequests: URL[] = []
  await page.route('**/api/upstreams/usage**', route => {
    const url = new URL(route.request().url())
    usageRequests.push(url)
    return route.fulfill({
      json: upstreamUsagePayload(url, upstreamUsageRevision, [upstreamUsageRow(), ambiguousUpstreamUsageRow], true),
    })
  })

  await page.goto('/admin/upstreams')
  await expect.poll(() => usageRequests.length).toBe(1)
  expect(usageRequests[0]!.searchParams.get('start')).toBe('2026-12-17T00:00:00+08:00')
  expect(usageRequests[0]!.searchParams.get('end')).toBe('2026-12-17T14:30:00+08:00')
  await expect(page.getByRole('columnheader', { name: '用量', exact: true })).toBeVisible()
  await expect(page.getByRole('columnheader', { name: '请求', exact: true })).toHaveCount(0)
  await expect(page.getByRole('columnheader', { name: 'Token', exact: true })).toHaveCount(0)
  await expect(page.getByRole('columnheader', { name: '估算费用', exact: true })).toHaveCount(0)
  await expect(page.getByText('部分时间范围超出明细保留期', { exact: true })).toBeVisible()

  const rows = page.locator('.upstream-workbench tbody tr')
  const alphaRow = rows.filter({ hasText: 'alpha' })
  const alphaUsage = alphaRow.locator('.upstream-usage-cell')
  await expect(alphaUsage.locator('.upstream-usage-chip')).toHaveCount(4)
  await expect(alphaUsage).toContainText('1,203')
  const failure = alphaUsage.locator('.upstream-usage-chip.is-danger')
  await expect(failure.locator('.upstream-usage-chip-label')).toHaveText('失败')
  await expect(failure.locator('.upstream-usage-chip-value')).toHaveText('7')
  await expect(alphaUsage.locator('.upstream-usage-notes')).not.toContainText('失败')
  await expect(alphaUsage).toContainText('1.3M')
  const alphaCostChip = alphaUsage.locator('.upstream-usage-chip').filter({ hasText: '费用' })
  await expect(alphaCostChip.getByText('$12.35', { exact: true })).toBeVisible()
  await expect(alphaCostChip).toHaveAttribute('title', /12\.3456/)
  await expect(alphaRow).toContainText('未定价 2')
  await expect(alphaUsage.locator('.upstream-usage-notes span')).toHaveAttribute('title', /缺少价格.*数据不一致/)

  const betaRow = rows.filter({ hasText: 'beta' })
  const betaUsage = betaRow.locator('td').filter({ hasText: '归属不唯一' })
  await expect(betaUsage).toContainText('归属不唯一')
  await expect(betaUsage.locator('span').first()).toHaveText('—')
})

test('upstream usage detail shows token breakdown, trend, model costs and ambiguity', async ({ page }) => {
  await mockConfig(page)
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': upstreamConfigItems }, api_version: 8, revision: upstreamUsageRevision,
  } }))
  await page.route('**/api/upstreams/usage**', route => route.fulfill({
    json: upstreamUsagePayload(new URL(route.request().url()), upstreamUsageRevision, [upstreamUsageRow(), ambiguousUpstreamUsageRow]),
  }))

  await page.goto('/admin/upstreams')
  const rows = page.locator('.upstream-workbench tbody tr')
  const alphaRow = rows.filter({ hasText: 'alpha' })
  await expect(alphaRow).toContainText('$12.35')
  await alphaRow.getByRole('button', { name: '打开 alpha 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '详情', exact: true }).click()

  const drawer = page.locator('[data-slot="sheet-content"]')
  const detail = drawer.locator('[data-upstream-usage-detail]')
  await expect(detail).toBeVisible()
  await expect(detail.getByText('用量核算', { exact: true })).toBeVisible()
  await expect(detail).toContainText('1,203')
  await expect(detail).toContainText('失败 7')
  await expect(detail).toContainText('总 Token')
  await expect(detail).toContainText('1,250,000')
  for (const [token, value] of [['uncached-input', '800K'], ['output', '250K'], ['cached', '200K'], ['reasoning', '50K']] as const) {
    const item = detail.locator(`[data-token="${token}"]`)
    await expect(item.locator('strong')).toHaveText(value)
  }
  await expect(detail.locator('[data-metric="cache-hit-rate"] strong')).toHaveText('20%')
  await expect(detail.locator('[data-metric="success-rate"] strong')).toHaveText('99.4%')
  await expect(detail.locator('[data-metric="average-tokens-per-request"] strong')).toHaveText('1,039')
  await expect(detail.getByText('用量趋势', { exact: true })).toBeVisible()
  await expect(detail.locator('.usage-trend-chart')).toBeVisible()

  await expect(detail.getByText('模型费用', { exact: true })).toBeVisible()
  const proRow = detail.getByRole('row').filter({ hasText: 'gemini-2.5-pro' })
  await expect(proRow).toContainText('1,000')
  await expect(proRow).toContainText('1M')
  await expect(proRow.getByText('$10.50', { exact: true })).toBeVisible()
  await expect(proRow.locator('[title="$10.5000"]')).toHaveCount(1)
  await expect(proRow).toContainText('未定价 1')

  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  const betaRow = rows.filter({ hasText: 'beta' })
  await betaRow.getByRole('button', { name: '打开 beta 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '详情', exact: true }).click()
  await expect(drawer.locator('[data-upstream-usage-detail]')).toContainText('归属不唯一')
  await expect(drawer.getByText('无法唯一归属用量', { exact: true })).toBeVisible()
})

test('upstream usage range controls reload the selected Beijing window and support custom time', async ({ page }) => {
  await mockConfig(page)
  await page.clock.setFixedTime(new Date('2026-12-17T06:30:00Z'))
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': upstreamConfigItems }, api_version: 8, revision: upstreamUsageRevision,
  } }))
  await page.route('**/api/upstreams/usage**', route => {
    const url = new URL(route.request().url())
    const start = new Date(url.searchParams.get('start')!).getTime()
    const end = new Date(url.searchParams.get('end')!).getTime()
    const days = Math.round((end - start) / 86_400_000)
    return route.fulfill({
      json: upstreamUsagePayload(url, upstreamUsageRevision, [
        upstreamUsageRow({ base_cost_usd: days }),
        ambiguousUpstreamUsageRow,
      ]),
    })
  })

  await page.goto('/admin/upstreams')
  const alphaRow = page.locator('.upstream-workbench tbody tr').filter({ hasText: 'alpha' })
  await expect(alphaRow.getByText('$1.00', { exact: true })).toBeVisible()

  for (const [name, days] of [['昨日', 1], ['近 24 小时', 1], ['近 3 日', 3], ['近 7 日', 7], ['近 30 日', 30], ['今日', 1]] as const) {
    const request = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
    await page.getByRole('tab', { name, exact: true }).click()
    const params = new URL((await request).url()).searchParams
    const start = params.get('start')!
    const end = params.get('end')!
    if (name === '昨日') {
      expect(start).toBe('2026-12-16T00:00:00+08:00')
      expect(end).toBe('2026-12-17T00:00:00+08:00')
    } else if (name === '今日') {
      expect(start).toBe('2026-12-17T00:00:00+08:00')
      expect(end).toBe('2026-12-17T14:30:00+08:00')
    } else {
      expect(new Date(end).getTime() - new Date(start).getTime()).toBe(days * 86_400_000)
    }
    await expect(alphaRow.getByText(`$${days.toFixed(2)}`, { exact: true })).toBeVisible()
  }

  await page.locator('[data-slot="date-time-range-trigger"]').click()
  await setTime(page.getByRole('group', { name: '开始时间', exact: true }), '00:15')
  const customRequest = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
  await page.getByRole('button', { name: '应用', exact: true }).click()
  const customParams = new URL((await customRequest).url()).searchParams
  expect(customParams.get('start')).toContain('T00:15:00')
  await expect(page.locator('[data-slot="date-time-range-trigger"]')).toContainText('00:15')
})

test('upstream usage revision mismatch hides mismatched indexes and recovers on refresh', async ({ page }) => {
  await mockConfig(page)
  let servedRevision = `"${'b'.repeat(64)}"`
  const usageRequests: URL[] = []
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': upstreamConfigItems }, api_version: 8, revision: upstreamUsageRevision,
  } }))
  await page.route('**/api/upstreams/usage**', route => {
    const url = new URL(route.request().url())
    usageRequests.push(url)
    return route.fulfill({
      json: upstreamUsagePayload(url, servedRevision, [upstreamUsageRow({ base_cost_usd: 99 }), ambiguousUpstreamUsageRow]),
    })
  })

  await page.goto('/admin/upstreams')
  await expect(page.getByText('上游配置已更新，请刷新用量', { exact: true })).toBeVisible()
  const alphaRow = page.locator('.upstream-workbench tbody tr').filter({ hasText: 'alpha' })
  await expect(alphaRow).not.toContainText('$99.00')
  await expect(alphaRow.getByRole('cell').nth(5)).toHaveText('—')

  servedRevision = upstreamUsageRevision
  const reloaded = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
  await page.getByRole('button', { name: '刷新', exact: true }).click()
  await reloaded
  await expect(page.getByText('上游配置已更新，请刷新用量', { exact: true })).toHaveCount(0)
  await expect(alphaRow.getByText('$99.00', { exact: true })).toBeVisible()
  expect(usageRequests).toHaveLength(2)
})

test('upstream usage failures clear stale figures without blocking configuration editing', async ({ page }) => {
  await mockConfig(page)
  let failUsage = false
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': upstreamConfigItems }, api_version: 8, revision: upstreamUsageRevision,
  } }))
  await page.route('**/api/upstreams/usage**', route => {
    if (failUsage) return route.fulfill({ status: 503, json: { detail: { message: 'usage backend unavailable' } } })
    return route.fulfill({
      json: upstreamUsagePayload(new URL(route.request().url()), upstreamUsageRevision, [upstreamUsageRow(), ambiguousUpstreamUsageRow]),
    })
  })

  await page.goto('/admin/upstreams')
  const alphaRow = page.locator('.upstream-workbench tbody tr').filter({ hasText: 'alpha' })
  await expect(alphaRow.getByText('$12.35', { exact: true })).toBeVisible()
  failUsage = true
  const failed = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
  await page.getByRole('button', { name: '刷新', exact: true }).click()
  await failed
  await expect(page.getByRole('alert').filter({ hasText: '上游用量暂不可用' })).toBeVisible()
  await expect(alphaRow).not.toContainText('$12.35')
  await expect(alphaRow.getByRole('cell').nth(5)).toHaveText('—')

  await alphaRow.getByRole('button', { name: '打开 alpha 的操作菜单', exact: true }).click()
  await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  const drawer = page.locator('[data-slot="sheet-content"]')
  await expect(drawer).toBeVisible()
  await expect(drawer.locator('#upstream-prefix')).toHaveValue('alpha')
})

test('upstream config mutation reloads usage against the new revision', async ({ page }) => {
  await mockConfig(page)
  let revision = upstreamUsageRevision
  let items = upstreamConfigItems.map(item => ({ ...item }))
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': items }, api_version: 8, revision,
  } }))
  await page.route('**/api/upstreams/gemini-api-key', route => {
    items = route.request().postDataJSON().items
    revision = `"${'b'.repeat(64)}"`
    return route.fulfill({ json: { status: 'updated' } })
  })
  await page.route('**/api/upstreams/usage**', route => {
    const url = new URL(route.request().url())
    const cost = revision === upstreamUsageRevision ? 1 : 2
    return route.fulfill({
      json: upstreamUsagePayload(url, revision, [upstreamUsageRow({ base_cost_usd: cost }), ambiguousUpstreamUsageRow]),
    })
  })

  await page.goto('/admin/upstreams')
  const alphaRow = page.locator('.upstream-workbench tbody tr').filter({ hasText: 'alpha' })
  await expect(alphaRow.getByText('$1.00', { exact: true })).toBeVisible()
  const reloaded = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
  await page.getByRole('switch', { name: '切换上游状态', exact: true }).first().click()
  await reloaded
  await expect(alphaRow.getByText('$2.00', { exact: true })).toBeVisible()
  await expect(alphaRow).not.toContainText('$1.00')
})

test('upstream usage quick-range refresh recalculates its current end time', async ({ page }) => {
  await page.clock.install({ time: new Date('2026-12-16T10:00:00+08:00') })
  await mockConfig(page)
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': upstreamConfigItems }, api_version: 8, revision: upstreamUsageRevision,
  } }))
  await page.route('**/api/upstreams/usage**', route => route.fulfill({
    json: upstreamUsagePayload(new URL(route.request().url()), upstreamUsageRevision, [upstreamUsageRow(), ambiguousUpstreamUsageRow]),
  }))

  await page.goto('/admin/upstreams')
  const alphaRow = page.locator('.upstream-workbench tbody tr').filter({ hasText: 'alpha' })
  await expect(alphaRow.getByText('$12.35', { exact: true })).toBeVisible()
  const selected = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
  await page.getByRole('tab', { name: '近 24 小时', exact: true }).click()
  const selectedParams = new URL((await selected).url()).searchParams
  const selectedStart = Date.parse(selectedParams.get('start')!)
  const selectedEnd = Date.parse(selectedParams.get('end')!)
  expect(selectedEnd - selectedStart).toBe(86_400_000)

  await page.clock.fastForward(30 * 60_000)
  const refreshed = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
  await page.getByRole('button', { name: '刷新', exact: true }).click()
  const refreshedParams = new URL((await refreshed).url()).searchParams
  const refreshedStart = Date.parse(refreshedParams.get('start')!)
  const refreshedEnd = Date.parse(refreshedParams.get('end')!)
  expect(refreshedEnd - selectedEnd).toBeGreaterThanOrEqual(30 * 60_000)
  expect(refreshedEnd - selectedEnd).toBeLessThan(30 * 60_000 + 10_000)
  expect(refreshedEnd - refreshedStart).toBe(86_400_000)
})

test('legacy upstream config mutation reloads usage with the new revision', async ({ page }) => {
  await mockConfig(page)
  let revision = 'legacy-revision-a'
  let items = upstreamConfigItems.map(item => ({ ...item }))
  const writes: unknown[] = []
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: { 'gemini-api-key': items }, revision,
  } }))
  await page.route('**/api/upstreams/gemini-api-key', route => {
    const body = route.request().postDataJSON()
    writes.push(body)
    items = body
    revision = 'legacy-revision-b'
    return route.fulfill({ json: { status: 'updated' } })
  })
  await page.route('**/api/upstreams/usage**', route => {
    const url = new URL(route.request().url())
    const cost = revision === 'legacy-revision-a' ? 1 : 2
    return route.fulfill({
      json: upstreamUsagePayload(url, revision, [upstreamUsageRow({ base_cost_usd: cost }), ambiguousUpstreamUsageRow]),
    })
  })

  await page.goto('/admin/upstreams')
  const alphaRow = page.locator('.upstream-workbench tbody tr').filter({ hasText: 'alpha' })
  await expect(alphaRow.getByText('$1.00', { exact: true })).toBeVisible()
  const reloaded = page.waitForRequest(req => new URL(req.url()).pathname === '/api/upstreams/usage')
  await page.getByRole('switch', { name: '切换上游状态', exact: true }).first().click()
  await reloaded
  expect(writes).toHaveLength(1)
  expect(Array.isArray(writes[0])).toBe(true)
  await expect(alphaRow.getByText('$2.00', { exact: true })).toBeVisible()
  await expect(page.getByText('上游配置已更新，请刷新用量', { exact: true })).toHaveCount(0)
})

test('upstream list mirrors credential toolbar and filters by upstream type', async ({ page }) => {
  await mockConfig(page)
  await page.route('**/api/upstreams', route => route.fulfill({ json: {
    sections: {
      'gemini-api-key': [upstreamConfigItems[0]],
      'codex-api-key': [{ 'api-key': 'codex-secret', 'base-url': 'https://codex.invalid/v1', priority: 10, _cpa_v8: { group: 0, key: 0 } }],
    },
    api_version: 8,
    revision: upstreamUsageRevision,
  } }))
  await page.route('**/api/upstreams/usage**', route => route.fulfill({
    json: upstreamUsagePayload(new URL(route.request().url()), upstreamUsageRevision, [
      upstreamUsageRow({ failed_records: 0, total_tokens: 211_800_000, base_cost_usd: 1_145.4073 }),
    ]),
  }))

  await page.goto('/admin/upstreams')
  await expect(page.getByText('上游列表', { exact: true })).toBeVisible()
  const upstreamToolbar = page.locator('.provider-list-header')
  const upstreamActions = upstreamToolbar.locator('.provider-list-heading .provider-bulk-actions')
  const upstreamFilters = upstreamToolbar.locator('.provider-filter-grid')
  await expect(upstreamActions).toBeVisible()
  await expect(upstreamToolbar.locator('.provider-result-count')).toHaveCount(0)
  await expect(page.getByText('已选择 0 个上游', { exact: true })).toHaveCount(0)
  const upstreamActionsBox = await upstreamActions.boundingBox()
  const upstreamFiltersBox = await upstreamFilters.boundingBox()
  expect(upstreamActionsBox).not.toBeNull()
  expect(upstreamFiltersBox).not.toBeNull()
  expect(upstreamActionsBox!.y + upstreamActionsBox!.height).toBeLessThanOrEqual(upstreamFiltersBox!.y + 1)
  const headers = page.locator('.upstream-workbench thead th')
  const headerTexts = (await headers.allTextContents()).map(text => text.trim()).filter(Boolean)
  expect(headerTexts.indexOf('优先级')).toBeLessThan(headerTexts.indexOf('用量'))
  const priorityHeader = page.getByRole('columnheader', { name: '优先级', exact: true })
  const usageHeader = page.getByRole('columnheader', { name: '用量', exact: true })
  const priorityBox = await priorityHeader.boundingBox()
  const usageBox = await usageHeader.boundingBox()
  expect(priorityBox).not.toBeNull()
  expect(usageBox).not.toBeNull()
  expect(priorityBox!.x).toBeLessThan(usageBox!.x)
  expect(usageBox!.width).toBeLessThan(280)

  const alphaUsage = page.locator('.upstream-workbench tbody tr').filter({ hasText: 'alpha' }).locator('.upstream-usage-cell')
  const failure = alphaUsage.locator('.upstream-usage-chip').filter({ hasText: '失败' })
  await expect(failure.locator('.upstream-usage-chip-value')).toHaveText('0')
  await expect(failure).not.toHaveClass(/is-danger/)
  const tokenChip = alphaUsage.locator('.upstream-usage-chip').filter({ hasText: 'Tokens' })
  await expect(tokenChip).toContainText('211.8M')
  expect(await tokenChip.locator('.upstream-usage-chip-value').evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true)
  const costChip = alphaUsage.locator('.upstream-usage-chip').filter({ hasText: '费用' })
  await expect(costChip).toContainText('$1,145.41')
  await expect(costChip).toHaveAttribute('title', /\$1,145\.4073/)

  const typeFilter = page.getByRole('combobox', { name: '类型', exact: true })
  await typeFilter.click()
  await page.getByRole('option', { name: 'Codex', exact: true }).click()
  await expect(typeFilter).toHaveValue('Codex')
  await expect(page.locator('.upstream-workbench tbody tr')).toHaveCount(1)
  await expect(page.locator('.upstream-workbench tbody tr')).toContainText('Codex')
})

test('upstream list supports bulk enable, disable and delete across sections', async ({ page }) => {
  await mockConfig(page)
  let revision = upstreamUsageRevision
  const sections: Record<string, Array<Record<string, unknown>>> = {
    'gemini-api-key': [{
      'api-key': 'gemini-bulk-key', 'base-url': 'https://gemini.invalid/v1', priority: 3,
      _cpa_v8: { group: 0, key: 0 },
    }],
    'codex-api-key': [
      { 'api-key': 'codex-bulk-key-1', 'base-url': 'https://codex-1.invalid/v1', priority: 10, _cpa_v8: { group: 0, key: 0 } },
      { 'api-key': 'codex-bulk-key-2', 'base-url': 'https://codex-2.invalid/v1', priority: 11, _cpa_v8: { group: 0, key: 1 } },
    ],
  }
  const writes: Array<{ section: string; revision: string; items: Array<Record<string, unknown>> }> = []

  await page.route('**/api/upstreams', route => route.fulfill({ json: { sections, api_version: 8, revision } }))
  for (const section of ['gemini-api-key', 'codex-api-key'] as const) {
    await page.route(`**/api/upstreams/${section}`, route => {
      const body = route.request().postDataJSON() as {
        items: Array<Record<string, unknown>>
        api_version: number
        revision: string
      }
      writes.push({ section, revision: body.revision, items: body.items })
      sections[section] = body.items
      revision = `"${String(writes.length).padStart(64, 'b')}"`
      return route.fulfill({ json: { status: 'updated' } })
    })
  }
  await page.route('**/api/upstreams/usage**', route => route.fulfill({
    json: { revision, start: '', end: '', partial: false, sections: {} },
  }))

  await page.goto('/admin/upstreams')
  const rows = page.locator('.upstream-workbench tbody tr')
  const bulkActions = page.locator('.provider-bulk-actions')
  await expect(rows).toHaveCount(3)
  await page.getByRole('checkbox', { name: '选择当前列表上游', exact: true }).click()
  await expect(page.getByText('已选择 3 个上游', { exact: true })).toBeVisible()

  await bulkActions.getByRole('button', { name: '禁用', exact: true }).click()
  const disableDialog = page.getByRole('alertdialog', { name: '批量禁用上游', exact: true })
  await expect(disableDialog).toContainText('确认禁用已选的 3 个上游？')
  await disableDialog.getByRole('button', { name: '禁用', exact: true }).click()
  await expect.poll(() => writes.length).toBe(2)
  expect(writes[0]!.revision).toBe(upstreamUsageRevision)
  expect(writes[1]!.revision).not.toBe(upstreamUsageRevision)
  for (const write of writes) {
    for (const item of write.items) expect(item['excluded-models']).toContain('*')
  }
  await expect(page.getByText('已选择 0 个上游', { exact: true })).toHaveCount(0)

  await page.getByRole('checkbox', { name: '选择当前列表上游', exact: true }).click()
  await bulkActions.getByRole('button', { name: '启用', exact: true }).click()
  const enableDialog = page.getByRole('alertdialog', { name: '批量启用上游', exact: true })
  await enableDialog.getByRole('button', { name: '启用', exact: true }).click()
  await expect.poll(() => writes.length).toBe(4)
  for (const write of writes.slice(2)) {
    for (const item of write.items) expect(item['excluded-models'] ?? []).not.toContain('*')
  }

  await page.getByRole('checkbox', { name: '选择当前列表上游', exact: true }).click()
  await bulkActions.getByRole('button', { name: '删除', exact: true }).click()
  const deleteDialog = page.getByRole('alertdialog', { name: '批量删除上游', exact: true })
  await deleteDialog.getByRole('button', { name: '删除', exact: true }).click()
  await expect.poll(() => writes.length).toBe(6)
  await expect(page.getByText('暂无上游配置', { exact: true })).toBeVisible()
  await expect(rows.filter({ hasText: '配置 #1' })).toHaveCount(0)
})
