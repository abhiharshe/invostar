import { describe, it, expect } from 'vitest'
import { applyUnit, applyVariant, blankLine, lineAmounts, lineFromSaved, type CatalogProduct } from '../../utils/salesLines'

const product: CatalogProduct = {
  id: 'p1',
  name: 'Cola',
  base_uom: 'PCS',
  variants: [{ id: 'v1', sku: 'COLA-1', variant_name: 'Default', retail_price: '3', wholesale_price: '2.5' }],
  uom_conversions: [{ uom_id: 'box-id', uom_code: 'BOX', conversion_factor: '24' }],
}

describe('sales lines', () => {
  it('fills a line with the wholesale price, base unit and default tax', () => {
    const line = blankLine()
    applyVariant(line, product, product.variants[0]!, { PCS: 'pcs-id' })
    expect(line).toMatchObject({
      variant_id: 'v1', sku: 'COLA-1', product_name: 'Cola', uom_id: 'pcs-id',
      uom_conversion_factor: 1, unit_price: 2.5, tax_rate_percent: 10,
    })
  })

  it('reprices and converts when a pack unit is chosen', () => {
    const line = blankLine()
    applyVariant(line, product, product.variants[0]!, { PCS: 'pcs-id' })
    applyUnit(line, 'box-id')
    expect(line).toMatchObject({ uom_id: 'box-id', uom_code: 'BOX', uom_conversion_factor: 24, unit_price: 60 })
  })

  it('keeps a zero tax rate', () => {
    const line = blankLine()
    applyVariant(line, { ...product, tax_rate: '0' }, product.variants[0]!, {})
    line.quantity = 4
    expect(lineAmounts(line)).toEqual({ tax: 0, total: 10 })
  })

  it('taxes the discounted amount and rounds to cents', () => {
    const line = { ...blankLine(), quantity: 3, unit_price: 0.35, discount_amount: 0.05 }
    expect(lineAmounts(line)).toEqual({ tax: 0.1, total: 1.1 })
  })

  it('rebuilds an editable line from a saved one, working the tax rate back', () => {
    const line = lineFromSaved({
      variant_id: 'v1', sku: 'COLA-1', product_name: 'Cola', uom_id: 'pcs-id', uom_code: 'PCS',
      uom_conversion_factor: '1.0000', quantity: '3.0000', unit_price: '60.0000',
      discount_amount: '10.00', tax_amount: '8.50',
    })
    expect(line).toMatchObject({ variant_id: 'v1', quantity: 3, unit_price: 60, discount_amount: 10, tax_rate_percent: 5 })
    expect(lineAmounts(line)).toEqual({ tax: 8.5, total: 178.5 })
    expect(line.units).toHaveLength(1)
  })
})
