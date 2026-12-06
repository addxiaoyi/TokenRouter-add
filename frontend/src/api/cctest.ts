import { buildApiUrl } from './url'

// cctest.ts exchanges temporary CCTest credentials through the authenticated
// fixed-origin relay. Site authorization occupies the HTTP header; vendor and
// target credentials occupy JSON fields. Paid submissions are never replayed
// by the shared client's token-refresh or locale-change interceptors.

// CCTestReport keeps vendor findings separate from local capability assessment scores.
export interface CCTestReport {
  status: 'pending' | 'running' | 'done' | 'error' // Vendor task state.
  step: number // Vendor step number.
  stepName: string // Vendor step label.
  progress: number // Completion fraction.
  expectedModel: string // Claimed model identifier.
  responseModel: string // Observed model identifier.
  scores: Record<string, number> // Vendor check scores.
  verdictKey: string // Vendor verdict identifier.
  total?: number // Vendor total score.
  streamChannel: string // Streaming channel label.
  nonStreamChannel: string // Nonstreaming channel label.
  hasVertex?: boolean // Vendor Vertex observation.
  metrics?: {
    latencyMs?: number // Milliseconds.
    ttfbMs?: number // Milliseconds.
    tokensPerSec?: number // Tokens per second.
    inputTokens?: number // Input token count.
    outputTokens?: number // Output token count.
  }
  tokenAudit?: {
    totalCost?: number // Vendor reported cost.
    baselineTotalCost?: number // Vendor baseline cost.
    overallRatio?: number // Observed baseline ratio.
    cacheHitRate?: number // Percent.
  }
}

// CCTestSubmission contains the user's explicit third-party authorization and target.
export type CCTestSubmission = {
  service_key: string // CCTest service credential.
  model: string // Requested model identifier.
  check_token_usage: boolean // Optional token auditing.
  consent: boolean // Confirmed third-party charges.
} & (
  | {
      api_key_id: number // Owned personal key identifier.
      api_key?: never // Excludes manual credential submission.
      url?: never // Server chooses site destination.
    }
  | {
      url: string // External HTTPS base URL.
      api_key: string // External model access credential.
      api_key_id?: never // Excludes site credential selection.
    }
)

// CCTestError exposes only stable local codes, never raw vendor messages or credentials.
export class CCTestError extends Error {
  // The code controls translated UI errors and uncertain-submission handling after transport failures.
  readonly code: string

  // constructor retains a safe error code for translated feedback.
  constructor(code: string) {
    super(code)
    this.code = code
  }
}

// startCCTest submits one explicitly confirmed paid check through the local relay.
// The caller supplies the current site token independently of both vendor keys.
// Any transport failure is uncertain and must never trigger an automatic retry.
export function startCCTest(input: CCTestSubmission, siteToken: string, signal: AbortSignal) {
  return cctestRequest<{ taskId: string }>('/tasks', input, siteToken, signal, true)
}

// readCCTest retrieves a known task without creating another vendor charge.
// The service credential stays in a POST body locally; the relay converts only
// this read operation into CCTest's authenticated GET request.
export function readCCTest(
  taskID: string,
  serviceKey: string,
  siteToken: string,
  signal: AbortSignal,
) {
  if (!/^[A-Za-z0-9_-]{1,128}$/.test(taskID)) {
    return Promise.reject(new CCTestError('CCTEST_INVALID_INPUT'))
  }
  return cctestRequest<CCTestReport>(
    `/tasks/${encodeURIComponent(taskID)}/read`,
    { service_key: serviceKey },
    siteToken,
    signal,
    false,
  )
}

// cctestRequest performs a single bounded relay call with explicit site authorization.
// Response failures expose allowlisted codes only. A lost or malformed submission
// reply is uncertain even when the remote task may already have consumed quota.
async function cctestRequest<T>(
  path: string,
  input: object,
  siteToken: string,
  signal: AbortSignal,
  submission: boolean,
): Promise<T> {
  const unknown = submission ? 'CCTEST_SUBMISSION_UNKNOWN' : 'CCTEST_READ_FAILED'
  try {
    const response = await fetch(buildApiUrl(`/model-quality/cctest${path}`), {
      method: 'POST',
      headers: { Authorization: `Bearer ${siteToken}`, 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
      credentials: 'omit',
      cache: 'no-store',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
      signal: AbortSignal.any([signal, AbortSignal.timeout(35000)]),
    })
    const envelope = await response.json()
    if (!response.ok || envelope?.code !== 0) {
      if (response.status === 401) throw new CCTestError('CCTEST_LOGIN_REQUIRED')
      const codes = [
        'CCTEST_INVALID_INPUT',
        'CCTEST_KEY_UNAVAILABLE',
        'CCTEST_SITE_URL_UNAVAILABLE',
        'CCTEST_AUTH',
        'CCTEST_QUOTA',
        'CCTEST_RATE_LIMIT',
        'CCTEST_REJECTED',
        'CCTEST_INVALID_REPORT',
        'CCTEST_SUBMISSION_UNKNOWN',
        'CCTEST_READ_FAILED',
      ]
      throw new CCTestError(codes.includes(envelope?.reason) ? envelope.reason : unknown)
    }
    if (!envelope.data || typeof envelope.data !== 'object') throw new CCTestError(unknown)
    return envelope.data as T
  } catch (error) {
    // Cancellation belongs to the panel generation check. Other transport failures
    // retain uncertainty without exposing fetch diagnostics that might contain secrets.
    if (signal.aborted) throw error
    if (error instanceof CCTestError) throw error
    throw new CCTestError(unknown)
  }
}
