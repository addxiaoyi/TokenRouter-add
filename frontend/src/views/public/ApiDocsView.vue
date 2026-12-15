<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AppHeader from '@/components/layout/AppHeader.vue'
import Icon from '@/components/icons/Icon.vue'
import { vScrollReveal } from '@/directives/scrollReveal'
import { buildGatewayUrl } from '@/api/url'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { sanitizeUrl } from '@/utils/url'

// ApiDocsView.vue gives developers a runnable path from an API key to a first
// gateway request and client setup guide.
// Examples and downloadable-client instructions use the deployment's gateway
// origin. Model discovery identifies usable model IDs, while each request still
// requires a key whose group permits the chosen protocol and model.

// The guide uses browser language and gateway configuration without loading any
// personal credentials; configured external documentation stays available separately.
const { t, locale } = useI18n()
const app = useAppStore()
const { copyToClipboard } = useClipboard()
const baseUrl = buildGatewayUrl('/v1')
// Anthropic clients append their own versioned Messages path to the gateway root.
const anthropicUrl = buildGatewayUrl('/').replace(/\/$/, '')
const externalDocs = computed(() => sanitizeUrl(app.docUrl))

// The examples follow the client workflow from listing available models to
// choosing a protocol and retrieving the result using the original key.
const examples = [
  { id: 'models', method: 'GET', path: '/models' },
  {
    id: 'chat',
    method: 'POST',
    path: '/chat/completions',
    body: { model: 'MODEL_ID', messages: [{ role: 'user', content: 'Hello' }] },
  },
  {
    id: 'responses',
    method: 'POST',
    path: '/responses',
    body: { model: 'MODEL_ID', input: 'Hello' },
  },
  {
    id: 'embeddings',
    method: 'POST',
    path: '/embeddings',
    body: { model: 'EMBEDDING_MODEL_ID', input: 'Text to embed' },
  },
  {
    id: 'images',
    method: 'POST',
    path: '/images/generations',
    body: { model: 'IMAGE_MODEL_ID', prompt: 'A mountain lake at dawn' },
  },
  {
    id: 'videos',
    method: 'POST',
    path: '/videos/generations',
    body: { model: 'VIDEO_MODEL_ID', prompt: 'A slow aerial shot over a mountain lake' },
  },
  { id: 'videoStatus', method: 'GET', path: '/videos/generations/REQUEST_ID' },
].map(({ id, method, path, body }) => {
  const lines = [`curl --fail-with-body '${baseUrl}${path}'`, `-H "Authorization: Bearer $API_KEY"`]
  if (body) lines.push(`-H 'Content-Type: application/json'`, `-d '${JSON.stringify(body)}'`)
  return { id, method, path, command: lines.join(' ' + '\\' + '\n  ') }
})

// These codes describe gateway errors that callers commonly need to diagnose
// before changing credentials, request arguments, or retry behavior.
const errorCodes = [400, 401, 403, 404, 429, 502]

// clientTools links setup cards to each product's official downloads,
// documentation, and project pages.
const clientTools = computed(
  () =>
    [
      {
        id: 'magpie',
        download: 'https://github.com/yetone/magpie-releases/releases/latest',
        guide: 'https://usemagpie.ai/docs/start',
        project: 'https://github.com/yetone/magpie',
      },
      {
        id: 'ccswitch',
        download: 'https://github.com/farion1231/cc-switch/releases',
        guide: `https://github.com/farion1231/cc-switch/blob/main/docs/user-manual/${locale.value.startsWith('zh') ? 'zh' : 'en'}/2-providers/2.1-add.md`,
        project: 'https://github.com/farion1231/cc-switch',
      },
    ] as const,
)

// copyExample copies the selected public configuration value without reading an
// API key. Clipboard failures leave selectable text in place and show feedback
// even if the fallback clipboard command throws.
async function copyExample(event: MouseEvent) {
  if (!(event.currentTarget instanceof HTMLButtonElement)) return
  try {
    await copyToClipboard(event.currentTarget.value)
  } catch {
    app.showError(t('common.copyFailed'))
  }
}
</script>

<template>
  <div class="ba-theme-shell relative min-h-screen pt-[var(--header-h)]">
    <div class="ba-theme-backdrop pointer-events-none fixed inset-0" aria-hidden="true"></div>
    <AppHeader public-page />

    <main class="relative z-10 mx-auto w-full max-w-6xl px-5 py-10 sm:px-8 sm:py-12">
      <header
        class="mb-10 flex flex-wrap items-end justify-between gap-6 border-b border-black/[0.08] pb-6 dark:border-white/[0.09]"
      >
        <div class="page-heading min-w-0">
          <h1 class="page-title">{{ t('apiDocs.title') }}</h1>
          <p class="page-description">{{ t('apiDocs.intro') }}</p>
        </div>
        <RouterLink to="/keys" class="btn btn-primary">
          <Icon name="key" size="sm" :animate-on-hover="false" />
          {{ t('apiDocs.manageKeys') }}
        </RouterLink>
      </header>

      <div class="grid min-w-0 items-start gap-8 lg:grid-cols-[14rem_minmax(0,1fr)] lg:gap-12">
        <nav
          :aria-label="t('apiDocs.sections')"
          class="washi-folio flex flex-wrap gap-1 p-3 lg:sticky lg:top-[calc(var(--header-h)+1.5rem)] lg:flex-col"
        >
          <a
            href="#connect"
            class="rounded-compact px-3 py-2 text-sm text-gray-700 transition-colors hover:bg-black/[0.04] hover:text-gray-950 dark:text-dark-200 dark:hover:bg-white/[0.06] dark:hover:text-white"
          >
            {{ t('apiDocs.connect') }}
          </a>
          <a
            href="#examples"
            class="rounded-compact px-3 py-2 text-sm text-gray-700 transition-colors hover:bg-black/[0.04] hover:text-gray-950 dark:text-dark-200 dark:hover:bg-white/[0.06] dark:hover:text-white"
          >
            {{ t('apiDocs.examples') }}
          </a>
          <a
            href="#errors"
            class="rounded-compact px-3 py-2 text-sm text-gray-700 transition-colors hover:bg-black/[0.04] hover:text-gray-950 dark:text-dark-200 dark:hover:bg-white/[0.06] dark:hover:text-white"
          >
            {{ t('apiDocs.errors') }}
          </a>
          <a
            href="#client-apps"
            class="rounded-compact px-3 py-2 text-sm text-gray-700 transition-colors hover:bg-black/[0.04] hover:text-gray-950 dark:text-dark-200 dark:hover:bg-white/[0.06] dark:hover:text-white"
          >
            {{ t('apiDocs.clients') }}
          </a>
          <RouterLink
            to="/models"
            class="rounded-compact px-3 py-2 text-sm text-gray-700 transition-colors hover:bg-black/[0.04] hover:text-gray-950 dark:text-dark-200 dark:hover:bg-white/[0.06] dark:hover:text-white"
          >
            {{ t('nav.modelMarketplace') }}
          </RouterLink>
          <a
            v-if="externalDocs"
            :href="externalDocs"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-secondary btn-sm lg:justify-start"
          >
            {{ t('apiDocs.externalDocs') }}
            <Icon name="externalLink" size="xs" :animate-on-hover="false" />
          </a>
        </nav>

        <div class="min-w-0 space-y-4">
          <section
            id="connect"
            aria-labelledby="connect-title"
            class="card scroll-mt-24 space-y-4 p-4 sm:p-6"
          >
            <h2 id="connect-title" class="text-lg font-semibold">{{ t('apiDocs.connect') }}</h2>
            <div
              class="flex flex-wrap items-center justify-between gap-2 rounded-control border border-black/[0.06] bg-white/40 p-4 dark:border-white/[0.08] dark:bg-white/[0.03]"
            >
              <div class="min-w-0 space-y-1">
                <div class="text-sm font-medium">{{ t('apiDocs.baseUrl') }}</div>
                <code class="block break-all font-mono text-sm">{{ baseUrl }}</code>
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :value="baseUrl"
                @click="copyExample"
              >
                <Icon name="copy" size="sm" :animate-on-hover="false" />
                {{ t('apiDocs.copyUrl') }}
              </button>
            </div>
            <ol class="list-decimal space-y-2 pl-5 text-sm text-gray-600 dark:text-dark-300">
              <li>{{ t('apiDocs.stepKey') }}</li>
              <li>{{ t('apiDocs.stepModel') }}</li>
              <li>{{ t('apiDocs.stepUsage') }}</li>
            </ol>
          </section>

          <section
            v-scroll-reveal
            id="examples"
            aria-labelledby="examples-title"
            class="card min-w-0 scroll-mt-24 p-4 sm:p-6"
          >
            <h2 id="examples-title" class="text-lg font-semibold">{{ t('apiDocs.examples') }}</h2>
            <p class="mt-2 text-sm text-gray-600 dark:text-dark-300">{{ t('apiDocs.shell') }}</p>
            <div class="mt-4 divide-y divide-gray-200 dark:divide-dark-700">
              <article
                v-for="example in examples"
                :key="example.id"
                class="min-w-0 space-y-2 py-4 last:pb-0"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="min-w-0">
                    <h3 class="font-medium">{{ t('apiDocs.endpoint.' + example.id) }}</h3>
                    <code class="break-all font-mono text-sm text-gray-600 dark:text-dark-300">
                      {{ example.method }} /v1{{ example.path }}
                    </code>
                  </div>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :value="example.command"
                    :aria-label="
                      t('apiDocs.copyNamed', { name: t('apiDocs.endpoint.' + example.id) })
                    "
                    @click="copyExample"
                  >
                    <Icon name="copy" size="sm" :animate-on-hover="false" />
                    {{ t('apiDocs.copyCommand') }}
                  </button>
                </div>
                <p
                  v-if="example.id === 'videoStatus'"
                  class="text-sm text-gray-600 dark:text-dark-300"
                >
                  {{ t('apiDocs.pollVideo') }}
                </p>
                <pre
                  class="code-block max-w-full whitespace-pre-wrap break-all"
                ><code>{{ example.command }}</code></pre>
              </article>
            </div>
          </section>

          <section
            v-scroll-reveal="60"
            id="client-apps"
            aria-labelledby="client-apps-title"
            class="card scroll-mt-24 space-y-4 p-4 sm:p-6"
          >
            <div>
              <h2 id="client-apps-title" class="text-lg font-semibold">
                {{ t('apiDocs.clientGuide') }}
              </h2>
              <p class="mt-2 text-sm text-gray-600 dark:text-dark-300">
                {{ t('apiDocs.clientIntro') }}
              </p>
            </div>
            <div class="grid gap-4 xl:grid-cols-2">
              <article
                v-for="tool in clientTools"
                :key="tool.id"
                class="min-w-0 rounded-surface border border-black/[0.08] bg-white/40 p-4 dark:border-white/[0.09] dark:bg-white/[0.03]"
              >
                <h3 class="font-semibold">{{ t(`apiDocs.clientApps.${tool.id}.title`) }}</h3>
                <p class="mt-1 text-sm leading-6 text-gray-600 dark:text-dark-300">
                  {{ t(`apiDocs.clientApps.${tool.id}.description`) }}
                </p>
                <ol
                  class="mt-3 list-decimal space-y-2 pl-5 text-sm leading-6 text-gray-600 dark:text-dark-300"
                >
                  <li>{{ t(`apiDocs.clientApps.${tool.id}.step1`) }}</li>
                  <li>{{ t(`apiDocs.clientApps.${tool.id}.step2`) }}</li>
                  <li>{{ t(`apiDocs.clientApps.${tool.id}.step3`) }}</li>
                  <li>{{ t(`apiDocs.clientApps.${tool.id}.step4`) }}</li>
                </ol>
                <div
                  class="mt-4 rounded-control border border-black/[0.06] bg-white/55 p-3 dark:border-white/[0.08] dark:bg-white/[0.04]"
                >
                  <span class="text-xs font-medium text-gray-600 dark:text-dark-300">
                    {{ t('apiDocs.baseUrl') }}
                  </span>
                  <code class="mt-1 block break-all font-mono text-sm">{{ baseUrl }}</code>
                  <span class="mt-3 block text-xs font-medium text-gray-600 dark:text-dark-300">
                    {{ t('apiDocs.anthropicUrl') }}
                  </span>
                  <code class="mt-1 block break-all font-mono text-sm">{{ anthropicUrl }}</code>
                </div>
                <div class="mt-4 flex flex-wrap gap-2">
                  <a
                    :href="tool.download"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="btn btn-primary btn-sm"
                  >
                    {{ t('apiDocs.downloadClient') }}
                    <Icon name="externalLink" size="xs" :animate-on-hover="false" />
                  </a>
                  <a
                    :href="tool.guide"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="btn btn-secondary btn-sm"
                  >
                    {{ t('apiDocs.clientManual') }}
                    <Icon name="externalLink" size="xs" :animate-on-hover="false" />
                  </a>
                  <a
                    :href="tool.project"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="btn btn-secondary btn-sm"
                  >
                    {{ t('apiDocs.clientProject') }}
                    <Icon name="externalLink" size="xs" :animate-on-hover="false" />
                  </a>
                </div>
              </article>
            </div>
            <p class="text-sm leading-6 text-gray-600 dark:text-dark-300">
              {{ t('apiDocs.clientModelHint') }}
              <RouterLink to="/models" class="text-link">{{
                t('nav.modelMarketplace')
              }}</RouterLink>
            </p>
          </section>

          <section
            v-scroll-reveal="60"
            id="errors"
            aria-labelledby="errors-title"
            class="card scroll-mt-24 space-y-4 p-4 sm:p-6"
          >
            <h2 id="errors-title" class="text-lg font-semibold">{{ t('apiDocs.errors') }}</h2>
            <dl class="divide-y divide-gray-200 dark:divide-dark-700">
              <div
                v-for="code in errorCodes"
                :key="code"
                class="grid grid-cols-[3rem_minmax(0,1fr)] gap-2 py-2 text-sm"
              >
                <dt class="font-mono font-semibold">{{ code }}</dt>
                <dd class="text-gray-600 dark:text-dark-300">{{ t('apiDocs.error.' + code) }}</dd>
              </div>
            </dl>
            <p class="text-sm text-gray-600 dark:text-dark-300">{{ t('apiDocs.troubleshoot') }}</p>
          </section>
        </div>
      </div>
    </main>
  </div>
</template>
