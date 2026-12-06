<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CCTestReport } from '@/api/cctest'

// CCTestReport.vue renders the vendor's verdict, scores, and optional observations.
// Vendor totals are displayed as received instead of summing unrelated checks.
// CCTest classifications retain their source label and remain separate from local
// fingerprint weights, capability scores, and the site's billing records.

// Props supplies one sanitized report received through the fixed-origin relay.
const props = defineProps<{
  report: CCTestReport // Sanitized third-party report.
  targetModel?: string // Model captured before submission.
  targetURL?: string // Destination captured before submission.
}>()
// Numeric observations retain their vendor units and distinguish missing values from zero.
const { t, locale } = useI18n()
const title = ref<HTMLElement | null>(null)
const verdict = computed(() => {
  const codes = ['official', 'official_flawed', 'unofficial', 'reversed', 'not_claude']
  return codes.includes(props.report.verdictKey) ? props.report.verdictKey : 'unknown'
})
const metrics = computed(
  () =>
    [
      ['latency', props.report.metrics?.latencyMs, 'ms'],
      ['ttfb', props.report.metrics?.ttfbMs, 'ms'],
      ['speed', props.report.metrics?.tokensPerSec, 't/s'],
      ['input', props.report.metrics?.inputTokens, ''],
      ['output', props.report.metrics?.outputTokens, ''],
    ] as const,
)

// number displays finite vendor observations and preserves zero as a measured value.
function number(value: number | undefined) {
  return value != null && Number.isFinite(value)
    ? new Intl.NumberFormat(locale.value, { maximumFractionDigits: 4 }).format(value)
    : t('quality.cctest.unavailable')
}

// focusResult moves reading focus to a terminal report without animated scrolling.
function focusResult() {
  title.value?.focus({ preventScroll: true })
}
defineExpose({ focusResult })
</script>

<template>
  <section class="card space-y-5 p-5" aria-labelledby="cctest-report-title">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div class="space-y-2">
        <h3
          id="cctest-report-title"
          ref="title"
          tabindex="-1"
          class="font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500"
          >{{ t('quality.cctest.result') }}</h3
        >
        <p v-if="report.status === 'done'" class="text-lg font-semibold">{{
          t(`quality.cctest.verdicts.${verdict}`)
        }}</p>
        <p v-else class="text-sm">{{ t(`quality.cctest.statuses.${report.status}`) }}</p>
      </div>
      <p
        v-if="report.status === 'done' && report.total != null"
        class="text-2xl font-semibold tabular-nums"
        >{{ number(report.total) }} / 100</p
      >
    </div>
    <div
      v-if="targetModel || targetURL"
      class="space-y-1 border-b border-gray-200 pb-4 text-sm dark:border-dark-600"
    >
      <p class="break-all"
        >{{ t('quality.workflow.testedModel') }}
        {{ targetModel || report.expectedModel || t('quality.cctest.unavailable') }}</p
      >
      <p v-if="targetURL" class="break-all text-gray-500 dark:text-dark-300">{{ targetURL }}</p>
    </div>
    <p class="text-sm leading-6 text-gray-500">{{ t('quality.cctest.resultNotice') }}</p>
    <p
      v-if="report.status === 'error'"
      role="alert"
      class="text-sm text-red-600 dark:text-red-400"
      >{{ t('quality.cctest.taskFailed') }}</p
    >
    <dl class="grid min-w-0 grid-cols-1 gap-4 text-sm sm:grid-cols-2">
      <div
        v-for="entry in [
          ['expected', report.expectedModel],
          ['observed', report.responseModel],
          ['stream', report.streamChannel],
          ['nonStream', report.nonStreamChannel],
        ]"
        :key="entry[0]"
        class="min-w-0 space-y-1"
      >
        <dt class="text-gray-500">{{ t(`quality.cctest.${entry[0]}`) }}</dt>
        <dd class="break-words">{{ entry[1] || t('quality.cctest.unavailable') }}</dd>
      </div>
    </dl>
    <div v-if="Object.keys(report.scores).length" class="space-y-2">
      <h4 class="text-sm font-semibold">{{ t('quality.cctest.scores') }}</h4>
      <dl class="divide-y divide-gray-100 dark:divide-dark-700">
        <div
          v-for="(score, name) in report.scores"
          :key="name"
          class="flex items-center justify-between gap-4 py-2 text-sm"
        >
          <dt>{{ t(`quality.cctest.checks.${name}`) }}</dt
          ><dd class="tabular-nums">{{ number(score) }}</dd>
        </div>
      </dl>
    </div>
    <dl v-if="report.metrics" class="grid grid-cols-2 gap-4 text-sm sm:grid-cols-3">
      <div v-for="[name, value, unit] in metrics" :key="name" class="space-y-1">
        <dt class="text-gray-500">{{ t(`quality.cctest.${name}`) }}</dt
        ><dd class="tabular-nums">{{ number(value) }} {{ value != null ? unit : '' }}</dd>
      </div>
    </dl>
    <div v-if="report.tokenAudit" class="space-y-3">
      <h4 class="text-sm font-semibold">{{ t('quality.cctest.audit') }}</h4>
      <p class="text-xs leading-5 text-gray-500">{{ t('quality.cctest.auditNotice') }}</p>
      <dl class="grid grid-cols-2 gap-4 text-sm">
        <div
          v-for="[name, value] in [
            ['cost', report.tokenAudit.totalCost],
            ['baseline', report.tokenAudit.baselineTotalCost],
            ['ratio', report.tokenAudit.overallRatio],
            ['cache', report.tokenAudit.cacheHitRate],
          ] as const"
          :key="name"
          class="space-y-1"
        >
          <dt class="text-gray-500">{{ t(`quality.cctest.${name}`) }}</dt
          ><dd class="tabular-nums"
            >{{ number(value) }}{{ name === 'cache' && value != null ? '%' : '' }}</dd
          >
        </div>
      </dl>
    </div>
    <p class="border-t border-gray-200 pt-4 text-sm leading-6 dark:border-dark-600">{{
      t(report.status === 'error' ? 'quality.workflow.failedNext' : 'quality.workflow.vendorNext')
    }}</p>
  </section>
</template>
