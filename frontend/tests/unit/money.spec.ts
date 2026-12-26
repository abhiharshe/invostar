import { describe, it, expect } from 'vitest'
import { allocateCents, currencySymbolOf, formatMoneyIn, percentOfCents, proportionCents, roundMoney, sumCents, toCents } from '../../utils/money'
import { priceCart } from '../../utils/cartPricing'

describe('money', () => {
  it('rounds half away from zero like the backend', () => {
    expect(toCents(1.005)).toBe(101)
    expect(toCents(2.675)).toBe(268)
    expect(toCents(-1.005)).toBe(-101)
    expect(toCents(0.004)).toBe(0)
    expect(roundMoney(0.1 * 3)).toBe(0.3)
    expect(sumCents([0.1, 0.2])).toBe(30)
    expect(percentOfCents(1010, 15)).toBe(152)
  })

  it('splits partial refunds so they add up to what was charged', () => {
    const parts = [0, 1, 2].map(before => proportionCents(1000, before, 1, 3))
    expect(parts).toEqual([333, 334, 333])
  })

  it('allocates every cent', () => {
    expect(allocateCents(100, [1, 1, 1])).toEqual([33, 34, 33])
    expect(allocateCents(50, [0, 0])).toEqual([0, 0])
  })
})

describe('priceCart', () => {
  const line = (price: number, taxRate: number, quantity = 1, lineDiscount = 0) =>
    ({ price, taxRate, quantity, lineDiscount })

  it('taxes each line at its own rate, including zero', () => {
    const p = priceCart([line(100, 15), line(100, 0), line(100, 10)], 0, 0)
    expect(p.lines.map(l => l.taxCents)).toEqual([1500, 0, 1000])
    expect(p.totalCents).toBe(32500)
  })

  it('counts a line discount once', () => {
    const p = priceCart([line(50, 10, 2, 20)], 0, 0)
    expect(p).toMatchObject({ subtotalCents: 10000, discountCents: 2000, taxCents: 800, totalCents: 8800 })
  })

  it('spreads order discounts before tax and keeps lines equal to totals', () => {
    const p = priceCart([line(19.99, 15), line(3.49, 0, 3)], 10, 1.5)
    expect(p.subtotalCents - p.discountCents + p.taxCents).toBe(p.totalCents)
    expect(p.lines.reduce((a, l) => a + l.totalCents, 0)).toBe(p.totalCents)
    expect(p.lines.reduce((a, l) => a + l.discountCents, 0)).toBe(p.discountCents)
  })

  it('never discounts below zero', () => {
    const p = priceCart([line(5, 10, 1, 50)], 50, 100)
    expect(p).toMatchObject({ discountCents: 500, taxCents: 0, totalCents: 0 })
  })
})

describe('formatMoneyIn', () => {
  it('uses the symbol and grouping of the currency', () => {
    expect(formatMoneyIn('1234567.5', 'INR')).toBe('₹12,34,567.50')
    expect(formatMoneyIn(1234567.5, 'USD')).toBe('$1,234,567.50')
    expect(formatMoneyIn(10, 'eur')).toBe('€10.00')
    expect(formatMoneyIn(10, 'CAD')).toBe('CA$10.00')
  })

  it("follows the currency's own decimals", () => {
    expect(formatMoneyIn('1500.00', 'JPY')).toBe('¥1,500')
  })

  it('gives the symbol on its own for labels', () => {
    expect(currencySymbolOf('INR')).toBe('₹')
    expect(currencySymbolOf('CAD')).toBe('CA$')
    expect(currencySymbolOf('')).toBe('')
  })

  it('prints a bare number when the currency is unknown', () => {
    expect(formatMoneyIn('1234.5', '')).toBe('1,234.50')
    expect(formatMoneyIn(undefined)).toBe('0.00')
  })
})
