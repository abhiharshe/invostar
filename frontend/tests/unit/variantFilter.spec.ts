import { describe, expect, it } from 'vitest'
import { filterVariants, variantAttributes } from '../../utils/variants'

const variants = [
  { variant_name: 'White', sku: 'KB-WHITE', barcodes: ['111'], attributes: { Colour: 'White' }, stock_on_hand: '5', inactive: false },
  { variant_name: 'Black', sku: 'KB-BLACK', attributes: { Colour: 'Black' }, stock_on_hand: '0', inactive: true },
]
const all = { search: '', status: 'all', stock: 'all', attributes: {} }
const skus = (filter: Partial<typeof all>) => filterVariants(variants, { ...all, ...filter }).map((v) => v.sku)

describe('filterVariants', () => {
  it('searches name, SKU and barcode', () => {
    expect(skus({ search: 'whi' })).toEqual(['KB-WHITE'])
    expect(skus({ search: '111' })).toEqual(['KB-WHITE'])
    expect(skus({ search: 'kb-' })).toHaveLength(2)
  })

  it('combines status, stock and option filters', () => {
    expect(skus({ status: 'inactive' })).toEqual(['KB-BLACK'])
    expect(skus({ stock: 'in' })).toEqual(['KB-WHITE'])
    expect(skus({ attributes: { Colour: 'Black' } })).toEqual(['KB-BLACK'])
    expect(skus({ attributes: { Colour: 'Black' }, stock: 'in' })).toEqual([])
    expect(skus({ attributes: { Colour: '' } })).toHaveLength(2)
  })

  it('lists the options in use', () => {
    expect(variantAttributes(variants)).toEqual({ Colour: ['White', 'Black'] })
  })
})
