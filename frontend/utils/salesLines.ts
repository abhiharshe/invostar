// Invoice and quotation lines built from catalog products.
import { fromCents, percentOfCents, toCents } from './money'

/** Rate for products without a tax category, the same default the POS cart charges. */
export const DEFAULT_TAX_RATE = 10

export interface CatalogVariant {
  inactive?: boolean
  id: string
  sku: string
  variant_name: string
  retail_price: string
  wholesale_price: string
}

export interface CatalogProduct {
  id: string
  name: string
  base_uom: string
  tax_rate?: string
  variants: CatalogVariant[]
  uom_conversions: {
    uom_id: string
    uom_code: string
    conversion_factor: string
    custom_price?: string
  }[]
}

export interface UnitOption {
  uom_id: string
  code: string
  factor: number
  price: number
}

export interface SalesLine {
  variant_id: string
  sku: string
  product_name: string
  uom_id: string
  uom_code: string
  uom_conversion_factor: number
  quantity: number
  unit_price: number
  discount_amount: number
  tax_rate_percent: number
  units: UnitOption[]
}

export function blankLine(): SalesLine {
  return {
    variant_id: '',
    sku: '',
    product_name: '',
    uom_id: '',
    uom_code: '',
    uom_conversion_factor: 1,
    quantity: 1,
    unit_price: 0,
    discount_amount: 0,
    tax_rate_percent: DEFAULT_TAX_RATE,
    units: [],
  }
}

export function variantLabel(product: CatalogProduct, variant: CatalogVariant): string {
  const name = variant.variant_name
  return !name || name === 'Default' || name === product.name ? product.name : `${product.name} - ${name}`
}

/**
 * Fills the line from a catalog variant: B2B price (wholesale, else retail), the product's tax rate
 * and its units. `uomIds` maps unit codes to ids, because the product only names its base unit.
 */
export function applyVariant(
  line: SalesLine,
  product: CatalogProduct,
  variant: CatalogVariant,
  uomIds: Record<string, string>,
): void {
  const basePrice = Number(variant.wholesale_price) || Number(variant.retail_price) || 0
  const base: UnitOption = { uom_id: uomIds[product.base_uom] ?? '', code: product.base_uom, factor: 1, price: basePrice }
  const packs = product.uom_conversions
    .filter(c => c.uom_code !== product.base_uom)
    .map((c): UnitOption => ({
      uom_id: c.uom_id,
      code: c.uom_code,
      factor: Number(c.conversion_factor),
      price: Number(c.custom_price) || fromCents(toCents(basePrice * Number(c.conversion_factor))),
    }))

  line.variant_id = variant.id
  line.sku = variant.sku
  line.product_name = variantLabel(product, variant)
  line.tax_rate_percent = product.tax_rate === undefined ? DEFAULT_TAX_RATE : Number(product.tax_rate)
  line.units = [base, ...packs]
  applyUnit(line, base.uom_id)
}

/** Switches the line's unit, taking that unit's price and conversion factor. */
export function applyUnit(line: SalesLine, uomId: string): void {
  const unit = line.units.find(u => u.uom_id === uomId)
  if (!unit) return
  line.uom_id = unit.uom_id
  line.uom_code = unit.code
  line.uom_conversion_factor = unit.factor
  line.unit_price = unit.price
}

export function lineAmounts(line: SalesLine): { tax: number; total: number } {
  const net = Math.max(0, toCents((line.quantity || 0) * (line.unit_price || 0)) - toCents(line.discount_amount || 0))
  const tax = percentOfCents(net, line.tax_rate_percent)
  return { tax: fromCents(tax), total: fromCents(net + tax) }
}

/** A saved invoice line as the API returns it (amounts arrive as strings). */
export interface SavedInvoiceLine {
  variant_id: string
  sku: string
  product_name: string
  uom_id: string
  uom_code: string
  uom_conversion_factor: string
  quantity: string
  unit_price: string
  discount_amount: string
  tax_amount: string
}

/**
 * Rebuilds an editable line from a saved one. The rate is not stored, so it is worked back from the
 * saved tax; the unit list holds only the saved unit until the user picks the product again.
 */
export function lineFromSaved(saved: SavedInvoiceLine): SalesLine {
  const quantity = Number(saved.quantity)
  const unitPrice = Number(saved.unit_price)
  const discount = Number(saved.discount_amount) || 0
  const net = toCents(quantity * unitPrice) - toCents(discount)
  const rate = net > 0 ? Math.round((toCents(Number(saved.tax_amount)) / net) * 10000) / 100 : DEFAULT_TAX_RATE
  const factor = Number(saved.uom_conversion_factor) || 1
  return {
    variant_id: saved.variant_id,
    sku: saved.sku,
    product_name: saved.product_name,
    uom_id: saved.uom_id,
    uom_code: saved.uom_code,
    uom_conversion_factor: factor,
    quantity,
    unit_price: unitPrice,
    discount_amount: discount,
    tax_rate_percent: rate,
    units: [{ uom_id: saved.uom_id, code: saved.uom_code, factor, price: unitPrice }],
  }
}
