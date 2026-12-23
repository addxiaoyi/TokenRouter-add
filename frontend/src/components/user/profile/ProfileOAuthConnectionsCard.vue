<template>
  <div class="card" data-testid="oauth-connections-card">
    <div
      class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-6 py-4 dark:border-dark-700"
    >
      <div class="min-w-0 flex-1 basis-48">
        <h2 class="text-lg font-medium text-gray-900 dark:text-white">
          {{ t('profile.oauthConnections.title') }}
        </h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ t('profile.oauthConnections.description') }}
        </p>
      </div>
      <button
        type="button"
        class="btn btn-secondary shrink-0"
        :disabled="loading"
        data-testid="oauth-connections-refresh"
        @click="loadConnections"
      >
        {{ t('profile.oauthConnections.refresh') }}
      </button>
    </div>

    <div class="px-6 py-5">
      <!-- Loading, failure and empty states keep the rest of the profile usable. -->
      <ContentSkeleton v-if="loading" variant="list" :rows="3" class="py-4" />
      <div v-else-if="loadFailed" class="py-3">
        <p class="text-sm text-red-600 dark:text-red-300">
          {{ t('profile.oauthConnections.loadFailed') }}
        </p>
        <button
          type="button"
          class="btn btn-secondary btn-sm mt-3"
          data-testid="oauth-connections-retry"
          @click="loadConnections"
        >
          {{ t('profile.oauthConnections.retry') }}
        </button>
      </div>
      <p
        v-else-if="providerGroups.length === 0"
        class="py-3 text-sm leading-6 text-gray-500 dark:text-gray-400"
      >
        {{ t('profile.oauthConnections.empty') }}
      </p>

      <!-- Each provider group lists its connection state, granted scopes and capabilities. -->
      <div v-else class="divide-y divide-gray-100 dark:divide-dark-700">
        <section
          v-for="group in providerGroups"
          :key="group.provider"
          class="py-4 first:pt-0 last:pb-0"
          :data-testid="`oauth-provider-${group.provider}`"
        >
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="min-w-0 break-words font-medium text-gray-900 dark:text-white">
              {{ providerName(group) }}
            </h3>
            <span
              class="inline-flex rounded-full px-2 py-0.5 text-xs"
              :class="
                group.connection
                  ? 'bg-green-50 text-green-700 dark:bg-green-900/30 dark:text-green-300'
                  : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
              "
            >
              {{ statusText(group) }}
            </span>
            <span
              v-if="group.provider === 'linuxdo' && linuxdoTrustLevel !== null"
              class="inline-flex rounded-full bg-primary-50 px-2 py-0.5 text-xs text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
              data-testid="oauth-linuxdo-trust-level"
            >
              {{ t('profile.oauthConnections.trustLevel', { level: linuxdoTrustLevel }) }}
            </span>
            <button
              v-if="group.connection"
              type="button"
              class="btn btn-ghost btn-sm ml-auto shrink-0 text-red-600 hover:bg-red-50 dark:text-red-300 dark:hover:bg-red-950/30"
              :disabled="busyProvider === group.provider"
              :data-testid="`oauth-revoke-${group.provider}`"
              @click="revokeConnection(group.provider)"
            >
              {{ t('profile.oauthConnections.revoke') }}
            </button>
          </div>

          <p
            v-if="group.connection?.display_name"
            class="mt-1 break-words text-xs text-gray-500 dark:text-gray-400"
          >
            {{ group.connection.display_name }}
          </p>

          <div
            v-if="group.connection?.scopes?.length"
            class="mt-2 flex flex-wrap items-center gap-1.5"
          >
            <span class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('profile.oauthConnections.scopes') }}
            </span>
            <span
              v-for="scope in group.connection.scopes"
              :key="scope"
              class="inline-flex rounded-full bg-gray-100 px-2 py-0.5 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300"
            >
              {{ scope }}
            </span>
          </div>

          <ul v-if="group.capabilities.length" class="mt-3 space-y-3">
            <li
              v-for="capability in group.capabilities"
              :key="capability.key"
              class="flex flex-wrap items-start gap-3"
            >
              <div class="min-w-0 flex-1 basis-48">
                <p class="break-words text-sm font-medium text-gray-900 dark:text-white">
                  {{ capability.label || capability.key }}
                  <span
                    v-if="capability.consented"
                    class="ml-2 inline-flex rounded-full bg-green-50 px-2 py-0.5 align-middle text-xs font-normal text-green-700 dark:bg-green-900/30 dark:text-green-300"
                  >
                    {{ t('profile.oauthConnections.consented') }}
                  </span>
                </p>
                <p
                  v-if="capability.description"
                  class="mt-0.5 break-words text-xs leading-5 text-gray-500 dark:text-gray-400"
                >
                  {{ capability.description }}
                </p>
                <p
                  v-else-if="capability.enabled === false"
                  class="mt-0.5 text-xs text-gray-500 dark:text-gray-400"
                >
                  {{ t('profile.oauthConnections.unavailable') }}
                </p>
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm shrink-0"
                :disabled="
                  capability.enabled === false ||
                  busyCapability === `${group.provider}:${capability.key}`
                "
                :data-testid="`oauth-connect-${group.provider}-${capability.key}`"
                @click="connectCapability(group.provider, capability.key)"
              >
                {{
                  capability.consented
                    ? t('profile.oauthConnections.reconnect')
                    : t('profile.oauthConnections.connect')
                }}
              </button>
            </li>
          </ul>
          <div
            v-else-if="group.connection?.capabilities?.length"
            class="mt-2 flex flex-wrap gap-1.5"
          >
            <span
              v-for="capability in group.connection.capabilities"
              :key="capability"
              class="inline-flex rounded-full bg-gray-100 px-2 py-0.5 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300"
            >
              {{ capability }}
            </span>
          </div>
        </section>
      </div>

      <!-- Notification toggles stay visible as a placeholder until the API exposes them. -->
      <div class="mt-5 border-t border-gray-100 pt-4 dark:border-dark-700">
        <h3 class="text-sm font-medium text-gray-900 dark:text-white">
          {{ t('profile.oauthConnections.notifications.title') }}
        </h3>
        <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
          {{
            notifications
              ? t('profile.oauthConnections.notifications.description')
              : t('profile.oauthConnections.notifications.comingSoon')
          }}
        </p>
        <ul class="mt-3 space-y-3">
          <li
            v-for="preference in displayedNotifications"
            :key="preference.key"
            class="flex flex-wrap items-center gap-3"
          >
            <div class="min-w-0 flex-1 basis-48">
              <p class="break-words text-sm text-gray-900 dark:text-white">
                {{ notificationLabel(preference) }}
              </p>
              <p
                v-if="preference.description"
                class="mt-0.5 break-words text-xs leading-5 text-gray-500 dark:text-gray-400"
              >
                {{ preference.description }}
              </p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="preference.enabled"
              :aria-label="notificationLabel(preference)"
              class="relative h-6 w-11 shrink-0 rounded-full transition-colors disabled:cursor-not-allowed disabled:opacity-50"
              :class="preference.enabled ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'"
              :disabled="!notifications || togglingKey === preference.key"
              :data-testid="`oauth-notification-${preference.key}`"
              @click="toggleNotification(preference)"
            >
              <span
                class="absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-all"
                :class="preference.enabled ? 'left-[22px]' : 'left-0.5'"
              />
            </button>
          </li>
        </ul>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import ContentSkeleton from '@/components/common/ContentSkeleton.vue'
import { oauthConnectionsAPI } from '@/api/oauthConnections'
import type { User } from '@/api/identity.types'
import type {
  OAuthCapabilityCatalogEntry,
  OAuthConnection,
  OAuthNotificationPreference,
} from '@/api/oauthConnections.types'
import { useAppStore } from '@/stores/app'

// ProfileOAuthConnectionsCard.vue is the profile connection center. It lists providers
// from the capability catalog merged with granted connections, starts capability consent
// through the bind-start endpoint, revokes whole provider connections, shows the LinuxDO
// trust level when metadata carries one, and renders notification toggles that persist
// through the same API when the backend exposes them.

// user supplies profile auth bindings so the LinuxDO trust level can fall back to binding
// metadata when the connection listing does not carry it.
const props = defineProps<{
  user?: User | null /* Signed-in profile, when already loaded. */
}>()

// ProviderGroup merges one provider's granted connection with its catalog capabilities.
interface ProviderGroup {
  provider: string // Provider identifier.
  connection: OAuthConnection | null // Granted connection, when present.
  capabilities: OAuthCapabilityCatalogEntry[] // Catalog capabilities for the provider.
}

// Translations and app notifications describe connection operations; local state tracks
// the listing, per-action busy markers and the optional notification preferences.
const { t, te } = useI18n()
const appStore = useAppStore()
const loading = ref(true)
const loadFailed = ref(false)
const connections = ref<OAuthConnection[]>([])
const catalog = ref<OAuthCapabilityCatalogEntry[]>([])
const notifications = ref<OAuthNotificationPreference[] | null>(null)
const busyProvider = ref('')
const busyCapability = ref('')
const togglingKey = ref('')

// Placeholder toggles preview the notification section while the backend exposes no
// preferences; they render disabled and never send requests.
const placeholderNotifications: OAuthNotificationPreference[] = [
  { key: 'announcements', enabled: false },
  { key: 'balance', enabled: false },
  { key: 'security', enabled: false },
]

// displayedNotifications prefers live preferences and falls back to the placeholder set.
const displayedNotifications = computed(() => notifications.value ?? placeholderNotifications)

// linuxdoTrustLevel resolves the trust level from connection or binding metadata.
const linuxdoTrustLevel = computed(() =>
  oauthConnectionsAPI.extractLinuxDoTrustLevel(props.user, { connections: connections.value }),
)

// providerGroups unions catalog and connection providers in catalog order, appending
// connection-only providers and a LinuxDO row when only its trust level is known.
const providerGroups = computed<ProviderGroup[]>(() => {
  const groups = new Map<string, ProviderGroup>()
  const ensureGroup = (provider: string): ProviderGroup => {
    let group = groups.get(provider)
    if (!group) {
      group = { provider, connection: null, capabilities: [] }
      groups.set(provider, group)
    }
    return group
  }
  for (const entry of catalog.value) {
    if (entry.provider) {
      ensureGroup(entry.provider).capabilities.push(entry)
    }
  }
  for (const connection of connections.value) {
    if (connection.provider) {
      ensureGroup(connection.provider).connection = connection
    }
  }
  if (linuxdoTrustLevel.value !== null) {
    ensureGroup('linuxdo')
  }
  return [...groups.values()]
})

// providerName prefers a backend label, then the localized provider name, then the raw
// provider identifier so unknown providers still render readably.
function providerName(group: ProviderGroup): string {
  const label = group.connection?.label?.trim()
  if (label) {
    return label
  }
  const key = `profile.authBindings.providers.${group.provider}`
  return te(key) ? t(key, { providerName: group.provider }) : group.provider
}

// statusText localizes known connection states and keeps unknown backend states visible
// verbatim instead of hiding them behind a generic label.
function statusText(group: ProviderGroup): string {
  if (!group.connection) {
    return t('profile.oauthConnections.status.notConnected')
  }
  const status = group.connection.status?.trim()
  if (!status) {
    return t('profile.oauthConnections.status.connected')
  }
  const key = `profile.oauthConnections.status.${status}`
  return te(key) ? t(key) : status
}

// notificationLabel prefers a backend label, then a localized name for known keys, then
// the raw preference key.
function notificationLabel(preference: OAuthNotificationPreference): string {
  const label = preference.label?.trim()
  if (label) {
    return label
  }
  const key = `profile.oauthConnections.notifications.keys.${preference.key}`
  return te(key) ? t(key) : preference.key
}

// loadConnections refreshes the catalog, connections and notification preferences. A
// failure keeps the card in its inline error state with a retry action.
async function loadConnections(): Promise<void> {
  loading.value = true
  loadFailed.value = false
  try {
    const state = await oauthConnectionsAPI.getOAuthConnections()
    connections.value = state.connections
    catalog.value = state.catalog
    notifications.value = state.notifications
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

// connectCapability starts consent for one capability; navigation leaves the profile, so
// only a failure to begin the flow needs local feedback.
async function connectCapability(provider: string, capability: string): Promise<void> {
  busyCapability.value = `${provider}:${capability}`
  try {
    await oauthConnectionsAPI.startOAuthConnection(provider, capability)
  } catch {
    appStore.showError(t('profile.oauthConnections.connectFailed'))
  } finally {
    busyCapability.value = ''
  }
}

// revokeConnection confirms, deletes the provider connection, then clears its local
// connection and consent markers so the card matches the backend without a reload.
async function revokeConnection(provider: string): Promise<void> {
  const group = providerGroups.value.find((entry) => entry.provider === provider)
  const name = group ? providerName(group) : provider
  if (!window.confirm(t('profile.oauthConnections.revokeConfirm', { providerName: name }))) {
    return
  }
  busyProvider.value = provider
  try {
    await oauthConnectionsAPI.revokeOAuthConnection(provider)
    connections.value = connections.value.filter((entry) => entry.provider !== provider)
    catalog.value = catalog.value.map((entry) =>
      entry.provider === provider ? { ...entry, consented: false } : entry,
    )
    appStore.showSuccess(t('profile.oauthConnections.revokeSuccess', { providerName: name }))
  } catch {
    appStore.showError(t('profile.oauthConnections.revokeFailed'))
  } finally {
    busyProvider.value = ''
  }
}

// toggleNotification flips one live preference optimistically and rolls it back when
// persisting fails. Placeholder toggles are disabled, so they never reach this handler.
async function toggleNotification(preference: OAuthNotificationPreference): Promise<void> {
  if (!notifications.value) {
    return
  }
  const next = !preference.enabled
  preference.enabled = next
  togglingKey.value = preference.key
  try {
    await oauthConnectionsAPI.updateOAuthNotificationPreference(preference.key, next)
  } catch {
    preference.enabled = !next
    appStore.showError(t('profile.oauthConnections.notifications.updateFailed'))
  } finally {
    togglingKey.value = ''
  }
}

onMounted(() => {
  void loadConnections()
})
</script>
