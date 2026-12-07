/**
 * Verdict: meanJsd → three-way conclusion (match / uncertain / mismatch),
 * or `insufficient` when too few cells are comparable.
 *
 * Threshold provenance (see constants.ts): the paper reports a same-model
 * cross-provider median distance of ≈ 0.227 and a different-model median of
 * ≈ 0.463; the cut points 0.25 / 0.35 sit between those with a deliberate
 * uncertainty band. Verdicts are statistical evidence, not proof.
 */
import type { CellJsdEntry } from './stats.js';
import type { ComparisonResult, VerdictLevel } from './types.js';
export declare function decideVerdict(meanJsd: number | null, comparableCellCount: number): VerdictLevel;
export declare function buildComparisonResult(entries: CellJsdEntry[], meanJsd: number | null, protocolMismatch: boolean): ComparisonResult;
