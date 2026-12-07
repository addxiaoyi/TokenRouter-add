import { fingerprintEndpoint } from './directFingerprint'
import type {
  CellId,
  ComparisonResult,
  SampleResult,
} from '../../../public/model-fingerprint/tosea-v0.1.0/types'

// tosea.ts collects bounded single-word samples and compares their distributions
// using ToSea's vendored algorithms. Only the selected model endpoint receives
// credentials; reference assets and calculations stay on this site's origin.
// The paper-derived reference protocol differs from the collection protocol,
// so distances remain exploratory evidence rather than model certification.
//
// Sampling deliberately bypasses the upstream transport and adapter discovery.
// Those helpers can add retries, calibration requests, and larger output budgets
// outside the consent shown here. Each confirmed job issues one request at most,
// stops on transport failure, and keeps the sixteen-token output cap unchanged.

// Presets determine the complete paid request budget before any credential is read.
export const TOSEA_PRESETS = { standard: 200, strict: 640 } as const

// ToseaConfig fixes one confirmed endpoint and sampling contract for the entire run.
export interface ToseaConfig {
  baseURL: string // Confirmed HTTPS API destination.
  apiKey: string // Temporary model API credential.
  model: string // Literal gateway model identifier.
  preset: keyof typeof TOSEA_PRESETS // Confirmed sampling budget selection.
  thinking: boolean // Sends explicit thinking disablement.
}

// ToseaProgress exposes observed completions without simulating streamed model text.
export interface ToseaProgress {
  done: number // Completed model response count.
  total: number // Maximum confirmed request count.
  cell: string // Current task language pair.
  text: string // Latest returned model answer.
  valid: number // Normalized valid answer count.
}

// ToseaMatch keeps reference identity beside its protocol-qualified statistical comparison.
export interface ToseaMatch {
  model: string // Reference model display identifier.
  comparison: ComparisonResult // Protocol-qualified sample distribution comparison.
}

// ReferenceBank describes the bundled paper-derived counts, retaining their attribution metadata.
interface ReferenceBank {
  protocol: string // Original reference collection protocol.
  models: Record<
    string,
    {
      model: string // Original reference model identifier.
      cells: Record<CellId, { counts: Record<string, number>; n: number }> // Per-cell published sample counts.
    }
  > // Independently named reference model entries.
}

// loadTosea loads same-origin assets before sampling can spend the confirmed budget.
// Module and reference failures stay operational errors. No credential enters
// these reads, and a failed load sends no model request.
export async function loadTosea(signal: AbortSignal) {
  const root = new URL(
    'model-fingerprint/tosea-v0.1.0/',
    new URL(import.meta.env.BASE_URL, location.origin),
  )
  try {
    const [battery, normalizer, stats, verdict, response] = await Promise.all([
      import(/* @vite-ignore */ new URL('battery.js', root).href) as Promise<
        typeof import('../../../public/model-fingerprint/tosea-v0.1.0/battery')
      >,
      import(/* @vite-ignore */ new URL('normalizer.js', root).href) as Promise<
        typeof import('../../../public/model-fingerprint/tosea-v0.1.0/normalizer')
      >,
      import(/* @vite-ignore */ new URL('stats.js', root).href) as Promise<
        typeof import('../../../public/model-fingerprint/tosea-v0.1.0/stats')
      >,
      import(/* @vite-ignore */ new URL('verdict.js', root).href) as Promise<
        typeof import('../../../public/model-fingerprint/tosea-v0.1.0/verdict')
      >,
      fetch(new URL('references.json', root), { signal, credentials: 'omit', redirect: 'error' }),
    ])
    if (!response.ok) throw new Error('toseaAssets')
    const bank = (await response.json()) as ReferenceBank
    if (!bank.models || Object.keys(bank.models).length !== 11) throw new Error('toseaAssets')
    return { battery, normalizer, stats, verdict, bank }
  } catch (error) {
    // Asset errors are distinct from endpoint errors so retrying preparation never implies another paid model call.
    throw Object.assign(new Error('toseaAssets'), { cause: error })
  }
}

// sampleWord performs exactly one bounded Chat Completions request without retries.
// The caller owns run cancellation; a child deadline limits this single call.
// Only safe status codes escape transport failures, never arbitrary provider errors.
async function sampleWord(
  config: ToseaConfig,
  system: string,
  prompt: string,
  signal: AbortSignal,
): Promise<string> {
  const controller = new AbortController()
  const abort = () => controller.abort()
  signal.addEventListener('abort', abort, { once: true })
  if (signal.aborted) controller.abort()
  // The upstream short-probe contract uses thirty seconds without increasing output tokens for reasoning models.
  const timeout = setTimeout(abort, 30_000)
  try {
    const response = await fetch(fingerprintEndpoint(config.baseURL, 'chat'), {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${config.apiKey.trim()}`,
      },
      body: JSON.stringify({
        model: config.model.trim(),
        messages: [
          { role: 'system', content: system },
          { role: 'user', content: prompt },
        ],
        temperature: 1,
        max_tokens: 16,
        stream: false,
        ...(config.thinking ? { thinking: { type: 'disabled' } } : {}),
      }),
      signal: controller.signal,
      credentials: 'omit',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
    })
    if (!response.ok) throw new Error(`http:${response.status}`)
    const reply = await response.json()
    const choice = reply?.choices?.[0]
    if (
      choice?.finish_reason !== 'stop' ||
      typeof choice?.message?.content !== 'string' ||
      choice.message.refusal ||
      choice.message.tool_calls?.length
    )
      throw new Error('invalidReply')
    return choice.message.content
  } catch (error) {
    if (signal.aborted) throw new DOMException('Cancelled', 'AbortError')
    if (controller.signal.aborted)
      throw Object.assign(new Error('requestTimeout'), { cause: error })
    if (error instanceof TypeError)
      throw Object.assign(new Error('networkFailed'), { cause: error })
    if (error instanceof SyntaxError)
      throw Object.assign(new Error('invalidReply'), { cause: error })
    throw error
  } finally {
    clearTimeout(timeout)
    signal.removeEventListener('abort', abort)
  }
}

// collectTosea samples a fixed budget and produces separately qualified reference distances.
// Configuration and consent belong to the caller and must stay fixed while this
// function runs. Shuffling cells distributes sampling across the run instead of
// grouping every observation of one task into a single period. Cancellation is
// checked before each request and after every response, preventing late replies
// from extending a cancelled budget. Any endpoint failure stops the run rather
// than silently increasing the user's approved number of charged requests.
export async function collectTosea(
  engine: Awaited<ReturnType<typeof loadTosea>>,
  config: ToseaConfig,
  signal: AbortSignal,
  publish: (progress: ToseaProgress) => void,
): Promise<ToseaMatch[]> {
  const { battery, normalizer, stats, verdict, bank } = engine
  const cells = battery.getCellsForPreset(config.preset)
  const perCell = TOSEA_PRESETS[config.preset] / cells.length
  const queue = cells.flatMap((cell) => Array<CellId>(perCell).fill(cell))
  for (let index = queue.length - 1; index > 0; index--) {
    const other = Math.floor(Math.random() * (index + 1))
    ;[queue[index], queue[other]] = [queue[other], queue[index]]
  }
  const samples = new Map<CellId, SampleResult[]>()
  let valid = 0
  for (const [index, cellId] of queue.entries()) {
    signal.throwIfAborted()
    const startedAt = performance.now()
    const raw = await sampleWord(
      config,
      battery.getSystemPrompt(cellId),
      battery.pickParaphrase(cellId),
      signal,
    )
    signal.throwIfAborted()
    const answer = normalizer.normalizeAnswer(raw, battery.getTaskSpec(cellId).domain)
    const sample: SampleResult = {
      cellId,
      raw,
      ...answer,
      latencyMs: performance.now() - startedAt,
      usage: null,
      arrivalIndex: index,
    }
    const bucket = samples.get(cellId) ?? []
    bucket.push(sample)
    samples.set(cellId, bucket)
    if (answer.category === 'valid') valid++
    publish({ done: index + 1, total: queue.length, cell: cellId, text: raw, valid })
  }
  const distributions = Object.fromEntries(
    cells.map((cell) => [
      cell,
      stats.buildCellDistribution(cell, samples.get(cell) ?? [], battery.getTaskSpec(cell).domain),
    ]),
  )
  return Object.values(bank.models)
    .map((reference) => {
      const referenceCells = Object.fromEntries(
        Object.entries(reference.cells).map(([cell, counts]) => [
          cell,
          { counts: counts.counts, validCount: counts.n },
        ]),
      )
      const { entries, meanJsd } = stats.compareCellSets(distributions, referenceCells)
      return {
        model: reference.model,
        comparison: verdict.buildComparisonResult(
          entries,
          meanJsd,
          bank.protocol !== 'one-token/v1',
        ),
      }
    })
    .sort(
      (left, right) =>
        (left.comparison.meanJsd ?? Infinity) - (right.comparison.meanJsd ?? Infinity),
    )
}
