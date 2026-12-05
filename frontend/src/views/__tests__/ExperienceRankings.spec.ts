import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ExperienceRankings from '../plugin/ExperienceRankings.vue'
import experience from '@/i18n/locales/en/experience'
import type { LeaderboardReport } from '@/api/leaderboards'

// ExperienceRankings.spec.ts checks category and calendar selection against an
// isolated API fixture. Deferred responses reproduce obsolete reads, while
// public leaders and a personal position beyond the displayed list verify that
// the page renders the server's authenticated rank without guessing from names.

// The API mock isolates selection and cancellation from network and authentication;
// each case controls when its selected publication arrives or fails.
const fixture = vi.hoisted(() => ({ read: vi.fn() }))
vi.mock('@/api/leaderboards', () => ({ readLeaderboard: fixture.read }))

/** publication supplies a complete leaderboard fixture with an out-of-list personal rank. */
function publication(period = 'This month'): LeaderboardReport {
  return {
    title: 'XP',
    period,
    metric: 'XP',
    note: 'Public policy',
    rows: [{ rank: 1, label: 'Leader', value: '200 XP', detail: 'Lv.7' }],
    mine: { rank: 121, label: 'Me', value: '7 XP', detail: 'Lv.1' },
    total: 125,
    updated_at: 1796184000,
    sort_by: '',
  }
}

/** mountRankings mounts only the experience leaderboard using the English message catalog. */
function mountRankings() {
  return mount(ExperienceRankings, {
    global: {
      plugins: [
        createI18n({
          legacy: false,
          locale: 'en',
          messages: { en: { experience, common: { loading: 'Loading' } } },
        }),
      ],
      directives: { segmented: {} },
      stubs: { TableSkeletonBody: true },
    },
  })
}

beforeEach(() => {
  vi.resetAllMocks()
  fixture.read.mockResolvedValue(publication())
})

describe('Experience rankings', () => {
  // Five choices share a server projection and personal ranks can exceed ten.
  // Only the two activity categories expose a calendar selector with three windows.
  it('switches categories and periods while displaying the exact personal rank', async () => {
    const wrapper = mountRankings()
    await flushPromises()
    expect(wrapper.text()).toContain('No. 121')
    expect(wrapper.findAll('.experience-ranking-choices button')).toHaveLength(5)
    expect(wrapper.find('.segmented').exists()).toBe(false)
    await wrapper.findAll('.experience-ranking-choices button')[0]!.trigger('click')
    await flushPromises()
    expect(fixture.read).toHaveBeenLastCalledWith('usage', 'month', expect.any(AbortSignal))
    await wrapper.findAll('.segmented button')[1]!.trigger('click')
    await flushPromises()
    expect(fixture.read).toHaveBeenLastCalledWith('usage', 'week', expect.any(AbortSignal))
    await wrapper.findAll('.experience-ranking-choices button')[1]!.trigger('click')
    await flushPromises()
    expect(fixture.read).toHaveBeenLastCalledWith('models', 'week', expect.any(AbortSignal))
    wrapper.unmount()
  })

  // A slow obsolete response can arrive after a newer category has finished.
  // The retired request must leave the active category's counters and loading state intact.
  it('ignores a retired response after the selection changes', async () => {
    let finishOld!: (report: LeaderboardReport) => void
    fixture.read.mockImplementationOnce(
      () =>
        new Promise<LeaderboardReport>((resolve) => {
          finishOld = resolve
        }),
    )
    const wrapper = mountRankings()
    const firstSignal = fixture.read.mock.calls[0]![2] as AbortSignal
    fixture.read.mockResolvedValue(publication('New selected period'))
    await wrapper.findAll('.experience-ranking-choices button')[0]!.trigger('click')
    await flushPromises()
    expect(firstSignal.aborted).toBe(true)
    finishOld(publication('Obsolete period'))
    await flushPromises()
    expect(wrapper.text()).toContain('New selected period')
    expect(wrapper.text()).not.toContain('Obsolete period')
    wrapper.unmount()
  })

  // apiClient rejects HTTP failures as plain structured objects rather than AxiosError instances.
  // A 403 status must display the disabled-leaderboard notice while other errors keep the retry warning.
  it('shows the disabled message for structured 403 errors and generic warning otherwise', async () => {
    fixture.read.mockRejectedValueOnce({ status: 403, message: 'Forbidden' })
    const wrapper = mountRankings()
    await flushPromises()
    expect(wrapper.text()).toContain(experience.rankings.disabled)
    expect(wrapper.text()).not.toContain(experience.rankings.failed)
    fixture.read.mockRejectedValueOnce({ status: 500, message: 'Server error' })
    await wrapper.get('.experience-journey-heading button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain(experience.rankings.failed)
    wrapper.unmount()
  })
})
