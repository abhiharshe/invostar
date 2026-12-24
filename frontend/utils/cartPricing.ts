import { allocateCents, percentOfCents, toCents } from './money'

export interface PriceableLine {
  price: number
  quantity: number
  lineDiscount: number
  taxRate: number
}

export interface LineAmounts {
  grossCents: number
  /** The line's own discount, never more than the line is worth. */
  lineDiscountCents: number
  netCents: number
}

export function lineAmounts(line: PriceableLine): LineAmounts {
  const grossCents = toCents(line.price * line.quantity)
  const lineDiscountCents = Math.min(grossCents, Math.max(0, toCents(line.lineDiscount)))
  return { grossCents, lineDiscountCents, netCents: grossCents - lineDiscountCents }
}

export interface PricedLine {
  /** Line discount plus this line's share of the order-wide discount. */
  discountCents: number
  taxCents: number
  totalCents: number
}

export interface CartPricing {
  lines: PricedLine[]
  subtotalCents: number
  discountCents: number
  taxCents: number
  totalCents: number
}

/**
 * Prices a whole cart. Order-wide discounts (percentage and promotions) are spread over the
 * lines before tax, so each line is taxed at its own rate on what is actually charged and the
 * lines add up exactly to the order totals.
 */
export function priceCart(items: PriceableLine[], orderDiscountPercent: number, promotionAmount: number): CartPricing {
  const amounts = items.map(lineAmounts)
  const nets = amounts.map(a => a.netCents)
  const netSum = nets.reduce((a, b) => a + b, 0)
  const orderDiscount = Math.min(netSum, percentOfCents(netSum, orderDiscountPercent) + toCents(promotionAmount))
  const shares = allocateCents(orderDiscount, nets)

  const lines = items.map((item, i) => {
    const taxable = nets[i] - shares[i]
    const taxCents = percentOfCents(taxable, item.taxRate)
    return {
      discountCents: amounts[i].lineDiscountCents + shares[i],
      taxCents,
      totalCents: taxable + taxCents,
    }
  })

  const sum = (values: number[]) => values.reduce((a, b) => a + b, 0)
  return {
    lines,
    subtotalCents: sum(amounts.map(a => a.grossCents)),
    discountCents: sum(lines.map(l => l.discountCents)),
    taxCents: sum(lines.map(l => l.taxCents)),
    totalCents: sum(lines.map(l => l.totalCents)),
  }
}
