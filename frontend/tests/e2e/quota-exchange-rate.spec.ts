import { expect, test } from '@playwright/test'
import { exchangeRate } from './helpers/exchange-rate'

test('member quotas switch between USD and CNY while preserving unlimited periods', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), route => {
    const { pathname } = new URL(route.request().url())
    if (pathname === '/api/auth/me') return route.fulfill({ json: {
      id: 2, username: 'member', nickname: 'Member', is_admin: false, email: '', avatar: '',
      created_at: '2026-12-01T00:00:00+08:00', cas_bound: false, oidc_bound: false, can_change_password: true,
      must_change_password: false, can_view_account_status: false, can_view_usage_history: true,
    } })
    if (pathname === '/api/exchange-rate') return route.fulfill({ json: exchangeRate })
    if (pathname === '/api/account/quota') return route.fulfill({ json: {
      unlimited: false, available_usd: 4.48454, cards_remaining_usd: 3.25, cards_total_usd: 5,
      limits_remaining_usd: 1.23454, daily_remaining_usd: 1.23454, daily_used_usd: 0.76546, daily_quota_usd: 2,
      weekly_remaining_usd: null, weekly_quota_usd: null, weekly_used_usd: 0,
      daily_resets_at: '2026-12-16T00:00:00+08:00', weekly_resets_at: '2026-12-21T00:00:00+08:00',
      paused: false, can_create_keys: true, unpriced_records: 0,
    } })
    if (pathname.startsWith('/api/account/quota/')) return route.fulfill({ json: { items: [], total: 0 } })
    return route.fulfill({ json: {} })
  })
  await page.goto('/account/quota')
  const cards = page.locator('[data-slot="card"]')
  const available = cards.filter({ hasText: '可用余额' })
  const cardBalance = cards.filter({ hasText: '额度卡余额' })
  const dailyQuota = page.getByTestId('quota-limits').locator('.quota-progress').filter({ hasText: '日配额' })
  await expect(available).toContainText('$4.4845')
  await expect(available).not.toContainText('¥')
  await expect(cardBalance).toContainText('$3.2500')
  await expect(dailyQuota.locator('.quota-amount')).toContainText('$1.2345 / $2.0000')
  await expect(dailyQuota.locator('.quota-amount')).not.toContainText('¥')
  await expect(page.getByRole('progressbar', { name: '日配额' })).toHaveAttribute('aria-valuetext', '剩余 $1.2345 / $2.0000')
  await expect(page.getByRole('progressbar', { name: '周配额' })).toHaveAttribute('aria-valuetext', '剩余 无限制')

  await page.getByTestId('currency-toggle').click()
  await expect(available).toContainText('¥32.5129')
  await expect(available).not.toContainText('$')
  await expect(cardBalance).toContainText('¥23.5625')
  await expect(dailyQuota.locator('.quota-amount')).toContainText('¥8.9504 / ¥14.5000')
  await expect(page.getByRole('progressbar', { name: '日配额' })).toHaveAttribute('aria-valuetext', '剩余 ¥8.9504 / ¥14.5000')
})
