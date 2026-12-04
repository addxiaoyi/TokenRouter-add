import { calculateRechargeCredit } from './rechargeCredit'

/**
 * currency.ts formats payment amounts and resolves subscription prices in the gateway
 * currency. Checkout and administration share precision rules, while order history formats
 * the saved charge currency. Invalid display labels use CNY; valid three-letter labels
 * retain their identity even when the symbol table has no entry.
 *
 * Plan prices and gateway charges carry separate currencies. Matching currencies retain
 * the face price, and USD-to-CNY conversion rounds the decimal principal before fees.
 * Unsupported pairs return null for callers to disable purchase. Legacy blank plan
 * currencies follow the gateway unit unless a configured CNY conversion supplies their
 * USD interpretation.
 */
// Payment display defaults and known symbols are shared by checkout previews and historical
// order rows.
export const DEFAULT_PAYMENT_CURRENCY = 'CNY'

const PAYMENT_CURRENCY_SYMBOLS: Record<string, string> = {
  USD: '$',
  CNY: '¥',
  RMB: '¥',
  EUR: '€',
  GBP: '£',
  JPY: '¥',
  HKD: 'HK$',
  TWD: 'NT$',
  KRW: '₩',
  AUD: 'A$',
  CAD: 'C$',
  SGD: 'S$',
  NZD: 'NZ$',
  MOP: 'MOP$',
  MYR: 'RM',
  THB: '฿',
  PHP: '₱',
  INR: '₹',
}

/**
 * normalizePaymentCurrency trims and uppercases a supplied currency label. Empty or
 * malformed labels become CNY; any three-letter ASCII label remains available for Intl
 * formatting or textual display by callers.
 */
export function normalizePaymentCurrency(currency?: string | null): string {
  const normalized = String(currency || '')
    .trim()
    .toUpperCase()
  return /^[A-Z]{3}$/.test(normalized) ? normalized : DEFAULT_PAYMENT_CURRENCY
}

/**
 * currencySymbol returns the configured symbol for a normalized payment currency. A valid
 * code absent from the symbol table is displayed as its own label, while malformed input
 * uses the shared CNY default.
 */
export function currencySymbol(currency?: string | null): string {
  const normalized = normalizePaymentCurrency(currency)
  return PAYMENT_CURRENCY_SYMBOLS[normalized] || normalized
}

/**
 * paymentCurrencyFractionDigits returns the currency precision resolved by Intl. Unsupported
 * formatter inputs use two decimal places, allowing amount display and fee rounding to share
 * the same precision rule.
 */
export function paymentCurrencyFractionDigits(currency: string): number {
  try {
    // Resolve ISO precision through Intl so fee previews and displayed totals agree for zero-
    // decimal and three-decimal currencies.
    return (
      new Intl.NumberFormat(undefined, {
        style: 'currency',
        currency,
      }).resolvedOptions().maximumFractionDigits ?? 2
    )
  } catch {
    // An unsupported Intl currency input still needs a usable precision for callers
    // constructing checkout amount previews.
    return 2
  }
}

/**
 * subscriptionGatewayAmount resolves a plan price in the gateway currency.
 * Matching explicit currencies keep their face value. USD to CNY requires a
 * positive rate; other explicit pairs return null so checkout can disable them.
 *
 * Unspecified legacy plans follow the gateway currency unless enabled CNY
 * conversion supplies a USD interpretation. The shared decimal cent multiplier
 * keeps converted prices consistent with backend rounding before gateway fees.
 */
export function subscriptionGatewayAmount(
  price: number,
  planCurrency: string | null | undefined,
  paymentCurrency: string,
  usdToCnyRate: number,
): number | null {
  const target = normalizePaymentCurrency(paymentCurrency)
  const rate = Number.isFinite(usdToCnyRate) && usdToCnyRate > 0 ? usdToCnyRate : 0
  const explicitSource = (planCurrency || '').trim().toUpperCase()
  // Legacy blank prices inherit the gateway unit unless enabled CNY conversion
  // provides the USD interpretation saved in the order's plan snapshot.
  const source = explicitSource || (target === 'CNY' && rate > 0 ? 'USD' : target)
  if (source === target) return price
  if (source !== 'USD' || target !== 'CNY' || rate <= 0) return null
  // Decimal multiplication rounds to CNY cents before percentage fees apply.
  return calculateRechargeCredit(price, rate)
}

/**
 * formatPaymentAmount formats a finite amount using the normalized payment currency.
 * Nonfinite amounts display as zero, and invalid locale or currency formatter inputs produce
 * a currency-code prefix with fixed decimals.
 */
export function formatPaymentAmount(
  amount: number,
  currency?: string | null,
  locale?: string,
): string {
  const normalized = normalizePaymentCurrency(currency)
  const fractionDigits = paymentCurrencyFractionDigits(normalized)
  try {
    return new Intl.NumberFormat(locale || undefined, {
      style: 'currency',
      currency: normalized,
      currencyDisplay: 'narrowSymbol',
      minimumFractionDigits: fractionDigits,
      maximumFractionDigits: fractionDigits,
    }).format(Number.isFinite(amount) ? amount : 0)
  } catch {
    // Keep the currency code visible when Intl rejects a locale or currency, so the amount
    // remains identifiable.
    return `${normalized} ${(Number.isFinite(amount) ? amount : 0).toFixed(fractionDigits)}`
  }
}
