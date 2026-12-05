<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  readLeaderboard,
  type LeaderboardKind,
  type LeaderboardPeriod,
  type LeaderboardReport,
} from '@/api/leaderboards'
import TableSkeletonBody from '@/components/common/TableSkeletonBody.vue'

// ExperienceRankings.vue presents the five shared bot and website leaderboards
// within the experience page. Usage and model activity share the selected calendar
// selections; invitation, prize, and XP categories keep their cumulative scope.
// Exact personal positions come from authenticated server projection, including
// accounts outside the ten displayed leaders and explicit inactive-account states.
//
// Each selection owns an AbortController. Changing a selection clears its old
// report and retires its request before starting another, while refreshing the
// same selection retains its visible report. Only the active controller may
// publish a result, warning, or loading completion. Unmount retires that controller
// so late responses cannot modify a detached page.

// Category and calendar choices reuse the application's existing tabs and segmented
// controls; their localized labels describe the same commands available in QQ.
const kinds: LeaderboardKind[] = ['usage', 'models', 'invites', 'lottery', 'xp']
const periods: LeaderboardPeriod[] = ['day', 'week', 'month']
const { t, locale } = useI18n()
const kind = ref<LeaderboardKind>('xp')
const period = ref<LeaderboardPeriod>('month')
const report = ref<LeaderboardReport | null>(null)
const loading = ref(false)
const errorKey = ref('')
let request: AbortController | undefined
// timed restricts calendar controls to activity categories; community totals always
// span retained lifetime activity and remain identical across calendar selections.
const timed = computed(() => kind.value === 'usage' || kind.value === 'models')
const updatedAt = computed(() =>
  report.value
    ? new Intl.DateTimeFormat(locale.value, {
        timeZone: 'Asia/Shanghai',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hour12: false,
      }).format(report.value.updated_at * 1000)
    : '',
)

/** isDisabledRankingError reports whether the server rejected ranking access with HTTP 403. */
function isDisabledRankingError(error: unknown): boolean {
  if (!error || typeof error !== 'object') return false
  if ('status' in error && error.status === 403) return true
  if ('response' in error && error.response && typeof error.response === 'object') {
    return 'status' in error.response && error.response.status === 403
  }
  return false
}

/** refreshRankings publishes the latest response belonging to the current selection.
 * A new read retires the prior controller, and each continuation checks controller
 * identity before writing reactive state. Selection changes clear their previous
 * report through the watcher; a same-selection refresh preserves it with an explicit
 * warning on failure. Unmount cancellation suppresses both late success and late
 * errors, while the current request alone owns the loading indicator's completion.
 */
async function refreshRankings(): Promise<void> {
  // Retire prior work before assigning its replacement so every continuation can
  // distinguish the active selection from an obsolete request that finishes later.
  request?.abort()
  const pending = new AbortController()
  request = pending
  loading.value = true
  errorKey.value = ''
  try {
    const publication = await readLeaderboard(kind.value, period.value, pending.signal)
    if (request === pending && !pending.signal.aborted) report.value = publication
  } catch (error) {
    if (request !== pending || pending.signal.aborted) return
    errorKey.value = isDisabledRankingError(error) ? 'disabled' : 'failed'
  } finally {
    if (request === pending && !pending.signal.aborted) loading.value = false
  }
}

/** chooseKind selects the category whose public and personal positions are displayed. */
function chooseKind(selection: LeaderboardKind): void {
  kind.value = selection
}

/** choosePeriod selects an explicit calendar window for activity categories only. */
function choosePeriod(selection: LeaderboardPeriod): void {
  period.value = selection
}

watch(
  [kind, period],
  () => {
    // A different selector starts with its own skeleton, keeping previous counters
    // from appearing beneath a newly selected category or calendar-period label.
    report.value = null
    void refreshRankings()
  },
  { immediate: true },
)
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <section
    class="experience-journey experience-rankings"
    aria-labelledby="experience-rankings-title"
  >
    <div class="experience-journey-heading">
      <div>
        <h2 id="experience-rankings-title">{{ t('experience.rankings.title') }}</h2>
        <p>{{ t('experience.rankings.description') }}</p>
      </div>
      <button type="button" class="btn btn-secondary" :disabled="loading" @click="refreshRankings">
        {{ loading ? t('experience.updating') : t('experience.refresh') }}
      </button>
    </div>

    <div class="experience-ranking-choices" :aria-label="t('experience.rankings.category')">
      <button
        v-for="choice in kinds"
        :key="choice"
        type="button"
        class="btn"
        :class="kind === choice ? 'btn-primary' : 'btn-secondary'"
        :aria-pressed="kind === choice"
        @click="chooseKind(choice)"
      >
        {{ t(`experience.rankings.kinds.${choice}`) }}
      </button>
    </div>

    <div class="experience-ranking-toolbar">
      <div
        v-if="timed"
        v-segmented
        class="segmented"
        role="group"
        :aria-label="t('experience.rankings.period')"
      >
        <button
          v-for="choice in periods"
          :key="choice"
          type="button"
          class="segmented-item px-3 py-1.5"
          :class="{ 'segmented-item-active': period === choice }"
          :aria-pressed="period === choice"
          @click="choosePeriod(choice)"
        >
          {{ t(`experience.rankings.periods.${choice}`) }}
        </button>
      </div>
      <span v-else>{{ t('experience.rankings.lifetime') }}</span>
      <span>{{ t('experience.rankings.timezone') }}</span>
    </div>

    <p v-if="errorKey" class="experience-ranking-warning" role="alert">
      {{ t(`experience.rankings.${errorKey}`) }}
    </p>

    <template v-if="report">
      <div class="experience-ranking-mine" role="status">
        <span>{{ t('experience.rankings.mine') }}</span>
        <strong v-if="report.mine">
          {{ t('experience.rankings.position', { rank: report.mine.rank }) }} ·
          {{ report.mine.value }}
        </strong>
        <span v-else>{{
          kind === 'models'
            ? t('experience.rankings.noPersonalModel')
            : t('experience.rankings.unranked')
        }}</span>
      </div>
      <p class="experience-help">{{ report.period }} · {{ report.note }}</p>
    </template>

    <table v-if="report || loading" class="experience-ranking-table" :aria-busy="loading">
      <caption class="sr-only">{{ t(`experience.rankings.kinds.${kind}`) }}</caption>
      <thead>
        <tr>
          <th scope="col">{{ t('experience.rankings.rank') }}</th>
          <th scope="col">{{
            kind === 'models' ? t('experience.rankings.model') : t('experience.rankings.user')
          }}</th>
          <th scope="col">{{ report?.metric ?? t('experience.rankings.value') }}</th>
        </tr>
      </thead>
      <TableSkeletonBody v-if="!report && loading" :columns="3" :rows="5" />
      <tbody v-else-if="report">
        <tr
          v-for="row in report.rows"
          :key="row.rank"
          :class="{ 'is-mine': row.rank === report.mine?.rank }"
        >
          <td>{{ row.rank }}</td>
          <td>
            <span>{{ row.label }}</span>
            <small>{{ row.detail }}</small>
          </td>
          <td>{{ row.value }}</td>
        </tr>
        <tr v-if="report.rows.length === 0">
          <td colspan="3" class="experience-ranking-empty">{{ t('experience.rankings.empty') }}</td>
        </tr>
      </tbody>
    </table>
    <p v-if="report" class="experience-help">
      {{ t('experience.rankings.updated', { time: updatedAt }) }}
    </p>
  </section>
</template>
