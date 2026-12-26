// Money arithmetic in integer cents. Rounding matches the backend's decimal Round(2):
// half away from zero.

/** Rounds to an integer, half away from zero, ignoring binary noise such as 100.49999999999999. */
function roundHalfAway(n: number): number {
  const magnitude = Math.round(Number(Math.abs(n).toPrecision(15)))
  return n < 0 && magnitude !== 0 ? -magnitude : magnitude
}

export function toCents(amount: number): number {
  return roundHalfAway(amount * 100)
}

export function fromCents(cents: number): number {
  return cents / 100
}

export function roundMoney(amount: number): number {
  return fromCents(toCents(amount))
}

export function sumCents(amounts: number[]): number {
  return amounts.reduce((acc, a) => acc + toCents(a), 0)
}

/** `percent` of an amount held in cents, in cents. */
export function percentOfCents(cents: number, percent: number): number {
  return roundHalfAway((cents * percent) / 100)
}

/**
 * The part of `totalCents` for `qty` more units after `before` of `of` units. Cumulative rounding,
 * as the returns API does it, so partial refunds add up exactly to the total.
 */
export function proportionCents(totalCents: number, before: number, qty: number, of: number): number {
  const upTo = (n: number) => roundHalfAway((totalCents * n) / of)
  return upTo(before + qty) - upTo(before)
}

/** Splits `total` cents in proportion to `weights`; the shares always add up to `total`. */
export function allocateCents(total: number, weights: number[]): number[] {
  const weightSum = weights.reduce((a, b) => a + b, 0)
  if (weightSum <= 0) return weights.map(() => 0)
  let weightSoFar = 0
  let allocated = 0
  return weights.map((w) => {
    weightSoFar += w
    const share = roundHalfAway((total * weightSoFar) / weightSum) - allocated
    allocated += share
    return share
  })
}

/**
 * Formats a stored amount for display in the given ISO 4217 currency. Without a currency
 * (branding not loaded yet) it prints the bare number: no symbol beats a wrong one.
 */
export function formatMoneyIn(amount: string | number | null | undefined, currency?: string): string {
  const value = Number(amount || 0)
  const code = (currency || '').toUpperCase()
  // Rupees group as lakh and crore.
  const locale = code === 'INR' ? 'en-IN' : 'en-US'
  if (/^[A-Z]{3}$/.test(code)) {
    return new Intl.NumberFormat(locale, { style: 'currency', currency: code }).format(value)
  }
  return new Intl.NumberFormat(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(value)
}

/** The symbol formatMoneyIn prints for a currency, or '' when the currency is unknown. */
export function currencySymbolOf(currency?: string): string {
  const code = (currency || '').toUpperCase()
  if (!/^[A-Z]{3}$/.test(code)) return ''
  return new Intl.NumberFormat('en-US', { style: 'currency', currency: code })
    .formatToParts(0)
    .find(part => part.type === 'currency')?.value ?? ''
}
