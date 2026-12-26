// Builds variant combinations (Colour x Size) from the options a user types.

export interface VariantOption {
  name: string
  /** Comma separated, as typed. */
  values: string
}

export interface Combination {
  /** "Red / M", in the order the options were entered. */
  name: string
  attributes: Record<string, string>
}

export function optionValues(text: string): string[] {
  const seen = new Map<string, string>()
  for (const raw of text.split(',')) {
    const value = raw.trim()
    if (value && !seen.has(value.toLowerCase())) seen.set(value.toLowerCase(), value)
  }
  return [...seen.values()]
}

export function buildCombinations(options: VariantOption[]): Combination[] {
  const used = options
    .map((o) => ({ name: o.name.trim(), values: optionValues(o.values) }))
    .filter((o) => o.name && o.values.length)
  if (!used.length) return []
  return used.reduce<Combination[]>(
    (combos, option) =>
      combos.flatMap((c) =>
        option.values.map((value) => ({
          name: c.name ? `${c.name} / ${value}` : value,
          attributes: { ...c.attributes, [option.name]: value },
        })),
      ),
    [{ name: '', attributes: {} }],
  )
}

/** The same combination however its options are ordered or capitalised. */
export function combinationKey(attributes: Record<string, unknown> | undefined): string {
  return Object.entries(attributes ?? {})
    .map(([k, v]) => `${k}=${v}`.toLowerCase())
    .sort()
    .join('|')
}

export function suggestSku(base: string, combination: Combination): string {
  const parts = Object.values(combination.attributes).map((v) => v.toUpperCase().replace(/[^\p{L}\p{N}]+/gu, ''))
  return [base, ...parts].filter(Boolean).join('-').slice(0, 100)
}
