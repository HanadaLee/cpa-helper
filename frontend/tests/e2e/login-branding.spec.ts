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
    const heading = page.getByRole('heading', { name, exact: true })
    await expect(heading).toBeVisible()
    await expect(heading).toHaveCSS('text-transform', 'none')
    await expect(page.getByText(subtitle, { exact: true })).toBeVisible()
    await expect(page).toHaveTitle(`${name} - ${subtitle}`)
    for (const width of [1440, 375]) {
      await page.setViewportSize({ width, height: 760 })
      await expect(heading).toBeVisible()
      const card = await page.locator('[data-slot="card"]').boundingBox()
      expect(Math.abs(card!.x + card!.width / 2 - width / 2)).toBeLessThan(2)
    }
    await expect(page.locator('#login-username')).toBeVisible()
    expect(brandingRequests).toBe(1)
  })
}

test('branding failure does not block first admin setup or replace setup instructions', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'en'))
  await page.route('**/api/auth/setup', route => route.fulfill({ json: { setup_required: true } }))
  await page.route('**/api/branding', route => route.fulfill({ status: 503, json: {} }))
  await page.goto('/login?skipsso=true')
  await expect(page.getByRole('heading', { name: 'CPA-Helper', exact: true })).toBeVisible()
  await expect(page.locator('[data-slot="card-title"]')).toHaveText('Create first admin account')
  await expect(page.getByRole('button', { name: 'Create and sign in' })).toBeVisible()
})
