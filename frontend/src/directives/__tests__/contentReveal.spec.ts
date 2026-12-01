import { afterEach, describe, expect, it, vi } from 'vitest'
import { gsap } from 'gsap'
import { defineComponent, onMounted } from 'vue'
import { createMemoryHistory, createRouter, useRoute } from 'vue-router'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { vContentReveal } from '../contentReveal'
import { mockMotionEnvironment } from '@/__tests__/helpers/motion'

// contentReveal.spec.ts verifies content opacity feedback across route changes, reduced
// motion, and unmount cleanup. A mounted router fixture retains an editable input across
// parameter changes. Real GSAP effects and motion-preference listeners expose
// cancellation and style restoration separately from component identity.

// The suite owns its mounted page; teardown unmounts the page and restores browser
// preference and computed-style replacements after each interaction scenario.
let wrapper: VueWrapper | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.restoreAllMocks()
})

// mountPage mounts a routed fixture with content feedback and a persistent input. It
// returns the router and mount counter, while suite teardown owns unmounting the shared
// wrapper and restoring browser doubles.
async function mountPage() {
  let mounts = 0
  const Page = defineComponent({
    directives: { contentReveal: vContentReveal },
    // setup exposes the active route and records component mounts for identity assertions.
    setup() {
      onMounted(() => mounts++)
      return { route: useRoute() }
    },
    template:
      '<main v-content-reveal="route.path" style="--motion-fast: 150ms; --motion-ease: ease-out"><input /></main>',
  })
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/page/:id', component: Page }],
  })
  await router.push('/page/1')
  wrapper = mount({ template: '<RouterView />' }, { global: { plugins: [router] } })
  await flushPromises()
  return { router, mounts: () => mounts }
}

describe('页面内容淡入', () => {
  // A routed page changes query, hash, and then its path parameter. Only the path change
  // replays opacity feedback, while component identity and the input draft remain
  // intact.
  it('查询参数及 hash 不触发动画，参数换页保留组件与输入状态', async () => {
    mockMotionEnvironment()
    const animate = vi.spyOn(gsap, 'fromTo')
    const page = await mountPage()
    const root = wrapper!.get('main').element as HTMLElement
    const first = gsap.getTweensOf(root)[0]
    await wrapper!.get('input').setValue('draft')
    expect(animate).toHaveBeenCalledTimes(1)
    await page.router.push('/page/1?sort=cost#details')
    await flushPromises()
    expect(animate).toHaveBeenCalledTimes(1)
    await page.router.push('/page/2')
    await flushPromises()
    expect(animate).toHaveBeenCalledTimes(2)
    expect(gsap.getTweensOf(root)).not.toContain(first)
    expect(page.mounts()).toBe(1)
    expect((wrapper!.get('input').element as HTMLInputElement).value).toBe('draft')
    expect(animate.mock.calls[0][1]).toEqual({ opacity: 0.65 })
    expect(animate.mock.calls[0][2]).toMatchObject({ duration: 0.15, opacity: 1 })
    gsap.getTweensOf(root).forEach((tween) => tween.progress(1))
    expect(root.style.opacity).toBe('')
  })

  // Rapid route changes replace active animations before reduced motion is enabled.
  // Earlier effects are cancelled, reduced motion suppresses new effects, and unmount
  // removes its preference listener.
  it('快速换页和动态开启减少动画时取消旧动画，卸载移除监听', async () => {
    const environment = mockMotionEnvironment()
    const animate = vi.spyOn(gsap, 'fromTo')
    const page = await mountPage()
    const root = wrapper!.get('main').element as HTMLElement
    const first = gsap.getTweensOf(root)[0]
    await page.router.push('/page/2')
    const second = gsap.getTweensOf(root)[0]
    await page.router.push('/page/3')
    await flushPromises()
    expect(gsap.getTweensOf(root)).not.toContain(first)
    expect(gsap.getTweensOf(root)).not.toContain(second)
    environment.reduce(true)
    expect(gsap.getTweensOf(root)).toHaveLength(0)
    expect(root.style.opacity).toBe('')
    await page.router.push('/page/4')
    await flushPromises()
    expect(animate).toHaveBeenCalledTimes(3)
    wrapper!.unmount()
    wrapper = undefined
    expect(environment.listeners.size).toBe(0)
  })

  // Reduced motion is enabled before mounting the routed page. Content remains
  // immediately interactive and present while no decorative opacity animation is created
  // for the first view.
  it('减少动态效果下首屏立即可用', async () => {
    mockMotionEnvironment(true)
    const animate = vi.spyOn(gsap, 'fromTo')
    await mountPage()
    expect(animate).not.toHaveBeenCalled()
    expect(wrapper!.find('input').exists()).toBe(true)
  })
})
