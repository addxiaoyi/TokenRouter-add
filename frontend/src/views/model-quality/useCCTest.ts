import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { CCTestError, readCCTest, startCCTest, type CCTestReport } from '@/api/cctest'

// useCCTest.ts owns one panel's temporary authorization and vendor task lifecycle.
// A confirmed submission is sent once; an uncertain reply blocks another paid
// submission until the user acknowledges checking vendor history. Known task IDs
// can be recovered without resending the target credential or buying another check.
//
// A generation separates disconnected panels from late network replies. Hidden
// pages pause polling and resume immediately when visible; a manual pause stays
// paused. Disconnect and unmount abort local work and clear both temporary keys,
// while remote tasks remain owned by CCTest and may continue consuming quota.

// Polling follows the vendor's documented interval without overlapping progress reads.
const POLL_MS = 2500

// useCCTest creates isolated task state for the current authenticated panel.
// siteToken is read before each request. The owning view must remount this panel
// when its account or route changes so credentials never cross those boundaries.
// personalKeyID is the caller's selector ref and is cleared on disconnect;
// personal submissions send only that identifier, never a browser-supplied site URL.
export function useCCTest(
  siteToken: () => string | null,
  personalKeyID = ref<number | null>(null),
) {
  // These credentials belong to this component instance. Only the service key
  // remains after admission so progress reads can continue without the target key.
  const serviceKey = ref('')
  const targetKey = ref('')
  const targetURL = ref('')
  const keySource = ref<'personal' | 'manual'>('personal')
  const model = ref('')
  const tokenAudit = ref(false)
  const taskID = ref('')
  const report = ref<CCTestReport | null>(null)
  const submitting = ref(false)
  const reading = ref(false)
  const polling = ref(false)
  const uncertain = ref(false)
  const error = ref('')
  let generation = 0
  let controller: AbortController | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  const active = computed(
    () => !!taskID.value && (!report.value || ['pending', 'running'].includes(report.value.status)),
  )
  const locked = computed(() => submitting.value || active.value)

  // stopLocal invalidates pending responses before aborting their transport work.
  // Keep the known task and service key for resumption. This operation pauses
  // browser reads only and never claims to cancel the vendor's running task.
  function stopLocal() {
    generation++
    polling.value = false
    reading.value = false
    if (timer) clearTimeout(timer)
    controller?.abort()
  }

  // disconnect releases local work and clears credentials, progress, and recovery state.
  // It is also called during unmount. CCTest may finish already admitted work;
  // callers copy the visible task ID before leaving when later recovery is needed.
  function disconnect() {
    stopLocal()
    serviceKey.value = ''
    targetKey.value = ''
    personalKeyID.value = null
    taskID.value = ''
    report.value = null
    error.value = ''
    uncertain.value = false
    submitting.value = false
  }

  // submit sends one approved check and preserves uncertain admission explicitly.
  // Target credentials are cleared after the attempt. Generation ownership rejects
  // replies from disconnected panels before publishing task IDs or starting polling.
  // Personal mode sends the current identifier for server resolution; manual mode
  // sends its URL and temporary key together. The selected mode is captured in
  // the request body before any asynchronous admission reply can update the panel.
  async function submit() {
    const token = siteToken()
    if (!token || locked.value || uncertain.value) return
    stopLocal()
    const current = generation
    controller = new AbortController()
    submitting.value = true
    error.value = ''
    report.value = null
    taskID.value = ''
    try {
      const admitted = await startCCTest(
        {
          service_key: serviceKey.value.trim(),
          ...(keySource.value === 'personal'
            ? { api_key_id: personalKeyID.value ?? 0 }
            : { url: targetURL.value.trim(), api_key: targetKey.value.trim() }),
          model: model.value.trim(),
          check_token_usage: tokenAudit.value,
          consent: true,
        },
        token,
        controller.signal,
      )
      if (current !== generation) return
      if (!/^[A-Za-z0-9_-]{1,128}$/.test(admitted.taskId)) {
        throw new CCTestError('CCTEST_SUBMISSION_UNKNOWN')
      }
      taskID.value = admitted.taskId
      polling.value = true
    } catch (failure) {
      if (current !== generation) return
      error.value = failure instanceof CCTestError ? failure.code : 'CCTEST_SUBMISSION_UNKNOWN'
      uncertain.value = error.value === 'CCTEST_SUBMISSION_UNKNOWN'
    } finally {
      // Only the current attempt can clear its input; a disconnected panel may
      // already contain fresh credentials that an older finally block must preserve.
      if (current === generation) {
        targetKey.value = ''
        submitting.value = false
      }
    }
    if (current === generation && polling.value) await poll()
  }

  // poll reads one known task and schedules the next read after completion.
  // Errors pause polling for explicit recovery; hidden pages keep their polling
  // intent but send no further reads until the visibility event resumes them.
  async function poll() {
    if (!polling.value || reading.value || document.hidden || !taskID.value) return
    const token = siteToken()
    if (!token) {
      stopLocal()
      error.value = 'CCTEST_LOGIN_REQUIRED'
      return
    }
    if (timer) clearTimeout(timer)
    const current = generation
    controller = new AbortController()
    reading.value = true
    error.value = ''
    try {
      const loaded = await readCCTest(
        taskID.value,
        serviceKey.value.trim(),
        token,
        controller.signal,
      )
      if (current !== generation) return
      report.value = loaded
      if (!['pending', 'running'].includes(loaded.status)) polling.value = false
    } catch (failure) {
      if (current !== generation) return
      polling.value = false
      error.value = failure instanceof CCTestError ? failure.code : 'CCTEST_READ_FAILED'
    } finally {
      if (current === generation) reading.value = false
    }
    if (current === generation && polling.value && !document.hidden) {
      timer = setTimeout(() => void poll(), POLL_MS)
    }
  }

  // recover resumes a task read without creating another paid vendor task.
  // The service key must belong to the task. The target key is unnecessary and
  // remains unused, including recovery after an earlier uncertain submission.
  function recover(id: string) {
    if (submitting.value || !serviceKey.value.trim() || !id.trim()) return
    stopLocal()
    taskID.value = id.trim()
    report.value = null
    uncertain.value = false
    polling.value = true
    void poll()
  }

  // visibilityChanged pauses local reads while preserving automatic polling intent.
  // Returning to a visible page immediately reads the known task. Manual pauses
  // leave polling false and are therefore respected across later visibility events.
  function visibilityChanged() {
    if (document.hidden) {
      if (timer) clearTimeout(timer)
      if (reading.value) {
        generation++
        reading.value = false
        controller?.abort()
      }
      return
    }
    if (polling.value) void poll()
  }

  onMounted(() => document.addEventListener('visibilitychange', visibilityChanged))
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', visibilityChanged)
    disconnect()
  })

  return {
    serviceKey,
    targetKey,
    targetURL,
    keySource,
    personalKeyID,
    model,
    tokenAudit,
    taskID,
    report,
    submitting,
    reading,
    polling,
    uncertain,
    error,
    active,
    locked,
    submit,
    recover,
    stopLocal,
    disconnect,
  }
}
