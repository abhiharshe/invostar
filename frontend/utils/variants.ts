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

export interface FilterableVariant {
  variant_name: string
  sku: string
  barcodes?: string[]
  attributes?: Record<string, string>
  stock_on_hand: string
  inactive: boolean
}

export interface VariantFilter {
  search: string
  /** 'all' | 'active' | 'inactive' */
  status: string
  /** 'all' | 'in' | 'out' */
  stock: string
  /** Option name to chosen value; an empty value means any. */
  attributes: Record<string, string>
}

export function filterVariants<T extends FilterableVariant>(variants: T[], filter: VariantFilter): T[] {
  const query = filter.search.trim().toLowerCase()
  return variants.filter((v) =>
    (!query || [v.variant_name, v.sku, ...(v.barcodes ?? [])].some((text) => text.toLowerCase().includes(query)))
    && (filter.status === 'all' || v.inactive === (filter.status === 'inactive'))
    && (filter.stock === 'all' || (Number(v.stock_on_hand) > 0) === (filter.stock === 'in'))
    && Object.entries(filter.attributes).every(([name, value]) => !value || v.attributes?.[name] === value),
  )
}

/** The option names these variants use, each with its values in first-seen order. */
export function variantAttributes(variants: FilterableVariant[]): Record<string, string[]> {
  const found: Record<string, string[]> = {}
  for (const variant of variants) {
    for (const [name, value] of Object.entries(variant.attributes ?? {})) {
      const values = (found[name] ??= [])
      if (!values.includes(value)) values.push(value)
    }
  }
  return found
}
