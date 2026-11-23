import { expect, test } from '@playwright/test'

const brand = {
  brand_name_zh: '租户网关', brand_subtitle_zh: '租户专属管理平台',
  brand_name_en: 'Acme eCloud', brand_subtitle_en: 'Tenant gateway console',
}

for (const lang of ['zh', 'en'] as const) {
  test(`login uses public ${lang} branding on desktop and mobile`, async ({ page }) => {
    await page.addInitScript(lang => localStorage.setItem('cpa-helper-language', lang), lang)
    await page.route('**/api/auth/setup', route => route.fulfill({ json: { setup_required: false } }))
    let brandingRequests = 0
    await page.route('**/api/branding', route => {
      brandingRequests++
      return route.fulfill({ json: brand })
    })
    await page.goto('/login?skipsso=true')
    const name = brand[`brand_name_${lang}`]
    const subtitle = brand[`brand_subtitle_${lang}`]
    await expect(page.locator('.brand-name')).toHaveText(name)
    await expect(page.locator('.brand-name')).toHaveCSS('text-transform', 'none')
    await expect(page.locator('.brand-subtitle')).toHaveText(subtitle)
    await expect(page.locator('.brand-name')).toBeVisible()
    await expect(page).toHaveTitle(`${name} - ${subtitle}`)
    await page.setViewportSize({ width: 375, height: 760 })
    await expect(page.locator('.brand-stage')).toBeHidden()
    await expect(page.locator('[data-slot="card-title"]')).toHaveText(name)
    await expect(page.locator('[data-slot="card-description"]')).toHaveText(subtitle)
    await expect(page.locator('#login-username')).toBeVisible()
    expect(brandingRequests).toBe(1)
  })
}

test('branding failure does not block first admin setup or replace setup instructions', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'en'))
  await page.route('**/api/auth/setup', route => route.fulfill({ json: { setup_required: true } }))
  await page.route('**/api/branding', route => route.fulfill({ status: 503, json: {} }))
  await page.goto('/login?skipsso=true')
  await expect(page.locator('.brand-name')).toHaveText('CPA-Helper')
  await expect(page.locator('[data-slot="card-title"]')).toHaveText('Create first admin account')
  await expect(page.getByRole('button', { name: 'Create and sign in' })).toBeVisible()
})
