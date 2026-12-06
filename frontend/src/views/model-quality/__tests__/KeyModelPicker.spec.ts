import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import KeyModelPicker from '../KeyModelPicker.vue'
import { personalKeyModels } from '@/api/modelQuality'

// KeyModelPicker.spec.ts verifies exact request identities and account-scoped
// catalogue ownership with offline API substitutes. Deferred replies reproduce
// overlapping Key changes without calling a gateway or exposing stored secrets.
// Failed discovery keeps a visible refresh and manual entry path.

vi.mock('@/api/modelQuality', () => ({ personalKeyModels: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => vi.mocked(personalKeyModels).mockReset())
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
})

// picker mounts the real lifecycle with a small selector exposing complete values.
function picker() {
  const wrapper = mount(KeyModelPicker, {
    props: {
      modelValue: '',
      personal: true,
      keyId: 12,
      ownerId: 7,
      disabled: false,
      id: 'model',
      label: 'Model',
    },
    global: {
      stubs: {
        Select: defineComponent({
          props: ['options', 'modelValue'],
          emits: ['update:modelValue'],
          template:
            '<div><button v-for="option in options" :key="option.value" @click="$emit(\'update:modelValue\', option.value)">{{ option.label }}</button></div>',
        }),
      },
    },
  })
  wrappers.push(wrapper)
  return wrapper
}

describe('personal model catalogue', () => {
  // A composite public ID contains a routing prefix while its display name does
  // not. Selecting the label must emit the full ID without modifying that prefix.
  it('keeps composite request IDs separate from display names', async () => {
    vi.mocked(personalKeyModels).mockResolvedValue([
      {
        id: 'paid/claude-example',
        display_name: 'Claude example',
        protocols: ['anthropic_messages'],
      },
    ])
    const wrapper = picker()
    await flushPromises()
    await wrapper.findAll('button')[0].trigger('click')
    expect(wrapper.text()).toContain('Claude example · paid/claude-example')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['paid/claude-example'])
  })

  // The old Key resolves after a replacement. Only the replacement catalogue
  // may become selectable, even when the mocked old transport ignores abort.
  it('rejects delayed responses after changing key and account', async () => {
    let finish!: (models: Awaited<ReturnType<typeof personalKeyModels>>) => void
    vi.mocked(personalKeyModels).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    vi.mocked(personalKeyModels).mockResolvedValue([
      { id: 'new-model', display_name: 'New', protocols: [] },
    ])
    const wrapper = picker()
    const oldSignal = vi.mocked(personalKeyModels).mock.calls[0][1]
    await wrapper.setProps({ keyId: 15, ownerId: 8 })
    await flushPromises()
    finish([{ id: 'old-model', display_name: 'Old', protocols: [] }])
    await flushPromises()
    expect(oldSignal.aborted).toBe(true)
    expect(wrapper.text()).toContain('new-model')
    expect(wrapper.text()).not.toContain('old-model')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([''])
  })

  // Discovery failure retains explicit recovery controls. Choosing manual entry
  // publishes the typed ID directly and requires no additional catalogue request.
  it('allows refresh and manual model entry after failure', async () => {
    vi.mocked(personalKeyModels).mockRejectedValue(new Error('offline'))
    const wrapper = picker()
    await flushPromises()
    expect(wrapper.text()).toContain('quality.catalog.failed')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'quality.catalog.useManual')!
      .trigger('click')
    await wrapper.get('input').setValue('custom/model')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['custom/model'])
    vi.mocked(personalKeyModels).mockResolvedValue([])
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'quality.catalog.refresh')!
      .trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('quality.catalog.empty')
  })
})
