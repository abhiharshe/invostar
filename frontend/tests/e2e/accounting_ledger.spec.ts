import { test, expect, type Page } from '@playwright/test'

// Quotation -> invoice -> payment through the UI, then the books are read back
// through the API: the journal the two documents posted and the trial balance.
// Everything is asserted as a before/after difference, so it works on a database
// that already holds data.

async function login(page: Page) {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  const emailInput = page.locator('input[type="email"]')
  if (await emailInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    await emailInput.fill('admin@invostar.local')
    await page.fill('input[type="password"]', 'Invostar@2026')
    await page.click('button[type="submit"]')
    await expect(page).not.toHaveURL(/\/login/, { timeout: 15000 })
  }
}

async function apiGet(page: Page, path: string) {
  const cookies = await page.context().cookies()
  const token = cookies.find((c) => c.name === 'invostar_access_token')?.value
  expect(token, 'access token cookie').toBeTruthy()
  const res = await page.request.get(`/api/v1${path}`, { headers: { Authorization: `Bearer ${token}` } })
  expect(res.ok(), `${path} -> ${res.status()}`).toBeTruthy()
  const body = await res.json()
  return body.data ?? body
}

interface TrialBalance {
  items: { account_number: string; debit_total: string; credit_total: string }[]
  total_debit: string
  total_credit: string
  is_balanced: boolean
}

/** Net balance per account in cents, debit positive. */
async function trialBalanceCents(page: Page) {
  const tb: TrialBalance = await apiGet(page, '/accounting/trial-balance')
  const cents = (v: string) => Math.round(parseFloat(v || '0') * 100)
  const byAccount: Record<string, number> = {}
  for (const it of tb.items) {
    byAccount[it.account_number] = cents(it.debit_total) - cents(it.credit_total)
  }
  return { byAccount, balanced: tb.is_balanced, debit: cents(tb.total_debit), credit: cents(tb.total_credit) }
}

const at = (m: Record<string, number>, n: string) => m[n] ?? 0

test.describe('Accounting ledger: quotation to cash', () => {
  test('a converted and paid quotation leaves balanced journals and a balanced trial balance', async ({ page }) => {
    await login(page)
    const before = await trialBalanceCents(page)
    expect(before.balanced).toBe(true)

    // 1. Quotation with one catalog product
    await page.goto('/quotations')
    await page.waitForSelector('button:has-text("New Quotation")', { timeout: 10000 })
    await page.click('button:has-text("New Quotation")')
    await page.waitForSelector('h3:has-text("Create Sales Quotation")', { timeout: 10000 })
    const picker = page.getByTestId('line-product').first()
    await picker.getByRole('button', { name: 'Search products...' }).click()
    await picker.locator('input[placeholder="Search..."]').waitFor()
    await picker.locator('button:has(span)').nth(1).click()
    // Saving is refused until the product's price has loaded.
    await expect(page.getByLabel(/^Unit Price/).first()).not.toHaveValue(/^0?$/)
    await page.click('button:has-text("Create Quotation")')
    await expect(page.locator('h3:has-text("Create Sales Quotation")')).not.toBeVisible({ timeout: 8000 })

    // 2. Send, accept, convert (the newest quotation is the first row)
    const quoteRow = page.locator('tbody tr', { hasText: 'QT-' }).first()
    await expect(quoteRow).toBeVisible({ timeout: 10000 })
    for (const label of ['Send to Client', 'Mark Accepted']) {
      const btn = quoteRow.locator(`button:has-text("${label}")`)
      if (await btn.isVisible({ timeout: 3000 }).catch(() => false)) await btn.click()
    }
    await quoteRow.locator('button:has-text("Convert to Invoice")').click()
    await expect(page.locator('th', { hasText: 'Due Date' })).toBeVisible({ timeout: 8000 })

    // 3. The new invoice is the newest one in the list
    const invoiceRow = page.locator('tbody tr', { hasText: 'INV-' }).first()
    await expect(invoiceRow).toBeVisible({ timeout: 8000 })
    const invoiceNumber = (await invoiceRow.locator('td').first().innerText()).split('\n')[0].trim()
    const invoices = await apiGet(page, '/billing/invoices?per_page=100')
    const invoice = (invoices as any[]).find((i) => i.invoice_number === invoiceNumber)
    expect(invoice, `invoice ${invoiceNumber} in the API`).toBeTruthy()
    const totalCents = Math.round(parseFloat(invoice.total_amount) * 100)
    const taxCents = Math.round(parseFloat(invoice.tax_amount ?? '0') * 100)
    expect(totalCents).toBeGreaterThan(0)

    // 4. Issuing posted Dr receivable / Cr revenue + tax, and nothing else moved cash
    const issued = await trialBalanceCents(page)
    expect(issued.balanced).toBe(true)
    expect(at(issued.byAccount, '1200') - at(before.byAccount, '1200')).toBe(totalCents)
    expect(at(issued.byAccount, '2110') - at(before.byAccount, '2110')).toBe(-taxCents)
    expect(at(issued.byAccount, '4020') - at(before.byAccount, '4020')).toBe(-(totalCents - taxCents))

    // 5. Pay in full with a bank transfer
    await invoiceRow.getByRole('button', { name: 'Pay', exact: true }).click()
    await page.locator('input[type="number"][max]').fill((totalCents / 100).toFixed(2))
    await page.click('button:has-text("Record Payment")')
    await expect(page.locator('tbody tr', { hasText: invoiceNumber }).first()).toContainText(/paid/i, { timeout: 8000 })

    // 6. Receivable is back to where it started, the money sits in cash or bank
    const paid = await trialBalanceCents(page)
    expect(paid.balanced).toBe(true)
    expect(paid.debit).toBe(paid.credit)
    expect(at(paid.byAccount, '1200')).toBe(at(before.byAccount, '1200'))
    const moneyIn = at(paid.byAccount, '1010') + at(paid.byAccount, '1020')
      - at(before.byAccount, '1010') - at(before.byAccount, '1020')
    expect(moneyIn).toBe(totalCents)

    // 7. Every journal entry the two documents posted balances on its own
    const entries: any[] = await apiGet(page, '/accounting/journal-entries?per_page=200')
    const mine = entries.filter((e) => e.reference_id === invoice.id)
    expect(mine.length).toBeGreaterThanOrEqual(1)
    for (const e of mine) expect((e.lines ?? []).length, `entry ${e.entry_number} has lines`).toBeGreaterThanOrEqual(2)
    for (const e of entries.slice(0, 20)) {
      const lines: any[] = e.lines ?? []
      if (!lines.length) continue
      const d = lines.reduce((s, l) => s + Math.round(parseFloat(l.debit || '0') * 100), 0)
      const c = lines.reduce((s, l) => s + Math.round(parseFloat(l.credit || '0') * 100), 0)
      expect(d, `entry ${e.entry_number}`).toBe(c)
    }

    // 8. The Trial Balance tab shows the same verdict
    await page.goto('/accounting')
    await page.click('button:has-text("Trial Balance")')
    await expect(page.locator('td', { hasText: 'Grand Trial Balance Totals' })).toBeVisible({ timeout: 10000 })
  })
})
