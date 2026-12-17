import { describe, it, expect } from 'vitest'
import { autoAllocate, openInvoices, type OpenInvoice } from '../../utils/allocation'

const inv = (id: string, due: string, balance: string, status = 'issued'): OpenInvoice =>
  ({ id, invoice_number: `INV-${id}`, due_date: due, balance_due: balance, status })

describe('payment allocation', () => {
  it('lists only invoices that can take money, oldest due first', () => {
    const list = openInvoices([
      inv('c', '2026-03-01', '50'),
      inv('a', '2026-01-01', '100'),
      inv('p', '2026-01-05', '0', 'paid'),
      inv('x', '2026-01-06', '10', 'cancelled'),
      inv('z', '2026-01-07', '0'),
      inv('b', '2026-02-01', '70.10', 'partially_paid'),
    ])
    expect(list.map(i => i.id)).toEqual(['a', 'b', 'c'])
  })

  it('pays oldest invoices in full and the remainder into the next', () => {
    const list = [inv('a', '2026-01-01', '100'), inv('b', '2026-02-01', '70.10'), inv('c', '2026-03-01', '50')]
    expect(autoAllocate(list, 15000)).toEqual({ shares: { a: 10000, b: 5000 }, leftover: 0 })
  })

  it('reports what is left when the receipt exceeds everything owed', () => {
    const list = [inv('a', '2026-01-01', '100.10')]
    expect(autoAllocate(list, 20000)).toEqual({ shares: { a: 10010 }, leftover: 9990 })
    expect(autoAllocate(list, 0)).toEqual({ shares: {}, leftover: 0 })
  })
})
