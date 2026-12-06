import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { keysAPI } from '@/api/keys'
import type { ApiKey } from '@/api/keys.types'

// usePersonalKeys.ts loads personal credential choices for account-scoped model
// checks. It projects list responses into metadata immediately, keeping raw keys
// out of selector state. The selected identifier remains a draft; the backend
// revalidates ownership and availability before admitting a paid CCTest task.
//
// Each reload invalidates the previous request before aborting it. Only the
// current account's latest complete list can replace the options, including
// across page boundaries. Unmount clears selection and metadata and rejects
// late responses, so a panel cannot reuse another account's credential choice.

// PersonalKeyChoice contains display metadata and saved admission limits only.
type PersonalKeyChoice = Pick<
  ApiKey,
  'id' | 'name' | 'status' | 'expires_at' | 'quota' | 'quota_used'
> & {
  groupName: string // Bound routing group name.
}

// isPersonalKeyAvailable checks saved lifecycle, expiration, and total spending
// allowance for the selector. Gateway policy remains authoritative when the
// model request arrives, including group access, IP restrictions, and billing.
export function isPersonalKeyAvailable(
  key: Pick<ApiKey, 'status' | 'expires_at' | 'quota' | 'quota_used'>,
): boolean {
  return (
    key.status === 'active' &&
    (!key.expires_at || new Date(key.expires_at).getTime() >= Date.now()) &&
    (key.quota <= 0 || key.quota_used < key.quota)
  )
}

// usePersonalKeys owns paginated metadata reads for one account-scoped panel.
// userID must remain reactive. Replacing the account clears selection before
// loading, and callers may reload explicitly after creating or enabling a key.
// Every page belongs to the same request generation; partially loaded lists
// remain private until completion. Cancellation and identity changes revoke that
// generation before aborting transport, so a late successful response cannot
// restore selection after the panel has moved to another account or unmounted.
export function usePersonalKeys(userID: () => number | undefined) {
  // Account identity and request generation own all list state and cancellation.
  const keys = ref<PersonalKeyChoice[]>([])
  const selectedID = ref<number | null>(null)
  const loading = ref(false)
  const failed = ref(false)
  let generation = 0
  let controller: AbortController | undefined
  const selected = computed(() => keys.value.find((key) => key.id === selectedID.value))

  // reload publishes a complete metadata list for the current account only.
  // A failure keeps the selector unavailable until an explicit retry. Selection
  // survives a successful refresh only while its key remains usable.
  // All pages are accumulated as metadata before publication, so credentials
  // from list responses never enter reactive option state. The generation and
  // owner checks after each read also cover a reload or account switch while
  // that read was in flight, independently of transport cancellation timing.
  async function reload() {
    const ownerID = userID()
    // Revoke publication before aborting the previous read because a completed
    // response may already be queued for its promise continuation.
    const current = ++generation
    controller?.abort()
    controller = new AbortController()
    const signal = controller.signal
    const previousID = selectedID.value
    keys.value = []
    selectedID.value = null
    failed.value = false
    loading.value = !!ownerID
    if (!ownerID) return
    const choices: PersonalKeyChoice[] = []
    try {
      for (let page = 1; ; page++) {
        const response = await keysAPI.list(page, 100, { scope: 'personal' }, { signal })
        if (current !== generation || ownerID !== userID()) return
        for (const key of response.items) {
          if (key.user_id !== ownerID || key.team_id != null) continue
          choices.push({
            id: key.id,
            name: key.name,
            status: key.status,
            expires_at: key.expires_at,
            quota: key.quota,
            quota_used: key.quota_used,
            groupName: key.is_composite
              ? (key.composite_groups ?? [])
                  .map((binding) => binding.group?.name || binding.prefix)
                  .join(' / ')
              : (key.group?.name ?? ''),
          })
        }
        if (page >= response.pages) break
      }
      keys.value = choices
      const usable = choices.filter(isPersonalKeyAvailable)
      selectedID.value = usable.find((key) => key.id === previousID)?.id ?? usable[0]?.id ?? null
    } catch {
      // Superseded or cancelled reads belong to another lifecycle; only the
      // current read can publish the selector's retryable failure state.
      if (current === generation && !signal.aborted) failed.value = true
    } finally {
      if (current === generation) loading.value = false
    }
  }

  // Account changes revoke selection before any replacement metadata can arrive;
  // the parent also remounts model-check panels across authenticated account scopes.
  watch(userID, () => void reload(), { immediate: true, flush: 'sync' })
  onBeforeUnmount(() => {
    // Revoke response ownership before aborting transport so queued completions
    // cannot repopulate credentials or selection after this panel has unmounted.
    generation++
    controller?.abort()
    keys.value = []
    selectedID.value = null
  })

  return { keys, selectedID, selected, loading, failed, reload }
}
