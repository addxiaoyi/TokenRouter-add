<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores'
import {
  getHelAxisAccountQuota,
  listHelAxisAccountGrants,
  revokeHelAxisAccountGrant,
} from '@/api/helaxisAccount'
import type { HelAxisAccountGrant, HelAxisAccountQuota } from '@/api/helaxisAccount.types'

// HelAxisAccountView.vue loads account grants and funding into the device management
// page. Signed-in users inspect each device independently, confirm revocation, and
// reload current account state after the server accepts the change.

/** useI18n supplies account labels and locale-aware dates. */
const { t, locale } = useI18n()
/** useAppStore provides the shared success notification after a completed revocation. */
const appStore = useAppStore()
/** pendingGrant blocks duplicate revocation requests while one device update is in flight. */
const pendingGrant = ref<number | null>(null)
/** revokeTarget remains visible in the confirmation until the signed-in user decides. */
const revokeTarget = ref<HelAxisAccountGrant | null>(null)
/** revokeError distinguishes action failure from a failed page refresh. */
const revokeError = ref(false)
/** dateFormatter follows the active interface language for server timestamps. */
const dateFormatter = computed(
  () => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }),
)

// grants, quota, loading, and error describe the latest complete account read
// presented by the page while its authenticated requests load or fail.
const grants = ref<HelAxisAccountGrant[]>([])
const quota = ref<HelAxisAccountQuota | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)

/** load refreshes grants and funding together for the signed-in account page.
 * A failed read displays retry feedback while retaining previously loaded state
 * for the next successful refresh.
 */
async function load(): Promise<void> {
  loading.value = true
  error.value = null
  try {
    const [nextGrants, nextQuota] = await Promise.all([
      listHelAxisAccountGrants(),
      getHelAxisAccountQuota(),
    ])
    grants.value = nextGrants
    quota.value = nextQuota
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('helaxisAccount.loadFailed')
  } finally {
    loading.value = false
  }
}

/** requestRevoke opens a per-device confirmation without starting a network mutation. */
function requestRevoke(grant: HelAxisAccountGrant): void {
  if (pendingGrant.value !== null) return
  revokeTarget.value = grant
}

/** revokeConfirmed removes the confirmed device grant and reloads the account view. */
async function revokeConfirmed(): Promise<void> {
  const grant = revokeTarget.value
  if (!grant || pendingGrant.value !== null) return
  pendingGrant.value = grant.id
  revokeError.value = false
  try {
    await revokeHelAxisAccountGrant(grant.id)
    revokeTarget.value = null
    await load()
    appStore.showSuccess(t('helaxisAccount.revoked', { device: grant.name }))
  } catch {
    revokeError.value = true
  } finally {
    pendingGrant.value = null
  }
}

/** formatDate uses the current interface language for a saved timestamp. */
function formatDate(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : dateFormatter.value.format(date)
}

/** expiresLabel distinguishes permanent account grants from earlier expiring records. */
function expiresLabel(grant: HelAxisAccountGrant): string {
  return grant.expires_at
    ? t('helaxisAccount.expiresAt', { date: formatDate(grant.expires_at) })
    : t('helaxisAccount.permanent')
}

onMounted(() => void load())
</script>

<template>
  <AppLayout>
    <section class="mx-auto w-full max-w-4xl space-y-6">
      <header class="card space-y-2 p-6">
        <h1 class="text-xl font-semibold">{{ t('helaxisAccount.title') }}</h1>
        <p class="text-sm text-gray-600 dark:text-dark-300">{{
          t('helaxisAccount.description')
        }}</p>
      </header>
      <p v-if="loading" role="status" aria-busy="true" class="card p-6">{{
        t('common.loading')
      }}</p>
      <div v-else-if="error" role="alert" class="card space-y-4 p-6">
        <p>{{ t('helaxisAccount.loadFailed') }}</p>
        <button class="btn btn-secondary" type="button" @click="load">{{
          t('common.retry')
        }}</button>
      </div>
      <div v-else class="space-y-4">
        <section v-if="quota" class="card grid gap-3 p-6 sm:grid-cols-2">
          <div
            ><p class="text-xs text-gray-500">{{ t('helaxisAccount.balance') }}</p
            ><p class="text-lg font-semibold">{{ quota.balance }} {{ quota.unit }}</p></div
          >
          <div
            ><p class="text-xs text-gray-500">{{ t('helaxisAccount.activeSubscriptions') }}</p
            ><p class="text-lg font-semibold">{{ quota.subscriptions.length }}</p></div
          >
          <ul class="space-y-2 sm:col-span-2">
            <li
              v-for="subscription in quota.subscriptions"
              :key="subscription.id"
              class="flex flex-wrap items-baseline justify-between gap-2 border-t border-black/[0.08] py-2 text-sm dark:border-white/[0.09]"
            >
              <span>{{ subscription.name }}</span>
              <span class="text-gray-500">{{
                t('helaxisAccount.subscriptionRemaining', {
                  amount: subscription.remaining,
                  unit: quota.unit,
                  date: formatDate(subscription.expires_at),
                })
              }}</span>
            </li>
          </ul>
        </section>
        <section class="card space-y-3 p-6">
          <h2 class="font-semibold">{{ t('helaxisAccount.devices') }}</h2>
          <p v-if="!grants.length" class="text-sm text-gray-600 dark:text-dark-300">{{
            t('helaxisAccount.empty')
          }}</p>
          <div
            v-for="grant in grants"
            :key="grant.id"
            class="flex items-center justify-between gap-4 border-b border-black/[0.08] py-3 last:border-0 dark:border-white/[0.09]"
          >
            <div class="min-w-0">
              <p class="font-medium">{{ grant.name }}</p>
              <p class="text-xs text-gray-500">{{
                t('helaxisAccount.statusCreated', {
                  status: grant.status,
                  date: formatDate(grant.created_at),
                })
              }}</p>
              <p class="text-xs text-gray-500">{{ expiresLabel(grant) }}</p>
              <p v-if="grant.last_used_at" class="text-xs text-gray-500">{{
                t('helaxisAccount.lastUsed', { date: formatDate(grant.last_used_at) })
              }}</p>
            </div>
            <button
              class="btn btn-danger shrink-0"
              type="button"
              :disabled="pendingGrant !== null"
              @click="requestRevoke(grant)"
            >
              {{
                pendingGrant === grant.id
                  ? t('helaxisAccount.revoking')
                  : t('helaxisAccount.revoke')
              }}
            </button>
          </div>
        </section>
        <p v-if="revokeError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{
          t('helaxisAccount.revokeFailed')
        }}</p>
      </div>
    </section>
    <ConfirmDialog
      :show="revokeTarget !== null"
      :title="t('helaxisAccount.confirmRevokeTitle')"
      :message="t('helaxisAccount.confirmRevoke', { device: revokeTarget?.name ?? '' })"
      :confirm-text="t('helaxisAccount.revoke')"
      :cancel-text="t('common.cancel')"
      :loading="pendingGrant !== null"
      danger
      @confirm="revokeConfirmed"
      @cancel="revokeTarget = null"
    />
  </AppLayout>
</template>
