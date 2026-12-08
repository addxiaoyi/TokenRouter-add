import { shallowMount, enableAutoUnmount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { createPinia } from 'pinia'
import postcss from 'postcss'
import ts from 'typescript'
import {
  applyTokens,
  attribute,
  classes,
  cssRules,
  declarations,
  directive,
  nodes,
  parseScript,
  parseVue,
  readSource,
  variableInitializer,
} from '@/__tests__/helpers/sourceSyntax'
import AppSidebar from '../AppSidebar.vue'
import type { PluginUI } from '@/api/plugins.types'
import { MEDIA_MIN_LG } from '@/constants/layout'

// AppSidebar.spec.ts exercises navigation visibility, width selection, scroll
// restoration, and the hover and keyboard overlay using mounted sidebar instances.
// Styles and the parent
// layout are checked through parsed rules and template elements because jsdom
// does not compile Tailwind utilities or calculate responsive page geometry.

// state supplies independent navigation fixtures and inert settings fetches for each mounted sidebar.
const state = vi.hoisted(() => ({
  plugins: [] as PluginUI[], // Accepted plugin contribution fixtures.
  isAdmin: false, // Administrator navigation fixture switch.
  collapsed: false, // Sidebar width fixture switch.
  scrollTop: 0, // Remembered navigation scroll offset.
  settings: {} as Record<string, boolean>, // Public navigation feature flags.
  closeMobile: vi.fn(), // Shared mobile-drawer close observation.
}))
// mobileDrawer provides reactive drawer visibility so mounted components observe
// opening, dismissal, and breakpoint changes without replacing the desktop preference.
const mobileDrawer = ref(true)
// Preserve i18n initialization used by badge and balance imports while keeping
// sidebar translations deterministic for navigation assertions.
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key, locale: ref('en') }),
}))
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/dashboard', fullPath: '/dashboard', meta: {} }),
  useRouter: () => ({ push: vi.fn() }),
}))
vi.mock('@/stores/plugins', () => ({ usePluginsStore: () => ({ plugins: state.plugins }) }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({
    sidebarCollapsed: state.collapsed,
    // mobileOpen exposes the same reactive drawer flag to every mounted selector.
    get mobileOpen() {
      return mobileDrawer.value
    },
    cachedPublicSettings: state.settings,
    // sidebarScrollTop reads the remembered offset from the current navigation fixture.
    get sidebarScrollTop() {
      return state.scrollTop
    },
    // sidebarScrollTop records the component's saved offset for later fixture assertions.
    set sidebarScrollTop(value: number) {
      state.scrollTop = value
    },
    // setMobileOpen updates the reactive drawer fixture and records requested visibility.
    // The mock mirrors the shared store so breakpoint and dismissal assertions can
    // inspect both rendering and the requested action.
    setMobileOpen(open: boolean) {
      mobileDrawer.value = open
      state.closeMobile(open)
    },
  }),
  useAuthStore: () => ({ isAdmin: state.isAdmin }),
  useOnboardingStore: () => ({ isCurrentStep: () => false }),
  useAdminSettingsStore: () => ({
    customMenuItems: [],
    paymentEnabled: false,
    opsMonitoringEnabled: false,
    fetch: vi.fn(),
  }),
}))
enableAutoUnmount(afterEach)
beforeEach(() => {
  state.plugins = []
  state.isAdmin = false
  state.collapsed = false
  state.scrollTop = 0
  state.settings = {}
  mobileDrawer.value = true
  state.closeMobile.mockClear()
})

// Parsed production sources expose stylesheet ownership and parent layout structure to these assertions.
const sidebar = parseVue('components/layout/AppSidebar.vue')
const layout = parseVue('components/layout/AppLayout.vue')
const styles = postcss.parse(readSource('style.css'))

// mountSidebar renders navigation slots with inert routing and a fresh Pinia
// context. The context supplies the injection required by balance formatting,
// while store mocks keep navigation fixtures independent of account requests.
function mountSidebar() {
  return shallowMount(AppSidebar, {
    global: {
      plugins: [createPinia()],
      renderStubDefaultSlot: true,
      stubs: { RouterLink: true },
    },
  })
}

// mockSidebarViewport supplies real media-query change events for the shared desktop
// breakpoint. Other queries retain their existing test behavior. Callers restore
// the browser spy during cleanup; component unmount releases its media subscription.
function mockSidebarViewport(desktop: boolean) {
  const original = window.matchMedia.bind(window)
  const viewport = Object.assign(new EventTarget(), { matches: desktop, media: MEDIA_MIN_LG })
  vi.spyOn(window, 'matchMedia').mockImplementation((query) =>
    query === MEDIA_MIN_LG ? (viewport as unknown as MediaQueryList) : original(query),
  )
  return (matches: boolean) => {
    viewport.matches = matches
    viewport.dispatchEvent(Object.assign(new Event('change'), { matches }))
  }
}

describe('AppSidebar mobile drawer', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  // A desktop user leaves the rail collapsed before opening navigation on a phone.
  // Mobile navigation must reveal full labels and keep the closed drawer inert.
  it('opens at full width despite a collapsed desktop preference', async () => {
    mockSidebarViewport(false)
    state.collapsed = true
    mobileDrawer.value = false
    const wrapper = mountSidebar()
    const aside = wrapper.get('aside')
    expect(aside.attributes('aria-hidden')).toBe('true')
    expect(aside.attributes('inert')).toBeDefined()

    mobileDrawer.value = true
    await nextTick()

    expect(aside.classes()).toContain('w-[var(--sidebar-w)]')
    expect(aside.classes()).not.toContain('-translate-x-full')
    expect(aside.findAll('.sidebar-label-collapsed')).toHaveLength(0)
    expect(aside.attributes('aria-hidden')).toBe('false')
    expect(aside.attributes('inert')).toBeUndefined()
    expect(wrapper.find('.mobile-overlay').exists()).toBe(true)
    expect(state.collapsed).toBe(true)

    await wrapper.get('.mobile-overlay').trigger('click')
    expect(aside.attributes('aria-hidden')).toBe('true')
    expect(state.closeMobile).toHaveBeenLastCalledWith(false)
  })

  // Resizing an open phone drawer to desktop restores the pinned rail preference.
  // Returning to mobile keeps navigation closed until the user opens it again.
  it('resets transient drawer state across the desktop breakpoint', async () => {
    const resize = mockSidebarViewport(false)
    state.collapsed = true
    const wrapper = mountSidebar()
    expect(wrapper.get('aside').classes()).toContain('w-[var(--sidebar-w)]')

    resize(true)
    await nextTick()
    expect(mobileDrawer.value).toBe(false)
    expect(wrapper.get('aside').classes()).toContain('w-[var(--sidebar-w-collapsed)]')

    resize(false)
    await nextTick()
    expect(wrapper.get('aside').attributes('aria-hidden')).toBe('true')
    mobileDrawer.value = true
    await nextTick()
    expect(wrapper.get('aside').classes()).toContain('w-[var(--sidebar-w)]')
    expect(state.collapsed).toBe(true)
  })

  // Keyboard dismissal applies to the phone drawer as well as footer menus.
  // Escape closes the drawer while retaining the desktop collapse preference.
  it('closes the mobile drawer on Escape', async () => {
    mockSidebarViewport(false)
    state.collapsed = true
    const wrapper = mountSidebar()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(wrapper.get('aside').attributes('aria-hidden')).toBe('true')
    expect(state.closeMobile).toHaveBeenCalledWith(false)
  })
})

describe('AppSidebar hover and focus overlay', () => {
  // dispatchPointer fires a pointer boundary event with the given pointer type; jsdom
  // lacks a full PointerEvent, so the type is attached to a plain event.
  function dispatchPointer(element: Element, type: string, pointerType: string) {
    const event = new Event(type)
    Object.defineProperty(event, 'pointerType', { value: pointerType })
    element.dispatchEvent(event)
  }

  // stubFocusVisible makes :focus-visible match, standing in for keyboard focus, because
  // jsdom never sets the keyboard modality flag.
  function stubFocusVisible(matches: boolean) {
    const original = Element.prototype.matches
    vi.spyOn(Element.prototype, 'matches').mockImplementation(function (
      this: Element,
      selector: string,
    ) {
      if (selector === ':focus-visible') return matches
      return original.call(this, selector)
    })
  }

  afterEach(() => {
    vi.restoreAllMocks()
  })

  // A mouse rests on the pinned-collapsed rail and then leaves, while a touch tap enters
  // the same rail. Only the mouse may float the overlay open, and leaving retracts it.
  it('expands for mouse hover only and retracts when the mouse leaves', async () => {
    state.collapsed = true
    const wrapper = mountSidebar()
    const aside = wrapper.get('aside')

    dispatchPointer(aside.element, 'pointerenter', 'touch')
    await nextTick()
    expect(aside.classes()).not.toContain('sidebar-hover-expanded')

    dispatchPointer(aside.element, 'pointerenter', 'mouse')
    await nextTick()
    expect(aside.classes()).toContain('sidebar-hover-expanded')

    dispatchPointer(aside.element, 'pointerleave', 'mouse')
    await nextTick()
    expect(aside.classes()).not.toContain('sidebar-hover-expanded')
  })

  // A keyboard user tabs into the collapsed rail, then presses Escape; a click-focused
  // control must not open the overlay at all.
  it('expands for keyboard focus, ignores click focus, and retracts on Escape', async () => {
    state.collapsed = true
    const wrapper = mountSidebar()
    const aside = wrapper.get('aside')
    const control = aside.get('button').element

    stubFocusVisible(false)
    control.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    await nextTick()
    expect(aside.classes()).not.toContain('sidebar-hover-expanded')

    vi.restoreAllMocks()
    stubFocusVisible(true)
    control.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    await nextTick()
    expect(aside.classes()).toContain('sidebar-hover-expanded')

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(aside.classes()).not.toContain('sidebar-hover-expanded')
  })
})

describe('AppSidebar layout controls', () => {
  // Selecting a different administrator page can unmount the current sidebar before
  // its route watcher runs. The click must close shared mobile state immediately.
  it('closes the mobile drawer when selecting the MCP management route', async () => {
    state.isAdmin = true
    const wrapper = mountSidebar()
    await nextTick()
    await wrapper.get('[to="/admin/mcp"]').trigger('click')
    expect(state.closeMobile).toHaveBeenCalledWith(false)
  })
  // Expanded and collapsed sidebars use shared width tokens while retaining their
  // theme and collapse controls; the collapse control clears hover overlays before
  // toggling. The content column references matching margin
  // tokens so the two widths agree.
  it.each([false, true])('uses shared widths when collapsed=%s', (collapsed) => {
    state.collapsed = collapsed
    const wrapper = mountSidebar()
    expect(wrapper.get('aside').classes()).toContain(
      collapsed ? 'w-[var(--sidebar-w-collapsed)]' : 'w-[var(--sidebar-w)]',
    )
    const column = layout.elements.find((element) => classes(element).includes('duration-layout'))!
    const binding = parseScript(`const binding = ${directive(column, 'bind', 'class')}`)
    expect(nodes(binding, ts.isStringLiteral).map((node) => node.text)).toEqual(
      expect.arrayContaining(['lg:ml-[var(--sidebar-w-collapsed)]', 'lg:ml-[var(--sidebar-w)]']),
    )
    expect(cssRules(styles, '.sidebar').flatMap((rule) => declarations(rule, 'width'))).toContain(
      'var(--sidebar-w)',
    )
    expect(sidebar.elements.map((element) => directive(element, 'on', 'click'))).toEqual(
      expect.arrayContaining(['toggleTheme', 'handleCollapseToggle']),
    )
  })

  // The full-height rail owns branding while the contextual header stays in the
  // main column. Branding remains free of decorative glow classes.
  it('keeps branding in the sidebar without decorative glows', () => {
    expect(
      sidebar.elements.some(
        (element) => element.tag === 'router-link' && attribute(element, 'to') === '/home',
      ),
    ).toBe(true)
    expect(sidebar.elements.some((element) => element.tag === 'VersionBadge')).toBe(true)
    expect(sidebar.elements.flatMap(classes)).not.toContain('shadow-glow')
    const tags = layout.elements.map((element) => element.tag)
    expect(tags.indexOf('AppHeader')).toBeGreaterThanOrEqual(0)
    expect(tags.indexOf('AppSidebar')).toBeGreaterThan(tags.indexOf('AppHeader'))
  })

  // The mobile scrim covers the viewport behind the full-height rail. Main
  // content keeps its header offset, and the scrim uses the shared fade timing.
  it('covers the viewport with the mobile scrim and offsets main content', () => {
    const overlay = sidebar.elements.find((element) =>
      classes(element).includes('z-sidebar-overlay'),
    )!
    expect(classes(overlay)).toEqual(
      expect.arrayContaining(['fixed', 'inset-0', 'bg-black/50', 'lg:hidden']),
    )
    const transition = sidebar.elements.find(
      (element) => element.tag === 'MotionTransition' && attribute(element, 'name') === 'fade',
    )!
    expect(transition.children).toContain(overlay)
    const column = layout.elements.find((element) => classes(element).includes('duration-layout'))!
    expect(classes(column)).toEqual(
      expect.arrayContaining([
        'relative',
        'z-10',
        'flex',
        'min-w-0',
        'flex-col',
        'pt-[var(--header-h)]',
        'transition-[margin-left]',
      ]),
    )
    expect(layout.elements.flatMap(classes)).not.toContain('lg:z-50')
    const branches = nodes(variableInitializer(layout.script, 'columnClass'), ts.isIfStatement)
    const lockedBranch = branches.find((branch) =>
      nodes(branch.thenStatement, ts.isStringLiteral).some(
        (node) => node.text === 'h-full min-h-0',
      ),
    )
    expect(lockedBranch).toBeDefined()
    if (!lockedBranch || !ts.isBinaryExpression(lockedBranch.expression))
      throw new Error('Missing combined locked-height condition')
    expect(lockedBranch.expression.operatorToken.kind).toBe(ts.SyntaxKind.BarBarToken)
    expect(nodes(lockedBranch.expression, ts.isIdentifier).map((node) => node.text)).toEqual(
      expect.arrayContaining(['fullViewport', 'value', 'props', 'fitViewport']),
    )
    expect(nodes(lockedBranch.expression, ts.isStringLiteral).map((node) => node.text)).toContain(
      'all',
    )
    expect(
      cssRules(styles, '.fade-enter-active').flatMap((rule) => declarations(rule, 'transition')),
    ).toContain('opacity var(--motion-fast) var(--motion-ease)')
    expect(
      cssRules(styles, '.fade-leave-active').flatMap((rule) => declarations(rule, 'transition')),
    ).toContain('opacity var(--motion-exit) var(--motion-ease-exit)')
  })

  // Route changes remount navigation, so saved scroll position must reach the
  // real nav element. Unmounting records the user's latest offset for restoration.
  it('restores and saves the navigation scroll offset', async () => {
    state.scrollTop = 120
    const wrapper = mountSidebar()
    await nextTick()
    expect(wrapper.get('nav.sidebar-nav').element.scrollTop).toBe(120)
    wrapper.get('nav.sidebar-nav').element.scrollTop = 260
    wrapper.unmount()
    expect(state.scrollTop).toBe(260)
  })
})

describe('AppSidebar styling', () => {
  // Navigation labels use neutral ink in both themes. The warm muted text
  // override applies only to light documents, preserving component-owned dark colors.
  it('uses neutral labels and a light-only muted text override', () => {
    const tokens = cssRules(styles, '.sidebar-link').flatMap(applyTokens)
    expect(tokens).toEqual(expect.arrayContaining(['text-gray-800/85', 'dark:text-dark-200/85']))
    expect(tokens).not.toContain('text-primary-900/75')
    const lightRules: postcss.Rule[] = []
    styles.walkRules((rule) => {
      if (/^html:not\(\.dark\)\s+:is\(/.test(rule.selector)) lightRules.push(rule)
    })
    expect(
      lightRules.some(
        (rule) =>
          rule.selector.includes('.text-gray-500') &&
          rule.selector.includes('.text-primary-900\\/65') &&
          declarations(rule, 'color').includes('rgb(24 23 21 / 0.62)'),
      ),
    ).toBe(true)
  })

  // Uploaded SVG icons may carry their own fills and strokes. Their wrapper
  // inherits currentColor while the nested SVG receives block layout without recoloring.
  it('keeps uploaded SVG colors intact', () => {
    expect(
      cssRules(sidebar.styles, '.sidebar-svg-icon').flatMap((rule) => declarations(rule, 'color')),
    ).toEqual(['currentColor'])
    expect(
      cssRules(sidebar.styles, '.sidebar-svg-icon :deep(svg)').flatMap((rule) =>
        declarations(rule, 'display'),
      ),
    ).toEqual(['block'])
    const overrides: string[] = []
    sidebar.styles.walkDecls(/^(fill|stroke)$/, (declaration) => {
      overrides.push(declaration.value)
    })
    expect(overrides).toEqual([])
  })
})

describe('AppSidebar navigation', () => {
  // Both ordinary accounts and administrators can open the public model detection
  // page from personal navigation. Its entry appears once alongside model browsing.
  it.each([false, true])('shows model detection for admin=%s', (isAdmin) => {
    state.isAdmin = isAdmin
    const paths = mountSidebar()
      .findAll('router-link-stub')
      .map((link) => link.attributes('to'))
    expect(paths.filter((path) => path === '/model-quality')).toHaveLength(1)
    expect(paths.indexOf('/model-quality')).toBeGreaterThan(paths.indexOf('/models'))
  })

  // Admin personal navigation keeps the dashboard before model browsing. Its
  // ordering is checked on rendered links after the separate administrator section.
  it('places the personal dashboard before models for administrators', () => {
    state.isAdmin = true
    const paths = mountSidebar()
      .findAll('router-link-stub')
      .map((link) => link.attributes('to'))
    expect(paths.indexOf('/dashboard')).toBeGreaterThanOrEqual(0)
    expect(paths.indexOf('/models')).toBeGreaterThan(paths.indexOf('/dashboard'))
  })

  // Team visibility uses the public switch for both ordinary and administrator
  // entries. Missing settings retain team access, while an explicit false hides it.
  it.each([undefined, false, true])('applies team_enabled=%s to both menus', (flag) => {
    if (flag !== undefined) state.settings.team_enabled = flag
    state.isAdmin = true
    const paths = mountSidebar()
      .findAll('router-link-stub')
      .map((link) => link.attributes('to'))
    expect(paths.includes('/team')).toBe(flag !== false)
    expect(paths.includes('/admin/teams')).toBe(flag !== false)
    state.isAdmin = false
    expect(
      mountSidebar()
        .findAll('router-link-stub')
        .some((link) => link.attributes('to') === '/team'),
    ).toBe(flag !== false)
  })

  // User and administrator personal menus share distinct icons for common routes.
  // Enabling affiliate access makes all four entries available for rendered inspection.
  it.each([false, true])('uses distinct personal icons for admin=%s', (isAdmin) => {
    state.isAdmin = isAdmin
    state.settings.affiliate_enabled = true
    const wrapper = mountSidebar()
    for (const [path, icon] of [
      ['/usage-ranking', 'ranking'],
      ['/usage', 'chart'],
      ['/team', 'users'],
      ['/affiliate', 'affiliate'],
    ]) {
      const link = wrapper
        .findAll('router-link-stub')
        .find((item) => item.attributes('to') === path)!
      expect(link.get('icon-stub').attributes('name')).toBe(icon)
    }
  })

  // Risk-control navigation follows its independent public feature flag. An
  // administrator sees the entry exactly when that flag is explicitly enabled.
  it.each([false, true])('gates risk control when enabled=%s', (enabled) => {
    state.isAdmin = true
    state.settings.risk_control_enabled = enabled
    expect(
      mountSidebar()
        .findAll('router-link-stub')
        .some((link) => link.attributes('to') === '/admin/risk-control'),
    ).toBe(enabled)
  })
})

// Different plugins declare tied priorities and both user and administrator menus.
// The sidebar preserves audience boundaries and stable plugin identity ordering in the ordinary user section.
it('filters and orders accepted plugin menu contributions', () => {
  state.plugins = ['test.zeta', 'test.alpha'].map((id): PluginUI => ({
    id,
    version: '1.0.0',
    name: id,
    script: { url: '/asset', integrity: 'hash' },
    styles: [],
    pages: [],
    menus: [
      {
        page: 'home',
        audience: 'user',
        route: `/ext/${id}`,
        label: id,
        order: 10,
        icon_svg: '<svg onload="alert(1)"><path /></svg>',
      },
      {
        page: 'admin',
        audience: 'admin',
        route: `/admin/ext/${id}`,
        label: 'Admin only',
        order: 0,
        icon_svg: '',
      },
    ],
  }))
  const wrapper = mountSidebar()
  const links = wrapper.findAll('[to]').map((link) => link.attributes('to'))
  expect(links.indexOf('/ext/test.alpha')).toBeLessThan(links.indexOf('/ext/test.zeta'))
  expect(links).not.toContain('/admin/ext/test.alpha')
  expect(wrapper.html()).not.toContain('onload=')
})
