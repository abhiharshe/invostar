import { describe, expect, it } from 'vitest'
import { creditLineAmounts, remainingQuantity, splitSettlement } from '~/utils/creditNote'

const line = { quantity: 5, unit_price: 50, discount_amount: 25, tax_amount: 11.25 }

describe('remainingQuantity', () => {
  it('subtracts what was already credited', () => {
    expect(remainingQuantity({ ...line, credited_quantity: 2 })).toBe(3)
    expect(remainingQuantity({ ...line, credited_quantity: '5' })).toBe(0)
    expect(remainingQuantity(line)).toBe(5)
  })
})

describe('creditLineAmounts', () => {
  it('takes the discounted net and tax pro rata', () => {
    // 5 x 50 - 25 = 225 net, 11.25 tax; 2 of 5 units = 90 net, 4.50 tax
    const a = creditLineAmounts(line, 2)
    expect(a.netCents).toBe(9000)
    expect(a.taxCents).toBe(450)
    expect(a.totalCents).toBe(9450)
    expect(a.unitPrice).toBe(45)
  })

  it('adds up to the whole line over several partial returns', () => {
    const l = { quantity: 3, unit_price: 10, discount_amount: 0, tax_amount: 1 }
    const first = creditLineAmounts(l, 1)
    const second = creditLineAmounts({ ...l, credited_quantity: 1 }, 1)
    const third = creditLineAmounts({ ...l, credited_quantity: 2 }, 1)
    expect(first.totalCents + second.totalCents + third.totalCents).toBe(3100)
  })

  it('is zero for no quantity', () => {
    expect(creditLineAmounts(line, 0).totalCents).toBe(0)
  })
})

describe('splitSettlement', () => {
  it('allocates up to the balance and keeps the rest as store credit', () => {
    expect(splitSettlement('allocate', 5000, 10000)).toEqual({ allocatedCents: 5000, refundCents: 0, storeCreditCents: 0 })
    expect(splitSettlement('allocate', 15000, 10000)).toEqual({ allocatedCents: 10000, refundCents: 0, storeCreditCents: 5000 })
  })
  it('refunds only what the balance does not absorb', () => {
    expect(splitSettlement('refund', 15000, 10000)).toEqual({ allocatedCents: 10000, refundCents: 5000, storeCreditCents: 0 })
    expect(splitSettlement('refund', 5000, 0)).toEqual({ allocatedCents: 0, refundCents: 5000, storeCreditCents: 0 })
  })
  it('store credit never touches the invoice', () => {
    expect(splitSettlement('store_credit', 5000, 10000)).toEqual({ allocatedCents: 0, refundCents: 0, storeCreditCents: 5000 })
  })
})
