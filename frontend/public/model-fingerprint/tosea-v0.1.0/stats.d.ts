/**
 * Statistics: Shannon entropy, Jensen-Shannon divergence (base 2, not
 * square-rooted, so per-cell values live in [0, 1] bit), distribution
 * aggregation and the split-half self check.
 *
 * Distance between two fingerprints (arXiv:2607.10252): the mean of per-cell
 * JSD over all cells where both sides have enough valid samples.
 */
import type { AnswerDomain, CellDistribution, CellId, SampleResult } from './types.js';
export type CountMap = Record<string, number>;
/** Shannon entropy in bits. */
export declare function shannonEntropyBits(counts: CountMap): number;
/** Nominal domain size (denominator log2(size) for normalized entropy). */
export declare function domainSize(domain: AnswerDomain): number;
/**
 * Jensen-Shannon divergence, base 2: JSD(P,Q) = H(M) − (H(P)+H(Q))/2 with
 * M = (P+Q)/2, over the union of both supports. Range [0, 1] bit.
 */
export declare function jensenShannonDivergence(countsP: CountMap, countsQ: CountMap): number;
export declare function median(values: number[]): number | null;
/** Aggregate raw samples into one cell's distribution. */
export declare function buildCellDistribution(cellId: CellId, samples: SampleResult[], domain: AnswerDomain): CellDistribution;
export interface CellJsdEntry {
    cellId: CellId;
    jsd: number;
    validA: number;
    validB: number;
}
/**
 * Distance between two fingerprint cell sets: mean JSD over cells where both
 * sides have ≥ minValidSamples valid samples. Returns per-cell details sorted
 * by descending JSD.
 */
export declare function compareCellSets(cellsA: Partial<Record<CellId, {
    counts: CountMap;
    validCount: number;
}>>, cellsB: Partial<Record<CellId, {
    counts: CountMap;
    validCount: number;
}>>, minValidSamples?: number): {
    entries: CellJsdEntry[];
    meanJsd: number | null;
};
/**
 * Split-half self check: split each cell's valid samples by arrival parity
 * and measure the JSD between the halves. Values far above the same-model
 * baseline (≈ 0.14) indicate the endpoint itself is unstable — a hint that an
 * aggregator is rotating between different backends.
 */
export declare function splitHalfJsd(samplesByCell: Map<CellId, SampleResult[]>, minPerHalf?: number): number | null;
