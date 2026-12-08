<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Disclosure from '@/components/common/Disclosure.vue'
import CallChip from '@/components/common/CallChip.vue'
import type { useChatMcp } from '@/composables/useChatMcp'
import { sanitizeUrl } from '@/utils/url'

// ChatMcpPanel.vue presents official external services inside the chat controls.
// Connection is an explicit user action after reviewing the service purpose and
// credential requirement. Tokens stay with the mounted workspace, while loading,
// failure, empty, and connected states remain visible beside the relevant action.
//
// Opening the disclosure or switching accounts while it remains open triggers a
// catalog read automatically once per account scope, avoiding dead empty panels
// on deep links without repeating requests after an explicit error or empty list.

// Panel inputs share the workspace controller and lock edits during generation.
const props = defineProps<{
  mcp: ReturnType<typeof useChatMcp> // Mounted account-scoped connection controller.
  disabled: boolean // Active chat generation prevents authorization edits.
  expanded?: boolean // Deep link initially opens service configuration.
}>()
const { t, te } = useI18n()
const { catalog, catalogLoaded, connections, credentials, loading, connecting, error, activeCall } =
  props.mcp
const open = ref(Boolean(props.expanded))
// Keep the last MCP call visible briefly after completion so CallChip shows done/error state.
const callNotice = ref<{ name: string; status: 'running' | 'done' | 'error' } | null>(null)
let callNoticeTimer: ReturnType<typeof setTimeout> | null = null

watch(
  activeCall,
  (nextName, prevName) => {
    if (callNoticeTimer !== null) {
      clearTimeout(callNoticeTimer)
      callNoticeTimer = null
    }
    if (nextName) {
      callNotice.value = { name: nextName, status: 'running' }
      return
    }
    if (prevName) {
      callNotice.value = { name: prevName, status: error.value ? 'error' : 'done' }
      callNoticeTimer = setTimeout(() => {
        callNotice.value = null
        callNoticeTimer = null
      }, 2600)
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  if (callNoticeTimer !== null) clearTimeout(callNoticeTimer)
})

// Deep links open the panel without forcing it closed when query parameters clear.
watch(
  () => props.expanded,
  (expanded) => {
    if (expanded) open.value = true
  },
)

// Defer catalog reads until exposed, and reload when account reset clears an open panel.
watch(
  [open, catalogLoaded],
  ([isOpen, isLoaded]) => {
    if (isOpen && !isLoaded && !loading.value && !error.value) {
      void props.mcp.loadCatalog()
    }
  },
  { immediate: true },
)

// isConnected reports whether discovery enabled this service for subsequent requests.
function isConnected(id: string): boolean {
  return connections.value.some((connection) => connection.server.id === id)
}

// safeDocsUrl rejects unsafe schemes before rendering an external setup reference link.
function safeDocsUrl(url: string): string {
  return sanitizeUrl(url)
}

// serviceSummary resolves localized descriptions for known catalog entries without exposing raw keys.
function serviceSummary(id: string, fallback: string): string {
  const key = `chat.mcp.services.${id}`
  return te(key) ? t(key) : fallback
}

// authSummary resolves localized authentication notices for known modes without exposing raw keys.
function authSummary(auth: string): string {
  const key = `chat.mcp.auth.${auth}`
  return te(key) ? t(key) : auth
}
</script>

<template>
  <Disclosure
    v-model:open="open"
    class="border-t border-gray-100 pt-4 dark:border-dark-700"
    summary-class="flex w-full items-center gap-2 text-left text-sm font-medium text-gray-900 dark:text-white"
  >
    <template #summary>
      <span>{{ t('chat.mcp.title') }}</span>
      <span class="text-xs font-normal text-gray-500 dark:text-dark-300">{{
        t('chat.mcp.connectedCount', { count: connections.length })
      }}</span>
    </template>
    <div class="mt-4 space-y-4">
      <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{ t('chat.mcp.notice') }}</p>
      <p class="text-xs leading-5 text-gray-500 dark:text-dark-400">{{
        t('chat.mcp.sessionOnly')
      }}</p>
      <p v-if="loading" role="status" class="text-sm text-gray-500 dark:text-dark-300">{{
        t('common.loading')
      }}</p>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
      <p
        v-if="!loading && !error && !catalog.length"
        class="text-sm text-gray-500 dark:text-dark-300"
        >{{ t('chat.mcp.empty') }}</p
      >
      <div v-if="catalog.length" class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section
          v-for="server in catalog"
          :key="server.id"
          class="min-w-0 space-y-3 rounded-surface border border-gray-200 p-4 dark:border-dark-600"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ server.name }}</h3>
            <a
              v-if="safeDocsUrl(server.docs_url)"
              :href="safeDocsUrl(server.docs_url)"
              target="_blank"
              rel="noopener noreferrer"
              class="text-link text-xs"
              >{{ t('chat.mcp.officialDocs') }}</a
            >
          </div>
          <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
            serviceSummary(server.id, server.name)
          }}</p>
          <p class="text-xs leading-5 text-gray-500 dark:text-dark-400">{{
            authSummary(server.auth)
          }}</p>
          <div
            v-if="isConnected(server.id)"
            class="flex flex-wrap items-center justify-between gap-3"
          >
            <span class="text-sm text-gray-900 dark:text-dark-100">{{
              t('chat.mcp.connected')
            }}</span>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="disabled"
              @click="mcp.disconnect(server.id)"
              >{{ t('chat.mcp.disconnect') }}</button
            >
          </div>
          <template v-else>
            <label v-if="server.auth !== 'none'" class="block space-y-2 text-xs">
              <span>{{ t('chat.mcp.token') }}</span>
              <input
                v-model="credentials[server.id]"
                type="password"
                autocomplete="off"
                spellcheck="false"
                class="input w-full"
                :disabled="disabled || !!connecting"
                :maxlength="8192"
                :placeholder="t(`chat.mcp.tokenHint.${server.auth}`)"
              />
            </label>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="
                disabled ||
                !!connecting ||
                (server.auth === 'required' && !credentials[server.id]?.trim())
              "
              @click="mcp.connect(server)"
            >
              {{ connecting === server.id ? t('chat.mcp.connecting') : t('chat.mcp.connect') }}
            </button>
          </template>
        </section>
      </div>
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="loading || disabled"
        @click="mcp.loadCatalog"
        >{{ error || !catalog.length ? t('chat.retry') : t('common.refresh') }}</button
      >
    </div>
  </Disclosure>
  <div v-if="callNotice" class="pt-1">
    <CallChip
      icon="terminal"
      :name="callNotice.name"
      :argument="
        callNotice.status === 'running'
          ? t('chat.mcp.running', { name: callNotice.name })
          : callNotice.name
      "
      :status="callNotice.status"
      :size="32"
    />
  </div>
</template>
