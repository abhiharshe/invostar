// Turns catalog API products into POS tiles (one per variant) and resolves scanned codes.
import type { PackagingUnitOption } from '~/stores/posCart'

export interface PosSourceProduct {
  id: string
  name: string
  product_type?: string
  category_name?: string
  base_uom?: string
  /** Percent; absent when the product has no tax category. */
  tax_rate?: string | number | null
  variants?: {
    id: string
    sku?: string
    variant_name?: string
    retail_price?: string | number
    stock_on_hand?: string | number
    barcodes?: string[]
    inactive?: boolean
  }[]
  uom_conversions?: {
    uom_id: string
    uom_code: string
    uom_name?: string
    conversion_factor: string | number
    custom_price?: string | number | null
    barcode?: string
  }[]
}

export interface POSProductItem {
  variantId: string
  productId: string
  sku: string
  /** Product and variant together, as printed on the ticket. */
  name: string
  productName: string
  /** Empty for a product without options. */
  variantName: string
  productType?: string
  category: string
  /** The first barcode, shown and searched on the tile. */
  barcode: string
  /** Every barcode of this variant in its base unit. */
  barcodes: string[]
  basePrice: number
  stock: number
  packagingUnits: (PackagingUnitOption & { barcode?: string })[]
  taxRate?: number
}

export function toPosItems(products: PosSourceProduct[]): POSProductItem[] {
  return products.flatMap((p) =>
    (p.variants ?? []).filter((v) => !v.inactive).map((v) => {
      const price = Number(v.retail_price || 0)
      const base = p.base_uom || 'PCS'
      const packs = (p.uom_conversions ?? []).map((u) => ({
        id: u.uom_id,
        name: u.uom_name || u.uom_code,
        code: u.uom_code,
        conversionFactor: Number(u.conversion_factor),
        priceOverride: u.custom_price ? Number(u.custom_price) : undefined,
        barcode: u.barcode || undefined,
      }))
      return {
        variantId: v.id,
        productId: p.id,
        sku: v.sku || '',
        name: v.variant_name && v.variant_name !== 'Standard' ? `${p.name} - ${v.variant_name}` : p.name,
        productName: p.name,
        variantName: v.variant_name && v.variant_name !== 'Standard' ? v.variant_name : '',
        productType: p.product_type || 'standard',
        category: (p.category_name || 'general').toLowerCase(),
        barcode: v.barcodes?.[0] ?? '',
        barcodes: v.barcodes ?? [],
        basePrice: price,
        stock: Number(v.stock_on_hand || 0),
        // Only units the product really has: the base unit and its configured packs.
        packagingUnits: [{ id: base, name: base, code: base, conversionFactor: 1, priceOverride: price }, ...packs],
        taxRate: p.tax_rate == null ? undefined : Number(p.tax_rate),
      }
    }),
  )
}

export interface ProductTile {
  productId: string
  name: string
  category: string
  /** More than one means the cashier has to choose before anything is added. */
  variants: POSProductItem[]
  stock: number
  minPrice: number
  maxPrice: number
}

/** One tile per product, in catalog order. */
export function groupByProduct(items: POSProductItem[]): ProductTile[] {
  const tiles = new Map<string, ProductTile>()
  for (const item of items) {
    const tile = tiles.get(item.productId)
    if (!tile) {
      tiles.set(item.productId, {
        productId: item.productId,
        name: item.productName,
        category: item.category,
        variants: [item],
        stock: item.stock,
        minPrice: item.basePrice,
        maxPrice: item.basePrice,
      })
      continue
    }
    tile.variants.push(item)
    tile.stock += item.stock
    tile.minPrice = Math.min(tile.minPrice, item.basePrice)
    tile.maxPrice = Math.max(tile.maxPrice, item.basePrice)
  }
  return [...tiles.values()]
}

export interface CodeMatch {
  item: POSProductItem
  uomCode?: string
}

export interface CodeChoice {
  choices: POSProductItem[]
  uomCode: string
}

/**
 * The variant a scanned or typed code stands for: its barcode, a pack barcode or its SKU (which
 * printed labels use when there is no barcode). A pack barcode shared by several variants returns
 * them as choices, so that the cashier picks instead of the till guessing.
 */
export function findByCode(items: POSProductItem[], code: string): CodeMatch | CodeChoice | null {
  const unit = items.find((i) => i.barcodes.includes(code))
  if (unit) return { item: unit }

  const packs = items.flatMap((item) =>
    item.packagingUnits.filter((u) => u.barcode === code).map((u) => ({ item, uomCode: u.code })),
  )
  if (packs.length > 1) return { choices: packs.map((p) => p.item), uomCode: packs[0].uomCode }
  if (packs.length === 1) return packs[0]

  const bySku = items.find((i) => i.sku.toLowerCase() === code.toLowerCase())
  return bySku ? { item: bySku } : null
}
