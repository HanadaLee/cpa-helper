import { expect, test, type Page } from '@playwright/test'

const alphaTargetID = `codex-api-key:fp:${'1'.repeat(64)}`
const betaTargetID = `openai-compatibility:fp:${'2'.repeat(64)}`
const removedTargetID = `codex-api-key:fp:${'f'.repeat(64)}`

const targets = [
  {
    id: alphaTargetID,
    section: 'codex-api-key',
    name: 'Alpha',
    key_hint: 'sk-a••••1a2b',
    base_url: 'https://alpha.invalid/v1',
    disabled: false,
  },
  {
    id: betaTargetID,
    section: 'openai-compatibility',
    name: 'Beta Group',
    key_hint: 'sk-b••••3c4d',
    base_url: 'https://beta.invalid/v1',
    disabled: true,
  },
  {
    id: `gemini-api-key:fp:${'a'.repeat(64)}`,
    section: 'gemini-api-key',
    name: 'Gamma',
    key_hint: 'AIza••••9z8y',
    base_url: 'https://gamma.invalid/v1',
    disabled: false,
  },
]

function keeperSettings(upstreamCooldownRules: unknown[] = []) {
  return {
    reset_credit_lead_minutes: 60,
    cliaproxy_url: 'http://127.0.0.1:8317',
    management_key_set: true,
    schedule_cron: '*/30 * * * *',
    next_run_times: [],
    quota_threshold: 100,
    usage_timeout_seconds: 30,
    cpa_timeout_seconds: 30,
    max_retries: 2,
    worker_threads: 8,
    conditional_refresh_interval_seconds: 30,
    account_refresh_cache_minutes: 10,
    dry_run: true,
    enable_credential_websockets: false,
    auto_start_daemon: false,
    priority_rules: [],
    cooldown_rules: [],
    upstream_cooldown_rules: upstreamCooldownRules,
  }
}

function keeperStatus() {
  return {
    running: false,
    running_modes: [],
    daemon_running: false,
    state: 'idle',
    detail: '',
    mode: null,
    last_started_at: null,
    last_finished_at: null,
    stats: {},
    logs: [],
  }
}

async function mockKeeperSettings(
  page: Page,
  options: {
    initialRules?: unknown[]
    failTargets?: boolean
    upstreamPermissions?: string[]
    deniedPermissions?: string[]
  } = {},
) {
  let settings = keeperSettings(options.initialRules)
  const writes: Array<Record<string, unknown>> = []
  let targetCalls = 0
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') {
      return route.fulfill({
        json: {
          id: 2,
          username: 'credential-inspector',
          nickname: 'Credential Inspector',
          email: '',
          avatar: '',
          created_at: '2026-12-17T00:00:00+08:00',
          is_admin: false,
          cas_bound: false,
          oidc_bound: false,
          can_change_password: true,
          must_change_password: false,
          tags: [],
          permissions: ['credentials.view', 'credentials.inspection.manage', ...(options.upstreamPermissions ?? ['upstreams.manage'])],
          denied_permissions: options.deniedPermissions ?? [],
        },
      })
    }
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
    if (path === '/api/codex-keeper/settings') {
      if (route.request().method() === 'PUT') {
        const payload = route.request().postDataJSON() as Record<string, unknown>
        writes.push(payload)
        settings = { ...settings, ...payload }
        return route.fulfill({ json: settings })
      }
      return route.fulfill({ json: settings })
    }
    if (path === '/api/codex-keeper/status') return route.fulfill({ json: keeperStatus() })
    if (path === '/api/codex-keeper/upstream-cooldown-targets') {
      targetCalls += 1
      if (options.failTargets) {
        return route.fulfill({ status: 503, json: { detail: { message: 'target lookup unavailable' } } })
      }
      return route.fulfill({ json: { targets } })
    }
    return route.fulfill({ json: {} })
  })
  return { writes, getTargetCalls: () => targetCalls }
}

for (const scenario of [
  { name: 'without upstream access', upstreamPermissions: [], deniedPermissions: [], visible: false },
  { name: 'with denied upstream view', upstreamPermissions: ['upstreams.manage'], deniedPermissions: ['upstreams.view'], visible: false },
  { name: 'with read-only upstream access', upstreamPermissions: ['upstreams.view'], deniedPermissions: [], visible: true },
]) {
  test(`inspection settings ${scenario.name} preserve upstream cooldown rules`, async ({ page }) => {
    const mock = await mockKeeperSettings(page, {
      ...scenario,
      initialRules: [{
        status_code: 503,
        keywords: ['maintenance'],
        duration_minutes: 30,
        description: 'saved rule',
        target_ids: [alphaTargetID],
      }],
    })
    await page.goto('/admin/settings')
    await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()
    const timeout = page.locator('#keeper-credit-lead')
    await expect(timeout).toHaveValue('60')
    const card = page.locator('.upstream-cooldown-rules-panel')
    if (scenario.visible) {
      await expect(card.getByText('只读', { exact: true })).toBeVisible()
      await expect(card.locator('.upstream-cooldown-target-chip')).toContainText('Codex · Alpha')
      await expect(card.getByRole('button')).toHaveCount(0)
      await expect(card.getByRole('combobox')).toHaveCount(0)
      await expect(card.locator('input[readonly]')).toHaveCount(4)
      await expect(card.getByLabel('关键词')).toHaveValue('maintenance')
    } else {
      await expect(card).toHaveCount(0)
    }
    await timeout.fill('45')
    await page.getByRole('button', { name: '保存设置', exact: true }).click()
    await expect.poll(() => mock.writes.length).toBe(1)
    expect(mock.writes[0]).toMatchObject({ reset_credit_lead_minutes: 45 })
    expect(mock.writes[0]).not.toHaveProperty('upstream_cooldown_rules')
    expect(mock.getTargetCalls()).toBe(scenario.visible ? 1 : 0)
  })
}

test('upstream cooldown rules load targets and save multiple selected upstreams', async ({ page }) => {
  const mock = await mockKeeperSettings(page)
  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()

  const card = page.locator('.upstream-cooldown-rules-panel')
  await expect(card).toBeVisible()
  await expect(card.getByText('上游冷却规则', { exact: true })).toBeVisible()
  await expect(card).toContainText('规则只作用于所选上游')
  await expect(card).toContainText('OpenAI 兼容上游因 CPA Core 只支持提供商组级禁用')
  await expect(card).toContainText('“只检查不修改”当前已开启')
  await expect.poll(() => mock.getTargetCalls()).toBe(1)

  await card.getByRole('button', { name: /529.*上游异常/ }).click()
  const rule = page.getByTestId('upstream-cooldown-rule-card')
  await expect(rule).toHaveCount(1)
  await expect(rule.getByLabel('错误码')).toHaveValue('529')
  await expect(rule.getByLabel('持续时间（分钟）')).toHaveValue('30')

  const picker = rule.getByRole('combobox', { name: '选择一个或多个上游', exact: true })
  await picker.evaluate(element => element.scrollIntoView({ block: 'center' }))
  await picker.click()
  const options = page.locator('[data-slot="combobox-content"]').getByRole('option')
  await expect(options).toHaveCount(3)
  await expect(options.filter({ hasText: 'Codex · Alpha · sk-a••••1a2b' })).toBeVisible()
  await expect(options.filter({ hasText: 'OpenAI 兼容 · Beta Group · sk-b••••3c4d · 已禁用' })).toBeVisible()
  await options.filter({ hasText: 'Codex · Alpha' }).click()
  await options.filter({ hasText: 'OpenAI 兼容 · Beta Group' }).click()
  await page.keyboard.press('Escape')
  const selectedTargets = rule.locator('.upstream-cooldown-target-chip')
  await expect(selectedTargets).toHaveCount(2)
  await expect(selectedTargets.nth(0)).toContainText('Codex · Alpha · sk-a••••1a2b')
  await expect(selectedTargets.nth(1)).toContainText('OpenAI 兼容 · Beta Group · sk-b••••3c4d · 已禁用')

  await rule.getByLabel('关键词').fill('overloaded, capacity, overloaded')
  const savedRequest = page.waitForRequest(request => (
    new URL(request.url()).pathname === '/api/codex-keeper/settings' && request.method() === 'PUT'
  ))
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  const saved = (await savedRequest).postDataJSON() as {
    upstream_cooldown_rules: Array<Record<string, unknown>>
  }
  expect(saved.upstream_cooldown_rules).toHaveLength(1)
  expect(saved.upstream_cooldown_rules[0]).toEqual({
    status_code: 529,
    keywords: ['overloaded', 'capacity'],
    duration_minutes: 30,
    description: '上游过载 - 暂停 30 分钟',
    target_ids: [alphaTargetID, betaTargetID],
  })
  expect(mock.writes).toHaveLength(1)
})

test('upstream cooldown rules reject empty targets without sending a save request', async ({ page }) => {
  const mock = await mockKeeperSettings(page)
  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()

  const card = page.locator('.upstream-cooldown-rules-panel')
  await card.getByRole('button', { name: '新增规则', exact: true }).click()
  const rule = page.getByTestId('upstream-cooldown-rule-card')
  await rule.getByLabel('关键词').fill('unavailable')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()

  await expect(page.getByText('规则 #1 至少需要选择一个上游目标', { exact: true })).toBeVisible()
  expect(mock.writes).toHaveLength(0)
})

test('upstream cooldown rule templates keep edits stable when reordered and deleted', async ({ page }) => {
  await mockKeeperSettings(page)
  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()

  const card = page.locator('.upstream-cooldown-rules-panel')
  await card.getByRole('button', { name: /529.*上游异常/ }).click()
  await card.getByRole('button', { name: /503.*上游不可用/ }).click()
  const rules = page.getByTestId('upstream-cooldown-rule-card')
  await expect(rules).toHaveCount(2)
  await rules.nth(0).getByLabel('描述').fill('first upstream rule')
  await rules.nth(1).getByLabel('描述').fill('second upstream rule')

  await rules.nth(1).getByRole('button', { name: '上移规则 #2' }).click()
  await expect(rules.nth(0).getByLabel('错误码')).toHaveValue('503')
  await expect(rules.nth(0).getByLabel('描述')).toHaveValue('second upstream rule')
  await expect(rules.nth(1).getByLabel('错误码')).toHaveValue('529')
  await expect(rules.nth(1).getByLabel('描述')).toHaveValue('first upstream rule')

  await rules.nth(1).getByRole('button', { name: '删除规则 #2' }).click()
  await expect(rules).toHaveCount(1)
  await expect(rules.nth(0).getByLabel('描述')).toHaveValue('second upstream rule')
})

test('target lookup failure keeps saved targets visible as unavailable without blocking settings', async ({ page }) => {
  const mock = await mockKeeperSettings(page, {
    initialRules: [
      {
        status_code: 503,
        keywords: ['maintenance'],
        duration_minutes: 30,
        description: 'saved rule',
        target_ids: [removedTargetID],
      },
    ],
    failTargets: true,
  })
  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()

  const card = page.locator('.upstream-cooldown-rules-panel')
  const rule = page.getByTestId('upstream-cooldown-rule-card')
  await expect(rule.getByLabel('关键词')).toHaveValue('maintenance')
  await expect(rule.getByLabel('描述')).toHaveValue('saved rule')
  await expect(card.getByRole('alert')).toContainText('上游目标列表加载失败')
  await expect(rule).toContainText('包含 1 个已失效目标')
  const unavailableChip = rule.locator('.upstream-cooldown-target-chip')
  await expect(unavailableChip).toHaveClass(/is-unavailable/)
  await expect(unavailableChip).toContainText(`已失效 · ${removedTargetID}`)

  const picker = rule.getByRole('combobox', { name: '选择一个或多个上游', exact: true })
  await picker.evaluate(element => element.scrollIntoView({ block: 'center' }))
  await picker.click()
  await expect(page.locator('[data-slot="combobox-content"]').getByRole('option')).toContainText(`已失效 · ${removedTargetID}`)
  await page.keyboard.press('Escape')

  const savedRequest = page.waitForRequest(request => (
    new URL(request.url()).pathname === '/api/codex-keeper/settings' && request.method() === 'PUT'
  ))
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  const saved = (await savedRequest).postDataJSON() as {
    upstream_cooldown_rules: Array<Record<string, unknown>>
  }
  expect(saved.upstream_cooldown_rules[0]?.target_ids).toEqual([removedTargetID])
  expect(mock.writes).toHaveLength(1)
})
