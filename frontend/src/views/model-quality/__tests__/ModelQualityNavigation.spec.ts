import { defineComponent, nextTick, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ModelQualityView from '@/views/ModelQualityView.vue'

// ModelQualityNavigation.spec.ts verifies detector departure without real model
// requests. Child stubs expose unfinished work and cleanup ownership, while
// router guards and native unload events exercise the same parent decisions
// used by method tabs, in-app routes and closing browser documents.

const fixtures = vi.hoisted(() => ({
  leave: vi.fn(),
  routeLeave: undefined as undefined | (() => Promise<boolean>),
  routeUpdate: undefined as undefined | (() => Promise<boolean>),
}))
vi.mock('@/api/modelQuality', () => ({
  listQuality: vi.fn().mockResolvedValue([]),
  qualityTargets: vi.fn(),
  readQuality: vi.fn(),
  startQuality: vi.fn(),
}))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: {} }))
vi.mock('@/components/layout/AppHeader.vue', () => ({ default: {} }))
vi.mock('@/views/model-quality/ModelFingerprintPanel.vue', () => ({ default: {} }))
vi.mock('@/views/model-quality/CCTestPanel.vue', () => ({ default: {} }))
vi.mock('@/views/model-quality/ToseaPanel.vue', () => ({ default: {} }))
vi.mock('@/views/model-quality/FingerprintDirectory.vue', () => ({ default: {} }))
vi.mock('@/stores', () => ({ useAuthStore: () => ({ isAuthenticated: true, user: { id: 7 } }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/model-quality', meta: {}, query: {} }),
  onBeforeRouteLeave: (guard: () => Promise<boolean>) => {
    fixtures.routeLeave = guard
  },
  onBeforeRouteUpdate: (guard: () => Promise<boolean>) => {
    fixtures.routeUpdate = guard
  },
}))
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => fixtures.leave.mockClear())
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))

// view mounts real parent navigation with unfinished detector and dialog fixtures.
function view() {
  const detector = defineComponent({
    setup(_, { expose }) {
      const needsLeaveConfirmation = ref(true)
      expose({ needsLeaveConfirmation, taskID: 'offline-task', leave: fixtures.leave })
      return {}
    },
    template: '<p>Unfinished detector</p>',
  })
  const wrapper = mount(ModelQualityView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        ModelFingerprintPanel: detector,
        CCTestPanel: detector,
        ToseaPanel: detector,
        FingerprintDirectory: { template: '<p>Directory</p>' },
        BaseDialog: defineComponent({
          props: ['show', 'title'],
          template:
            '<section v-if="show" role="dialog"><h2>{{ title }}</h2><slot /><slot name="footer" /></section>',
        }),
        Icon: true,
        RouterLink: true,
      },
    },
  })
  wrappers.push(wrapper)
  return wrapper
}

describe('detector departure confirmation', () => {
  // Cancelling a method switch keeps the existing detector mounted and its work
  // untouched. Approval then cleans that detector once before mounting the next.
  it('keeps work on cancellation and cleans up only on approval', async () => {
    const wrapper = view()
    await flushPromises()
    await wrapper.get('#quality-tab-cctest').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.get('#quality-tab-fingerprint').attributes('aria-selected')).toBe('true')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'quality.leave.stay')!
      .trigger('click')
    expect(fixtures.leave).not.toHaveBeenCalled()
    await wrapper.get('#quality-tab-cctest').trigger('click')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'quality.leave.confirm')!
      .trigger('click')
    await flushPromises()
    expect(fixtures.leave).toHaveBeenCalledTimes(1)
    expect(wrapper.get('#quality-tab-cctest').attributes('aria-selected')).toBe('true')
  })

  // Route guards keep navigation pending until the dialog resolves. Cancelling
  // either a path or query update preserves the detector and returns false.
  it('guards routes, query updates and native browser closing', async () => {
    const wrapper = view()
    await flushPromises()
    for (const guard of [fixtures.routeLeave, fixtures.routeUpdate]) {
      const navigation = guard!()
      await nextTick()
      await wrapper
        .findAll('button')
        .find((button) => button.text() === 'quality.leave.stay')!
        .trigger('click')
      expect(await navigation).toBe(false)
    }
    const closing = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(closing)
    expect(closing.defaultPrevented).toBe(true)
    expect(fixtures.leave).not.toHaveBeenCalled()
  })
})
