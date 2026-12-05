import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AmountInput from '@/components/payment/AmountInput.vue'

/**
 * AmountInput.spec.ts verifies decimal text retention, preset benchmark selection, keyboard
 * stepping, and direct pointer scrubbing along the logarithmic vernier drafting scale.
 * Controlled props isolate logarithmic mapping and magnetic preset snapping without backend state.
 */

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

describe('AmountInput', () => {
  // Entering a partial decimal keeps custom text editable while emitting valid positive numbers
  // and rejecting inputs with more than two fractional digits.
  it('retains valid two-decimal input and rejects over-precise edits', async () => {
    const wrapper = mount(AmountInput, {
      props: {
        modelValue: 100,
        min: 10,
        max: 5000,
        currency: 'CNY',
      },
    })

    const input = wrapper.get('#payment-custom-amount')
    await input.setValue('125.5')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([125.5])

    await input.setValue('125.556')
    expect(wrapper.emitted('update:modelValue')).toHaveLength(1)
  })

  // Keyboard arrows, Home, and End on the vernier slider step across configured preset stops
  // and active checkout boundaries.
  it('steps across preset benchmarks with keyboard navigation on the vernier slider', async () => {
    const wrapper = mount(AmountInput, {
      props: {
        modelValue: 100,
        min: 10,
        max: 5000,
        currency: 'CNY',
      },
    })

    const slider = wrapper.get('[data-testid="amount-vernier-ruler"]')
    await slider.trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([200])

    await slider.trigger('keydown', { key: 'ArrowLeft' })
    expect(wrapper.emitted('update:modelValue')?.[1]).toEqual([50])

    await slider.trigger('keydown', { key: 'Home' })
    expect(wrapper.emitted('update:modelValue')?.[2]).toEqual([10])

    await slider.trigger('keydown', { key: 'End' })
    expect(wrapper.emitted('update:modelValue')?.[3]).toEqual([5000])
  })

  // Pressing along the vernier track converts pointer X position logarithmically and locks
  // magnetically onto nearby preset stops such as 5000 at the far right edge.
  it('maps direct pointer press on the vernier scale to logarithmic checkout amounts', async () => {
    const wrapper = mount(AmountInput, {
      props: {
        modelValue: 100,
        min: 10,
        max: 5000,
        currency: 'CNY',
      },
    })

    const slider = wrapper.get('[data-testid="amount-vernier-ruler"]')
    vi.spyOn(slider.element, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      width: 400,
      height: 32,
      right: 400,
      bottom: 32,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    })

    slider.element.dispatchEvent(
      new MouseEvent('pointerdown', { bubbles: true, button: 0, clientX: 400 }),
    )
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([5000])

    slider.element.dispatchEvent(
      new MouseEvent('pointerdown', { bubbles: true, button: 0, clientX: 0 }),
    )
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('update:modelValue')?.[1]).toEqual([10])
    wrapper.unmount()
  })
})
