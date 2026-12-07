import type { FingerprintChallenge, FingerprintJob, FingerprintResult } from './fingerprint'

// fingerprint.worker.ts runs the vendored ModelTrace engine away from the UI.
// Reference modules and their bank share one local asset directory and version.
// Answer parsing uses the engine's own parser so the visible completeness rule
// and attribution algorithm operate on the same integer sequence.
//
// The upstream engine accepts shorter samples, but this page requires all three
// requested sequences to be complete before publishing attribution. A missing,
// duplicated, or malformed answer is an input error, never evidence of a false
// model. The parent owns worker termination and receives only catalogue metadata
// or the attribution fields it needs for the result panel.

// ModelTraceModule describes the trusted vendored engine's analysis and parsing exports.
interface ModelTraceModule {
  parseNumbers(text: string): number[] // Parse upstream integer sequences.
  analyzeGlobalOutputs(
    outputs: { text: string; expected_count: number }[],
    bank: unknown,
  ): FingerprintResult // Attribute complete answer sets.
}

// ReferenceBank exposes display metadata while leaving engine internals with ModelTrace.
interface ReferenceBank {
  models: { id: string; display_name: string }[] // Reference catalogue labels.
  built_at: string // Upstream bank timestamp.
}

// workerScope uses message APIs shared by workers without adding conflicting DOM libraries.
const workerScope = globalThis as unknown as Pick<Worker, 'onmessage' | 'postMessage'>

workerScope.onmessage = async (event: MessageEvent<FingerprintJob & { assetRoot: string }>) => {
  // Keep the failed local phase so analysis errors cannot be mistaken for
  // missing assets after paid sampling.
  let failureCode = 'engineFailed'
  try {
    const job = event.data
    const root = new URL('model-fingerprint/', job.assetRoot)
    const engine = (await import(
      /* @vite-ignore */ new URL('fingerprint-core.js', root).href
    )) as ModelTraceModule
    const response = await fetch(new URL('unified_bank.json', root), { credentials: 'omit' })
    if (!response.ok) throw new Error('engineFailed')
    const bank: ReferenceBank = await response.json()
    if (!Array.isArray(bank.models) || !bank.models.length) throw new Error('engineFailed')
    if (job.action === 'prepare') {
      failureCode = 'challengeFailed'
      const challenges = (await import(
        /* @vite-ignore */ new URL('challenge-browser.js', root).href
      )) as {
        generateChallenges(count: number): FingerprintChallenge[]
      }
      workerScope.postMessage({
        value: {
          challenges: challenges.generateChallenges(3),
          models: bank.models.map(({ id, display_name }) => ({ id, display_name })),
          builtAt: bank.built_at,
        },
      })
      return
    }
    failureCode = 'analysisFailed'
    if (job.outputs.length !== 3) throw new Error('incompleteSamples')
    const sequences = job.outputs.map((sample) => engine.parseNumbers(sample.text))
    // Exact prompt counts keep truncated and surplus sequences outside the attribution decision.
    if (sequences.some((numbers, index) => numbers.length !== job.outputs[index].expected_count)) {
      throw new Error('incompleteSamples')
    }
    // Identical pasted answers provide one observation, even when they occupy three separate fields in the form.
    if (new Set(sequences.map((numbers) => numbers.join(','))).size !== 3)
      throw new Error('duplicateSamples')
    const attribution = engine.analyzeGlobalOutputs(job.outputs, bank)
    if (attribution.used_outputs !== 3) throw new Error('incompleteSamples')
    if (
      !Number.isFinite(attribution.unknown_probability) ||
      attribution.results.some((candidate) => !Number.isFinite(candidate.probability))
    )
      throw new Error('incompleteSamples')
    workerScope.postMessage({
      value: {
        decision: attribution.decision,
        accepted_model: attribution.accepted_model,
        accepted_model_name: attribution.accepted_model_name,
        unknown_probability: attribution.unknown_probability,
        used_outputs: attribution.used_outputs,
        results: attribution.results.map(({ model, display_name, probability }) => ({
          model,
          display_name,
          probability,
        })),
      },
    })
  } catch (error) {
    const code = error instanceof Error ? error.message : ''
    workerScope.postMessage({
      error: ['incompleteSamples', 'duplicateSamples'].includes(code) ? code : failureCode,
    })
  }
}
