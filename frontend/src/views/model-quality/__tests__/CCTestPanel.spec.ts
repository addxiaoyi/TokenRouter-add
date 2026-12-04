import { defineComponent } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import CCTestPanel from '../CCTestPanel.vue'
import { CCTestError, readCCTest, startCCTest } from '@/api/cctest'
import zh from '@/i18n/locales/zh/quality'

// CCTestPanel.spec.ts exercises confirmation and task recovery using offline API
// substitutes. These cases issue no paid checks. They verify separate credentials,
// single admission, hidden-page polling, uncertain outcomes, result attribution,
// and cleanup when the owning account panel leaves the page.

// Test doubles expose translated keys and an authenticated placeholder identity.
vi.mock('@/stores', () => ({ useAuthStore: () => ({ isAuthenticated: true, token: 'site-only' }) }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'zh' } }),
}))
vi.mock('@/api/cctest', async (original) => ({
  ...(await original<typeof import('@/api/cctest')>()),
  startCCTest: vi.fn(),
  readCCTest: vi.fn(),
}))
const wrappers: ReturnType<typeof mount>[] = []
const pending = {
  status: 'running' as const,
  progress: 0.3,
  step: 3,
  stepName: 'check',
  scores: {},
  verdictKey: '',
  expectedModel: '',
  responseModel: '',
  streamChannel: '',
  nonStreamChannel: '',
}
beforeEach(() => {
  vi.useFakeTimers()
  vi.clearAllMocks()
  vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  vi.mocked(startCCTest).mockResolvedValue({ taskId: 'task-example' })
  vi.mocked(readCCTest).mockResolvedValue(pending)
})
afterEach(() => {
  wrappers.forEach((wrapper) => wrapper.unmount())
  wrappers.length = 0
  vi.restoreAllMocks()
  vi.useRealTimers()
})

// panel mounts the real form while replacing dialog animation with visible slots.
function panel() {
  const wrapper = mount(CCTestPanel, {
    global: {
      stubs: {
        BaseDialog: defineComponent({
          props: ['show'],
          template: '<div v-if="show" data-test="confirm"><slot/><slot name="footer"/></div>',
        }),
      },
    },
  })
  wrappers.push(wrapper)
  return wrapper
}

// fill provides distinct placeholder keys and valid target input before confirmation.
async function fill(wrapper: ReturnType<typeof panel>) {
  await wrapper.get('[name="cctest-service-key"]').setValue('vendor-only')
  await wrapper.get('[name="cctest-target-key"]').setValue('target-only')
  await wrapper.get('[name="cctest-target-url"]').setValue('https://example.com')
  await wrapper.get('[name="cctest-model"]').setValue('claude-example')
}

// confirm consumes the visible cost checkbox and submits the confirmation dialog.
async function confirm(wrapper: ReturnType<typeof panel>) {
  await wrapper.findAll('form')[0].trigger('submit')
  await wrapper.get('[data-test="confirm"] input[type="checkbox"]').setValue(true)
  await wrapper.get('[data-test="confirm"] .btn-primary').trigger('click')
  await flushPromises()
}

describe('CCTest paid admission and recovery', () => {
  // Opening confirmation and changing its target must not create a paid task.
  // Consent applies only to the exact values displayed when the checkbox was accepted.
  it('requires fresh explicit confirmation and submits separate keys once', async () => {
    const wrapper = panel()
    await fill(wrapper)
    await wrapper.findAll('form')[0].trigger('submit')
    expect(startCCTest).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="confirm"] .btn-primary').attributes('disabled')).toBeDefined()
    await wrapper.get('[name="cctest-model"]').setValue('claude-other')
    expect(wrapper.find('[data-test="confirm"]').exists()).toBe(false)
    await confirm(wrapper)
    expect(startCCTest).toHaveBeenCalledTimes(1)
    expect(startCCTest).toHaveBeenCalledWith(
      expect.objectContaining({
        service_key: 'vendor-only',
        api_key: 'target-only',
        model: 'claude-other',
        consent: true,
      }),
      'site-only',
      expect.any(AbortSignal),
    )
    expect((wrapper.get('[name="cctest-target-key"]').element as HTMLInputElement).value).toBe('')
    await wrapper.findAll('form')[0].trigger('submit')
    expect(startCCTest).toHaveBeenCalledTimes(1)
  })

  // A transport failure after admission can still consume a vendor credit.
  // Recovery reads a known task and avoids another submission despite repeated form actions.
  it('blocks uncertain submissions and recovers only by reading a known task', async () => {
    vi.mocked(startCCTest).mockRejectedValue(new CCTestError('CCTEST_SUBMISSION_UNKNOWN'))
    const wrapper = panel()
    await fill(wrapper)
    await confirm(wrapper)
    expect(wrapper.text()).toContain('quality.cctest.errors.CCTEST_SUBMISSION_UNKNOWN')
    await wrapper.get('[name="cctest-target-key"]').setValue('target-again')
    await wrapper.findAll('form')[0].trigger('submit')
    expect(startCCTest).toHaveBeenCalledTimes(1)
    await wrapper.get('[name="cctest-recovery-id"]').setValue('existing-task')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()
    expect(readCCTest).toHaveBeenLastCalledWith(
      'existing-task',
      'vendor-only',
      'site-only',
      expect.any(AbortSignal),
    )
  })

  // Background tabs should send no periodic reads, while returning should read
  // immediately. A manual pause survives subsequent visibility changes.
  it('pauses while hidden, resumes immediately, and respects manual pause', async () => {
    const wrapper = panel()
    await fill(wrapper)
    await confirm(wrapper)
    expect(readCCTest).toHaveBeenCalledTimes(1)
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(10000)
    expect(readCCTest).toHaveBeenCalledTimes(1)
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(readCCTest).toHaveBeenCalledTimes(2)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'quality.cctest.pause')!
      .trigger('click')
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(10000)
    expect(readCCTest).toHaveBeenCalledTimes(2)
  })

  // Vendor totals are authoritative for their own report, not a sum computed
  // from individual checks. Zero measurements remain visible and attribution is explicit.
  it('renders vendor verdict and zero-valued observations without recomputing totals', async () => {
    vi.mocked(readCCTest).mockResolvedValue({
      ...pending,
      status: 'done',
      progress: 1,
      verdictKey: 'official',
      total: 100,
      scores: { tag_check: 0 },
      metrics: { ttfbMs: 0 },
      tokenAudit: { totalCost: 0 },
    })
    const wrapper = panel()
    await fill(wrapper)
    await confirm(wrapper)
    expect(wrapper.text()).toContain('quality.cctest.verdicts.official')
    expect(wrapper.text()).toContain('100 / 100')
    expect(wrapper.text()).toContain('0 ms')
    expect(wrapper.text()).toContain('quality.cctest.resultNotice')
    await vi.advanceTimersByTimeAsync(10000)
    expect(readCCTest).toHaveBeenCalledTimes(1)
  })

  // Disconnect clears the service credential and aborts active browser work.
  // Late completion from that disconnected request cannot start another poll.
  it('clears authorization and rejects late replies when disconnected', async () => {
    let finish!: (value: { taskId: string }) => void
    vi.mocked(startCCTest).mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    const wrapper = panel()
    await fill(wrapper)
    await confirm(wrapper)
    const signal = vi.mocked(startCCTest).mock.calls[0][2]
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'quality.cctest.disconnect')!
      .trigger('click')
    expect(signal.aborted).toBe(true)
    expect((wrapper.get('[name="cctest-service-key"]').element as HTMLInputElement).value).toBe('')
    finish({ taskId: 'late-task' })
    await flushPromises()
    expect(readCCTest).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain('late-task')
  })

  // The cost text must name both charges before user consent is possible.
  // It also discloses the missing balance query instead of inventing available credits.
  it('discloses vendor credits, upstream costs, and unknown account balance', () => {
    expect(zh.cctest.confirmCost).toContain('1 次 CCTest')
    expect(zh.cctest.confirmCost).toContain('上游费用')
    expect(zh.cctest.balanceNotice).toContain('无法核实')
  })
})
