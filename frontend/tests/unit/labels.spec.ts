import { describe, expect, it } from 'vitest'
import { barcodeFormat, expandLabels, labelQuantity, paginateLabels } from '../../utils/labels'

describe('barcode labels', () => {
  it('uses EAN-13 only for a 13 digit code with a right check digit', () => {
    expect(barcodeFormat('4006381333931')).toBe('EAN13')
    expect(barcodeFormat('4006381333932')).toBe('CODE128')
    expect(barcodeFormat('89898889789')).toBe('CODE128')
    expect(barcodeFormat('HPK360d-WHITE')).toBe('CODE128')
  })

  it('reads quantities as whole, non-negative numbers', () => {
    expect(['3', '2.9', '-1', '', 'x'].map(labelQuantity)).toEqual([3, 2, 0, 0, 0])
  })

  it('repeats each item by its own quantity', () => {
    const labels = expandLabels([{ id: 'a' }, { id: 'b' }, { id: 'c' }], { a: '2', b: '0', c: 1 })
    expect(labels.map((l) => l.id)).toEqual(['a', 'a', 'c'])
  })

  it('fills sheets after the used positions', () => {
    expect(paginateLabels([1, 2, 3], 2, 1)).toEqual([[null, 1], [2, 3]])
    expect(paginateLabels([1, 2, 3], 1)).toEqual([[1], [2], [3]])
    expect(paginateLabels([], 44, 5)).toEqual([])
  })
})
