// fingerprint.ts defines the page's worker messages and runs cancellable local
// attribution jobs. Only challenge text and model answers cross the worker
// boundary. API credentials belong to the direct-request form and never enter
// the analysis worker, persistent storage, or the public assessment API.
//
// Each call owns a worker so cancellation discards its computation and pending
// messages together. The worker loads the bundled reference assets from this
// application rather than a remote script host. A result belongs to the submitted
// three answers; callers discard it whenever those answers or their reference
// selection change. Infrastructure errors remain separate from attribution.

// FingerprintChallenge identifies an independent prompt and its required answer length.
export interface FingerprintChallenge {
  id: string // Generated challenge identity.
  expected_count: number // Required integer count.
  prompt: string // Verbatim upstream prompt.
}

// FingerprintCandidate represents one reference label and its algorithm weight.
export interface FingerprintCandidate {
  model: string // Reference model identifier.
  display_name: string // Upstream display label.
  probability: number // Open-set algorithm weight.
}

// FingerprintResult carries selective attribution, including explicit rejection of weak evidence.
export interface FingerprintResult {
  decision: string // Upstream decision code.
  accepted_model: string | null // Accepted reference identifier.
  accepted_model_name: string // Accepted display label.
  unknown_probability: number // Outside-library algorithm weight.
  used_outputs: number // Included answer count.
  results: FingerprintCandidate[] // Ordered reference candidates.
}

// FingerprintPreparation pairs generated challenges with the bundled reference catalogue.
export interface FingerprintPreparation {
  challenges: FingerprintChallenge[] // Three independent prompts.
  models: { id: string; display_name: string }[] // Upstream reference labels.
  builtAt: string // Reference build timestamp.
}

// FingerprintJob excludes credentials and preserves prompt lengths beside their answers.
export type FingerprintJob =
  { action: 'prepare' } | { action: 'analyze'; outputs: { text: string; expected_count: number }[] }

// runFingerprint performs one local job and releases its worker on every exit.
// The caller owns cancellation; aborting rejects with AbortError. Infrastructure
// failures reject instead of returning a model classification or a partial result.
// Each invocation owns its timeout and listeners, and termination prevents a
// cancelled worker from publishing a later result. Browser policy can reject
// construction before event handlers exist, so that failure receives its own
// code while worker-reported input and analysis errors retain their safe codes.
export function runFingerprint<T>(job: FingerprintJob, signal: AbortSignal): Promise<T> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(new DOMException('Cancelled', 'AbortError'))
      return
    }
    let worker: Worker
    try {
      worker = new Worker(new URL('./fingerprint.worker.ts', import.meta.url), { type: 'module' })
    } catch {
      // Browser security policy can block construction before worker events
      // exist; report that separately from bank or analysis failures.
      reject(new Error('workerUnavailable'))
      return
    }
    // Analysis remains bounded even if a browser worker fails to deliver its error event.
    const timeout = setTimeout(() => finish(new Error('engineTimeout')), 60_000)

    // finish settles one owned worker and removes its timer and cancellation listener.
    function finish(error?: Error, value?: T) {
      clearTimeout(timeout)
      signal.removeEventListener('abort', cancel)
      worker.terminate()
      if (error) reject(error)
      else resolve(value as T)
    }

    // cancel terminates computation so abandoned answers cannot publish a later result.
    function cancel() {
      finish(new DOMException('Cancelled', 'AbortError'))
    }

    signal.addEventListener('abort', cancel, { once: true })
    worker.onmessage = (event: MessageEvent<{ value?: T; error?: string }>) => {
      if (event.data.error) finish(new Error(event.data.error))
      else finish(undefined, event.data.value)
    }
    worker.onerror = () => finish(new Error('engineFailed'))
    worker.postMessage({
      ...job,
      assetRoot: new URL(import.meta.env.BASE_URL, location.origin).href,
    })
  })
}
