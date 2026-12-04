<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import { fingerprintSites } from './fingerprintSites'

// FingerprintDirectory.vue presents external tools with searchable integration
// disclosures. Website access and authenticated API integration are separate
// capabilities. Every link opens without page access, and the directory never
// receives or forwards the direct-test form's credentials or model answers.

// Directory filters are local to this panel and never alter the underlying source records.
const { t } = useI18n()
const search = ref('')
const mode = ref('all')
const modeOptions = computed(() =>
  ['all', 'manual', 'direct', 'hosted', 'source', 'listed'].map((value) => ({
    value,
    label: t(`quality.fingerprint.directory.modes.${value}`),
  })),
)
const visibleSites = computed(() => {
  const query = search.value.trim().toLocaleLowerCase()
  return fingerprintSites.filter(
    (site) =>
      (mode.value === 'all' || site.mode === mode.value) &&
      `${site.name} ${site.url}`.toLocaleLowerCase().includes(query),
  )
})
</script>

<template>
  <section class="space-y-4" aria-labelledby="fingerprint-directory-title">
    <div class="card space-y-3 p-5">
      <h2 id="fingerprint-directory-title" class="font-semibold">{{
        t('quality.fingerprint.directory.title', { count: fingerprintSites.length })
      }}</h2>
      <p class="text-sm leading-6 text-gray-500">{{ t('quality.fingerprint.directory.notice') }}</p>
      <p class="text-sm leading-6 text-gray-500">{{
        t('quality.fingerprint.directory.disclosure')
      }}</p>
      <div class="flex flex-wrap gap-3">
        <label class="min-w-0 flex-1"
          ><span class="sr-only">{{ t('quality.fingerprint.directory.search') }}</span
          ><input
            v-model="search"
            class="input w-full"
            :placeholder="t('quality.fingerprint.directory.search')"
        /></label>
        <label class="w-full sm:w-52"
          ><span class="sr-only">{{ t('quality.fingerprint.directory.filter') }}</span
          ><Select v-model="mode" :options="modeOptions"
        /></label>
      </div>
      <a
        class="text-link text-xs"
        href="https://www.gettokens365.com/fingerprint"
        target="_blank"
        rel="noopener noreferrer"
        >{{ t('quality.fingerprint.directory.source') }}</a
      >
    </div>
    <p
      v-if="!visibleSites.length"
      role="status"
      class="card p-8 text-center text-sm text-gray-500"
      >{{ t('quality.fingerprint.directory.empty') }}</p
    >
    <div v-else class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <article
        v-for="site in visibleSites"
        :key="site.url"
        class="card flex min-w-0 flex-col gap-3 p-5"
      >
        <div class="flex flex-wrap items-start justify-between gap-2"
          ><h3 class="break-words font-semibold">{{ site.name }}</h3
          ><span class="text-xs text-gray-500">{{
            t(`quality.fingerprint.directory.modes.${site.mode}`)
          }}</span></div
        >
        <p class="break-all text-xs text-gray-500">{{ site.url }}</p>
        <p class="text-xs leading-5 text-gray-500">{{
          t(`quality.fingerprint.directory.reviews.${site.review}`)
        }}</p>
        <p
          v-if="site.note"
          class="text-sm leading-6"
          :class="
            site.note === 'retainedKey' ? 'text-amber-700 dark:text-amber-400' : 'text-gray-500'
          "
          >{{ t(`quality.fingerprint.directory.notes.${site.note}`) }}</p
        >
        <div class="mt-auto flex flex-wrap gap-4 pt-1"
          ><a :href="site.url" target="_blank" rel="noopener noreferrer" class="text-link text-sm"
            >{{ t('quality.fingerprint.directory.visit') }} ↗</a
          ><a
            v-if="site.docs"
            :href="site.docs"
            target="_blank"
            rel="noopener noreferrer"
            class="text-link text-sm"
            >{{ t('quality.fingerprint.directory.apiDocs') }} ↗</a
          ></div
        >
      </article>
    </div>
  </section>
</template>
