import { expect, test, type Page } from '@playwright/test'

const forcedOIDC = {
  setup_required: false,
  cas_enabled: true,
  cas_default_login: false,
  oidc_enabled: true,
  sso_default_login: 'oidc',
}

async function mockPublicEndpoints(page: Page) {
  await page.route('**/api/health**', route => route.fulfill({ json: { status: 'ok' } }))
  await page.route('**/api/branding', route => route.fulfill({ json: {
    brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test',
  } }))
}

test('forced SSO redirects normal and unauthorized sessions to the provider', async ({ page }) => {
  await mockPublicEndpoints(page)
  await page.route('**/api/auth/setup', route => route.fulfill({ json: forcedOIDC }))
  await page.route('**/api/auth/me', route => route.fulfill({
    status: 401,
    json: { detail: { code: 'authentication_failed', message: '登录会话已失效' } },
  }))
  await page.route('**/oidc/login?**', route => route.fulfill({
    contentType: 'text/html',
    body: '<h1>OIDC redirect target</h1>',
  }))

  await page.goto('/login?redirect=%2Faccount%2Fquota')
  await expect(page).toHaveURL(/\/oidc\/login\?returnTo=%2Faccount%2Fquota$/)
  await expect(page.getByRole('heading', { name: 'OIDC redirect target' })).toBeVisible()

  await page.goto('/admin/usage')
  await expect(page).toHaveURL(/\/oidc\/login\?returnTo=%2Fadmin%2Fusage$/)
  await expect(page.getByRole('heading', { name: 'OIDC redirect target' })).toBeVisible()
})

test('SSO status pages do not expose local login while manual skip-SSO still works', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await mockPublicEndpoints(page)
  await page.route('**/api/auth/setup', route => route.fulfill({ json: forcedOIDC }))
  await page.route('**/oidc/login?**', route => route.fulfill({
    contentType: 'text/html',
    body: '<h1>OIDC redirect target</h1>',
  }))

  await page.goto('/login?sso_error=oidc')
  await expect(page).toHaveURL(/\/login\?sso_error=oidc$/)
  await expect(page.getByText('OIDC 登录未完成，请重试。', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: '使用 OIDC 登录' })).toBeVisible()
  await expect(page.getByRole('link', { name: '使用 CAS 登录' })).toBeVisible()
  await expect(page.getByLabel('账号', { exact: true })).toHaveCount(0)

  await page.goto('/login?sso_logout=complete')
  await expect(page).toHaveURL(/\/login\?sso_logout=complete$/)
  await expect(page.getByRole('link', { name: '使用 OIDC 登录' })).toBeVisible()
  await expect(page.getByLabel('账号', { exact: true })).toHaveCount(0)

  await page.goto('/login?sso_logout=local')
  await expect(page).toHaveURL(/\/login\?sso_logout=local$/)
  await expect(page.getByText('已退出本平台；身份服务未完成退出，如需切换账号请前往身份服务退出。', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: '使用 OIDC 登录' })).toBeVisible()
  await expect(page.getByLabel('账号', { exact: true })).toHaveCount(0)

  await page.goto('/login?skipsso=true')
  await expect(page).toHaveURL(/\/login\?skipsso=true$/)
  await expect(page.getByLabel('账号', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: '使用 OIDC 登录' })).toBeVisible()
})
