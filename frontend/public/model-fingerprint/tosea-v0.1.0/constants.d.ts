/**
 * Thresholds and statistical constants, centralized for calibration.
 *
 * Baselines from Bruckner, "One Token Is Enough" (arXiv:2607.10252):
 *  - same model, split-half distance (median)        ≈ 0.140
 *  - same model served by different providers (median) ≈ 0.227
 *  - different models (median)                        ≈ 0.463
 *  - equal error rate: ≈ 10.6% with 8 cells, ≈ 7.3% with 40 cells
 *
 * The match/mismatch cut points below sit between those baselines and leave a
 * deliberate "uncertain" band; they are heuristics, not proofs.
 */
/** meanJsd ≤ this → `match` (paper same-model cross-provider median 0.227, plus margin). */
export declare const JSD_MATCH_THRESHOLD = 0.25;
/**
 * meanJsd > this → `mismatch` (paper different-model median 0.463; impostor
 * distances rarely fall below ≈ 0.3). Between the two thresholds → `uncertain`.
 */
export declare const JSD_MISMATCH_THRESHOLD = 0.35;
/** Paper baseline anchors, exposed for result interpretation. */
export declare const JSD_BASELINE_SELF = 0.14;
export declare const JSD_BASELINE_CROSS_PROVIDER = 0.227;
export declare const JSD_BASELINE_DIFFERENT_MODEL = 0.463;
/** A cell participates in the distance only when both sides have ≥ this many valid samples. */
export declare const MIN_VALID_SAMPLES_PER_CELL = 10;
/** Fewer comparable cells than this → verdict `insufficient`. */
export declare const MIN_COMPARABLE_CELLS = 4;
/** Split-half self check: a cell participates only when each half has ≥ this many valid samples. */
export declare const MIN_SPLIT_HALF_SAMPLES = 5;
/** Split-half JSD above this suggests unstable routing (multi-backend aggregator). */
export declare const SPLIT_HALF_WARN_THRESHOLD = 0.25;
/** Probe request parameters (paper protocol). */
export declare const PROBE_TEMPERATURE = 1;
export declare const PROBE_MAX_TOKENS = 16;
/** Fallback max_tokens when reasoning cannot be disabled (post-reasoning channel). */
export declare const POST_REASONING_MAX_TOKENS = 1024;
/** Sampler defaults. */
export declare const DEFAULT_SAMPLES_PER_CELL = 25;
export declare const DEFAULT_CELL_COUNT = 8;
export declare const DEFAULT_CONCURRENCY = 4;
export declare const DEFAULT_REQUEST_TIMEOUT_MS = 30000;
export declare const DEFAULT_MAX_RETRIES = 2;
/** Abort the run after this many consecutive transport-level failures. */
export declare const CONSECUTIVE_NETWORK_ERROR_LIMIT = 8;
/** Fingerprint artifact identifiers. */
export declare const FINGERPRINT_FORMAT_VERSION: 1;
/** Protocol id for fingerprints collected by this package's battery. */
export declare const PROBE_PROTOCOL = "one-token/v1";
/** Protocol id for samples derived from the paper's Zenodo dataset. */
export declare const ZENODO_PROTOCOL = "bruckner-zenodo-2026";
