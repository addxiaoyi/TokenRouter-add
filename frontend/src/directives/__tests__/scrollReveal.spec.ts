import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'

// scrollReveal.spec.ts verifies one-shot viewport reveal classes, stagger delay binding,
// reduced-motion immediate visibility, unobserve plus idle-observer disconnect on unmount,
// and the no-IntersectionObserver fallback. Dynamic
// module resets isolate the shared IntersectionObserver instance between test fixtures.

describe('vScrollReveal', () => {
  let observeMock: ReturnType<typeof vi.fn>
  let unobserveMock: ReturnType<typeof vi.fn>
  let disconnectMock: ReturnType<typeof vi.fn>
  let triggerIntersect: ((target: Element) => void) | null = null
  let reduceMotion = false

  beforeEach(() => {
    vi.resetModules()
    observeMock = vi.fn()
    unobserveMock = vi.fn()
    disconnectMock = vi.fn()
    triggerIntersect = null
    reduceMotion = false

    vi.stubGlobal(
      'IntersectionObserver',
      class {
        callback: IntersectionObserverCallback
        constructor(callback: IntersectionObserverCallback) {
          this.callback = callback
          triggerIntersect = (target: Element) => {
            callback([{ isIntersecting: true, target } as IntersectionObserverEntry], this as never)
          }
        }
        observe = observeMock
        unobserve = unobserveMock
        disconnect = disconnectMock
      },
    )
    vi.spyOn(window, 'matchMedia').mockImplementation(
      () => ({ matches: reduceMotion }) as unknown as MediaQueryList,
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  // A below-the-fold section mounts with a numeric stagger delay and later enters the
  // viewport. The directive must set the delay variable, start ready, then transition to
  // visible and unobserve once intersected.
  it('applies stagger delay, reveals once on intersection, and unobserves the element', async () => {
    const { vScrollReveal } = await import('../scrollReveal')
    const Host = defineComponent({
      directives: { scrollReveal: vScrollReveal },
      template: '<section v-scroll-reveal="80">Content</section>',
    })
    const wrapper = mount(Host)
    const section = wrapper.get('section').element as HTMLElement

    expect(section.style.getPropertyValue('--reveal-delay')).toBe('80ms')
    expect(section.classList.contains('scroll-reveal-ready')).toBe(true)
    expect(observeMock).toHaveBeenCalledWith(section)

    triggerIntersect?.(section)
    expect(section.classList.contains('scroll-reveal-ready')).toBe(false)
    expect(section.classList.contains('scroll-reveal-visible')).toBe(true)
    expect(unobserveMock).toHaveBeenCalledWith(section)

    wrapper.unmount()
  })

  // Reduced motion is active when a page mounts below-the-fold sections. The directive must
  // settle content visible immediately without registering an IntersectionObserver target.
  it('settles immediately without hiding content when reduced motion is preferred', async () => {
    reduceMotion = true
    const { vScrollReveal } = await import('../scrollReveal')
    const Host = defineComponent({
      directives: { scrollReveal: vScrollReveal },
      template: '<section v-scroll-reveal>Content</section>',
    })
    const wrapper = mount(Host)
    const section = wrapper.get('section').element as HTMLElement

    expect(section.classList.contains('scroll-reveal-visible')).toBe(true)
    expect(section.classList.contains('scroll-reveal-ready')).toBe(false)
    expect(observeMock).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  // A section unmounts during navigation before it ever intersects. The directive must
  // unobserve it and disconnect the shared observer because no pending targets remain.
  it('unobserves pending sections on unmount and disconnects the idle observer', async () => {
    const { vScrollReveal } = await import('../scrollReveal')
    const Host = defineComponent({
      directives: { scrollReveal: vScrollReveal },
      template: '<section v-scroll-reveal>Content</section>',
    })
    const wrapper = mount(Host)
    const section = wrapper.get('section').element as HTMLElement

    wrapper.unmount()
    expect(unobserveMock).toHaveBeenCalledWith(section)
    expect(disconnectMock).toHaveBeenCalledTimes(1)
  })

  // The browser lacks IntersectionObserver entirely. Content must never stay hidden, so the
  // directive settles the section visible without the ready offset class.
  it('settles visible when IntersectionObserver is unavailable', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const { vScrollReveal } = await import('../scrollReveal')
    const Host = defineComponent({
      directives: { scrollReveal: vScrollReveal },
      template: '<section v-scroll-reveal>Content</section>',
    })
    const wrapper = mount(Host)
    const section = wrapper.get('section').element as HTMLElement

    expect(section.classList.contains('scroll-reveal-visible')).toBe(true)
    expect(section.classList.contains('scroll-reveal-ready')).toBe(false)

    wrapper.unmount()
  })
})
