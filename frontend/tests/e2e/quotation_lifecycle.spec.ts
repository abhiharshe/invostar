import { test, expect, type Page } from '@playwright/test'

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

async function newQuotation(page: Page): Promise<string> {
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
  const row = page.locator('tbody tr', { hasText: 'QT-' }).first()
  await expect(row).toBeVisible({ timeout: 10000 })
  return (await row.locator('td').first().innerText()).trim()
}

const rowOf = (page: Page, number: string) => page.locator('tbody tr', { hasText: number }).first()

test.describe('Quotation lifecycle', () => {
  test('edit a quotation, preview it, reject and reopen it', async ({ page }) => {
    await login(page)
    const number = await newQuotation(page)

    // Edit: quantity 3 instead of 1 changes the total
    const before = await rowOf(page, number).locator('td').nth(3).innerText()
    await rowOf(page, number).getByTestId('edit-quotation').click()
    await page.waitForSelector(`h3:has-text("Edit Quotation ${number}")`, { timeout: 10000 })
    await expect(page.getByTestId('quote-customer').getByRole('button').first()).toBeDisabled()
    await page.locator('input[type="number"][step="any"]').first().fill('3')
    await page.click('button:has-text("Save Changes")')
    await expect(page.locator('h3:has-text("Edit Quotation")')).not.toBeVisible({ timeout: 8000 })
    await expect(rowOf(page, number).locator('td').nth(3)).not.toHaveText(before)

    // Preview shows the same number and total as the list
    const total = (await rowOf(page, number).locator('td').nth(3).innerText()).trim()
    await rowOf(page, number).getByTestId('print-quotation').click()
    const preview = page.getByTestId('quotation-preview')
    await expect(preview).toContainText(number)
    await expect(preview).toContainText(total)
    await page.getByRole('button', { name: 'Close', exact: true }).click()

    // Reject: it can no longer be edited or converted, and it can be reopened
    await rowOf(page, number).getByTestId('reject-quotation').click()
    await expect(rowOf(page, number)).toContainText('rejected')
    await expect(rowOf(page, number).getByTestId('edit-quotation')).toHaveCount(0)
    await expect(rowOf(page, number).locator('button:has-text("Convert to Invoice")')).toHaveCount(0)
    await rowOf(page, number).getByTestId('reopen-quotation').click()
    await expect(rowOf(page, number)).toContainText('draft')
    await expect(rowOf(page, number).getByTestId('edit-quotation')).toBeVisible()

    // Expire it, the same way
    await rowOf(page, number).getByTestId('expire-quotation').click()
    await expect(rowOf(page, number)).toContainText('expired')
  })

  test('a failed status change is shown, not hidden', async ({ page }) => {
    await login(page)
    const number = await newQuotation(page)
    // Another session accepts it behind this page's back: the stale Reject must be refused and say so
    await page.route('**/crm/quotations/*/status', route => route.fulfill({
      status: 409, contentType: 'application/json',
      body: JSON.stringify({ success: false, error: { code: 'INVALID_TRANSITION', message: 'A accepted quotation cannot become rejected' } }),
    }))
    await rowOf(page, number).getByTestId('reject-quotation').click()
    await expect(page.getByText('cannot become rejected')).toBeVisible()
    await expect(rowOf(page, number)).toContainText('draft')
  })
})
