// Splitting one customer receipt across their open invoices.
import { toCents } from './money'

export interface OpenInvoice {
  id: string
  invoice_number: string
  due_date: string
  balance_due: string
  status: string
}

/** Invoices that can still take a payment, oldest due date first (number breaks ties). */
export function openInvoices<T extends OpenInvoice>(all: T[]): T[] {
  return all
    .filter(i => i.status !== 'cancelled' && i.status !== 'paid' && toCents(Number(i.balance_due)) > 0)
    .sort((a, b) => a.due_date.localeCompare(b.due_date) || a.invoice_number.localeCompare(b.invoice_number))
}

/**
 * Pays the oldest invoices in full first and the remainder into the next one. Returns cents per
 * invoice id (only invoices that get something) and what is left over if the receipt exceeds
 * everything owed.
 */
export function autoAllocate(invoices: OpenInvoice[], receiptCents: number): { shares: Record<string, number>; leftover: number } {
  const shares: Record<string, number> = {}
  let left = Math.max(0, receiptCents)
  for (const inv of invoices) {
    if (left <= 0) break
    const take = Math.min(left, toCents(Number(inv.balance_due)))
    if (take > 0) {
      shares[inv.id] = take
      left -= take
    }
  }
  return { shares, leftover: left }
}
