import { expect, test, type Page } from '@playwright/test'

const emptySync = { last_success_at: null, last_error: '', updated_at: null }

const admin = {
  id: 1, username: 'admin', nickname: 'Admin', email: '', avatar: '',
  created_at: '2026-12-17T00:00:00+08:00', is_admin: true, cas_bound: false, oidc_bound: false,
  can_change_password: true, must_change_password: false, tags: [], permissions: ['*'], denied_permissions: [],
}

const users = [
  { id: 1, username: 'admin', nickname: 'Admin', is_admin: true, disabled: false, api_key_count: 1, tag_ids: [] },
  { id: 2, username: 'alice', nickname: 'Alice', is_admin: false, disabled: false, api_key_count: 2, tag_ids: [7] },
]

const longUserTagName = 'enterprise-cross-region-observability-production-critical-workload-0123456789'
const longResourceTagName = '资料归档与跨区域生产环境专用认证凭证高优先级资源标签名称'

const regularUserTags = [
  { id: 7, name: 'VIP', description: 'Priority users', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', user_ids: [2], system_key: '', is_system: false },
  { id: 8, name: 'Ops', description: 'Operations', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', user_ids: [], system_key: '', is_system: false },
  { id: 9, name: longUserTagName, description: 'Long tag name', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', user_ids: [], system_key: '', is_system: false },
]

const systemUserTags = [
  { id: -1, name: '所有用户', description: '系统中的全部用户', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', user_ids: [1, 2], system_key: 'all_users', is_system: true },
  { id: -2, name: '未分组用户', description: '未加入任何普通用户标签的用户', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', user_ids: [1], system_key: 'ungrouped_users', is_system: true },
  { id: -3, name: '全局管理员', description: '拥有全部平台管理权限', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', user_ids: [1], system_key: 'administrator', is_system: true },
]

const permissionCatalog = [
  { key: 'insights.usage.read', group: 'insights', label: '查看用量分析', label_en: 'View usage analytics', description: '查看全站用量分析', description_en: 'View site-wide usage analytics' },
  { key: 'credentials.manage', group: 'credentials', label: '管理凭证', label_en: 'Manage credentials', description: '管理凭证与巡检', description_en: 'Manage credentials and inspection' },
]

const userTags = [...systemUserTags, ...regularUserTags]

const regularResourceTags = [
  {
    id: 12, name: 'Production', description: 'Production resources',
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
    upstreams: [{ credential_id: 'cpa-helper-123', fingerprint: 'abc', key: 'cpa-helper-123' }], auth_files: ['fixture.json'], system_key: '', is_system: false,
  },
  {
    id: 13, name: longResourceTagName, description: 'Long resource tag name',
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
    upstreams: [], auth_files: [], system_key: '', is_system: false,
  },
]

const systemResourceTags = [
  { id: -1, name: '所有凭证', description: '全部认证凭证和上游 API Key', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', upstreams: [], auth_files: [], system_key: 'all_credentials', is_system: true },
  { id: -2, name: '未分组凭证', description: '未加入任何普通资源标签的认证凭证和上游 API Key', created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', upstreams: [], auth_files: [], system_key: 'ungrouped_credentials', is_system: true },
]

const resourceTags = [...systemResourceTags, ...regularResourceTags]

const accessResources = {
  upstreams: [
    { section: 'codex-api-key', family: 'codex', group_index: 0, key_index: 0, group_name: 'team', credential_id: 'cpa-helper-123', key: 'cpa-helper-123', fingerprint: 'abc', base_url: 'https://upstream.example/v1', key_hint: 'upst••••-one', assignable: true },
  ],
  credentials: [
    { name: 'fixture.json', key: 'fixture.json', provider: 'codex', email: 'fixture@example.invalid', label: 'Fixture' },
  ],
  core_error: '', sync: emptySync,
}

async function mockAdmin(page: Page) {
  await page.addInitScript(() => localStorage.setItem('cpa-helper-language', 'zh'))
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: admin })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    return route.fulfill({ json: {} })
  })
}

async function expectNoDesktopVerticalOverflow(page: Page) {
  await expect.poll(() => page.locator('.content-scroll').evaluate(element => element.scrollHeight <= element.clientHeight + 1)).toBe(true)
}

async function expectTruncatedTagBadge(page: Page, name: string) {
  const badge = page.locator('[data-slot="table-body"] tr').filter({ hasText: name }).locator('[data-slot="badge"]').filter({ hasText: name }).first()
  await expect(badge).toHaveAttribute('title', name)
  const text = badge.locator('span')
  await expect(text).toHaveText(name)
  const style = await text.evaluate(element => {
    const computed = getComputedStyle(element)
    return {
      clientWidth: element.clientWidth,
      scrollWidth: element.scrollWidth,
      textOverflow: computed.textOverflow,
      textAlign: computed.textAlign,
      scrollLeft: element.scrollLeft,
    }
  })
  expect(style.scrollWidth).toBeGreaterThan(style.clientWidth)
  expect(style.textOverflow).toBe('ellipsis')
  expect(['left', 'start']).toContain(style.textAlign)
  expect(style.scrollLeft).toBe(0)
}

test('sidebar fits full navigation at review height and scrolls internally without native chrome', async ({ page }) => {
  await mockAdmin(page)
  await page.setViewportSize({ width: 1012, height: 821 })
  await page.goto('/admin/tags')

  const sidebar = page.locator('.app-sidebar')
  const menu = sidebar.locator('.sider-menu')
  const navigation = sidebar.locator('[data-navigation="true"]')
  const header = sidebar.locator('[data-sidebar="header"]')
  const footer = sidebar.locator('[data-sidebar="footer"]')
  await expect(navigation).toHaveCount(17)
  await expect.poll(() => menu.evaluate(element => element.scrollHeight <= element.clientHeight + 1)).toBe(true)
  await expect.poll(() => navigation.evaluateAll(elements => elements.every(element => {
    const bounds = element.getBoundingClientRect()
    return bounds.top >= 0 && bounds.bottom <= window.innerHeight
  }))).toBe(true)
  expect(await navigation.evaluateAll(elements => [...new Set(elements.map(element => `${getComputedStyle(element).fontSize}/${element.getBoundingClientRect().height}`))])).toEqual(['14px/32'])
  expect(await sidebar.locator('[data-sidebar="group-label"]').evaluateAll(elements => elements.map(element => element.getBoundingClientRect().height))).toEqual([20, 20, 20, 20, 20])
  expect(await sidebar.locator('[data-sidebar="group"]').evaluateAll(groups => groups.slice(1).map((group, index) => (
    Math.round(group.getBoundingClientRect().top - groups[index]!.getBoundingClientRect().bottom)
  )))).toEqual([8, 8, 8, 8])
  await page.screenshot({ path: 'test-results/sidebar-review-821.png', animations: 'disabled' })

  await page.setViewportSize({ width: 1012, height: 640 })
  await expect.poll(() => menu.evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true)
  expect(await menu.evaluate(element => {
    const computed = getComputedStyle(element)
    return { overflowY: computed.overflowY, scrollbarWidth: computed.scrollbarWidth, overscrollBehaviorY: computed.overscrollBehaviorY, horizontalOverflow: element.scrollWidth - element.clientWidth }
  })).toEqual({ overflowY: 'auto', scrollbarWidth: 'none', overscrollBehaviorY: 'contain', horizontalOverflow: 0 })
  expect(await page.evaluate(() => ({ document: document.documentElement.scrollHeight - window.innerHeight, body: document.body.scrollHeight - window.innerHeight }))).toEqual({ document: 0, body: 0 })
  const pinnedEdges = async () => ({
    header: await header.evaluate(element => element.getBoundingClientRect().toJSON()),
    footer: await footer.evaluate(element => element.getBoundingClientRect().toJSON()),
  })
  const edgesBefore = await pinnedEdges()
  const menuBox = await menu.boundingBox()
  expect(menuBox).not.toBeNull()
  await page.mouse.move(menuBox!.x + menuBox!.width / 2, menuBox!.y + menuBox!.height / 2)
  await page.mouse.wheel(0, 180)
  await expect.poll(() => menu.evaluate(element => element.scrollTop)).toBeGreaterThan(0)
  expect(await pinnedEdges()).toEqual(edgesBefore)

  await menu.evaluate(element => { element.scrollTop = 0 })
  await navigation.first().focus()
  for (let index = 1; index < 17; index += 1) {
    await page.keyboard.press('Tab')
  }
  await expect(navigation.last()).toBeFocused()
  await expect(navigation.last()).toBeInViewport()
  expect(await menu.evaluate(element => element.scrollTop)).toBeGreaterThan(0)
  expect(await pinnedEdges()).toEqual(edgesBefore)
  await page.screenshot({ path: 'test-results/sidebar-review-640.png', animations: 'disabled' })

  await page.getByRole('button', { name: /打开导航|Open navigation/ }).click()
  await expect(page.locator('div[data-state="collapsed"][data-side="left"]')).toBeVisible()
  await expect.poll(() => menu.evaluate(element => element.scrollWidth <= element.clientWidth && element.scrollHeight > element.clientHeight)).toBe(true)
  const collapsedBox = await page.locator('[data-slot="sidebar-container"]').boundingBox()
  const collapsedHeader = await header.boundingBox()
  const collapsedFooter = await footer.boundingBox()
  expect(collapsedBox).not.toBeNull()
  expect(collapsedHeader).not.toBeNull()
  expect(collapsedFooter).not.toBeNull()
  expect(collapsedHeader!.y).toBeGreaterThanOrEqual(collapsedBox!.y)
  expect(collapsedFooter!.y + collapsedFooter!.height).toBeLessThanOrEqual(collapsedBox!.y + collapsedBox!.height + 1)
  expect(collapsedHeader!.y + collapsedHeader!.height).toBeLessThanOrEqual(collapsedFooter!.y)
})

test('tag management creates user and resource tags with the new API contract', async ({ page }) => {
  await mockAdmin(page)
  let savedUserTag: Record<string, unknown> | null = null
  let savedResourceTag: Record<string, unknown> | null = null
  await page.route(url => url.pathname.startsWith('/api/access/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/access/user-tags' && request.method() === 'GET') return route.fulfill({ json: { items: userTags, sync: emptySync } })
    if (path === '/api/access/users') return route.fulfill({ json: { items: users, tags: userTags, sync: emptySync } })
    if (path === '/api/access/user-tags' && request.method() === 'POST') {
      savedUserTag = request.postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { item: { ...regularUserTags[0], ...savedUserTag, id: 9 }, sync: emptySync } })
    }
    if (path === '/api/access/resource-tags' && request.method() === 'GET') return route.fulfill({ json: { items: resourceTags, sync: emptySync } })
    if (path === '/api/access/resources') return route.fulfill({ json: accessResources })
    if (path === '/api/access/resource-tags' && request.method() === 'POST') {
      savedResourceTag = request.postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { item: { ...regularResourceTags[0], ...savedResourceTag, id: 13 }, sync: emptySync } })
    }
    return route.fulfill({ json: { items: [], sync: emptySync } })
  })

  await page.goto('/admin/tags')
  await expect(page.locator('[data-page-title]')).toContainText('标签管理')
  const sidebar = page.locator('[data-slot="sidebar-container"]')
  await expect(sidebar.locator('[data-sidebar="content"] [data-sidebar="separator"]')).toHaveCount(0)
  const border = await page.locator('.app-header').evaluate(element => getComputedStyle(element).borderBottomColor)
  await expect(sidebar).toHaveCSS('border-right-color', border)
  for (const section of ['洞察', '访问控制', '网关资源', '系统', '我的网关']) {
    await expect(page.locator('.app-sidebar').getByText(section, { exact: true })).toBeVisible()
  }
  await expect(page.getByRole('tab', { name: '用户标签' })).toBeVisible()
  await expect(page.getByText('VIP').first()).toBeVisible()
  const builtInUserRows = page.locator('tr[data-system-tag="true"]')
  await expect(builtInUserRows).toHaveCount(3)
  const allUsersRow = builtInUserRows.filter({ hasText: '所有用户' })
  await expect(allUsersRow).toContainText('内置')
  await expect(allUsersRow).toContainText('Admin、Alice')
  await expect(allUsersRow).toContainText('只读')
  await expect(allUsersRow.getByRole('button')).toHaveCount(0)
  const ungroupedUsersRow = builtInUserRows.filter({ hasText: '未分组用户' })
  await expect(ungroupedUsersRow).toContainText('内置')
  await expect(ungroupedUsersRow).toContainText('Admin')
  await expect(ungroupedUsersRow.getByRole('button')).toHaveCount(0)
  const adminTagRow = builtInUserRows.filter({ hasText: '全局管理员' })
  await expect(adminTagRow.getByRole('button')).toHaveCount(0)
  await expect(page.getByRole('columnheader', { name: '管理权限', exact: true })).toHaveCount(0)
  await expectNoDesktopVerticalOverflow(page)
  const tagTabs = page.getByRole('tablist', { name: '标签类型' })
  await expect(page.locator('[data-slot="tabs"]').first()).toHaveCSS('flex-direction', 'column')
  await expect(tagTabs.getByRole('tab', { selected: true })).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  const tagTabsBox = await tagTabs.boundingBox()
  expect(tagTabsBox).not.toBeNull()
  expect(tagTabsBox!.height).toBeLessThanOrEqual(40)
  expect(tagTabsBox!.width).toBeLessThan(300)
  await expectTruncatedTagBadge(page, longUserTagName)
  await page.screenshot({ path: 'test-results/tag-review-desktop.png', animations: 'disabled' })
  await page.getByRole('button', { name: '删除 VIP' }).click()
  const deleteConfirmation = page.getByRole('alertdialog')
  await expect(deleteConfirmation).toContainText('自动解除关联，并删除不再包含用户标签的策略')
  await deleteConfirmation.getByRole('button', { name: '取消', exact: true }).click()

  await page.getByRole('button', { name: '新增用户标签' }).click()
  const userDialog = page.getByRole('dialog')
  await expect(userDialog.getByText('平台管理权限', { exact: true })).toHaveCount(0)
  await userDialog.locator('#user-tag-name').fill('Engineering')
  await userDialog.locator('#user-tag-description').fill('Engineering team')
  await userDialog.locator('label').filter({ hasText: 'Alice' }).getByRole('checkbox').click()
  await userDialog.getByRole('button', { name: '创建', exact: true }).click()
  await expect.poll(() => savedUserTag).not.toBeNull()
  expect(savedUserTag).toMatchObject({ name: 'Engineering', description: 'Engineering team', user_ids: [2] })

  await page.getByRole('tab', { name: '资源标签' }).click()
  await expect(page.getByText('Production').first()).toBeVisible()
  const builtInResourceRows = page.locator('tr[data-system-tag="true"]')
  await expect(builtInResourceRows).toHaveCount(2)
  const allCredentialsRow = builtInResourceRows.filter({ hasText: '所有凭证' })
  await expect(allCredentialsRow).toContainText('内置')
  await expect(allCredentialsRow).toContainText('2 项资源（1 个上游 · 1 份凭证）')
  await expect(allCredentialsRow).toContainText('只读')
  await expect(allCredentialsRow.getByRole('button')).toHaveCount(0)
  const ungroupedCredentialsRow = builtInResourceRows.filter({ hasText: '未分组凭证' })
  await expect(ungroupedCredentialsRow).toContainText('内置')
  await expect(ungroupedCredentialsRow).toContainText('0 项资源（0 个上游 · 0 份凭证）')
  await expect(ungroupedCredentialsRow.getByRole('button')).toHaveCount(0)
  await expectNoDesktopVerticalOverflow(page)
  await expect(page.locator('tbody tr').filter({ hasText: 'Production' }).locator('[data-slot="badge"]')).toHaveText('Production')
  await expectTruncatedTagBadge(page, longResourceTagName)
  await page.getByRole('button', { name: '删除 Production' }).click()
  const resourceDeleteConfirmation = page.getByRole('alertdialog')
  await expect(resourceDeleteConfirmation).toContainText('失去最后一个资源标签且没有权限类型的策略会被删除')
  await expect(resourceDeleteConfirmation).toContainText('不再匹配允许策略的资源会继续保持无访问权限')
  await resourceDeleteConfirmation.getByRole('button', { name: '取消', exact: true }).click()
  await page.getByRole('button', { name: '新增资源标签' }).click()
  const resourceDialog = page.getByRole('dialog')
  await resourceDialog.locator('#resource-tag-name').fill('Staging')
  await resourceDialog.locator('[data-access-panel="upstreams"] label').first().getByRole('checkbox').click()
  await resourceDialog.locator('[data-access-panel="credentials"] label').first().getByRole('checkbox').click()
  await resourceDialog.getByRole('button', { name: '创建', exact: true }).click()
  await expect.poll(() => savedResourceTag).not.toBeNull()
  expect(savedResourceTag).toMatchObject({ name: 'Staging', upstreams: ['cpa-helper-123'], auth_files: ['fixture.json'] })

  await page.setViewportSize({ width: 390, height: 844 })
  const tagTable = page.getByRole('tabpanel').locator('[data-slot="table-container"]')
  await expect.poll(() => tagTable.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  await expect(page.getByRole('button', { name: '编辑 Production' })).toBeInViewport()
  await page.getByRole('tab', { name: '用户标签' }).click()
  const mobileTabsBox = await tagTabs.boundingBox()
  expect(mobileTabsBox).not.toBeNull()
  expect(mobileTabsBox!.height).toBeLessThanOrEqual(40)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1)).toBe(true)
  const mobileEdit = page.getByRole('button', { name: '编辑 VIP' })
  await expect(mobileEdit).toBeInViewport()
  expect(await tagTable.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  await expect(tagTabs.getByRole('tab', { selected: true })).toHaveText('用户标签')
  await page.screenshot({ path: 'test-results/tag-review-mobile.png', animations: 'disabled' })
  await mobileEdit.click()
  await expect(page.getByRole('dialog')).toContainText('编辑用户标签')
  await page.getByRole('dialog').getByRole('button', { name: '取消', exact: true }).click()
})

test('confirming a tag deletion only sends DELETE for that tag and refreshes its list', async ({ page }) => {
  await mockAdmin(page)
  const mutations: string[] = []
  await page.route(url => url.pathname.startsWith('/api/access/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() !== 'GET') {
      mutations.push(`${request.method()} ${path}`)
      return route.fulfill({ json: { sync: emptySync } })
    }
    if (path === '/api/access/resources') return route.fulfill({ json: accessResources })
    if (path === '/api/access/users') return route.fulfill({ json: { items: users, tags: userTags, sync: emptySync } })
    const tags = path === '/api/access/user-tags' ? userTags : resourceTags
    const items = tags.filter(tag => !mutations.includes(`DELETE ${path}/${tag.id}`))
    return route.fulfill({ json: { items, sync: emptySync } })
  })
  await page.goto('/admin/tags')
  for (const [tab, name] of [['用户标签', 'VIP'], ['资源标签', 'Production']]) {
    await page.getByRole('tab', { name: tab }).click()
    const remove = page.getByRole('button', { name: `删除 ${name}`, exact: true })
    await remove.click()
    await page.getByRole('alertdialog').getByRole('button', { name: '删除', exact: true }).click()
    await expect(remove).toHaveCount(0)
    await expect(page.locator('tbody tr').first()).toBeVisible()
  }
  expect(mutations).toEqual(['DELETE /api/access/user-tags/7', 'DELETE /api/access/resource-tags/12'])
})

test('authorization policies support allow, deny, enabled and direct toggling', async ({ page }) => {
  await mockAdmin(page)
  let created: Record<string, unknown> | null = null
  let toggled: Record<string, unknown> | null = null
  let releaseToggle!: () => void
  const toggleGate = new Promise<void>((resolve) => { releaseToggle = resolve })
  const policy = {
    id: 5, name: 'VIP access', description: 'VIP team', effect: 'allow', enabled: true,
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00', user_tag_ids: [7], resource_tag_ids: [12],
    permissions: ['insights.usage.read'], system_key: '', is_system: false,
  }
  const secondPolicy = { ...policy, id: 6, name: 'Guest access', description: 'Guest team' }
  await page.route(url => url.pathname.startsWith('/api/access/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/access/policies' && request.method() === 'GET') return route.fulfill({ json: { items: [policy, secondPolicy], sync: emptySync, permission_catalog: permissionCatalog } })
    if (path === '/api/access/user-tags') return route.fulfill({ json: { items: userTags, sync: emptySync } })
    if (path === '/api/access/resource-tags') return route.fulfill({ json: { items: resourceTags, sync: emptySync } })
    if (path === '/api/access/policies' && request.method() === 'POST') {
      created = request.postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { item: { ...policy, ...created, id: 6 }, sync: emptySync } })
    }
    if (path === '/api/access/policies/5' && request.method() === 'PUT') {
      toggled = request.postDataJSON() as Record<string, unknown>
      await toggleGate
      return route.fulfill({ json: { item: { ...policy, ...toggled }, sync: emptySync } })
    }
    return route.fulfill({ json: { items: [], sync: emptySync } })
  })

  await page.goto('/admin/access-policies')
  await expect(page.locator('[data-page-title]')).toContainText('授权策略')
  await expect(page.getByText('VIP access').first()).toBeVisible()
  await expectNoDesktopVerticalOverflow(page)
  await page.getByRole('switch', { name: '停用 VIP access' }).click()
  await expect.poll(() => toggled).not.toBeNull()
  await expect(page.getByRole('switch').nth(0)).toBeDisabled()
  await expect(page.getByRole('switch').nth(1)).toBeDisabled()
  releaseToggle()
  await expect(page.getByRole('switch').nth(0)).toBeEnabled()
  expect(toggled).toMatchObject({ effect: 'allow', enabled: false, user_tag_ids: [7], resource_tag_ids: [12], permissions: ['insights.usage.read'] })

  await page.getByRole('button', { name: '新建策略' }).click()
  const dialog = page.getByRole('dialog')
  const userTagChoices = dialog.locator('[data-access-panel="user-tags"] label')
  const resourceTagChoices = dialog.locator('[data-access-panel="resource-tags"] label')
  const userTagPanel = dialog.locator('[data-access-panel="user-tags"]')
  const resourceTagPanel = dialog.locator('[data-access-panel="resource-tags"]')
  const permissionPanel = dialog.locator('[data-access-panel="permissions"]')
  const [userTagBox, resourceTagBox, permissionBox] = await Promise.all([
    userTagPanel.boundingBox(), resourceTagPanel.boundingBox(), permissionPanel.boundingBox(),
  ])
  expect(userTagBox).not.toBeNull()
  expect(resourceTagBox).not.toBeNull()
  expect(permissionBox).not.toBeNull()
  expect(userTagBox!.width).toBeGreaterThan(resourceTagBox!.width)
  expect(resourceTagBox!.y).toBeGreaterThanOrEqual(userTagBox!.y + userTagBox!.height)
  expect(Math.abs(resourceTagBox!.y - permissionBox!.y)).toBeLessThanOrEqual(1)
  expect(permissionBox!.x).toBeGreaterThan(resourceTagBox!.x)
  await expect(userTagChoices.nth(0)).toContainText('所有用户')
  await expect(userTagChoices.nth(0)).toContainText('内置')
  await expect(userTagChoices.nth(1)).toContainText('未分组用户')
  await expect(resourceTagChoices.nth(0)).toContainText('所有凭证')
  await expect(resourceTagChoices.nth(0)).toContainText('内置')
  await expect(resourceTagChoices.nth(1)).toContainText('未分组凭证')
  await dialog.locator('#policy-name').fill('Block guests')
  await dialog.locator('#policy-effect').click()
  await page.getByRole('option', { name: '拒绝', exact: true }).click()
  await dialog.locator('#policy-enabled').click()
  const submit = dialog.getByRole('button', { name: '创建', exact: true })
  await expect(submit).toBeDisabled()
  await userTagChoices.filter({ hasText: 'VIP' }).getByRole('checkbox').click()
  await expect(submit).toBeDisabled()
  await permissionPanel.getByRole('checkbox', { name: '查看用量分析', exact: true }).click()
  await expect(submit).toBeEnabled()
  await resourceTagChoices.filter({ hasText: 'Production' }).getByRole('checkbox').click()
  await expect(submit).toBeEnabled()
  await submit.click()
  await expect.poll(() => created).not.toBeNull()
  expect(created).toMatchObject({ name: 'Block guests', effect: 'deny', enabled: false, user_tag_ids: [7], resource_tag_ids: [12], permissions: ['insights.usage.read'] })
})

test('built-in administrator policy stays read-only', async ({ page }) => {
  await mockAdmin(page)
  const systemPolicy = {
    id: 1, name: '全局管理员权限', description: '拥有全部平台管理权限', effect: 'allow', enabled: true,
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
    user_tag_ids: [-3], resource_tag_ids: [], permissions: ['*'], system_key: 'administrator', is_system: true,
  }
  await page.route(url => url.pathname.startsWith('/api/access/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/access/policies' && request.method() === 'GET') {
      return route.fulfill({ json: { items: [systemPolicy], sync: emptySync, permission_catalog: permissionCatalog } })
    }
    if (path === '/api/access/user-tags') return route.fulfill({ json: { items: userTags, sync: emptySync } })
    if (path === '/api/access/resource-tags') return route.fulfill({ json: { items: resourceTags, sync: emptySync } })
    return route.fulfill({ json: { items: [], sync: emptySync } })
  })

  await page.goto('/admin/access-policies')
  const row = page.locator('tbody tr').filter({ hasText: '全局管理员权限' })
  await expect(row).toContainText('内置')
  await expect(row).toContainText('全部权限')
  await expect(row.getByRole('switch')).toBeDisabled()
  await expect(row.getByRole('button')).toHaveCount(0)
  await expect(row).toContainText('只读')
})

test('user editor saves user tag membership through tag_ids', async ({ page }) => {
  await mockAdmin(page)
  let updatedPayload: Record<string, unknown> | null = null
  const user = {
    id: 2, username: 'alice', is_admin: false, nickname: 'Alice', disabled_at: null, password_set: true,
    created_at: '2026-12-17T00:00:00+08:00', updated_at: '2026-12-17T00:00:00+08:00',
    api_keys: [], key_count: 1, records: 0, success_records: 0, failed_records: 0, total_tokens: 0,
    today_records: 0, today_success_records: 0, today_failed_records: 0, today_input_tokens: 0,
    today_output_tokens: 0, today_cached_tokens: 0, today_reasoning_tokens: 0, today_total_tokens: 0,
    today_estimated_cost_usd: 0, today_unpriced_records: 0, first_seen_at: null, last_seen_at: null,
    last_provider: null, last_model: null, providers: [], models: [], tags: [{ id: 7, name: 'VIP' }],
    quota: { unlimited: false, cards_remaining_usd: 0, cards_total_usd: 0, limits_remaining_usd: 100, available_usd: 100, daily_quota_usd: 100, weekly_quota_usd: 100, daily_used_usd: 0, weekly_used_usd: 0, daily_remaining_usd: 100, weekly_remaining_usd: 100, daily_resets_at: '', weekly_resets_at: '', paused: false, pause_reason: null, sync_error: null, unpriced_records: 0 },
  }
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/auth/me') return route.fulfill({ json: admin })
    if (path === '/api/branding') return route.fulfill({ json: { brand_name_zh: 'Gateway', brand_name_en: 'Gateway', brand_subtitle_zh: '测试', brand_subtitle_en: 'Test' } })
    if (path === '/api/users' && request.method() === 'GET') return route.fulfill({ json: [user] })
    if (path === '/api/access/user-tags') return route.fulfill({ json: { items: userTags, sync: emptySync } })
    if (path === '/api/users/2' && request.method() === 'PUT') {
      updatedPayload = request.postDataJSON() as Record<string, unknown>
      return route.fulfill({ json: { ...user, ...updatedPayload, tags: userTags.filter(tag => (updatedPayload?.tag_ids as number[] | undefined)?.includes(tag.id)) } })
    }
    if (path === '/api/users/2/quota' && request.method() === 'PUT') return route.fulfill({ json: user.quota })
    return route.fulfill({ json: {} })
  })

  await page.goto('/admin/users')
  await expect(page.locator('.user-table-toolbar')).toBeVisible()
  await expect(page.locator('.user-metrics')).toHaveCount(0)
  await expectNoDesktopVerticalOverflow(page)
  await page.getByRole('button', { name: '编辑 Alice' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('用户标签', { exact: true })).toBeVisible()
  await expect(dialog.getByText('所有用户', { exact: true })).toHaveCount(0)
  await expect(dialog.getByText('未分组用户', { exact: true })).toHaveCount(0)
  await dialog.getByRole('checkbox', { name: '为用户分配 Ops 标签' }).click()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()

  await expect.poll(() => updatedPayload).not.toBeNull()
  expect(updatedPayload?.tag_ids).toEqual([7, 8])
})
