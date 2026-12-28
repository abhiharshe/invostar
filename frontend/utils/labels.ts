// Barcode label printing: what to encode and how labels are laid out on paper.

export interface LabelItem {
  id: string
  name: string
  variant?: string
  sku: string
  barcode?: string
  price: string | number
  uom: string
  stock: string | number
}

/** 50 x 25 mm labels on A4: 4 across, 11 down, centred with no gaps. */
export const A4_COLUMNS = 4
export const A4_ROWS = 11
export const A4_PER_PAGE = A4_COLUMNS * A4_ROWS
export const MAX_LABELS = 1000

export function labelCode(item: LabelItem): string {
  return item.barcode || item.sku
}

/** EAN-13 only when the check digit is right; anything else prints as Code 128. */
export function barcodeFormat(code: string): 'EAN13' | 'CODE128' {
  if (!/^\d{13}$/.test(code)) return 'CODE128'
  const sum = [...code.slice(0, 12)].reduce((total, digit, i) => total + Number(digit) * (i % 2 ? 3 : 1), 0)
  return (10 - (sum % 10)) % 10 === Number(code[12]) ? 'EAN13' : 'CODE128'
}

/** A typed quantity as a whole number of labels, never negative. */
export function labelQuantity(value: string | number): number {
  const n = Math.floor(Number(value))
  return Number.isFinite(n) && n > 0 ? n : 0
}

export function expandLabels<T extends { id: string }>(items: T[], quantities: Record<string, string | number>): T[] {
  return items.flatMap((item) => Array<T>(labelQuantity(quantities[item.id] ?? 0)).fill(item))
}

/** Splits labels into pages. `skip` leaves that many used positions empty on the first page. */
export function paginateLabels<T>(labels: T[], perPage: number, skip = 0): (T | null)[][] {
  if (!labels.length) return []
  const cells: (T | null)[] = [...Array<null>(skip).fill(null), ...labels]
  return Array.from({ length: Math.ceil(cells.length / perPage) }, (_, page) =>
    cells.slice(page * perPage, (page + 1) * perPage),
  )
}
