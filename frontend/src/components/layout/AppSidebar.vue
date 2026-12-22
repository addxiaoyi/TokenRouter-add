<template>
  <aside
    id="app-sidebar"
    class="sidebar"
    :aria-hidden="!isDesktop && !mobileOpen"
    :inert="(!isDesktop && !mobileOpen) || undefined"
    :class="[
      sidebarCollapsed ? 'w-[var(--sidebar-w-collapsed)]' : 'w-[var(--sidebar-w)]',
      {
        'sidebar-hover-expanded': isHoverOverlay,
        '-translate-x-full lg:translate-x-0': !mobileOpen,
      },
    ]"
    @pointerenter="handleSidebarPointerEnter"
    @pointerleave="handleSidebarPointerLeave"
    @focusin="handleSidebarFocusIn"
    @focusout="handleSidebarFocusOut"
  >
    <!-- Borderless sidebar top header: brand identity and rail collapse toggle. -->
    <header
      class="flex h-[var(--header-h)] shrink-0 items-center px-3"
      :class="sidebarCollapsed ? 'justify-center' : 'justify-between gap-2'"
    >
      <router-link
        v-if="!sidebarCollapsed"
        to="/home"
        class="group/brand flex min-w-0 items-center gap-2 rounded-control px-1 py-1 transition-colors duration-fast hover:bg-black/[0.04] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:hover:bg-white/[0.05]"
        :aria-label="siteName"
      >
        <span
          class="flex h-7 w-7 shrink-0 items-center justify-center overflow-hidden rounded-control border border-white/80 bg-white/80 p-0.5 shadow-sm dark:border-white/[0.12] dark:bg-white/[0.08]"
        >
          <img
            :src="siteLogo || '/logo.svg'"
            :alt="siteName"
            class="h-full w-full object-contain"
          />
        </span>
        <span class="min-w-0">
          <span
            class="block truncate text-sm font-medium leading-tight tracking-[-0.015em] text-gray-950 dark:text-white"
          >
            {{ siteName }}
          </span>
          <VersionBadge v-if="siteVersion" :version="siteVersion" />
        </span>
      </router-link>

      <button
        type="button"
        class="group/collapse hidden shrink-0 cursor-pointer items-center justify-center rounded-control text-gray-500 transition-colors duration-fast hover:bg-black/[0.05] hover:text-gray-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 lg:inline-flex dark:text-dark-400 dark:hover:bg-white/[0.07] dark:hover:text-white"
        :class="sidebarCollapsed ? 'relative h-8 w-8' : 'h-7 w-7'"
        :title="sidebarPinnedCollapsed ? t('common.expand') : t('common.collapse')"
        :aria-label="sidebarPinnedCollapsed ? t('common.expand') : t('common.collapse')"
        @click="handleCollapseToggle"
      >
        <template v-if="sidebarCollapsed">
          <span
            class="flex h-7 w-7 items-center justify-center overflow-hidden rounded-control border border-white/80 bg-white/80 p-0.5 shadow-sm transition-opacity duration-fast group-hover/collapse:opacity-0 group-focus-visible/collapse:opacity-0 dark:border-white/[0.12] dark:bg-white/[0.08]"
          >
            <img
              :src="siteLogo || '/logo.svg'"
              :alt="siteName"
              class="h-full w-full object-contain"
            />
          </span>
          <Icon
            name="chevronRight"
            size="sm"
            class="absolute opacity-0 transition-opacity duration-fast group-hover/collapse:opacity-100 group-focus-visible/collapse:opacity-100"
          />
        </template>
        <Icon v-else :name="sidebarPinnedCollapsed ? 'chevronRight' : 'chevronLeft'" size="sm" />
      </button>

      <button
        type="button"
        class="inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-gray-500 transition-colors duration-fast hover:bg-black/[0.05] hover:text-gray-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 lg:hidden dark:text-dark-400 dark:hover:bg-white/[0.07] dark:hover:text-white"
        :aria-label="t('common.close')"
        @click="closeMobile"
      >
        <Icon name="x" size="sm" />
      </button>
    </header>

    <div
      v-if="!isDesktop"
      class="flex min-h-10 shrink-0 items-center border-b border-black/[0.07] px-4 text-sm font-medium text-gray-700 dark:border-white/[0.08] dark:text-dark-200 lg:hidden"
    >
      <span class="truncate">
        {{ pageTitle || (route.meta.titleKey ? t(route.meta.titleKey) : siteName) }}
      </span>
    </div>

    <!-- Scrollable Navigation -->
    <nav ref="sidebarNavRef" class="sidebar-nav scrollbar-hide">
      <!-- Admin View: Semantic Codex groups followed by personal account destinations -->
      <template v-if="isAdmin">
        <div
          v-for="(section, sectionIndex) in groupedAdminSections"
          :key="section.key"
          class="sidebar-section"
          :class="{ 'mt-0': sectionIndex === 0 }"
        >
          <div
            class="sidebar-section-title"
            :class="{ 'sidebar-section-title-collapsed': sidebarCollapsed }"
            :aria-hidden="sidebarCollapsed ? 'true' : 'false'"
          >
            <span
              class="sidebar-section-title-text"
              :class="{ 'sidebar-section-title-text-collapsed': sidebarCollapsed }"
            >
              {{ section.label }}
            </span>
          </div>

          <template v-for="item in section.items" :key="item.path">
            <!-- Collapsible group (has children) -->
            <template v-if="item.children?.length">
              <button
                type="button"
                class="sidebar-link mb-0.5 w-full"
                :class="{
                  'sidebar-link-active': isGroupActive(item) && !isGroupExpanded(item),
                  'sidebar-link-collapsed': sidebarCollapsed,
                }"
                :title="sidebarCollapsed ? item.label : undefined"
                :aria-expanded="!sidebarCollapsed && isGroupExpanded(item)"
                :aria-controls="`sidebar-group-${item.path}`"
                @click="handleGroupClick(item)"
              >
                <Icon :name="item.icon ?? 'home'" size="sm" class="h-4 w-4 flex-shrink-0" />
                <span
                  class="sidebar-label sidebar-label-flex flex-1"
                  :class="{ 'sidebar-label-collapsed': sidebarCollapsed }"
                  :aria-hidden="sidebarCollapsed ? 'true' : 'false'"
                >
                  <span class="min-w-0 truncate">{{ item.label }}</span>
                  <Icon
                    name="chevronDown"
                    size="xs"
                    :animate-on-hover="false"
                    class="h-3.5 w-3.5 flex-shrink-0 opacity-60 transition-transform duration-normal"
                    :class="isGroupExpanded(item) ? 'rotate-180' : ''"
                  />
                </span>
              </button>
              <!-- Children -->
              <Collapse
                :id="`sidebar-group-${item.path}`"
                :open="!sidebarCollapsed && isGroupExpanded(item)"
                unmount-on-hide
              >
                <div class="mb-1 ml-3.5 border-l border-black/[0.08] pl-2 dark:border-white/[0.08]">
                  <router-link
                    v-for="child in item.children"
                    :key="child.path"
                    :to="child.path"
                    class="sidebar-link mb-0.5 h-8 py-1 text-xs"
                    :class="{ 'sidebar-link-active': route.path === child.path }"
                    @click="handleMenuItemClick(child.path)"
                  >
                    <Icon
                      :name="child.icon ?? 'home'"
                      size="xs"
                      class="h-3.5 w-3.5 flex-shrink-0 opacity-75"
                    />
                    <span class="min-w-0 truncate">{{ child.label }}</span>
                  </router-link>
                </div>
              </Collapse>
            </template>

            <!-- Normal item (no children) -->
            <router-link
              v-else
              :to="item.path"
              class="sidebar-link mb-0.5"
              :class="{
                'sidebar-link-active': isActive(item.path),
                'sidebar-link-collapsed': sidebarCollapsed,
              }"
              :title="sidebarCollapsed ? item.label : undefined"
              :id="
                item.path === '/admin/providers'
                  ? 'sidebar-channel-manage'
                  : item.path === '/admin/groups'
                    ? 'sidebar-group-manage'
                    : item.path === '/admin/redeem'
                      ? 'sidebar-wallet'
                      : undefined
              "
              @click="handleMenuItemClick(item.path)"
            >
              <span
                v-if="item.iconSvg"
                class="flex-shrink-0 sidebar-svg-icon"
                v-html="sanitizeSvg(item.iconSvg)"
              ></span>
              <Icon v-else :name="item.icon ?? 'home'" size="sm" class="h-4 w-4 flex-shrink-0" />
              <span
                class="sidebar-label"
                :class="{ 'sidebar-label-collapsed': sidebarCollapsed }"
                :aria-hidden="sidebarCollapsed ? 'true' : 'false'"
                >{{ item.label }}</span
              >
            </router-link>
          </template>
        </div>

        <!-- Personal account destinations for administrators. -->
        <div class="sidebar-section">
          <div
            class="sidebar-section-title"
            :class="{ 'sidebar-section-title-collapsed': sidebarCollapsed }"
            :aria-hidden="sidebarCollapsed ? 'true' : 'false'"
          >
            <span
              class="sidebar-section-title-text"
              :class="{ 'sidebar-section-title-text-collapsed': sidebarCollapsed }"
            >
              {{ t('nav.myAccount') }}
            </span>
          </div>

          <router-link
            v-for="item in accountNavItems"
            :key="item.path"
            :to="item.path"
            class="sidebar-link mb-0.5"
            :class="{
              'sidebar-link-active': isActive(item.path),
              'sidebar-link-collapsed': sidebarCollapsed,
            }"
            :title="sidebarCollapsed ? item.label : undefined"
            :data-tour="
              item.path === '/keys'
                ? 'sidebar-my-keys'
                : item.path === '/usage'
                  ? 'sidebar-usage'
                  : undefined
            "
            @click="handleMenuItemClick(item.path)"
          >
            <span
              v-if="item.iconSvg"
              class="flex-shrink-0 sidebar-svg-icon"
              v-html="sanitizeSvg(item.iconSvg)"
            ></span>
            <Icon v-else :name="item.icon ?? 'home'" size="sm" class="h-4 w-4 flex-shrink-0" />
            <span
              class="sidebar-label"
              :class="{ 'sidebar-label-collapsed': sidebarCollapsed }"
              :aria-hidden="sidebarCollapsed ? 'true' : 'false'"
              >{{ item.label }}</span
            >
          </router-link>
        </div>
      </template>

      <!-- Regular User View -->
      <template v-else-if="!appStore.backendModeEnabled">
        <div class="sidebar-section">
          <router-link
            v-for="item in accountNavItems"
            :key="item.path"
            :to="item.path"
            class="sidebar-link mb-0.5"
            :class="{
              'sidebar-link-active': isActive(item.path),
              'sidebar-link-collapsed': sidebarCollapsed,
            }"
            :title="sidebarCollapsed ? item.label : undefined"
            :data-tour="
              item.path === '/keys'
                ? 'sidebar-my-keys'
                : item.path === '/usage'
                  ? 'sidebar-usage'
                  : undefined
            "
            @click="handleMenuItemClick(item.path)"
          >
            <span
              v-if="item.iconSvg"
              class="flex-shrink-0 sidebar-svg-icon"
              v-html="sanitizeSvg(item.iconSvg)"
            ></span>
            <Icon v-else :name="item.icon ?? 'home'" size="sm" class="h-4 w-4 flex-shrink-0" />
            <span
              class="sidebar-label"
              :class="{ 'sidebar-label-collapsed': sidebarCollapsed }"
              :aria-hidden="sidebarCollapsed ? 'true' : 'false'"
              >{{ item.label }}</span
            >
          </router-link>
        </div>
      </template>
    </nav>

    <!-- Borderless bottom account footer: avatar, balance, theme toggle, and upward account menu. -->
    <footer
      v-if="user"
      ref="accountMenuRef"
      class="relative flex shrink-0 items-center gap-1.5 px-2.5 pb-3 pt-2"
      :class="sidebarCollapsed ? 'flex-col justify-center' : 'justify-between'"
    >
      <button
        type="button"
        class="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 rounded-control px-2 py-1.5 text-left transition-colors duration-fast hover:bg-black/[0.045] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:hover:bg-white/[0.06]"
        :class="sidebarCollapsed ? 'justify-center px-0' : ''"
        :title="sidebarCollapsed ? `${displayName} · ${formattedBalance}` : undefined"
        :aria-expanded="accountMenuOpen"
        :aria-label="t('common.userMenu')"
        @click="accountMenuOpen = !accountMenuOpen"
      >
        <UserAvatar
          :avatar-url="avatarUrl"
          :user-id="user.id"
          :alt="displayName"
          size-class="h-7 w-7 shrink-0"
        />
        <span v-if="!sidebarCollapsed" class="min-w-0 flex-1">
          <span
            class="block truncate text-xs font-medium leading-tight text-gray-950 dark:text-white"
          >
            {{ displayName }}
          </span>
          <span
            class="mt-0.5 block truncate font-mono text-xs tabular-nums text-gray-600 dark:text-dark-300"
          >
            {{ formattedBalance }}
          </span>
          <span
            class="mt-0.5 flex items-center gap-1 font-mono text-xs tabular-nums text-amber-600 dark:text-amber-300"
            :title="starsTitle"
          >
            <Icon name="stars" class="h-[15px] w-[15px]" />
            <span class="truncate">{{ formattedStars }} 星辰</span>
          </span>
        </span>
      </button>

      <button
        type="button"
        class="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-control text-gray-600 transition-colors duration-fast hover:bg-black/[0.05] hover:text-gray-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:text-dark-300 dark:hover:bg-white/[0.07] dark:hover:text-white"
        :aria-label="isDark ? t('nav.lightMode') : t('nav.darkMode')"
        :title="isDark ? t('nav.lightMode') : t('nav.darkMode')"
        @click="toggleTheme"
      >
        <Icon :name="isDark ? 'sun' : 'moon'" size="sm" />
      </button>

      <MotionTransition name="dropdown-fade">
        <div
          v-if="accountMenuOpen"
          class="dropdown user-menu-panel bottom-full left-2 right-2 z-modal mb-2 w-auto min-w-[220px] origin-bottom-left py-0"
        >
          <div class="menu-section">
            <router-link to="/profile" class="user-menu-card" @click="accountMenuOpen = false">
              <UserAvatar
                :avatar-url="avatarUrl"
                :user-id="user.id"
                :alt="displayName"
                size-class="h-8 w-8 shrink-0"
              />
              <span class="min-w-0 flex-1">
                <span class="block truncate text-xs font-medium text-gray-950 dark:text-white">
                  {{ displayName }}
                </span>
                <span class="block truncate text-xs text-gray-500 dark:text-dark-400">
                  {{ user.email }}
                </span>
              </span>
              <Icon name="cog" size="xs" class="shrink-0 text-gray-400 dark:text-dark-400" />
            </router-link>
          </div>

          <div class="menu-section">
            <router-link
              to="/subscriptions"
              class="menu-item text-xs"
              @click="accountMenuOpen = false"
            >
              <Icon name="creditCard" size="sm" class="shrink-0" />
              <span class="flex-1">{{ t('nav.mySubscriptions') }}</span>
              <span class="font-mono text-xs tabular-nums text-gray-500 dark:text-dark-400">
                {{ formattedBalance }}
              </span>
            </router-link>
            <div class="menu-item text-xs" :title="starsTitle">
              <Icon name="stars" size="sm" class="shrink-0" />
              <span class="flex-1">星辰余额</span>
              <span class="font-mono text-xs tabular-nums text-gray-500 dark:text-dark-400">
                {{ formattedStars }}
              </span>
            </div>
            <router-link to="/keys" class="menu-item text-xs" @click="accountMenuOpen = false">
              <Icon name="key" size="sm" class="shrink-0" />
              {{ t('nav.apiKeys') }}
            </router-link>
          </div>

          <!-- Compact palette swatches inside the Codex account popover. -->
          <div class="menu-section">
            <div class="flex items-center justify-between px-2.5 py-1.5">
              <span class="text-xs text-gray-500 dark:text-dark-400">
                {{ isZhLocale ? '色板' : 'Palette' }}
              </span>
              <div class="flex items-center gap-1.5">
                <button
                  v-for="item in paletteOptions"
                  :key="item.id"
                  type="button"
                  :title="item.label"
                  :aria-pressed="themePalette === item.id"
                  class="h-3.5 w-3.5 rounded-full transition-transform duration-fast hover:scale-110"
                  :class="
                    themePalette === item.id
                      ? 'ring-2 ring-gray-900 ring-offset-2 ring-offset-white dark:ring-white dark:ring-offset-dark-900'
                      : 'opacity-65 hover:opacity-100'
                  "
                  :style="{ backgroundColor: item.swatch }"
                  @click="setThemePalette(item.id)"
                />
              </div>
            </div>
          </div>

          <div class="menu-section">
            <button type="button" class="menu-item menu-item-danger text-xs" @click="handleLogout">
              <Icon name="logout" size="sm" />
              {{ t('nav.logout') }}
            </button>
          </div>
        </div>
      </MotionTransition>
    </footer>
  </aside>

  <!-- Full-height Mobile Overlay -->
  <MotionTransition name="fade">
    <div
      v-if="mobileOpen"
      class="mobile-overlay fixed inset-0 z-sidebar-overlay bg-black/50 lg:hidden"
      @click="closeMobile"
    ></div>
  </MotionTransition>
</template>

<script setup lang="ts">
import MotionTransition from '@/components/common/MotionTransition.vue'
import Collapse from '@/components/common/Collapse.vue'
import UserAvatar from '@/components/common/UserAvatar.vue'
import VersionBadge from '@/components/admin/system/VersionBadge.vue'

import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import Icon from '@/components/icons/Icon.vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAdminSettingsStore, useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import { sanitizeSvg } from '@/utils/sanitize'
import { sanitizeUrl } from '@/utils/url'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import { formatStarsBalance } from '@/utils/formatters'
import { usePageMeta } from '@/composables/usePageMeta'
import { useTheme, type ThemePalette } from '@/composables/useTheme'
import { useNavigationItems, type NavItem } from '@/components/layout/navigationItems'
import { MEDIA_MIN_LG } from '@/constants/layout'

// AppSidebar.vue renders console navigation, branding, and account controls for
// desktop rails and mobile drawers. Role-specific destinations come from the
// shared navigation catalog, while the desktop rail retains its pinned collapse
// preference and temporarily reveals labels for mouse hover or keyboard focus.
// Mobile drawers always show complete labels, regardless of that desktop choice.
//
// The shared large-screen breakpoint selects the presentation. Crossing it closes
// the drawer and clears temporary hover and account-menu state, so returning to a
// phone keeps navigation closed and returning to desktop restores the pinned
// preference. A closed mobile drawer is inert and hidden from assistive navigation.

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const adminSettingsStore = useAdminSettingsStore()
const { accountNavItems, adminNavItems } = useNavigationItems()
// pageTitle uses the same localized route metadata that labels the page heading.
const { pageTitle } = usePageMeta()
const { formatBalanceAmount, balanceUnitSymbol } = useBalanceDisplay()
const { isDark, themePalette, setThemePalette, toggleTheme } = useTheme()

// Viewport and drawer selectors separate temporary mobile visibility from the
// shared desktop preference; only desktop presentation may collapse.
const isDesktop = useMediaQuery(MEDIA_MIN_LG)
const mobileOpen = computed(() => appStore.mobileOpen)
const sidebarPinnedCollapsed = computed(() => appStore.sidebarCollapsed)
// hoverExpanded floats the collapsed desktop ghost rail open while a mouse pointer rests
// inside the sidebar or keyboard focus sits within it, so users can browse destinations
// without reflowing page content.
const hoverExpanded = ref(false)
const sidebarCollapsed = computed(
  () =>
    isDesktop.value &&
    sidebarPinnedCollapsed.value &&
    !hoverExpanded.value &&
    !accountMenuOpen.value,
)
const isHoverOverlay = computed(
  () =>
    isDesktop.value &&
    sidebarPinnedCollapsed.value &&
    (hoverExpanded.value || accountMenuOpen.value),
)

// isKeyboardFocused reports whether the element received focus through keyboard-style
// navigation. Mouse clicks and touch taps also focus links and buttons, but they should
// not hold the overlay open; environments without :focus-visible support count as false.
function isKeyboardFocused(element: Element | null): boolean {
  if (!element) return false
  try {
    return element.matches(':focus-visible')
  } catch {
    return false
  }
}

// mouseInside records whether a mouse pointer currently rests over the rail, so route
// changes and focus exits do not retract an overlay the user is still hovering.
let mouseInside = false

// handleSidebarPointerEnter temporarily expands a pinned desktop rail for mouse
// pointers. Mobile layouts, touch, and pen events keep their current presentation
// because explicit drawer actions control mobile visibility instead of pointer hover.
const handleSidebarPointerEnter = (event: PointerEvent) => {
  if (!isDesktop.value || event.pointerType !== 'mouse') return
  mouseInside = true
  if (sidebarPinnedCollapsed.value) hoverExpanded.value = true
}

// handleSidebarPointerLeave clears desktop mouse expansion after the pointer exits.
// Keyboard focus within the rail keeps labels visible until focus leaves or Escape
// dismisses the temporary overlay.
const handleSidebarPointerLeave = (event: PointerEvent) => {
  if (!isDesktop.value || event.pointerType !== 'mouse') return
  mouseInside = false
  const sidebar = event.currentTarget as HTMLElement | null
  const active = document.activeElement
  if (sidebar?.contains(active) && isKeyboardFocused(active)) return
  hoverExpanded.value = false
}

// handleSidebarFocusIn reveals labels when keyboard focus enters a pinned desktop
// rail. Touch and mouse focus, expanded desktop rails, and mobile drawers keep their
// existing presentation so activation does not create an unwanted hover overlay.
const handleSidebarFocusIn = (event: FocusEvent) => {
  if (!isDesktop.value || !sidebarPinnedCollapsed.value) return
  if (isKeyboardFocused(event.target as Element | null)) hoverExpanded.value = true
}

// handleSidebarFocusOut retracts the overlay only when focus leaves the sidebar entirely
// and no mouse is hovering it; moves between links inside the rail report a related
// target within the aside.
const handleSidebarFocusOut = (event: FocusEvent) => {
  const sidebar = event.currentTarget as HTMLElement | null
  const nextTarget = event.relatedTarget as Node | null
  if (sidebar && nextTarget && sidebar.contains(nextTarget)) return
  if (mouseInside) return
  hoverExpanded.value = false
}

// handleCollapseToggle flips the pinned rail state and clears any hover or focus overlay
// first, so each press visibly changes the rail instead of leaving it overlaid open.
const handleCollapseToggle = () => {
  hoverExpanded.value = false
  appStore.toggleSidebar()
}
const isAdmin = computed(() => authStore.isAdmin)
const user = computed(() => authStore.user)
const isZhLocale = computed(() =>
  String(locale.value || '')
    .toLowerCase()
    .startsWith('zh'),
)

const siteName = computed(() => appStore.siteName)
const siteLogo = computed(() =>
  sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }),
)
const siteVersion = computed(() => appStore.siteVersion)

const displayName = computed(() => {
  const current = user.value
  if (!current) return ''
  return current.username?.trim() || current.email || ''
})
const avatarUrl = computed(() =>
  sanitizeUrl(user.value?.avatar_url || '', { allowRelative: true, allowDataUrl: true }),
)
// formattedBalance displays nonnegative account balances with the configured
// symbol and locale formatting.
const formattedBalance = computed(() => {
  const amount = Math.max(0, Number(user.value?.balance ?? 0))
  const text = formatBalanceAmount(amount)
  return text.startsWith(balanceUnitSymbol.value) ? text : `${balanceUnitSymbol.value}${text}`
})
// formattedStars shows the Free-group stars balance beside the wallet balance;
// one star equals one baseline dollar of model pricing.
const formattedStars = computed(() => formatStarsBalance(user.value?.stars_balance))
const starsTitle = 'Free 分组星辰余额（1 星辰 = 基准价 $1，每日签到领 500–3000 星辰）'

const paletteOptions: Array<{ id: ThemePalette; label: string; swatch: string }> = [
  { id: 'terracotta', label: '暖玉', swatch: '#C96442' },
  { id: 'pearl', label: '珍珠', swatch: '#27272A' },
  { id: 'indigo', label: '雾靛', swatch: '#5E6AD2' },
]

// Semantic Codex section buckets keep the 20+ admin entries scannable without dropping any route.
const OVERVIEW_PATHS = new Set(['/admin/dashboard', '/admin/ops', '/admin/profit'])
const RESOURCE_PATHS = new Set([
  '/admin/providers',
  '/admin/groups',
  '/admin/model-management',
  '/admin/proxies',
  '/admin/mcp',
  '/admin/plugins',
])
const COMMERCE_PATHS = new Set([
  '/admin/users',
  '/admin/teams',
  '/admin/subscriptions',
  '/admin/orders',
  '/admin/redeem',
  '/admin/promo-codes',
  '/admin/affiliates',
  '/admin/risk-control',
  '/admin/announcements',
])

const groupedAdminSections = computed(() => {
  const overview: NavItem[] = []
  const resources: NavItem[] = []
  const commerce: NavItem[] = []
  const system: NavItem[] = []

  for (const item of adminNavItems.value) {
    if (OVERVIEW_PATHS.has(item.path)) overview.push(item)
    else if (RESOURCE_PATHS.has(item.path)) resources.push(item)
    else if (COMMERCE_PATHS.has(item.path)) commerce.push(item)
    else system.push(item)
  }

  const zh = isZhLocale.value
  return [
    { key: 'overview', label: zh ? '概览' : 'Overview', items: overview },
    { key: 'resources', label: zh ? '资源与路由' : 'Routing & Models', items: resources },
    { key: 'commerce', label: zh ? '商业与风控' : 'Users & Billing', items: commerce },
    { key: 'system', label: zh ? '审计与系统' : 'Audit & System', items: system },
  ].filter((section) => section.items.length > 0)
})

const sidebarNavRef = ref<HTMLElement | null>(null)
const accountMenuRef = ref<HTMLElement | null>(null)
const accountMenuOpen = ref(false)
const groupExpandOverrides = ref<Map<string, boolean>>(new Map())

// Breakpoint changes discard interaction state from the previous presentation,
// preventing an open drawer or pointer overlay from carrying into another mode.
watch(isDesktop, () => {
  mouseInside = false
  hoverExpanded.value = false
  accountMenuOpen.value = false
  appStore.setMobileOpen(false)
})

watch(
  () => route.fullPath,
  () => {
    if (mobileOpen.value) appStore.setMobileOpen(false)
    accountMenuOpen.value = false
    // Navigation retracts a keyboard overlay because clicked links keep focus; a mouse
    // still resting on the rail keeps its hover overlay until the pointer leaves.
    if (!mouseInside) hoverExpanded.value = false
  },
)

function closeMobile() {
  appStore.setMobileOpen(false)
}

async function handleLogout() {
  accountMenuOpen.value = false
  await authStore.logout()
  await router.push('/login')
}

function handleDocumentClick(event: MouseEvent) {
  if (!accountMenuOpen.value) return
  const target = event.target as Node | null
  if (accountMenuRef.value && target && !accountMenuRef.value.contains(target)) {
    accountMenuOpen.value = false
  }
}

function handleMenuItemClick(itemPath: string) {
  if (mobileOpen.value) {
    appStore.setMobileOpen(false)
  }

  const pathToSelector: Record<string, string> = {
    '/admin/groups': '#sidebar-group-manage',
    '/admin/providers': '#sidebar-channel-manage',
    '/keys': '[data-tour="sidebar-my-keys"]',
    '/usage': '[data-tour="sidebar-usage"]',
  }

  const selector = pathToSelector[itemPath]
  if (selector && onboardingStore.isCurrentStep(selector)) {
    onboardingStore.nextStep(500)
  }
}

function isActive(path: string): boolean {
  return route.path === path || route.path.startsWith(path + '/')
}

function isGroupActive(item: NavItem): boolean {
  if (!item.children) return false
  return item.children.some((child) => route.path === child.path)
}

function isGroupExpanded(item: NavItem): boolean {
  const override = groupExpandOverrides.value.get(item.path)
  if (override !== undefined) return override
  return isGroupActive(item)
}

function toggleGroup(item: NavItem) {
  groupExpandOverrides.value.set(item.path, !isGroupExpanded(item))
}

// handleGroupClick expands a collapsed rail before opening the requested group so
// tapping a parent item from icon-only mode (touch, where no hover overlay opens)
// reveals its child routes immediately.
function handleGroupClick(item: NavItem) {
  if (sidebarCollapsed.value) {
    appStore.toggleSidebar()
    groupExpandOverrides.value.set(item.path, true)
    return
  }
  toggleGroup(item)
}

// handleDocumentKeydown dismisses navigation overlays when the user presses Escape.
// It closes the mobile drawer and footer menu, then retracts temporary desktop
// expansion while preserving the pinned desktop collapse preference.
function handleDocumentKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  if (mobileOpen.value) closeMobile()
  if (accountMenuOpen.value) {
    accountMenuOpen.value = false
  }
  hoverExpanded.value = false
}

watch(
  isAdmin,
  (v) => {
    if (v) {
      adminSettingsStore.fetch()
    }
  },
  { immediate: true },
)

onMounted(() => {
  document.addEventListener('click', handleDocumentClick)
  document.addEventListener('keydown', handleDocumentKeydown)
  if (isAdmin.value) {
    adminSettingsStore.fetch()
  }
  if (appStore.sidebarScrollTop > 0 && sidebarNavRef.value) {
    void nextTick(() => {
      if (sidebarNavRef.value) {
        sidebarNavRef.value.scrollTop = appStore.sidebarScrollTop
      }
    })
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleDocumentClick)
  document.removeEventListener('keydown', handleDocumentKeydown)
  if (sidebarNavRef.value) {
    appStore.sidebarScrollTop = sidebarNavRef.value.scrollTop
  }
})
</script>

<style scoped>
.sidebar-link-collapsed {
  gap: 0;
  justify-content: center;
  padding-left: 0;
  padding-right: 0;
}

.sidebar-section-title {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 1.25rem;
  overflow: hidden;
  white-space: nowrap;
}

.sidebar-section-title-text {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition:
    opacity var(--motion-fast) var(--motion-ease),
    transform var(--motion-fast) var(--motion-ease);
}

.sidebar-section-title::after {
  content: '';
  position: absolute;
  left: 0.75rem;
  right: 0.75rem;
  top: 50%;
  height: 1px;
  background: rgb(229 231 235);
  opacity: 0;
  transform: translateY(-50%);
  transition: opacity var(--motion-fast) var(--motion-ease);
}

.dark .sidebar-section-title::after {
  background: rgb(255 255 255 / 0.1);
}

.sidebar-section-title-text-collapsed {
  opacity: 0;
  transform: translateX(-4px);
}

.sidebar-section-title-collapsed::after {
  opacity: 1;
}

.sidebar-label {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition:
    max-width var(--motion-layout) var(--motion-ease),
    opacity var(--motion-fast) var(--motion-ease),
    transform var(--motion-fast) var(--motion-ease);
  max-width: 12rem;
}

.sidebar-label-flex {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.sidebar-label-collapsed {
  max-width: 0;
  opacity: 0;
  transform: translateX(-4px);
  pointer-events: none;
}

.sidebar-svg-icon {
  width: 1rem;
  height: 1rem;
  color: currentColor;
}

.sidebar-svg-icon :deep(svg) {
  display: block;
  width: 100%;
  height: 100%;
}
</style>
