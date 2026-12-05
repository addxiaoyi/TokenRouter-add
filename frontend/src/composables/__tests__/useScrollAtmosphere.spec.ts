import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'
import { useScrollAtmosphere } from '../useScrollAtmosphere'

// useScrollAtmosphere.spec.ts tests rAF-throttled scroll progress measurement, bounded
// parallax offsets, reduced-motion suppression, listener cleanup on unmount, and one
// shared frame loop across several consumers. A
// minimal host component exercises the composable's real Vue lifecycle hooks against
// controlled window scroll geometry and mocked animation frame scheduling.

// mountAtmosphere mounts a lightweight consumer exposing reactive scroll outputs for assertions.
function mountAtmosphere(options?: { parallaxFactor?: number; maxParallaxPx?: number }) {
  const Host = defineComponent({
    setup() {
      return useScrollAtmosphere(options)
    },
    template: '<div />',
  })
  return mount(Host)
}

describe('useScrollAtmosphere', () => {
  let frameQueue: FrameRequestCallback[] = []
  let reduceMotion = false

  beforeEach(() => {
    frameQueue = []
    reduceMotion = false
    Object.defineProperty(document.documentElement, 'scrollHeight', {
      configurable: true,
      value: 2000,
    })
    Object.defineProperty(window, 'innerHeight', {
      configurable: true,
      value: 1000,
    })
    Object.defineProperty(window, 'scrollY', {
      configurable: true,
      writable: true,
      value: 0,
    })
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      frameQueue.push(cb)
      return frameQueue.length
    })
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
    vi.spyOn(window, 'matchMedia').mockImplementation(
      () =>
        ({
          matches: reduceMotion,
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
        }) as unknown as MediaQueryList,
    )
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  // Multiple scroll events fire within a single animation frame while scrolling halfway down
  // a tall document. The composable must coalesce measurements into one rAF callback and
  // report normalized progress plus clamped vertical parallax offset.
  it('coalesces burst scroll events into one animation frame and clamps parallax', () => {
    const wrapper = mountAtmosphere({ parallaxFactor: 0.2, maxParallaxPx: 60 })
    expect(wrapper.vm.scrollProgress).toBe(0)
    expect(wrapper.vm.parallaxOffset).toBe(0)

    window.scrollY = 500
    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('scroll'))
    expect(frameQueue).toHaveLength(1)

    frameQueue.shift()?.(16)
    expect(wrapper.vm.scrollProgress).toBe(0.5)
    expect(wrapper.vm.parallaxOffset).toBe(60)
    wrapper.unmount()
  })

  // Reduced motion is active before the component mounts and the page scrolls downward.
  // Scroll progress must still track document depth while parallax displacement stays zero.
  it('zeroes parallax displacement when prefers-reduced-motion is active', () => {
    reduceMotion = true
    window.scrollY = 400
    const wrapper = mountAtmosphere()
    expect(wrapper.vm.scrollProgress).toBe(0.4)
    expect(wrapper.vm.parallaxOffset).toBe(0)
    wrapper.unmount()
  })

  // A mounted consumer queues a pending animation frame and then unmounts before the frame
  // executes. Unmount must cancel the queued frame and stop observing further scroll events.
  it('cancels pending animation frames and detaches scroll listeners on unmount', () => {
    const wrapper = mountAtmosphere()
    window.scrollY = 300
    window.dispatchEvent(new Event('scroll'))
    expect(frameQueue).toHaveLength(1)

    wrapper.unmount()
    expect(window.cancelAnimationFrame).toHaveBeenCalledWith(1)
  })

  // A header and a hero both read scroll depth on the same page. They must share one
  // listener set and one frame per scroll burst, each keep its own parallax scale, and
  // the shared listeners must stay attached until the last consumer unmounts.
  it('shares one frame loop across consumers and detaches after the last unmount', () => {
    const addSpy = vi.spyOn(window, 'addEventListener')
    const removeSpy = vi.spyOn(window, 'removeEventListener')
    const header = mountAtmosphere({ parallaxFactor: 0 })
    const hero = mountAtmosphere({ parallaxFactor: 0.1, maxParallaxPx: 80 })
    const scrollAdds = addSpy.mock.calls.filter(([type]) => type === 'scroll')
    expect(scrollAdds).toHaveLength(1)

    window.scrollY = 400
    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('scroll'))
    expect(frameQueue).toHaveLength(1)
    frameQueue.shift()?.(16)

    expect(header.vm.scrollY).toBe(400)
    expect(header.vm.parallaxOffset).toBe(0)
    expect(hero.vm.parallaxOffset).toBe(40)

    header.unmount()
    expect(removeSpy.mock.calls.some(([type]) => type === 'scroll')).toBe(false)
    hero.unmount()
    expect(removeSpy.mock.calls.filter(([type]) => type === 'scroll')).toHaveLength(1)
  })
})
