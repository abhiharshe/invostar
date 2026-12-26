import { describe, expect, it } from 'vitest'
import { isActive, isLapsed } from '../../utils/quotations'

const now = new Date(2026, 11, 26)
const q = (status: string, valid_until: string) => ({ status, valid_until })

describe('quotation validity', () => {
  it('lapses the day after the valid-until date, unless accepted', () => {
    expect(isLapsed(q('sent', '2026-12-26'), now)).toBe(false)
    expect(isLapsed(q('sent', '2026-12-25'), now)).toBe(true)
    expect(isLapsed(q('accepted', '2026-12-25'), now)).toBe(false)
  })

  it('counts only open quotations as active', () => {
    const all = ['draft', 'sent', 'accepted', 'rejected', 'expired', 'converted'].map((s) => q(s, '2027-01-01'))
    expect(all.filter((x) => isActive(x, now))).toHaveLength(3)
    expect(isActive(q('draft', '2026-01-01'), now)).toBe(false)
  })
})
