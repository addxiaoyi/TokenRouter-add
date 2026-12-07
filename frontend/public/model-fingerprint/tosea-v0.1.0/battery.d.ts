/**
 * Probe battery: 8 tasks × 2 languages = 16 cells.
 *
 * Design (arXiv:2607.10252):
 *  - ≥3 paraphrases per task per language, drawn at random per request — every
 *    probe is a plain semantic question, so gateways cannot keyword-filter them;
 *  - a fixed minimal system prompt forces a one-word answer; max_tokens=16
 *    truncates stragglers;
 *  - cells are ordered by empirical discriminativeness (random-number tasks
 *    separate models best); presets take a prefix of that order.
 */
import type { CellId, ProbeLang, ProbePreset, ProbePresetId, ProbeTaskId, ProbeTaskSpec } from './types.js';
/**
 * Fixed minimal system prompt — a critical invariant.
 *
 * The reference fingerprint and the endpoint under test MUST be collected
 * under the *same* system prompt. Swapping only the system prompt (all else
 * equal) can shift a model's fingerprint by JSD ≈ 0.44–0.46 — the same
 * magnitude as swapping the model itself — which would turn a prompt
 * difference into a false "different model" verdict.
 */
export declare const SYSTEM_PROMPTS: Record<ProbeLang, string>;
export declare const PROBE_TASKS: Record<ProbeTaskId, ProbeTaskSpec>;
export declare function makeCellId(task: ProbeTaskId, lang: ProbeLang): CellId;
export declare function parseCellId(cellId: CellId): {
    task: ProbeTaskId;
    lang: ProbeLang;
};
export declare function isCellId(value: string): value is CellId;
/**
 * All 16 cells, ordered by discriminativeness (random-number tasks first,
 * per the paper and our own cross-model measurements). Presets take a prefix.
 */
export declare const CELL_PRIORITY_ORDER: CellId[];
export declare const PROBE_PRESETS: Record<ProbePresetId, ProbePreset>;
export declare function getCellsForPreset(preset: ProbePresetId): CellId[];
export declare function getTaskSpec(cellId: CellId): ProbeTaskSpec;
export declare function getSystemPrompt(cellId: CellId): string;
export declare function pickParaphrase(cellId: CellId, random?: () => number): string;
