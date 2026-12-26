<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  approveHelAxisAuthorization,
  getHelAxisAuthorizationRequest,
} from '@/api/helaxisAuthorization'
import Select from '@/components/common/Select.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import type { HelAxisAuthorizationRequest } from '@/api/helaxisAuthorization.types'

/**
 * HelAxisAuthorizationView.vue lets the signed-in account review and approve a
 * desktop request (helAxis, Magpie, or OpenCode) for a personal routing group
 * or, for HelAxis, the complete website account, on both authorization routes. Copy
 * names the requesting client and the issued key's lifetime from the review
 * response rather than assuming helAxis. HelAxis requests authorize the
 * website account and every currently permitted group; other clients retain
 * explicit single-group selection. The route supplies a
 * human-readable request code, and the existing dashboard session authorizes
 * the read and decision. The page displays the account rate override when
 * present, current models, credential lifetime, and the website revocation path.
 * Gateway credentials reach the desktop only through its separate polling exchange.
 *
 * Every route code starts a new review with an empty group selection. Request
 * generations keep earlier reads and approvals from replacing a newer review
 * after navigation. A successful decision retains the server's authorized group
 * and directs the user back to the desktop, while expired and completed
 * requests receive distinct recovery guidance. Selectable groups come only
 * from the current personal-group directory; account display metadata cannot
 * grant access to a group omitted from that directory.
 */

/** AuthorizationError identifies the translated recovery message for a failed consent operation. */
type AuthorizationError =
  | 'invalidRequest'
  | 'expiredRequest'
  | 'completedRequest'
  | 'noChatModels'
  | 'loadFailed'
  | 'approveFailed'

/** Route and locale state supply the active request code and localized consent presentation. */
const route = useRoute()
const { t, locale } = useI18n()

/** Request state belongs to this page; each code requires a fresh explicit billing-group choice. */
const code = computed(() => {
  const value = route.query.user_code
  return typeof value === 'string' ? value.trim().toUpperCase() : ''
})
const request = ref<HelAxisAuthorizationRequest | null>(null)
const selectedGroupID = ref<number | null>(null)
const loading = ref(false)
const submitting = ref(false)
const loadError = ref<AuthorizationError | null>(null)
const submitError = ref<AuthorizationError | null>(null)
const complete = ref(false)
let generation = 0

/** Client identity comes from the review response; before it loads, copy falls back to a generic client label. */
const clientName = computed(() => request.value?.client_name ?? '')
const displayClient = computed(() => clientName.value || t('helaxisAuthorization.clientFallback'))
const keyLifetimeDays = computed(() => request.value?.key_lifetime_days ?? 30)
const accountScoped = computed(() => request.value?.account_scoped === true)

/** Model previews keep the consent summary compact while the full count remains visible. */
const MAX_VISIBLE_MODELS = 8

/** Group choices retain current model details only for groups in the signed-in account's personal scope. */
const groupOptions = computed(() =>
  (request.value?.groups ?? []).map((group) => ({
    value: group.id,
    label: group.available
      ? group.display_name || group.name
      : `${group.display_name || group.name} · ${t('helaxisAuthorization.noChatModels', { client: displayClient.value })}`,
    disabled: !group.available,
    unavailableReason: group.unavailable_reason,
  })),
)
const availableGroups = computed(
  () => request.value?.groups.filter((group) => group.available) ?? [],
)
const selectedGroup = computed(
  () =>
    request.value?.groups.find((group) => group.id === selectedGroupID.value && group.available) ??
    null,
)

/** expiryText formats the server's ISO expiry in the active interface language. */
const expiryText = computed(() => {
  const expiresAt = request.value?.expires_at
  if (!expiresAt) return ''
  const date = new Date(expiresAt)
  if (Number.isNaN(date.getTime())) return expiresAt
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(
    date,
  )
})

/**
 * authorizationError chooses localized guidance for expired, unavailable, and
 * completed requests. The shared HTTP client exposes numeric status codes;
 * other failures keep the calling operation's translated retry message.
 */
function authorizationError(error: unknown, fallback: AuthorizationError): AuthorizationError {
  const status =
    typeof error === 'object' && error !== null && 'status' in error ? error.status : null
  const reason =
    typeof error === 'object' && error !== null && 'reason' in error ? error.reason : null
  if (reason === 'HELAXIS_GROUP_NO_CHAT_MODELS') return 'noChatModels'
  switch (status) {
    case 404:
      return 'invalidRequest'
    case 410:
      return 'expiredRequest'
    case 409:
      return 'completedRequest'
    default:
      return fallback
  }
}

/**
 * loadAuthorization reads the request for the current route and clears the
 * previous group's consent. Each invocation owns a generation, including empty
 * route codes, so older reads cannot restore a previous request or clear a
 * newer spinner. Navigation and disposal invalidate the same generation. The
 * request shows only group choices shared with the current personal directory,
 * and read failures preserve
 * a translated retry or restart instruction instead of a partial consent form.
 */
async function loadAuthorization(): Promise<void> {
  const current = ++generation
  request.value = null
  selectedGroupID.value = null
  complete.value = false
  loadError.value = null
  submitError.value = null
  submitting.value = false
  loading.value = Boolean(code.value)
  if (!code.value) {
    loadError.value = 'invalidRequest'
    return
  }
  try {
    const review = await getHelAxisAuthorizationRequest(code.value)
    if (current !== generation) return
    request.value = review
  } catch (error) {
    if (current === generation) loadError.value = authorizationError(error, 'loadFailed')
  } finally {
    if (current === generation) loading.value = false
  }
}

/**
 * approve submits the reviewed request and the user's selected group through
 * the website session. It captures the current generation before submission so
 * a late decision for an earlier route cannot complete a newer review. While
 * submitting, group selection stays fixed to the reviewed state. The success
 * state names a returned group or the approved account scope. Failures leave
 * the review visible with translated recovery guidance.
 * Desktop credential delivery belongs to the separate polling exchange.
 */
async function approve(): Promise<void> {
  const review = request.value
  const group = selectedGroup.value
  if (!review || (!accountScoped.value && !group) || submitting.value || complete.value) return
  const current = generation
  submitError.value = null
  submitting.value = true
  try {
    const approval = await approveHelAxisAuthorization({
      user_code: review.user_code,
      ...(accountScoped.value ? { account_scoped: true } : { group_id: group!.id }),
    })
    if (current !== generation) return
    request.value = {
      ...review,
      ...(approval.group ? { groups: [approval.group] } : {}),
    }
    if (approval.group?.id) selectedGroupID.value = approval.group.id
    complete.value = true
  } catch (error) {
    if (current === generation) submitError.value = authorizationError(error, 'approveFailed')
  } finally {
    if (current === generation) submitting.value = false
  }
}

watch(code, () => void loadAuthorization(), { immediate: true })

onBeforeUnmount(() => {
  generation++
  request.value = null
})
</script>

<template>
  <AppLayout hide-page-heading>
    <section class="mx-auto w-full max-w-2xl space-y-6">
      <header class="card space-y-3 p-5 sm:p-6">
        <div class="flex items-center gap-3">
          <span
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-control text-primary-500"
          >
            <Icon name="key" size="md" :animate-on-hover="false" />
          </span>
          <div>
            <h1 class="page-title">
              {{
                clientName
                  ? t('helaxisAuthorization.title', { client: clientName })
                  : t('helaxisAuthorization.pageTitle')
              }}
            </h1>
            <p class="page-description">
              {{ t('helaxisAuthorization.subtitle', { client: displayClient }) }}
            </p>
          </div>
        </div>
      </header>

      <div v-if="loading" role="status" aria-busy="true" class="card space-y-4 p-5 sm:p-6">
        <p class="sr-only">{{ t('common.loading') }}</p>
        <span class="skeleton block h-5 w-40"></span>
        <span class="skeleton block h-10 w-full"></span>
        <span class="skeleton block h-12 w-full"></span>
      </div>

      <div v-else-if="loadError" role="alert" class="card space-y-4 p-5 sm:p-6">
        <p class="text-sm text-red-600 dark:text-red-400">{{
          t(`helaxisAuthorization.${loadError}`, { client: displayClient })
        }}</p>
        <button class="btn btn-secondary" @click="loadAuthorization">
          <Icon name="refresh" size="sm" />{{ t('common.retry') }}
        </button>
      </div>

      <div v-else-if="complete" role="status" class="card space-y-4 p-5 sm:p-6">
        <p class="text-sm font-medium text-gray-950 dark:text-white">
          {{
            accountScoped
              ? t('helaxisAuthorization.accountApproved')
              : t('helaxisAuthorization.approved', {
                  group: selectedGroup?.display_name || selectedGroup?.name || '',
                })
          }}
        </p>
        <p class="text-sm text-gray-600 dark:text-dark-300">
          {{ t('helaxisAuthorization.returnToClient', { client: displayClient }) }}
        </p>
        <p class="text-xs leading-relaxed text-gray-500 dark:text-dark-400">
          {{
            accountScoped
              ? t('helaxisAuthorization.permanentGrant')
              : t('helaxisAuthorization.scopeNotice', {
                  days: keyLifetimeDays,
                  client: displayClient,
                })
          }}
        </p>
      </div>

      <form v-else-if="request" class="card space-y-5 p-5 sm:p-6" @submit.prevent="approve">
        <div class="space-y-1">
          <p class="text-sm text-gray-700 dark:text-dark-200">
            {{ t('helaxisAuthorization.requestedBy', { client: request.client_name }) }}
          </p>
          <p class="font-mono text-sm font-semibold tracking-wider text-gray-950 dark:text-white">
            {{ request.user_code }}
          </p>
          <p class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('helaxisAuthorization.expiresAt', { date: expiryText }) }}
          </p>
        </div>

        <label class="block space-y-2">
          <span class="input-label">{{
            accountScoped
              ? t('helaxisAuthorization.accountScope')
              : t('helaxisAuthorization.chooseGroup')
          }}</span>
          <Select
            :model-value="selectedGroupID"
            :options="groupOptions"
            :aria-label="t('helaxisAuthorization.chooseGroup')"
            :placeholder="t('helaxisAuthorization.chooseGroup')"
            :disabled="accountScoped || submitting || !request.groups.length"
            @update:model-value="selectedGroupID = typeof $event === 'number' ? $event : null"
          />
        </label>
        <p v-if="accountScoped" role="status" class="text-sm text-gray-600 dark:text-dark-300">
          {{ t('helaxisAuthorization.accountScopeDescription', { count: availableGroups.length }) }}
        </p>
        <p v-if="accountScoped" class="text-xs text-gray-500 dark:text-dark-400">
          {{ t('helaxisAuthorization.permanentGrant') }}
        </p>

        <p
          v-if="!accountScoped && !request.groups.length"
          role="status"
          class="text-sm text-gray-600 dark:text-dark-300"
        >
          {{ t('helaxisAuthorization.noGroups') }}
        </p>
        <p
          v-else-if="accountScoped && !availableGroups.length"
          role="status"
          class="text-sm text-gray-600 dark:text-dark-300"
        >
          {{ t('helaxisAuthorization.accountNoGroups') }}
        </p>
        <p
          v-else-if="!availableGroups.length"
          role="status"
          class="text-sm text-gray-600 dark:text-dark-300"
        >
          {{ t('helaxisAuthorization.noChatGroups', { client: displayClient }) }}
        </p>

        <div
          v-if="selectedGroup"
          class="rounded-surface border border-black/[0.08] bg-gray-50 p-4 dark:border-white/[0.09] dark:bg-dark-800"
        >
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="font-semibold text-gray-950 dark:text-white">
                {{ selectedGroup.display_name || selectedGroup.name }}
              </h2>
              <p class="mt-1 text-sm text-gray-600 dark:text-dark-300">
                {{
                  t('helaxisAuthorization.groupRate', {
                    rate: selectedGroup.user_rate_multiplier ?? selectedGroup.rate_multiplier,
                  })
                }}
              </p>
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                {{ t('helaxisAuthorization.billingNotice') }}
              </p>
              <p
                v-if="selectedGroup.routing_only"
                class="mt-1 text-xs text-gray-500 dark:text-dark-400"
              >
                {{ t('helaxisAuthorization.routingOnlyNotice') }}
              </p>
            </div>
          </div>
          <div class="mt-4 space-y-2">
            <p class="text-xs font-medium uppercase tracking-wide text-gray-500 dark:text-dark-400">
              {{
                t('helaxisAuthorization.availableModels', { count: selectedGroup.models.length })
              }}
            </p>
            <ul v-if="selectedGroup.models.length" class="flex flex-wrap gap-2">
              <li
                v-for="model in selectedGroup.models.slice(0, MAX_VISIBLE_MODELS)"
                :key="model"
                class="max-w-full break-all rounded-compact bg-white px-2 py-1 font-mono text-xs text-gray-700 dark:bg-dark-700 dark:text-dark-200"
              >
                {{ model }}
              </li>
              <li
                v-if="selectedGroup.models.length > MAX_VISIBLE_MODELS"
                class="px-2 py-1 text-xs text-gray-500 dark:text-dark-400"
              >
                {{
                  t('helaxisAuthorization.moreModels', {
                    count: selectedGroup.models.length - MAX_VISIBLE_MODELS,
                  })
                }}
              </li>
            </ul>
            <p v-else class="text-xs text-gray-500 dark:text-dark-400">
              {{ t('helaxisAuthorization.modelsNotListed') }}
            </p>
          </div>
        </div>

        <p v-if="submitError" role="alert" class="text-sm text-red-600 dark:text-red-400">
          {{ t(`helaxisAuthorization.${submitError}`, { client: displayClient }) }}
        </p>

        <button
          type="submit"
          class="btn btn-primary w-full"
          :disabled="submitting || (!accountScoped && !selectedGroup)"
        >
          <Icon
            v-if="submitting"
            name="loader"
            size="sm"
            class="animate-spin"
            :animate-on-hover="false"
          />
          <Icon v-else name="check" size="sm" />
          {{
            submitting
              ? t('helaxisAuthorization.approving')
              : t(
                  accountScoped
                    ? 'helaxisAuthorization.approveAccount'
                    : 'helaxisAuthorization.approve',
                  { client: displayClient },
                )
          }}
        </button>
        <p class="text-xs leading-relaxed text-gray-500 dark:text-dark-400">
          {{
            t(
              accountScoped
                ? 'helaxisAuthorization.accountScopeNotice'
                : 'helaxisAuthorization.scopeNotice',
              { days: keyLifetimeDays, client: displayClient },
            )
          }}
        </p>
      </form>
    </section>
  </AppLayout>
</template>
