import { nextTick } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import HoldButton from '@/components/common/HoldButton.vue'
import FuseButton from '@/components/common/FuseButton.vue'
import SlideCommit from '@/components/common/SlideCommit.vue'
import ScrubField from '@/components/common/ScrubField.vue'
import WakeSlider from '@/components/common/WakeSlider.vue'
import StatusMark from '@/components/common/StatusMark.vue'
import CallChip from '@/components/common/CallChip.vue'
import ThoughtLine from '@/components/common/ThoughtLine.vue'
import SloshGauge from '@/components/common/SloshGauge.vue'
import ShinyText from '@/components/common/ShinyText.vue'
import SplitFlapText from '@/components/common/SplitFlapText.vue'
import ScrollVelocity from '@/components/common/ScrollVelocity.vue'
import PageLogos from '@/components/common/PageLogos.vue'
import PricingPlans from '@/components/payment/PricingPlans.vue'

/**
 * tactileControls.spec.ts verifies core interaction contracts for the ported Vue 3 tactile
 * and editorial primitives: HoldButton, FuseButton, SlideCommit, ScrubField, WakeSlider,
 * StatusMark, CallChip, ThoughtLine, SloshGauge, ShinyText, SplitFlapText, ScrollVelocity,
 * PageLogos, and PricingPlans. Each test exercises state transitions, keyboard controls,
 * and accessible attributes without requiring a real browser animation loop.
 */

describe('tactile controls', () => {
  // HoldButton ignores short taps for destructive completion and emits tap instead, while
  // holding for the full duration transitions to done and emits hold once.
  it('emits tap on quick release and hold after completing holdTime', async () => {
    vi.useFakeTimers()
    const wrapper = mount(HoldButton, {
      props: { label: 'Hold to delete', doneLabel: 'Deleted', holdTime: 400, resetAfter: 0 },
    })
    const btn = wrapper.get('button')
    await btn.trigger('keydown', { key: ' ' })
    vi.advanceTimersByTime(100)
    await btn.trigger('keyup', { key: ' ' })
    expect(wrapper.emitted('tap')).toHaveLength(1)
    expect(wrapper.emitted('hold')).toBeUndefined()

    await btn.trigger('keydown', { key: 'Enter' })
    vi.advanceTimersByTime(550)
    await nextTick()
    expect(wrapper.emitted('hold')).toHaveLength(1)
    expect(btn.attributes('data-phase')).toBe('done')
    vi.useRealTimers()
  })

  // FuseButton arms on click, allows Escape or clicking Undo to cancel before fuseEnd, and
  // emits commit when the fuse completes without undo.
  it('supports undo cancellation and deferred fuseEnd commit on FuseButton', async () => {
    vi.useFakeTimers()
    const wrapper = mount(FuseButton, {
      props: { label: 'Cancel', undoLabel: 'Undo', undoWindow: 500, commitOn: 'fuseEnd' },
    })
    await wrapper.get('.fuse-button__idle').trigger('click')
    expect(wrapper.attributes('data-phase')).toBe('armed')
    await wrapper.get('.fuse-button__undo').trigger('click')
    expect(wrapper.emitted('undo')).toHaveLength(1)
    expect(wrapper.emitted('commit')).toBeUndefined()

    await wrapper.get('.fuse-button__idle').trigger('click')
    vi.advanceTimersByTime(550)
    expect(wrapper.emitted('fuseEnd')).toHaveLength(1)
    expect(wrapper.emitted('commit')?.[0]).toEqual(['fuseEnd'])
    vi.useRealTimers()
  })

  // SlideCommit commits immediately when keyboard End is pressed and transitions to done.
  it('commits via End key on SlideCommit', async () => {
    const onConfirm = vi.fn()
    const wrapper = mount(SlideCommit, {
      props: { label: 'Slide to pay', doneLabel: 'Paid', onConfirm, holdMs: 0 },
    })
    await wrapper.get('[role="slider"]').trigger('keydown', { key: 'End' })
    expect(onConfirm).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('done')).toHaveLength(1)
    expect(wrapper.attributes('data-phase')).toBe('done')
  })

  // ScrubField steps its numeric value via ArrowUp and emits both update:modelValue and commit.
  it('updates and commits numeric values via keyboard on ScrubField', async () => {
    const wrapper = mount(ScrubField, {
      props: { label: 'Temp', modelValue: 20, min: 0, max: 100, step: 5 },
    })
    await wrapper.get('input').trigger('keydown', { key: 'ArrowUp' })
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([25])
    expect(wrapper.emitted('commit')?.[0]).toEqual([25])
  })

  // WakeSlider steps through bounds via keyboard arrows and reports updated aria-valuenow.
  it('steps value cleanly on WakeSlider keyboard navigation', async () => {
    const wrapper = mount(WakeSlider, {
      props: { defaultValue: 50, min: 0, max: 100, step: 10, bars: 12 },
    })
    await wrapper.get('[role="slider"]').trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([60])
  })

  // StatusMark exposes its lifecycle state attribute and optional label text.
  it('renders lifecycle state and label on StatusMark', () => {
    const wrapper = mount(StatusMark, {
      props: { status: 'done', label: 'Completed' },
    })
    expect(wrapper.attributes('data-status')).toBe('done')
    expect(wrapper.text()).toContain('Completed')
  })

  // CallChip shows retry overlay when status is error and retryable is true, emitting retry.
  it('emits retry when clicking failed retryable CallChip', async () => {
    const wrapper = mount(CallChip, {
      props: { name: 'probe', argument: 'gpt-4o', status: 'error', retryable: true },
    })
    await wrapper.get('.call-chip__retry').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  // ThoughtLine toggles its collapsible step trace and emits settle when working turns false.
  it('toggles trace visibility and emits settle on ThoughtLine', async () => {
    const wrapper = mount(ThoughtLine, {
      props: { working: true, steps: ['Step 1', 'Step 2'], elapsed: 1.4 },
    })
    expect(wrapper.attributes('data-open')).toBe('')
    await wrapper.setProps({ working: false })
    expect(wrapper.emitted('settle')?.[0]).toEqual([1.4])
    expect(wrapper.attributes('data-open')).toBeUndefined()
  })

  // SloshGauge updates interactive level via ArrowUp keyboard input and clamps within 0..100.
  it('steps interactive level on SloshGauge', async () => {
    const wrapper = mount(SloshGauge, {
      props: { modelValue: 60, interactive: true, unit: '%' },
    })
    await wrapper.trigger('keydown', { key: 'ArrowUp' })
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([62])
  })

  // ShinyText renders slot or prop text, mounts the decorative glow layer only when glow > 0,
  // and falls back to the flat base-color gradient when disabled.
  it('renders ShinyText content, optional glow layer, and disabled base fill', async () => {
    const wrapper = mount(ShinyText, {
      props: { text: 'TokenRouter', color: '#141413', shineColor: '#c96442', glow: 0.3 },
    })
    expect(wrapper.text()).toContain('TokenRouter')
    expect(wrapper.find('.shiny-text__glow').exists()).toBe(true)

    await wrapper.setProps({ glow: 0, disabled: true })
    expect(wrapper.find('.shiny-text__glow').exists()).toBe(false)
    expect(wrapper.attributes('style')).toContain('linear-gradient')
  })

  // SplitFlapText renders a screen-reader phrase label, pads tiles to padTo, and applies
  // minimal or glare modifier classes according to props.
  it('renders SplitFlapText tiles, screen-reader label, and glare/minimal classes', async () => {
    const wrapper = mount(SplitFlapText, {
      props: { text: 'LIVE', padTo: 6, intro: false, glare: 0.4, tileStyle: 'board' },
    })
    expect(wrapper.get('.split-flap-text__sr').text()).toBe('LIVE')
    expect(wrapper.findAll('.split-flap-text__tile')).toHaveLength(6)
    expect(wrapper.classes()).toContain('split-flap-text--glare')

    await wrapper.setProps({ tileStyle: 'minimal' })
    expect(wrapper.classes()).toContain('split-flap-text--minimal')
    expect(wrapper.classes()).not.toContain('split-flap-text--glare')
  })

  // ScrollVelocity renders one row per text entry with repeated copies and outlineAlternate on odd rows.
  it('renders ScrollVelocity rows, copies, and alternate outline style', () => {
    const wrapper = mount(ScrollVelocity, {
      props: {
        texts: ['GATEWAY', 'MODELS'],
        numCopies: 3,
        outlineAlternate: true,
        fadeEdges: true,
      },
    })
    expect(wrapper.findAll('.scroll-velocity__parallax')).toHaveLength(2)
    expect(wrapper.findAll('.scroll-velocity__copy')).toHaveLength(6)
    const scrollers = wrapper.findAll('.scroll-velocity__scroller')
    expect(scrollers[1].attributes('style')).toContain('transparent')
  })

  // PageLogos renders marquee groups when marquee is enabled and a static flex row otherwise.
  it('renders PageLogos marquee and static modes', async () => {
    const wrapper = mount(PageLogos, {
      props: { title: 'Providers', marquee: true, items: [{ label: 'OpenAI' }] },
    })
    expect(wrapper.text()).toContain('Providers')
    expect(wrapper.findAll('.page-logos__group')).toHaveLength(2)

    await wrapper.setProps({ marquee: false })
    expect(wrapper.find('.page-logos__marquee').exists()).toBe(false)
  })

  // PricingPlans switches between horizontal and vertical layouts and applies scale spacing.
  it('renders PricingPlans responsive grid variants', async () => {
    const wrapper = mount(PricingPlans, {
      props: { count: 3, scale: true },
      slots: { default: '<div class="plan-slot">Plan</div>' },
    })
    expect(wrapper.classes()).toContain('pricing-plans--horizontal')
    expect(wrapper.classes()).toContain('pricing-plans--scale')
    expect(wrapper.attributes('style')).toContain('--pricing-count: 3')

    await wrapper.setProps({ orientation: 'vertical', compact: true })
    expect(wrapper.classes()).toContain('pricing-plans--vertical')
    expect(wrapper.classes()).toContain('pricing-plans--compact')
  })
})
