import { readFileSync } from 'node:fs'
import { expect, test } from '@playwright/test'

const appVersion = readFileSync(new URL('../../../VERSION', import.meta.url), 'utf8').trim()

test('runtime version changes reload once and remove the cache-busting marker', async ({ page }) => {
  let serverVersion = appVersion
  let healthRequests = 0
  let loadEvents = 0
  page.on('load', () => { loadEvents += 1 })

  await page.route('**/api/auth/setup', route => route.fulfill({ json: { setup_required: false } }))
  await page.route('**/api/branding', route => route.fulfill({ json: {
    brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
  } }))
  await page.route('**/api/health**', route => {
    healthRequests += 1
    return route.fulfill({ json: { status: 'ok', version: serverVersion } })
  })

  await page.goto('/login?skipsso=true')
  await expect(page.locator('#login-username')).toBeVisible()
  await expect.poll(() => healthRequests).toBeGreaterThanOrEqual(1)
  expect(loadEvents).toBe(1)

  serverVersion = '999.0.0'
  const reloaded = page.waitForEvent('load')
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await reloaded

  await expect(page.locator('#login-username')).toBeVisible()
  await expect.poll(() => healthRequests).toBeGreaterThanOrEqual(2)
  expect(new URL(page.url()).searchParams.has('__cpa_v')).toBe(false)
  await page.waitForTimeout(150)
  expect(loadEvents).toBe(2)
})

test('runtime version polling refreshes an active tab without a focus event', async ({ page }) => {
  await page.clock.install()
  let serverVersion = appVersion
  let healthRequests = 0
  await page.route('**/api/auth/setup', route => route.fulfill({ json: { setup_required: false } }))
  await page.route('**/api/branding', route => route.fulfill({ json: {
    brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
  } }))
  await page.route('**/api/health**', route => {
    healthRequests += 1
    return route.fulfill({ json: { status: 'ok', version: serverVersion } })
  })

  await page.goto('/login?skipsso=true')
  await expect(page.locator('#login-username')).toBeVisible()
  await expect.poll(() => healthRequests).toBeGreaterThanOrEqual(1)

  serverVersion = '999.0.0'
  const reloaded = page.waitForEvent('load')
  await page.clock.fastForward(30_000)
  await reloaded
  await expect(page.locator('#login-username')).toBeVisible()
  expect(new URL(page.url()).searchParams.has('__cpa_v')).toBe(false)
})
