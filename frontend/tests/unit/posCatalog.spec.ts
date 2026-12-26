import { describe, expect, it } from 'vitest'
import { findByCode, groupByProduct, toPosItems } from '~/utils/posCatalog'

const items = toPosItems([
  {
    id: 'tee', name: 'Tee', base_uom: 'PCS', tax_rate: '5',
    variants: [
      { id: 's', sku: 'TEE-S', variant_name: 'Small', retail_price: '24.00', barcodes: ['111', '112'] },
      { id: 'm', sku: 'TEE-M', variant_name: 'Medium', retail_price: '26.00', barcodes: ['222'] },
    ],
    uom_conversions: [{ uom_id: 'u-box', uom_code: 'BOX', conversion_factor: '6', custom_price: '130', barcode: '999' }],
  },
  { id: 'mug', name: 'Mug', base_uom: 'PCS', variants: [{ id: 'mug-1', sku: 'MUG', variant_name: 'Standard', retail_price: '8' }] },
])

describe('POS catalog', () => {
  it('makes one item per variant with only the units the product has', () => {
    expect(items.map((i) => i.name)).toEqual(['Tee - Small', 'Tee - Medium', 'Mug'])
    expect(items[0].packagingUnits.map((u) => u.code)).toEqual(['PCS', 'BOX'])
    expect(items[2].packagingUnits).toEqual([{ id: 'PCS', name: 'PCS', code: 'PCS', conversionFactor: 1, priceOverride: 8 }])
  })

  it('resolves any barcode of a variant, and the SKU', () => {
    expect(findByCode(items, '112')).toMatchObject({ item: { variantId: 's' } })
    expect(findByCode(items, '222')).toMatchObject({ item: { variantId: 'm' } })
    expect(findByCode(items, 'mug')).toMatchObject({ item: { variantId: 'mug-1' } })
  })

  it('never invents an item for an unknown code', () => {
    expect(findByCode(items, '8901234567890')).toBeNull()
  })

  it('does not guess a variant for a shared pack barcode', () => {
    expect(findByCode(items, '999')).toMatchObject({ choices: [{ variantId: 's' }, { variantId: 'm' }], uomCode: 'BOX' })
    expect(findByCode([items[0]], '999')).toMatchObject({ uomCode: 'BOX' })
  })

  it('makes one tile per product so that a variant has to be chosen', () => {
    const [tee, mug] = groupByProduct(items)
    expect(tee).toMatchObject({ name: 'Tee', minPrice: 24, maxPrice: 26 })
    expect(tee.variants.map((v) => v.variantName)).toEqual(['Small', 'Medium'])
    expect(mug.variants).toHaveLength(1)
  })

  it('leaves deactivated variants out', () => {
    const only = toPosItems([
      { id: 'p', name: 'P', variants: [{ id: 'on' }, { id: 'off', inactive: true }] },
    ])
    expect(only.map((i) => i.variantId)).toEqual(['on'])
  })
})
