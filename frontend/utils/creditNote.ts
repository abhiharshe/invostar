// Credit note maths in integer cents. It mirrors the backend (billing.splitCreditSettlement and
// the line rounding in CreateCreditNote); the server stays the authority and re-checks everything.
import { fromCents, proportionCents, toCents } from '~/utils/money'

export type SettlementMode = 'allocate' | 'store_credit' | 'refund'
export type InventoryAction = 'restock' | 'quarantine_damaged' | 'write_off'

export interface CreditableLine {
  quantity: number | string
  unit_price: number | string
  discount_amount: number | string
  tax_amount: number | string
  credited_quantity?: number | string
}

export interface CreditLineAmounts {
  /** Net price per returned unit, to 4 places: unit_price * quantity rounds to net cents. */
  unitPrice: number
  netCents: number
  taxCents: number
  totalCents: number
}

/** How much of a line can still be returned. */
export function remainingQuantity(line: CreditableLine): number {
  return Math.max(0, Number(line.quantity) - Number(line.credited_quantity || 0))
}

/**
 * The value of returning `qty` units of a line: its discounted net price and tax, pro rata, with
 * cumulative rounding so several partial returns add up to exactly the line.
 */
export function creditLineAmounts(line: CreditableLine, qty: number): CreditLineAmounts {
  const sold = Number(line.quantity)
  if (!(qty > 0) || !(sold > 0)) return { unitPrice: 0, netCents: 0, taxCents: 0, totalCents: 0 }
  const before = Number(line.credited_quantity || 0)
  const grossNet = toCents(sold * Number(line.unit_price)) - toCents(Number(line.discount_amount || 0))
  const netCents = proportionCents(grossNet, before, qty, sold)
  const taxCents = proportionCents(toCents(Number(line.tax_amount || 0)), before, qty, sold)
  return {
    unitPrice: Math.round((fromCents(netCents) / qty) * 10000) / 10000,
    netCents,
    taxCents,
    totalCents: netCents + taxCents,
  }
}

export interface SettlementSplit {
  allocatedCents: number
  refundCents: number
  storeCreditCents: number
}

/**
 * Splits a credit between the invoice balance, a cash/bank refund and store credit. The invoice
 * balance is always reduced first, so a refund or store credit only covers money already paid.
 * `store_credit` leaves the invoice untouched and holds the whole amount for the customer.
 */
export function splitSettlement(mode: SettlementMode, totalCents: number, balanceDueCents: number): SettlementSplit {
  if (mode === 'store_credit') return { allocatedCents: 0, refundCents: 0, storeCreditCents: totalCents }
  const allocatedCents = Math.min(totalCents, Math.max(balanceDueCents, 0))
  const rest = totalCents - allocatedCents
  return mode === 'refund'
    ? { allocatedCents, refundCents: rest, storeCreditCents: 0 }
    : { allocatedCents, refundCents: 0, storeCreditCents: rest }
}
