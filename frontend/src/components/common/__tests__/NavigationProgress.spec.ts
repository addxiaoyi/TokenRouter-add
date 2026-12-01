import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { gsap } from 'gsap'
import NavigationProgress from '../NavigationProgress.vue'
import { mockMotionEnvironment } from '@/__tests__/helpers/motion'
import {
  _resetNavigationLoadingInstance,
  useNavigationLoadingState,
} from '@/composables/useNavigationLoading'

/**
 * NavigationProgress.spec.ts checks the rendered navigation indicator against the
 * shared loading controller. Cases cover immediate completion, interrupted playback,
 * reduced motion, and accessible labeling; resetting the controller around each case
 * isolates navigation identifiers and state.
 */

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: () => '加载中' }) }))

// wrappers retains mounted indicators so cleanup releases every animation and listener,
// including when an assertion interrupts an interaction before its normal completion.
const wrappers: ReturnType<typeof mount>[] = []
let environment: ReturnType<typeof mockMotionEnvironment>

beforeEach(() => {
  _resetNavigationLoadingInstance()
  environment = mockMotionEnvironment()
})
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  _resetNavigationLoadingInstance()
  vi.restoreAllMocks()
})

// mountProgress registers the mounted indicator for suite-owned cleanup after each case.
function mountProgress() {
  const wrapper = mount(NavigationProgress)
  wrappers.push(wrapper)
  return wrapper
}

describe('NavigationProgress', () => {
  /**
   * Navigation starts and completes before the next render tick. The completion state
   * still appears and its GSAP completion callback removes the progress indicator.
   */
  it('导航完成后由动效回调隐藏，快速切换也会显示完成反馈', async () => {
    const state = useNavigationLoadingState()
    const wrapper = mountProgress()
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
    const id = state.startNavigation()
    state.endNavigation(id)
    await nextTick()
    expect(wrapper.get('.navigation-progress').classes()).toContain('is-complete')
    const bar = wrapper.get('.navigation-progress-bar').element
    expect(gsap.getTweensOf(bar)).toHaveLength(1)
    gsap.getTweensOf(bar).forEach((tween) => tween.progress(1))
    await nextTick()
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
  })

  /**
   * The advance animation finishes while navigation is still loading. It leaves
   * the progress indicator visible because only completion callbacks can finish the
   * displayed feedback.
   */
  it('推进动画结束不会提前隐藏仍在加载的导航', async () => {
    const state = useNavigationLoadingState()
    const id = state.startNavigation()
    const wrapper = mountProgress()
    await nextTick()
    const bar = wrapper.get('.navigation-progress-bar').element
    gsap.getTweensOf(bar).forEach((tween) => tween.progress(1))
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(true)
    expect(Number(gsap.getProperty(bar, 'scaleX'))).toBeCloseTo(0.9)
    state.endNavigation(id)
    await nextTick()
    expect(Number(gsap.getProperty(bar, 'scaleX'))).toBeCloseTo(0.9)
  })

  /**
   * Navigation is active and exposes its status to assistive technology. The progress
   * bar has a loading label and omits a fabricated current percentage value.
   */
  it('向辅助技术提供加载标签，不报告虚构百分比', () => {
    useNavigationLoadingState().startNavigation()
    const wrapper = mountProgress()
    const bar = wrapper.get('[role="progressbar"]')
    expect(bar.attributes('aria-label')).toBe('加载中')
    expect(bar.attributes('aria-valuenow')).toBeUndefined()
  })

  // A second navigation starts while the first completion is pending. The cancelled
  // callback keeps its original identity and leaves the new loading indicator visible.
  it('旧完成回调保持导航身份，不会隐藏后续导航', async () => {
    const state = useNavigationLoadingState()
    const first = state.startNavigation()
    const wrapper = mountProgress()
    state.endNavigation(first)
    await nextTick()
    const bar = wrapper.get('.navigation-progress-bar').element
    const complete = gsap.getTweensOf(bar)[0].vars.onComplete!
    state.startNavigation()
    await nextTick()
    complete()
    await nextTick()
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(true)
    expect(wrapper.get('.navigation-progress').classes()).not.toContain('is-complete')
  })

  // Reduced motion becomes active during pending navigation completion. Its lifecycle
  // callback runs immediately and removes the indicator without waiting for another frame.
  it('动态开启减少动画时立即完成收尾', async () => {
    const state = useNavigationLoadingState()
    const id = state.startNavigation()
    const wrapper = mountProgress()
    state.endNavigation(id)
    await nextTick()
    environment.reduce(true)
    await nextTick()
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
  })
})
