<script setup lang="ts">
import type { Component } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { isNavigationFailure, NavigationFailureType, useRoute, useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Separator } from '@/components/ui/separator'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarSeparator,
  SidebarTrigger,
} from '@/components/ui/sidebar'
import {
  BarChart3,
  Boxes,
  Cpu,
  DollarSign,
  EllipsisVertical,
  KeyRound,
  Languages,
  List,
  ListChecks,
  LogOut,
  Monitor,
  Moon,
  Network,
  ShieldCheck,
  Tags,
  Waypoints,
  ReceiptText,
  Settings,
  Sun,
  UserRound,
  Users,
} from '@lucide/vue'

import { getMe, logout, normalizeAuthUser } from '@/features/auth/api/authApi'
import { hasAnyPermission, hasPermission, PERMISSIONS } from '@/features/auth/permissions'
import { useCurrentUser } from '@/features/auth/state/currentUser'
import { accessTagName } from '@/features/access/accessTags'
import { usageFilterNavigationQuery } from '@/features/usage/utils/filterNavigation'
import { brandName, brandSubtitle } from '@/app/state/branding'
import { isUnauthorizedApiError } from '@/shared/api/apiClient'
import { useThemePreference } from '@/shared/composables/useThemePreference'
import { useI18n } from '@/shared/i18n'
import { logoUrl } from '@/shared/utils/assets'
import CurrencyToggle from './CurrencyToggle.vue'
import RouteContentSkeleton from './RouteContentSkeleton.vue'

const route = useRoute()
const router = useRouter()
const navigationTarget = ref<string | null>(null)
const isRouteTransitioning = ref(false)
const { currentUser, setCurrentUser } = useCurrentUser()
const hasLoadedUser = ref(currentUser.value !== null)
const { isDark, preference, setThemePreference } = useThemePreference()
const { language, t, toggleLanguage } = useI18n()
const isMobileViewport = useMediaQuery('(max-width: 768px)')
let navigationFeedbackTimer: number | undefined
let routeTransitionReleaseTimer: number | undefined

onBeforeUnmount(() => {
  if (navigationFeedbackTimer !== undefined) {
    window.clearTimeout(navigationFeedbackTimer)
  }
  if (routeTransitionReleaseTimer !== undefined) {
    window.clearTimeout(routeTransitionReleaseTimer)
  }
})

async function refreshCurrentUser() {
  try {
    setCurrentUser(await getMe())
  } catch (error) {
    if (isUnauthorizedApiError(error)) {
      setCurrentUser(null)
    }
  } finally {
    hasLoadedUser.value = true
  }
}

onMounted(() => {
  void refreshCurrentUser()
})

function handleAccountUpdated(event: Event) {
  const nextUser = normalizeAuthUser((event as CustomEvent<unknown>).detail)
  if (nextUser) {
    setCurrentUser(nextUser)
    hasLoadedUser.value = true
    return
  }
  void refreshCurrentUser()
}

window.addEventListener('cpa:account-updated', handleAccountUpdated)
onBeforeUnmount(() => {
  window.removeEventListener('cpa:account-updated', handleAccountUpdated)
})

interface NavigationItem {
  label: string
  key: string
  icon: Component
  permissions?: string[]
}

interface NavigationSection {
  label: string
  items: NavigationItem[]
}

const adminNavigationSections = computed<NavigationSection[]>(() => [
  {
    label: t('洞察', 'Insights'),
    items: [
      { label: t('用量分析', 'Usage Analytics'), key: '/admin/usage', icon: BarChart3, permissions: [PERMISSIONS.insightsUsageRead] },
      { label: t('费用核算', 'Cost Accounting'), key: '/admin/billing', icon: ReceiptText, permissions: [PERMISSIONS.insightsBillingRead] },
      { label: t('请求明细', 'Request Records'), key: '/admin/records', icon: List, permissions: [PERMISSIONS.insightsRecordsRead] },
    ],
  },
  {
    label: t('访问控制', 'Access Control'),
    items: [
      { label: t('用户管理', 'Users'), key: '/admin/users', icon: Users, permissions: [PERMISSIONS.accessUsersView, PERMISSIONS.accessUsersManage, PERMISSIONS.accessQuotasManage, PERMISSIONS.accessUserTagsManage] },
      { label: t('标签管理', 'Tag Management'), key: '/admin/tags', icon: Tags, permissions: [PERMISSIONS.accessUserTagsManage, PERMISSIONS.accessResourceTagsManage] },
      { label: t('授权策略', 'Authorization Policies'), key: '/admin/access-policies', icon: ShieldCheck, permissions: [PERMISSIONS.accessPoliciesManage] },
    ],
  },
  {
    label: t('网关资源', 'Gateway Resources'),
    items: [
      { label: t('模型管理', 'Model Management'), key: '/admin/models', icon: Boxes, permissions: [PERMISSIONS.modelsView, PERMISSIONS.modelsManage, PERMISSIONS.modelsSyncManage, PERMISSIONS.modelsRepricingManage] },
      { label: t('上游管理', 'Upstreams'), key: '/admin/upstreams', icon: Network, permissions: [PERMISSIONS.upstreamsView, PERMISSIONS.upstreamsManage] },
      { label: t('凭证管理', 'Credential Management'), key: '/admin/credential-mgmt', icon: ListChecks, permissions: [PERMISSIONS.credentialsView, PERMISSIONS.credentialsManage] },
      { label: t('代理管理', 'Proxy Management'), key: '/admin/proxies', icon: Waypoints, permissions: [PERMISSIONS.proxiesView, PERMISSIONS.proxiesManage] },
      { label: 'CPAMC', key: '/admin/cpamc', icon: Monitor, permissions: [PERMISSIONS.settingsManage] },
    ],
  },
  {
    label: t('系统', 'System'),
    items: [
      { label: t('系统设置', 'System Settings'), key: '/admin/settings', icon: Settings, permissions: [PERMISSIONS.settingsManage, PERMISSIONS.cpaConfigManage, PERMISSIONS.cpaFlowControlManage, PERMISSIONS.tutorialsManage, PERMISSIONS.credentialsInspectionManage] },
    ],
  },
].map(section => ({
  ...section,
  items: section.items.filter(item => !item.permissions?.length || hasAnyPermission(currentUser.value, item.permissions)),
})).filter(section => section.items.length > 0))

const showAccountStatusForUser = computed(
  () => currentUser.value
    ? !hasPermission(currentUser.value, PERMISSIONS.credentialsView) && currentUser.value.can_view_account_status
    : false,
)
const showUsageHistoryForUser = computed(
  () => currentUser.value
    ? !hasPermission(currentUser.value, PERMISSIONS.insightsUsageRead) && currentUser.value.can_view_usage_history
    : false,
)

const accountMenuItems = computed<NavigationItem[]>(() => [
  ...(showUsageHistoryForUser.value
    ? [{ label: t('用量分析', 'Usage Analytics'), key: '/account/history', icon: BarChart3 }]
    : []),
  { label: t('我的用量', 'My Usage'), key: '/account/usage', icon: BarChart3 },
  { label: t('我的明细', 'My Records'), key: '/account/records', icon: List },
  { label: t('我的配额', 'My Quota'), key: '/account/quota', icon: DollarSign },
  { label: t('API 密钥', 'API Keys'), key: '/account/keys', icon: KeyRound },
  { label: t('可用模型', 'Available Models'), key: '/account/models', icon: Cpu },
  ...(showAccountStatusForUser.value
    ? [{ label: t('凭证状态', 'Credential Status'), key: '/account/credential-status', icon: ListChecks }]
    : []),
])

const userTagText = computed(() => {
  if (currentUser.value) {
    const tags = currentUser.value.tags ?? []
    if (tags.length) return tags.map(tag => accessTagName(tag, t)).join(' / ')
    return currentUser.value.is_admin ? t('管理员', 'Administrator') : t('普通用户', 'Standard user')
  }
  if (!hasLoadedUser.value && route.path.startsWith('/admin')) return t('管理员', 'Administrator')
  return t('普通用户', 'Standard user')
})
const accountText = computed(() => currentUser.value?.nickname?.trim() || currentUser.value?.username || t('当前账号', 'Current account'))
const accountSecondaryText = computed(() => currentUser.value?.email?.trim() || currentUser.value?.username || userTagText.value)
const avatarInitials = computed(() => {
  const characters = Array.from(accountText.value.trim())
  return characters.slice(0, 2).join('').toUpperCase() || 'U'
})

const navigationSections = computed<NavigationSection[]>(() => [
  ...adminNavigationSections.value,
  { label: t('我的网关', 'My Gateway'), items: accountMenuItems.value },
])
const leafMenuOptions = computed(() => navigationSections.value.flatMap(section => section.items))

const selectedKey = computed(() => {
  const matched = leafMenuOptions.value.find((item) => route.path.startsWith(String(item.key)))
  return matched ? String(matched.key) : route.path
})
const currentNavigationLabel = computed(
  () => route.name === 'account-profile'
    ? t('个人资料', 'Profile')
    : leafMenuOptions.value.find((item) => item.key === selectedKey.value)?.label ?? brandName.value,
)
const isMenuNavigationPending = computed(() => navigationTarget.value !== null)
const isAwaitingRouteCommit = computed(
  () => navigationTarget.value !== null && route.path !== navigationTarget.value,
)
function finishNavigationFeedback(target: string) {
  if (navigationFeedbackTimer !== undefined) {
    window.clearTimeout(navigationFeedbackTimer)
  }
  navigationFeedbackTimer = window.setTimeout(() => {
    if (navigationTarget.value === target) {
      navigationTarget.value = null
    }
  }, 180)
}

function beginRouteTransition() {
  if (routeTransitionReleaseTimer !== undefined) {
    window.clearTimeout(routeTransitionReleaseTimer)
    routeTransitionReleaseTimer = undefined
  }
  isRouteTransitioning.value = true
}

function finishRouteTransition() {
  if (routeTransitionReleaseTimer !== undefined) {
    window.clearTimeout(routeTransitionReleaseTimer)
  }
  routeTransitionReleaseTimer = window.setTimeout(() => {
    isRouteTransitioning.value = false
    routeTransitionReleaseTimer = undefined
  }, 60)
}

async function handleMenuUpdate(key: string) {
  if (key === route.path) {
    return
  }
  navigationTarget.value = key
  await nextTick()
  const destination = {
    path: key,
    query: usageFilterNavigationQuery(route.path, key, route.query),
  }
  try {
    const result = await router.push(destination)
    if (
      isNavigationFailure(result, NavigationFailureType.cancelled) &&
      route.path !== key
    ) {
      await router.push(destination)
    }
  } finally {
    finishNavigationFeedback(key)
  }
}

async function handleLogout() {
  const result = await logout()
  setCurrentUser(null)
  hasLoadedUser.value = true
  const logoutURL = result.logout_url ?? result.cas_logout_url
  if (logoutURL) {
    window.location.assign(logoutURL)
    return
  }
  toast.success(t('已退出登录', 'Signed out'))
  await router.push('/login?skipsso=true')
}

function cycleTheme() {
  if (preference.value === 'system') {
    setThemePreference('light')
    return
  }
  if (preference.value === 'light') {
    setThemePreference('dark')
    return
  }
  setThemePreference('system')
}

const themeIcon = computed(() => {
  if (preference.value === 'system') {
    return Monitor
  }
  return isDark.value ? Moon : Sun
})

const languageLabel = computed(() => (language.value === 'zh' ? 'EN' : 'CN'))
const languageAriaLabel = computed(() => t('切换语言', 'Switch language'))
const themeAriaLabel = computed(() => t('切换主题', 'Switch theme'))
</script>

<template>
  <SidebarProvider class="app-shell" :default-open="true">
    <Sidebar class="app-sidebar border-r border-sidebar-border" collapsible="icon" variant="inset">
      <SidebarHeader class="sidebar-brand-header">
        <div class="sidebar-brand-button">
          <span class="brand-mark">
            <img :src="logoUrl" alt="">
          </span>
          <span class="brand-copy group-data-[collapsible=icon]:hidden">
            <strong>{{ brandName }}</strong>
            <span>{{ brandSubtitle }}</span>
          </span>
        </div>
      </SidebarHeader>

      <SidebarContent class="sider-menu gap-2 overflow-x-hidden group-data-[collapsible=icon]:overflow-y-auto">
        <SidebarGroup v-for="section in navigationSections" :key="section.label" class="px-2 py-0">
          <SidebarGroupLabel class="h-5 overflow-hidden whitespace-nowrap group-data-[collapsible=icon]:-mt-5">{{ section.label }}</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="item in section.items" :key="item.key">
                <SidebarMenuButton
                  data-navigation="true"
                  :is-active="selectedKey === item.key"
                  :tooltip="item.label"
                  @click="handleMenuUpdate(item.key)"
                >
                  <component :is="item.icon" />
                  <span>{{ item.label }}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>

      <SidebarSeparator />
      <SidebarFooter class="sidebar-user-footer">
        <SidebarMenu>
          <SidebarMenuItem>
            <DropdownMenu>
              <DropdownMenuTrigger as-child>
                <SidebarMenuButton size="lg" class="user-menu-button">
                  <Avatar class="user-avatar">
                    <AvatarImage v-if="currentUser?.avatar" :src="currentUser.avatar" alt="" />
                    <AvatarFallback>{{ avatarInitials }}</AvatarFallback>
                  </Avatar>
                  <span class="user-copy group-data-[collapsible=icon]:hidden">
                    <strong>{{ accountText }}</strong>
                    <span>{{ accountSecondaryText }}</span>
                  </span>
                  <EllipsisVertical class="user-menu-chevron group-data-[collapsible=icon]:hidden" />
                </SidebarMenuButton>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                :side="isMobileViewport ? 'top' : 'right'"
                align="end"
                :side-offset="8"
                class="user-dropdown"
              >
                <DropdownMenuGroup>
                  <DropdownMenuLabel>{{ accountText }}</DropdownMenuLabel>
                  <DropdownMenuItem @select="handleMenuUpdate('/account/profile')">
                    <UserRound />
                    <span>{{ t('个人资料', 'Profile') }}</span>
                  </DropdownMenuItem>
                </DropdownMenuGroup>
                <DropdownMenuSeparator />
                <DropdownMenuGroup>
                  <DropdownMenuItem variant="destructive" @select="handleLogout">
                    <LogOut />
                    <span>{{ t('退出登录', 'Sign out') }}</span>
                  </DropdownMenuItem>
                </DropdownMenuGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>

    <SidebarInset class="app-main md:!m-0 md:!rounded-none md:!shadow-none">
      <header class="app-header">
        <SidebarTrigger class="navigation-trigger" :aria-label="t('打开导航', 'Open navigation')" />
        <Separator orientation="vertical" class="header-divider data-[orientation=vertical]:h-4" />
        <div class="desktop-location">
          {{ currentNavigationLabel }}
        </div>
        <div class="mobile-brand" :aria-label="`${brandName} · ${accountText}`">
          <img class="mobile-brand-logo" :src="logoUrl" alt="" aria-hidden="true">
          <div class="mobile-brand-copy">
            <div class="mobile-title-row">
              <strong>{{ brandName }}</strong>
            </div>
            <span>{{ accountText }} · {{ userTagText }}</span>
          </div>
        </div>
        <div class="header-actions">
          <CurrencyToggle />
          <Button variant="ghost" size="icon" :aria-label="languageAriaLabel" @click="toggleLanguage">
            <Languages />
            <span class="sr-only">{{ languageLabel }}</span>
          </Button>
          <Button variant="ghost" size="icon" :aria-label="themeAriaLabel" @click="cycleTheme">
            <component :is="themeIcon" />
          </Button>
        </div>
      </header>

      <main
        class="content"
        :class="{
          'is-route-pending': isMenuNavigationPending,
          'is-route-transitioning': isRouteTransitioning,
        }"
      >
        <div v-if="isMenuNavigationPending" class="route-progress" aria-hidden="true" />
        <div class="content-scroll">
          <RouteContentSkeleton v-if="isAwaitingRouteCommit" />
          <RouterView v-else v-slot="{ Component: RouteComponent, route: activeRoute }">
            <Transition
              name="route-fade"
              mode="out-in"
              @before-enter="beginRouteTransition"
              @after-enter="finishRouteTransition"
              @enter-cancelled="finishRouteTransition"
              @before-leave="beginRouteTransition"
              @after-leave="finishRouteTransition"
              @leave-cancelled="finishRouteTransition"
            >
              <component :is="RouteComponent" :key="activeRoute.name ?? activeRoute.path" />
            </Transition>
          </RouterView>
        </div>
      </main>
    </SidebarInset>
  </SidebarProvider>
</template>

<style scoped>
.app-shell {
  height: 100vh;
  height: 100dvh;
  min-height: 0;
  overflow: hidden;
  background: var(--sidebar);
}

.brand-mark {
  display: grid;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  place-items: center;
  border: 1px solid var(--cpa-border);
  border-radius: 10px;
  overflow: hidden;
  background: var(--cpa-surface-solid);
  box-shadow: 0 1px 2px rgb(15 23 42 / 6%);
}

.brand-mark img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.brand-copy {
  display: grid;
  flex: 1 1 auto;
  min-width: 0;
  gap: 1px;
  text-align: left;
}

.mobile-title-row {
  display: flex;
  min-width: 0;
  align-items: center;
}

.brand-copy strong {
  color: var(--cpa-text-strong);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.2;
}

.brand-copy > span {
  color: var(--cpa-text-muted);
  font-size: 12px;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  border: 0;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
}

.app-main {
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
  border: 0;
  background: var(--cpa-canvas);
  box-shadow: var(--cpa-shadow-shell);
}

.content {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
  padding: 0;
  scrollbar-width: thin;
  scrollbar-color: var(--content-scrollbar-thumb) transparent;
  --content-scrollbar-thumb: color-mix(in srgb, var(--cpa-text-muted) 44%, transparent);
  --content-scrollbar-thumb-hover: color-mix(
    in srgb,
    var(--cpa-primary) 58%,
    var(--cpa-text-muted)
  );
  background: var(--cpa-bg);
}

.content.is-route-pending {
  cursor: progress;
}

.route-progress {
  position: absolute;
  z-index: 3;
  top: 0;
  right: 0;
  left: 0;
  height: 2px;
  overflow: hidden;
  background: color-mix(in srgb, var(--cpa-primary) 12%, transparent);
  pointer-events: none;
}

.route-progress::before {
  display: block;
  width: 38%;
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, var(--cpa-primary), var(--cpa-accent-blue));
  animation: route-progress-slide 900ms ease-in-out infinite;
  content: "";
}

.route-fade-enter-active,
.route-fade-leave-active {
  transition:
    opacity 180ms ease,
    transform 180ms ease;
}

.route-fade-enter-from,
.route-fade-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

@keyframes route-progress-slide {
  0% {
    transform: translateX(-120%);
    opacity: 0.35;
  }

  50% {
    opacity: 0.9;
  }

  100% {
    transform: translateX(260%);
    opacity: 0.35;
  }
}

.mobile-brand {
  display: inline-grid;
  grid-template-columns: 28px minmax(0, auto);
  gap: 7px;
  align-items: center;
  justify-self: center;
  min-width: 0;
  max-width: calc(100vw - 116px);
}

.mobile-brand-logo {
  display: block;
  width: 28px;
  height: 28px;
  border-radius: 9px;
  object-fit: cover;
}

.mobile-brand-copy {
  display: grid;
  min-width: 0;
  gap: 1px;
  line-height: 1.1;
}

.mobile-brand-copy strong,
.mobile-brand-copy span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mobile-title-row {
  gap: 5px;
}

.mobile-brand-copy strong {
  color: var(--cpa-text-strong);
  font-size: 14px;
  font-weight: 760;
}

.mobile-brand-copy > span {
  color: var(--cpa-text-muted);
  font-size: 11px;
  font-weight: 600;
}

.sidebar-brand-header {
  padding: 10px 12px;
  overflow: hidden;
}

:global([data-collapsible="icon"] [data-sidebar="header"].sidebar-brand-header) {
  padding: 8px;
  overflow: visible;
}

.sidebar-brand-button {
  display: flex;
  align-items: center;
  height: 40px;
  gap: 10px;
  padding-inline: 6px;
  overflow: hidden;
  border-radius: var(--radius);
}

:global([data-collapsible="icon"] .sidebar-brand-button) {
  justify-content: center;
  padding-inline: 0;
  overflow: visible;
}

:global([data-collapsible="icon"] .sidebar-brand-button .brand-copy) {
  display: none;
}

.sidebar-user-footer {
  padding: 10px 12px;
}

.sider-menu {
  min-height: 0;
  overscroll-behavior: contain;
  scrollbar-width: none;
  -ms-overflow-style: none;
}

.sider-menu::-webkit-scrollbar {
  display: none;
  width: 0;
  height: 0;
}

.user-avatar {
  position: relative;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  border: 0;
  border-radius: 9999px;
}

.user-avatar::after {
  position: absolute;
  inset: 0;
  border: 1px solid color-mix(in oklch, var(--cpa-border) 58%, transparent);
  border-radius: inherit;
  content: "";
  pointer-events: none;
}

.user-copy {
  display: grid;
  min-width: 0;
  gap: 2px;
  text-align: left;
}

.user-copy {
  flex: 1 1 auto;
}

.user-copy strong,
.user-copy span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-copy strong {
  color: var(--cpa-text-strong);
  font-size: 12px;
  font-weight: 500;
}

.user-copy span {
  color: var(--cpa-text-muted);
  font-size: 12px;
}

.user-menu-chevron {
  margin-left: auto;
  color: var(--cpa-text-muted);
}

.user-dropdown {
  width: var(--reka-dropdown-menu-trigger-width);
  min-width: 176px;
}

.app-header {
  display: grid;
  grid-template-columns: auto 1px minmax(0, 1fr) auto;
  flex: 0 0 56px;
  align-items: center;
  gap: 12px;
  height: 56px;
  padding: 0 24px;
  border-bottom: 1px solid var(--cpa-border);
  background: color-mix(in srgb, var(--cpa-canvas) 94%, transparent);
  backdrop-filter: blur(12px);
}

.navigation-trigger {
  margin-left: -4px;
  width: 32px;
  height: 32px;
  color: var(--cpa-text-muted);
}

.header-divider {
  align-self: center;
  width: 1px;
  height: 16px;
  background: var(--cpa-border);
}

.header-divider[data-orientation="vertical"] {
  height: 16px;
}

.desktop-location {
  min-width: 0;
  overflow: hidden;
  color: var(--cpa-text-strong);
  font-size: 14px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.header-actions {
  display: inline-flex;
  gap: 3px;
  align-items: center;
}

.header-actions :deep(button) {
  color: var(--cpa-text-muted);
}

.content {
  display: flex;
  flex-direction: column;
}

.content-scroll {
  flex: 1 1 auto;
  min-width: 0;
  min-height: 0;
  overflow: auto;
  padding: 28px 32px 36px;
  scrollbar-gutter: stable;
  scrollbar-width: thin;
  scrollbar-color: var(--content-scrollbar-thumb) transparent;
  background: var(--cpa-canvas);
}

.content-scroll :deep(.page) {
  width: 100%;
  max-width: 1920px;
  margin-inline: auto;
}

.content-scroll::-webkit-scrollbar {
  width: 18px;
  height: 18px;
}

.content-scroll::-webkit-scrollbar-track,
.content-scroll::-webkit-scrollbar-corner {
  background: transparent;
}

.content-scroll::-webkit-scrollbar-thumb {
  min-height: 56px;
  border: 6px solid transparent;
  border-radius: 999px;
  background: var(--content-scrollbar-thumb);
  background-clip: content-box;
}

.content-scroll::-webkit-scrollbar-thumb:hover {
  background: var(--content-scrollbar-thumb-hover);
  background-clip: content-box;
}

.content.is-route-pending .content-scroll,
.content.is-route-transitioning .content-scroll {
  overflow: hidden;
}

@media (max-width: 768px) {
  .app-header {
    grid-template-columns: 36px minmax(0, 1fr) auto;
    gap: 6px;
    height: 58px;
    padding: 0 10px;
  }

  .header-divider,
  .desktop-location {
    display: none;
  }

  .mobile-brand {
    display: inline-grid;
  }

  .content-scroll {
    padding: 14px 16px 18px;
  }
}

@media (min-width: 769px) {
  .mobile-brand {
    display: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .route-progress::before {
    animation: none;
    opacity: 0.8;
    transform: none;
  }

  .route-fade-enter-active,
  .route-fade-leave-active {
    transition: opacity 80ms ease;
  }

  .route-fade-enter-from,
  .route-fade-leave-to {
    opacity: 0;
    transform: none;
  }
}
</style>
