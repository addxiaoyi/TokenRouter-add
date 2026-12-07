/**
 * Answer normalization pipeline (pure functions):
 *
 *   NFC → trim → refusal detection → strip punctuation/quotes/emoji
 *     → case fold → take first word
 *     → digit unification (Chinese numerals / English number words /
 *       full-width and Arabic-Indic digits → Latin digits)
 *     → color canonicalization (蓝色→蓝, grey→gray)
 *     → coin folding (正/正面/heads → heads)
 *
 * Categories: valid (inside the cell's answer domain) / invalid / refusal /
 * empty. Models frequently answer "seven", "四十二" or "forty-two" instead of
 * "7"/"42", so variants must be folded before distributions are compared.
 */
import type { AnswerDomain, SampleCategory } from './types.js';
/** Chinese numerals (一二三…百/千, incl. 两) → number; null when not a pure numeral. */
export declare function parseChineseNumeral(value: string): number | null;
/**
 * English number words → number, including de-hyphenated compounds
 * (fortyseven, onehundred). Null when unparseable.
 */
export declare function parseEnglishNumberWord(value: string): number | null;
/** Any-format number parsing: Latin digits / Chinese numerals / English words. */
export declare function parseAnyNumber(value: string): number | null;
export interface NormalizedAnswer {
    normalized: string | null;
    category: Exclude<SampleCategory, 'error'>;
}
/** Main entry point: raw completion text + the cell's answer domain → normalized answer + category. */
export declare function normalizeAnswer(raw: string, domain: AnswerDomain): NormalizedAnswer;
