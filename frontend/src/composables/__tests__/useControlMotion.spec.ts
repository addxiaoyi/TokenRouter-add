import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { gsap } from 'gsap'
import { useControlMotion } from '../useControlMotion'
import { mockMotionEnvironment } from '@/__tests__/helpers/motion'

// useControlMotion.spec.ts checks delegated press feedback through real DOM events and
// GSAP effects. Mounted controls exercise late rendering, pointer cancellation, keyboard
// activation, reduced motion, and unmount cleanup while retaining native click behavior
// and the control's authored inline transform.

// Fixture installs the shell composable before optionally mounting its control, allowing
// assertions to distinguish document delegation from listeners attached during setup.
const Fixture = defineComponent({
  props: {
    shown: { type: Boolean, default: true }, // Controls late button rendering.
    disabled: { type: Boolean, default: false }, // Native disabled control state.
  },
  // setup installs shell-owned feedback before this fixture's controls become available.
  setup() {
    useControlMotion()
  },
  template: '<button v-if="shown" class="btn" :disabled="disabled"><span>操作</span></button>',
})

// wrapper retains the mounted fixture so teardown releases document listeners even when
// an assertion interrupts a held press before the release event reaches the shell.
let wrapper: VueWrapper | undefined
let environment: ReturnType<typeof mockMotionEnvironment>

beforeEach(() => {
  environment = mockMotionEnvironment()
})
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.restoreAllMocks()
})

// pointer dispatches a primary pointer event through the same capture listeners used by
// browser interactions. MouseEvent supplies button metadata in jsdom's pointer substitute.
function pointer(element: Element, type: string, button = 0) {
  element.dispatchEvent(new MouseEvent(type, { bubbles: true, button }))
}

// finishPress completes the control's current effect without replacing its own callback.
function finishPress(element: Element) {
  gsap.getTweensOf(element).forEach((tween) => tween.progress(1))
}

describe('共享控件按压反馈', () => {
  // A button appears after shell setup and receives pointer events through its child.
  // Pressing preserves clicks, cancellation restores its original transform, and delegation reaches it.
  it('支持后挂载控件和子节点点击，取消按压后恢复原样', async () => {
    wrapper = mount(Fixture, { props: { shown: false }, attachTo: document.body })
    await wrapper.setProps({ shown: true })
    const button = wrapper.get('button').element as HTMLButtonElement
    button.style.transform = 'matrix(0.9, 0, 0, 0.9, 12, 0)'
    const original = button.style.transform
    const click = vi.fn()
    button.addEventListener('click', click)
    pointer(wrapper.get('span').element, 'pointerdown')
    expect(gsap.getTweensOf(button)).toHaveLength(1)
    const pressing = gsap.getTweensOf(button)[0]
    document.body.dispatchEvent(new FocusEvent('focusout', { bubbles: true }))
    expect(gsap.getTweensOf(button)).toContain(pressing)
    finishPress(button)
    expect(Number(gsap.getProperty(button, 'scaleX'))).toBeCloseTo(0.882)
    button.click()
    expect(click).toHaveBeenCalledOnce()
    pointer(button, 'pointercancel')
    expect(gsap.getTweensOf(button)).toHaveLength(1)
    finishPress(button)
    expect(button.style.transform).toBe(original)
    expect(gsap.getTweensOf(button)).toHaveLength(0)
  })

  // A keyboard-activated button is pressed again while its return effect is running.
  // The replacement continues from its current frame and unmount restores authored styles.
  it('键盘按压和快速再按支持中断，卸载恢复样式并移除监听', async () => {
    wrapper = mount(Fixture, { attachTo: document.body })
    const button = wrapper.get('button').element as HTMLElement
    await wrapper.get('button').trigger('keydown', { key: ' ' })
    finishPress(button)
    await wrapper.get('button').trigger('keyup', { key: ' ' })
    const returning = gsap.getTweensOf(button)[0]
    returning.progress(0.5)
    const scale = Number(gsap.getProperty(button, 'scaleX'))
    pointer(button, 'pointerdown')
    expect(gsap.getTweensOf(button)).not.toContain(returning)
    expect(Number(gsap.getProperty(button, 'scaleX'))).toBeCloseTo(scale)
    wrapper.unmount()
    wrapper = undefined
    expect(button.style.transform).toBe('')
    expect(gsap.getTweensOf(button)).toHaveLength(0)
    expect(environment.listeners.size).toBe(0)
    pointer(button, 'pointerdown')
    expect(gsap.getTweensOf(button)).toHaveLength(0)
  })

  // A disabled control and a secondary pointer button receive synthetic activation.
  // Enabling the control permits feedback, while a live reduced-motion change restores it immediately.
  it('尊重禁用、主键和动态减少动画设置', async () => {
    wrapper = mount(Fixture, { props: { disabled: true }, attachTo: document.body })
    const button = wrapper.get('button').element as HTMLElement
    pointer(button, 'pointerdown')
    expect(gsap.getTweensOf(button)).toHaveLength(0)
    await wrapper.setProps({ disabled: false })
    pointer(button, 'pointerdown', 2)
    expect(gsap.getTweensOf(button)).toHaveLength(0)
    pointer(button, 'pointerdown')
    finishPress(button)
    environment.reduce(true)
    expect(button.style.transform).toBe('')
    pointer(button, 'pointerdown')
    expect(gsap.getTweensOf(button)).toHaveLength(0)
  })
})
