import { expect, test, type Page } from '@playwright/test'

async function mockKeeperSettings(page: Page, initialRules: Array<{ account_type: string, priority: number }>) {
  const writes: Array<Record<string, unknown>> = []
  let settings = {
    schedule_cron: '*/30 * * * *',
    quota_threshold: 100,
    usage_timeout_seconds: 30,
    cpa_timeout_seconds: 30,
    max_retries: 2,
    reset_credit_lead_minutes: 60,
    worker_threads: 8,
    conditional_refresh_interval_seconds: 30,
    account_refresh_cache_minutes: 10,
    dry_run: true,
    enable_credential_websockets: false,
    auto_start_daemon: false,
    priority_rules: initialRules,
    cooldown_rules: [],
    next_run_times: [],
  }

  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') {
      return route.fulfill({ json: {
        id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '', created_at: '2026-11-13T00:00:00+08:00',
        is_admin: true, cas_bound: false, can_change_password: true, must_change_password: false, tags: [], permissions: ['*'], denied_permissions: [],
      } })
    }
    if (path === '/api/branding') {
      return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    }
    if (path === '/api/settings') {
      return route.fulfill({ json: {
        cliaproxy_url: 'http://127.0.0.1:8317', management_key: 'synthetic-key', model_request_url: '', model_request_extra_endpoints: [],
        cpamc_url: '/cpamc', brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
        collector_enabled: false, batch_size: 100, poll_interval_seconds: 2, retry_interval_seconds: 10, usage_detail_retention_days: 90,
        new_user_quota_unlimited: false, new_user_quota_daily_usd: 0, new_user_quota_weekly_usd: 0,
      } })
    }
    if (path === '/api/codex-keeper/settings') {
      if (route.request().method() === 'PUT') {
        const payload = route.request().postDataJSON() as Record<string, unknown>
        writes.push(payload)
        settings = { ...settings, ...payload, next_run_times: [] }
      }
      return route.fulfill({ json: settings })
    }
    if (path === '/api/codex-keeper/status') {
      return route.fulfill({ json: {
        daemon_running: false, running_modes: [], last_started_at: null, last_finished_at: null,
      } })
    }
    return route.fulfill({ json: {} })
  })
  return writes
}

test('priority rule inputs keep row order and focus while typing', async ({ page }) => {
  const writes = await mockKeeperSettings(page, [
    { account_type: 'pro_20x', priority: 10 },
    { account_type: 'plus', priority: 5 },
  ])
  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()

  const panel = page.locator('.priority-rules-panel')
  const table = panel.locator('.priority-table')
  const typeInputs = table.getByLabel('凭证类型')
  const priorityInputs = table.getByLabel('优先级')
  await expect(typeInputs).toHaveCount(2)
  await expect(typeInputs.nth(0)).toHaveValue('pro_20x')
  await expect(typeInputs.nth(1)).toHaveValue('plus')

  const plusPriority = priorityInputs.nth(1)
  await plusPriority.focus()
  await page.keyboard.press('Control+A')
  await page.keyboard.press('Backspace')
  await expect(plusPriority).toHaveValue('')
  await expect(plusPriority).toBeFocused()
  await page.keyboard.type('1')
  await expect(plusPriority).toHaveValue('1')
  await expect(plusPriority).toBeFocused()
  await expect(typeInputs.nth(0)).toHaveValue('pro_20x')
  await expect(typeInputs.nth(1)).toHaveValue('plus')
  await page.keyboard.type('2')
  await expect(plusPriority).toHaveValue('12')
  await expect(plusPriority).toBeFocused()
  await expect(typeInputs.nth(0)).toHaveValue('pro_20x')
  await expect(typeInputs.nth(1)).toHaveValue('plus')

  const plusType = typeInputs.nth(1)
  await plusType.focus()
  await page.keyboard.press('Control+A')
  await page.keyboard.type('plus_custom')
  await expect(plusType).toHaveValue('plus_custom')
  await expect(plusType).toBeFocused()
  await expect(plusPriority).toHaveValue('12')
  await expect(typeInputs.nth(0)).toHaveValue('pro_20x')

  await panel.getByRole('button', { name: '新增规则', exact: true }).click()
  await expect(typeInputs).toHaveCount(3)
  const newType = typeInputs.nth(2)
  await newType.focus()
  await page.keyboard.type('team')
  await expect(newType).toHaveValue('team')
  await expect(newType).toBeFocused()
  const newPriority = priorityInputs.nth(2)
  await newPriority.focus()
  await page.keyboard.press('Control+A')
  await page.keyboard.press('Backspace')
  await page.keyboard.type('12')
  await expect(newPriority).toHaveValue('12')
  await expect(newPriority).toBeFocused()
  await expect(typeInputs.nth(0)).toHaveValue('pro_20x')
  await expect(typeInputs.nth(1)).toHaveValue('plus_custom')
  await expect(typeInputs.nth(2)).toHaveValue('team')

  const save = page.waitForRequest(request => new URL(request.url()).pathname === '/api/codex-keeper/settings' && request.method() === 'PUT')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  const payload = (await save).postDataJSON()
  expect(writes).toHaveLength(1)
  expect(payload.priority_rules).toEqual([
    { account_type: 'pro_20x', priority: 10 },
    { account_type: 'plus_custom', priority: 12 },
    { account_type: 'team', priority: 12 },
  ])
})

test('blank and duplicate priority rules remain invalid on save', async ({ page }) => {
  const writes = await mockKeeperSettings(page, [
    { account_type: 'pro_20x', priority: 10 },
  ])
  await page.goto('/admin/settings')
  await page.getByRole('tab', { name: '凭证巡检', exact: true }).click()

  const panel = page.locator('.priority-rules-panel')
  const table = panel.locator('.priority-table')
  const priorityInput = table.getByLabel('优先级').first()
  await priorityInput.focus()
  await page.keyboard.press('Control+A')
  await page.keyboard.press('Backspace')
  await expect(priorityInput).toHaveValue('')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect(page.getByText('凭证类型不可为空或重复，优先级必须在 0 ~ 20').first()).toBeVisible()
  expect(writes).toHaveLength(0)

  await priorityInput.focus()
  await page.keyboard.type('12')
  await panel.getByRole('button', { name: '新增规则', exact: true }).click()
  await table.getByLabel('凭证类型').nth(1).fill('PRO_20X')
  await table.getByLabel('优先级').nth(1).fill('12')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect(page.getByText('凭证类型不可为空或重复，优先级必须在 0 ~ 20').first()).toBeVisible()
  expect(writes).toHaveLength(0)
})
