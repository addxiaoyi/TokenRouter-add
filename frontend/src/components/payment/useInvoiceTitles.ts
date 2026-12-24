import { getActivePinia } from 'pinia'
import { computed, reactive, ref, watch } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useAuthStore } from '@/stores/auth'
import type { TaxInvoiceBuyer } from '@/api/taxInvoices.types'

const MAX_TITLE_LENGTH = 160
const MAX_EMAIL_BYTES = 214

const emptyBuyer = (): TaxInvoiceBuyer => ({
  buyer_type: 'INDIVIDUAL',
  title: '',
  tax_id: '',
  email: '',
})

// Use the same field and byte limits for local entries and a new application.
export function validInvoiceBuyer(buyer: TaxInvoiceBuyer): boolean {
  const validTitle =
    buyer.title.length > 0 && buyer.title.length <= MAX_TITLE_LENGTH && !/\p{Cc}/u.test(buyer.title)
  const validEmail =
    /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(buyer.email) &&
    new TextEncoder().encode(buyer.email).length <= MAX_EMAIL_BYTES
  const validTaxID =
    buyer.buyer_type === 'INDIVIDUAL' ? buyer.tax_id === '' : /^[A-Z0-9]{15,20}$/.test(buyer.tax_id)
  return validTitle && validEmail && validTaxID
}

// A changed address updates the same buyer only with fresh consent.
export function invoiceTitleKey(buyer: TaxInvoiceBuyer): string {
  return buyer.buyer_type === 'ORGANIZATION'
    ? 'org:' + buyer.tax_id.trim()
    : 'person:' + buyer.title.trim().toLowerCase()
}

function readTitles(key: string): TaxInvoiceBuyer[] {
  const raw = localStorage.getItem(key)
  if (!raw) return []
  const entries: unknown = JSON.parse(raw)
  if (!Array.isArray(entries)) throw new Error('Invalid invoice title list')
  const titles = new Map<string, TaxInvoiceBuyer>()
  for (const entry of entries) {
    if (!entry || typeof entry !== 'object') continue
    const { buyer_type, title, tax_id, email } = entry
    if (
      (buyer_type !== 'INDIVIDUAL' && buyer_type !== 'ORGANIZATION') ||
      typeof title !== 'string' ||
      typeof tax_id !== 'string' ||
      typeof email !== 'string'
    )
      continue
    const buyer: TaxInvoiceBuyer = {
      buyer_type,
      title: title.trim(),
      tax_id: tax_id.trim(),
      email: email.trim(),
    }
    if (validInvoiceBuyer(buyer)) titles.set(invoiceTitleKey(buyer), buyer)
  }
  return [...titles.values()]
}

type TitleNotice = '' | 'titleReadError' | 'titleSaveError' | 'titleRemoveError' | 'titleRemoved'

export function useInvoiceTitles() {
  const auth = getActivePinia() ? useAuthStore() : null
  const storageKey = computed(() => (auth?.user ? 'invoice_titles_' + auth.user.id : ''))
  const draft = reactive(emptyBuyer())
  const titles = ref<TaxInvoiceBuyer[]>([])
  const rememberTitle = ref(false)
  const titleNotice = ref<TitleNotice>('')
  const selectedTitle = computed(() =>
    titles.value.find((buyer) => invoiceTitleKey(buyer) === invoiceTitleKey(draft)),
  )
  const canSaveTitle = computed(() => {
    if (!storageKey.value || titleNotice.value === 'titleReadError') return false
    const saved = selectedTitle.value
    return !saved || saved.title !== draft.title.trim() || saved.email !== draft.email.trim()
  })

  function loadTitles() {
    titleNotice.value = ''
    rememberTitle.value = false
    try {
      titles.value = storageKey.value ? readTitles(storageKey.value) : []
    } catch {
      titles.value = []
      titleNotice.value = 'titleReadError'
    }
  }

  watch(
    storageKey,
    () => {
      Object.assign(draft, emptyBuyer())
      loadTitles()
    },
    { immediate: true },
  )
  watch(
    () => draft.buyer_type,
    () => {
      rememberTitle.value = false
      if (draft.buyer_type === 'INDIVIDUAL') draft.tax_id = ''
    },
  )
  watch(canSaveTitle, (canSave) => {
    if (!canSave) rememberTitle.value = false
  })
  useEventListener('storage', (event) => {
    if (event.key === storageKey.value || event.key === null) loadTitles()
  })

  function selectTitle(key: unknown) {
    const buyer = titles.value.find((item) => invoiceTitleKey(item) === key)
    Object.assign(draft, buyer ?? emptyBuyer())
    rememberTitle.value = false
    titleNotice.value = ''
  }

  function removeTitle() {
    if (!selectedTitle.value || !storageKey.value) return
    const key = storageKey.value
    const removed = invoiceTitleKey(selectedTitle.value)
    try {
      const next = readTitles(key).filter((item) => invoiceTitleKey(item) !== removed)
      if (next.length) localStorage.setItem(key, JSON.stringify(next))
      else localStorage.removeItem(key)
      titles.value = next
      rememberTitle.value = false
      titleNotice.value = 'titleRemoved'
    } catch {
      titleNotice.value = 'titleRemoveError'
    }
  }

  // Persist the validated form snapshot once, including when a later status read confirms acceptance.
  function saveAcceptedTitle(buyer: TaxInvoiceBuyer) {
    if (!rememberTitle.value || !canSaveTitle.value) return
    rememberTitle.value = false
    const key = storageKey.value
    try {
      const id = invoiceTitleKey(buyer)
      const others = readTitles(key).filter((item) => invoiceTitleKey(item) !== id)
      localStorage.setItem(key, JSON.stringify([buyer, ...others]))
      titleNotice.value = ''
    } catch {
      titleNotice.value = 'titleSaveError'
    }
  }

  return {
    draft,
    titles,
    selectedTitle,
    rememberTitle,
    canSaveTitle,
    titleNotice,
    selectTitle,
    removeTitle,
    saveAcceptedTitle,
  }
}
