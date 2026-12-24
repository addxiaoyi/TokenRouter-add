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
    <!-- The brand and pin remain above the scrolling workspace. -->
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
            class="block truncate text-base font-semibold leading-tight tracking-[-0.025em] text-gray-950 dark:text-white"
          >
            {{ siteName }}
          </span>
          <VersionBadge v-if="siteVersion" :version="siteVersion" />
        </span>
      </router-link>

      <button
        v-if="!sidebarCollapsed && activeWorkspace && !tourActive"
        type="button"
        class="ml-auto flex h-10 w-10 shrink-0 items-center justify-center text-gray-500 hover:text-gray-950 focus-visible:ring-2 focus-visible:ring-primary-500 lg:h-8 lg:w-8 dark:text-dark-400 dark:hover:text-white"
        :title="t('nav.sidebar.customize')"
        :aria-label="t('nav.sidebar.customize')"
        @click="editingSidebar = true"
      >
        <Icon name="sliders" size="sm" :animate-on-hover="false" />
      </button>
      <button
        type="button"
        class="group/collapse hidden shrink-0 cursor-pointer items-center justify-center rounded-control text-gray-500 transition-colors duration-fast hover:bg-black/[0.05] hover:text-gray-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 lg:inline-flex dark:text-dark-400 dark:hover:bg-white/[0.07] dark:hover:text-white"
        :class="sidebarCollapsed ? 'relative h-9 w-9' : 'h-8 w-8'"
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

    <!-- The workspace switch stays reachable while the destination list scrolls. -->
    <div
      v-if="isAdmin && !tourActive"
      class="sidebar-workspaces mx-2.5 flex shrink-0 justify-center"
    >
      <button
        v-if="sidebarCollapsed"
        type="button"
        class="sidebar-link sidebar-link-collapsed h-full w-full"
        :aria-label="t(showAdmin ? 'nav.sidebar.personal' : 'nav.sidebar.admin')"
        :title="t(showAdmin ? 'nav.sidebar.personal' : 'nav.sidebar.admin')"
        @click="selectWorkspace(!showAdmin)"
      >
        <Icon name="columns" size="md" />
      </button>
      <div v-else v-segmented class="segmented w-full overflow-hidden">
        <button
          v-for="area in workspaces"
          :key="area.key"
          type="button"
          class="segmented-item flex min-w-0 flex-1 items-center justify-center gap-1.5 whitespace-nowrap text-[13px]"
          :class="{ 'segmented-item-active': area.admin === showAdmin }"
          :aria-pressed="area.admin === showAdmin"
          @click="selectWorkspace(area.admin)"
        >
          <Icon :name="area.admin ? 'terminal' : 'columns'" size="sm" :animate-on-hover="false" />
          <span class="truncate">{{ t('nav.sidebar.' + area.key) }}</span>
        </button>
      </div>
    </div>

    <nav
      ref="sidebarNavRef"
      class="sidebar-nav scrollbar-hide"
      :aria-label="t(showAdmin ? 'nav.sidebar.admin' : 'nav.sidebar.personal')"
    >
      <template v-for="area in workspaces" :key="area.key">
        <div
          v-for="section in area.sections"
          v-show="tourActive || area.admin === showAdmin"
          :key="area.key + '-' + section.key"
          class="sidebar-section"
          :data-area="area.key"
        >
          <button
            type="button"
            class="sidebar-section-title w-full justify-between rounded-control hover:text-gray-950 focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:hover:text-white"
            :class="{
              'sidebar-divider': sidebarCollapsed,
              'sidebar-current-section': currentSection === section && !isSectionOpen(section.key),
            }"
            :aria-label="t('nav.sidebar.' + section.key)"
            :title="sidebarCollapsed ? t('nav.sidebar.' + section.key) : undefined"
            :aria-expanded="isSectionOpen(section.key)"
            :aria-controls="'sidebar-section-' + area.key + '-' + section.key"
            :disabled="tourActive"
            @click="toggleSection(section.key)"
          >
            <span v-if="!sidebarCollapsed" class="truncate">{{
              t('nav.sidebar.' + section.key)
            }}</span>
            <Icon
              v-if="!sidebarCollapsed || !isSectionOpen(section.key)"
              :name="isSectionOpen(section.key) ? 'chevronDown' : 'chevronRight'"
              size="xs"
              :animate-on-hover="false"
            />
          </button>
          <Transition
            :css="false"
            @enter="openSection"
            @leave="closeSection"
            @enter-cancelled="stopSection"
            @leave-cancelled="stopSection"
          >
            <div
              v-show="isSectionOpen(section.key)"
              class="sidebar-items"
              :inert="!isSectionOpen(section.key) || undefined"
              :id="'sidebar-section-' + area.key + '-' + section.key"
            >
              <template v-for="item in section.items" :key="item.path">
                <!-- Collapsible group (has children) -->
                <template v-if="item.children?.length">
                  <button
                    type="button"
                    class="sidebar-link mb-0.5 w-full"
                    :class="{
                      'sidebar-link-active':
                        isGroupActive(item) && (sidebarCollapsed || !isGroupExpanded(item)),
                      'sidebar-link-collapsed': sidebarCollapsed,
                    }"
                    :aria-label="item.label"
                    :title="sidebarCollapsed ? item.label : undefined"
                    :aria-expanded="!sidebarCollapsed && isGroupExpanded(item)"
                    :aria-controls="`sidebar-group-${item.path}`"
                    @click="handleGroupClick(item)"
                  >
                    <Icon :name="item.icon ?? 'home'" size="md" class="shrink-0" />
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
                    <div
                      class="mb-1 ml-5 border-l border-black/[0.1] pl-2 dark:border-white/[0.12]"
                    >
                      <router-link
                        v-for="child in item.children"
                        :key="child.path"
                        :to="child.path"
                        class="sidebar-link sidebar-child mb-0.5 h-8 py-1 text-xs"
                        :class="{ 'sidebar-link-active': route.path === child.path }"
                        @click="handleMenuItemClick(child.path)"
                      >
                        <Icon :name="child.icon ?? 'home'" size="sm" class="shrink-0 opacity-75" />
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
                  :aria-label="item.label"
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
                  <Icon v-else :name="item.icon ?? 'home'" size="md" class="shrink-0" />
                  <span
                    class="sidebar-label"
                    :class="{ 'sidebar-label-collapsed': sidebarCollapsed }"
                    :aria-hidden="sidebarCollapsed ? 'true' : 'false'"
                    >{{ item.label }}</span
                  >
                </router-link>
              </template>
            </div>
          </Transition>
        </div>
      </template>
    </nav>

    <!-- Account controls remain reachable below the scrolling links. -->
    <footer
      v-if="user"
      ref="accountMenuRef"
      class="sidebar-footer relative flex shrink-0 items-center gap-1.5 px-2.5 py-2"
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

  <SidebarEditor
    v-if="editingSidebar && activeWorkspace"
    :key="layoutKey(activeWorkspace.key)"
    :workspace="activeWorkspace.key"
    :catalog="activeWorkspace.sections"
    :preferences="layouts[layoutKey(activeWorkspace.key)] ?? defaultSidebar()"
    @close="editingSidebar = false"
    @save="saveSidebar"
  />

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

import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from 'vue'
import { arrangeSidebar, defaultSidebar, type SidebarPreferences } from './sidebarPreferences'
import { useLocalStorage, useMediaQuery, usePreferredReducedMotion } from '@vueuse/core'
import { gsap } from 'gsap'
import { motionDuration, motionEase } from '@/utils/motion'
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
import { vSegmented } from '@/directives/segmented'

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

// Section order follows common tasks. Paths refer only to the already filtered
// catalog so a disabled feature or an uninstalled plugin leaves no placeholder.
const personalLayout = {
  workspace: ['/dashboard', '/keys', '/chat', '/creative', '/usage', '/task-history'],
  billing: [
    '/purchase',
    '/subscriptions',
    '/orders',
    '/invoice-center',
    '/ext/starpay.invoice',
    '/redeem',
  ],
  models: [
    '/models',
    '/model-quality',
    '/monitoring',
    '/usage-ranking',
    '/ext/helstare.freewatch',
    '/ext/helstare.groupreports',
    '/ext/helstare.fingerprint',
    '/ext/helstare.intelligence',
  ],
  rewards: [
    '/ext/tokenflux.checkin',
    '/ext/helstare.lottery',
    '/ext/helstare.exp',
    '/affiliate',
    '/ext/helstare.partner',
    '/ext/helstare.partner/subscribe',
  ],
  account: [
    '/profile',
    '/team',
    '/account/verification',
    '/account/bindings',
    '/support-tickets',
    '/custom/legacy-faq',
  ],
}
const adminLayout = {
  overview: [
    '/admin/dashboard',
    '/admin/profit',
    '/admin/ops',
    '/admin/usage',
    '/admin/requests',
    '/admin/task-history',
  ],
  routing: [
    '/admin/groups',
    '/admin/providers',
    '/admin/model-management',
    '/admin/proxies',
    '/admin/ext/helstare.freewatch/admin',
    '/admin/ext/helstare.groupreports/admin',
    '/admin/ext/helstare.channels',
  ],
  members: ['/admin/users', '/admin/teams', '/admin/support-tickets', '/admin/announcements'],
  sales: [
    '/admin/orders',
    '/admin/subscriptions',
    '/admin/redeem',
    '/admin/promo-codes',
    '/admin/affiliates',
    '/admin/ext/helstare.partner',
    '/admin/ext/helstare.lottery',
    '/admin/ext/tokenflux.checkin',
  ],
  security: ['/admin/risk-control', '/admin/permissions', '/admin/audit-logs'],
  system: [
    '/admin/settings',
    '/admin/plugins',
    '/admin/mcp',
    '/admin/ext/helstare.qqbot',
    '/admin/ext/helstare.tgbot',
  ],
}

// groupDestinations places each available link once, including new plugin routes.
// Unassigned links keep their catalog order in the final section. Empty sections
// disappear when role or payment settings hide their last destination.
function groupDestinations(items: NavItem[], layout: Record<string, string[]>) {
  const remaining = new Map(items.map((item) => [item.path, item]))
  const sections = []
  for (const [key, paths] of Object.entries(layout)) {
    const links: NavItem[] = []
    for (const path of paths) {
      const item = remaining.get(path)
      if (!item) continue
      links.push(item)
      remaining.delete(path)
    }
    if (links.length) sections.push({ key, items: links })
  }
  if (remaining.size) sections.push({ key: 'more', items: [...remaining.values()] })
  return sections
}

// Administrators can browse either menu without leaving their current page.
// Both menus stay mounted for tours that move between management and personal links.
const workspaceCatalog = computed(() => {
  const personal = {
    key: 'personal',
    admin: false,
    sections: groupDestinations(accountNavItems.value, personalLayout),
  }
  if (!isAdmin.value) return appStore.backendModeEnabled ? [] : [personal]
  return [
    personal,
    { key: 'admin', admin: true, sections: groupDestinations(adminNavItems.value, adminLayout) },
  ]
})
const tourActive = computed(() => Boolean(onboardingStore.getDriverInstance?.()))
const workspaceOverride = ref<boolean | null>(null)
const showAdmin = computed(
  () =>
    isAdmin.value &&
    (workspaceOverride.value ??
      (route.meta.requiresAdmin === true ||
        isActive('/admin') ||
        adminNavItems.value.some((item) => route.path === item.path))),
)

// Load dragging code on demand. Preferences belong to the current account on
// this device, with independent layouts for personal and administrator links.
const SidebarEditor = defineAsyncComponent(() => import('./SidebarEditor.vue'))
const editingSidebar = ref(false)
const layouts = useLocalStorage<Record<string, SidebarPreferences>>(
  'sidebar:layouts',
  {},
  { writeDefaults: false },
)
const activeWorkspace = computed(() =>
  workspaceCatalog.value.find((area) => area.admin === showAdmin.value),
)
const workspaces = computed(() =>
  workspaceCatalog.value.map((area) => {
    const preferences = layouts.value[layoutKey(area.key)]
    if (tourActive.value || !preferences) return area
    const sections = arrangeSidebar(
      area.sections,
      preferences,
      (item) => isGroupActive(item) || isActive(item.path),
    )
    return { ...area, sections }
  }),
)

// layoutKey separates accounts sharing a browser and workspaces sharing paths.
function layoutKey(workspace: string) {
  return user.value?.id + ':' + workspace
}

// saveSidebar commits the draft and restores the active link after reordering.
function saveSidebar(preferences: SidebarPreferences) {
  const area = activeWorkspace.value
  if (!area) return
  layouts.value[layoutKey(area.key)] = preferences
  editingSidebar.value = false
  foldedSections.value.delete('favorites')
  void nextTick(revealCurrentLink)
}

// Keep section positions stable as mouse and keyboard users move between
// the icon rail and the expanded list. Both views share the same folds.
const foldedSections = useLocalStorage('sidebar:folded-sections', new Set<string>())

// isSectionOpen exposes all onboarding targets throughout a guided tour.
function isSectionOpen(key: string): boolean {
  return tourActive.value || !foldedSections.value.has(key)
}

// toggleSection changes the visibility of one set of links.
function toggleSection(key: string) {
  if (foldedSections.value.has(key)) foldedSections.value.delete(key)
  else foldedSections.value.add(key)
}

// selectWorkspace changes the visible menu. Route changes resume following the
// destination, including links opened from search and browser history.
function selectWorkspace(admin: boolean) {
  if (showAdmin.value === admin) return
  workspaceOverride.value = admin
}

const sidebarNavRef = ref<HTMLElement | null>(null)
const accountMenuRef = ref<HTMLElement | null>(null)
const accountMenuOpen = ref(false)
const groupExpandOverrides = ref<Map<string, boolean>>(new Map())

// Section tweens own only their wrapper. Link presses and the workspace
// indicator use independent controllers, so interrupting a fold leaves both intact.
const sectionMotion = new Map<Element, gsap.core.Tween>()
const motionPreference = usePreferredReducedMotion()
let workspaceMotion: gsap.core.Tween | undefined
let labelMotion: gsap.core.Tween | undefined

// Reveal labels inside the fixed icon rows when opening a desktop rail.
// Finish interrupted reveals before Vue reuses the labels for another workspace.
watch(sidebarCollapsed, (collapsed) => {
  labelMotion?.progress(1)
  if (collapsed || !isDesktop.value) return
  void nextTick(() => {
    const nav = sidebarNavRef.value
    if (!nav || sidebarCollapsed.value) return
    const duration = motionDuration(nav, 'fast')
    if (!duration) return
    const area = showAdmin.value ? 'admin' : 'personal'
    const labels = nav.querySelectorAll(`[data-area="${area}"] .sidebar-label`)
    if (!labels.length) return
    labelMotion = gsap.fromTo(
      labels,
      { x: -5, opacity: 0 },
      {
        x: 0,
        opacity: 1,
        duration,
        ease: motionEase(nav),
        clearProps: 'transform,opacity',
      },
    )
  })
})

// stopSection retains the interrupted height so a reversed fold starts there.
function stopSection(element: Element) {
  sectionMotion.get(element)?.kill()
  sectionMotion.delete(element)
}

// moveSection animates the space occupied by a navigation group. Vue handles
// display after completion, while clearing height lets plugin items resize the list.
function moveSection(element: Element, opening: boolean, done: () => void) {
  const panel = element as HTMLElement
  const duration = motionDuration(panel, opening ? 'layout' : 'fast')
  const finish = () => {
    sectionMotion.delete(panel)
    gsap.set(panel, { clearProps: 'height,opacity,overflow' })
    done()
  }
  if (!duration || tourActive.value) {
    finish()
    return
  }
  if (opening && !panel.style.height) gsap.set(panel, { height: 0, opacity: 0 })
  const tween = gsap.to(panel, {
    height: opening ? 'auto' : 0,
    opacity: opening ? 1 : 0,
    overflow: 'hidden',
    duration,
    ease: motionEase(panel, opening ? 'enter' : 'leave'),
    onComplete: finish,
  })
  sectionMotion.set(panel, tween)
}

// Vue passes a completion callback to each JavaScript transition hook.
function openSection(element: Element, done: () => void) {
  moveSection(element, true, done)
}

// closeSection collapses the panel after it leaves keyboard navigation.
function closeSection(element: Element, done: () => void) {
  moveSection(element, false, done)
}

// Respect a motion preference change even during an unfinished transition.
function settleSidebar() {
  labelMotion?.progress(1)
  workspaceMotion?.progress(1)
  for (const tween of sectionMotion.values()) tween.progress(1)
}
watch(motionPreference, settleSidebar)

// Remember each workspace's position independently. The selected route only
// moves the list when it would otherwise be outside the visible scroll area.
const scrollOffsets = { personal: 0, admin: 0 }
function revealCurrentLink() {
  const nav = sidebarNavRef.value
  if (!nav || tourActive.value) return
  const area = showAdmin.value ? 'admin' : 'personal'
  const link = nav.querySelector<HTMLElement>(`[data-area="${area}"] .sidebar-link-active`)
  if (!link || !link.getClientRects().length) return
  const viewport = nav.getBoundingClientRect()
  const bounds = link.getBoundingClientRect()
  if (bounds.top < viewport.top || bounds.bottom > viewport.bottom) {
    nav.scrollTop += bounds.top - viewport.top - (viewport.height - bounds.height) / 2
  }
}

watch(showAdmin, (admin) => {
  const nav = sidebarNavRef.value
  if (!nav) return
  scrollOffsets[admin ? 'personal' : 'admin'] = nav.scrollTop
  labelMotion?.progress(1)
  workspaceMotion?.progress(1)
  void nextTick(() => {
    if (admin !== showAdmin.value || nav !== sidebarNavRef.value) return
    const area = admin ? 'admin' : 'personal'
    nav.scrollTop = scrollOffsets[area]
    revealCurrentLink()
    const duration = motionDuration(nav, 'normal')
    if (!duration || tourActive.value) return
    const sections = nav.querySelectorAll(`[data-area="${area}"]`)
    if (!sections.length) return
    workspaceMotion = gsap.fromTo(
      sections,
      { x: admin ? 6 : -6, opacity: 0.48 },
      {
        x: 0,
        opacity: 1,
        duration,
        stagger: { amount: 0.06 },
        ease: motionEase(nav),
        clearProps: 'transform,opacity',
      },
    )
  })
})

// Search, browser history and direct links can navigate into a section the user
// folded earlier. Reveal the selected link and its parent when the path changes.
watch(
  () => route.path,
  () => {
    workspaceOverride.value = null
  },
)

// A plugin may register its link after routing completes. Watch the matching
// section as well as the path so late contributions can reveal their destination.
const currentSection = computed(() => {
  const area = workspaces.value.find((area) => area.admin === showAdmin.value)
  return area?.sections.find((section) =>
    section.items.some((item) => isGroupActive(item) || isActive(item.path)),
  )
})
watch(
  [() => route.path, () => currentSection.value?.key],
  () => {
    const section = currentSection.value
    if (!section) return
    foldedSections.value.delete(section.key)
    const parent = section.items.find(isGroupActive)
    if (parent) groupExpandOverrides.value.delete(parent.path)
    void nextTick(revealCurrentLink)
  },
  { immediate: true },
)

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
  if (event.key !== 'Escape' || editingSidebar.value) return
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
  document.addEventListener('visibilitychange', settleSidebar)
  document.addEventListener('click', handleDocumentClick)
  document.addEventListener('keydown', handleDocumentKeydown)
  if (isAdmin.value) {
    adminSettingsStore.fetch()
  }
  if (appStore.sidebarScrollTop > 0 && sidebarNavRef.value) {
    void nextTick(() => {
      if (sidebarNavRef.value) {
        sidebarNavRef.value.scrollTop = appStore.sidebarScrollTop
        revealCurrentLink()
      }
    })
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', settleSidebar)
  labelMotion?.kill()
  workspaceMotion?.kill()
  for (const tween of sectionMotion.values()) tween.kill()
  sectionMotion.clear()
  document.removeEventListener('click', handleDocumentClick)
  document.removeEventListener('keydown', handleDocumentKeydown)
  if (sidebarNavRef.value) {
    appStore.sidebarScrollTop = sidebarNavRef.value.scrollTop
  }
})
</script>

<style scoped>
.sidebar {
  --nav-radius: 0.625rem;
  --nav-tint: rgb(var(--color-primary-500) / 0.1);
  box-shadow: 1px 0 var(--tr-color-border);
}

.sidebar-hover-expanded {
  box-shadow:
    1px 0 var(--tr-color-border),
    12px 0 32px rgb(0 0 0 / 0.09);
}

.sidebar header button,
.sidebar header a,
.sidebar-footer > button,
.sidebar .sidebar-link,
.sidebar-section-title {
  border-radius: var(--nav-radius);
}

.sidebar-workspaces {
  height: 2.5rem;
  margin-block: 0.25rem;
}

.sidebar-workspaces .segmented {
  --segmented-item-radius: 0.5rem;
  padding: 0.1875rem;
  border-radius: var(--nav-radius);
  background-color: color-mix(in srgb, var(--tr-color-text) 5%, transparent);
  border-color: color-mix(in srgb, var(--tr-color-text) 5%, transparent);
}

.sidebar-workspaces .segmented-item-active {
  font-weight: 600;
}

.sidebar-workspaces .segmented-item-active svg {
  color: var(--tr-color-accent);
}

.sidebar-workspaces .segmented-item:focus-visible {
  outline: 2px solid var(--tr-color-accent);
  outline-offset: -2px;
}

.sidebar header > button {
  background: color-mix(in srgb, var(--tr-color-text) 4%, transparent);
}

.sidebar-nav {
  overflow-x: hidden;
  overscroll-behavior: contain;
  overflow-anchor: none;
}

.sidebar-items {
  display: flow-root;
}

.sidebar-footer {
  border-top: 1px solid var(--tr-color-border);
  padding-bottom: max(0.5rem, env(safe-area-inset-bottom));
}

.sidebar-link-collapsed {
  gap: 0;
  justify-content: center;
  padding-left: 0;
  padding-right: 0;
}

.sidebar-section {
  margin-bottom: 0.625rem;
}

.sidebar-section-title {
  min-height: 1.875rem;
  margin-bottom: 0.1875rem;
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.045em;
  color: var(--tr-color-text-muted);
}

.sidebar-section-title::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--tr-color-border);
}

.sidebar-section-title > svg {
  order: 1;
  opacity: 0.75;
}

.sidebar-section-title:hover,
.sidebar-section-title:focus-visible {
  background-color: color-mix(in srgb, var(--tr-color-text) 5%, transparent);
  color: var(--tr-color-text);
}

.sidebar-current-section {
  background: var(--nav-tint);
  color: var(--tr-color-text);
}

.sidebar-divider {
  justify-content: center;
}

.sidebar-divider[aria-expanded='false']::after {
  display: none;
}

@media (min-width: 1024px) {
  .sidebar-footer {
    height: 5.5rem;
  }
}

@media (max-width: 1023px) {
  .sidebar {
    width: min(86vw, 19rem);
  }

  .sidebar header > button,
  .sidebar-footer > button:last-of-type {
    width: 2.75rem;
    height: 2.75rem;
  }

  .sidebar-workspaces {
    height: 3.25rem;
  }

  .sidebar-section-title {
    min-height: 2.75rem;
  }

  .sidebar .sidebar-link {
    font-size: 0.9375rem;
  }
}

.sidebar-label {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
  width: 1.125rem;
  height: 1.125rem;
  color: currentColor;
}

.sidebar-svg-icon :deep(svg) {
  display: block;
  width: 100%;
  height: 100%;
}
</style>
