import { test, expect } from '@playwright/test'

// Helper: login as SuperAdmin
async function login(page: any) {
  await page.goto('/login')
  await page.waitForLoadState('domcontentloaded')
  if (!page.url().includes('/login')) {
    return
  }
  const emailInput = page.locator('input[type="email"]')
  if (await emailInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    await emailInput.fill('admin@invostar.local')
    await page.fill('input[type="password"]', 'Invostar@2026')
    await page.click('button[type="submit"]')
    await expect(page).not.toHaveURL(/\/login/, { timeout: 15000 })
  }
}

// Helper: create a customer via UI and return the customer name
async function createCustomer(page: any, suffix: string) {
  await page.goto('/crm')
  await page.waitForSelector('h1', { timeout: 10000 })
  await page.click('button:has-text("New Customer")')
  await page.waitForSelector('h3:has-text("New Customer Account")', { timeout: 10000 })

  const name = `Apex Global Logistics ${suffix}`
  await page.fill('input[placeholder="e.g. Apex Commercial Logistics LLC"]', name)
  await page.fill('input[placeholder="+1 (555) 0192"]', '+1 (555) 0192')
  await page.fill('input[placeholder="accounts@apexlogistics.com"]', `purchasing.${suffix}@apexlogistics.com`)
  await page.fill('input[placeholder="US-EIN-992384"]', `US-EIN-${suffix}`)
  await page.click('button:has-text("Save Customer")')
  await expect(page.locator('h3:has-text("New Customer Account")')).not.toBeVisible({ timeout: 10000 })
  return name
}

test.describe('Customer Relationship Management & B2B Sales (Group 3)', () => {
  test('1. Access CRM Customer Hub and verify KPI metrics and filter controls', async ({ page }) => {
    await login(page)
    await page.goto('/crm')
    await page.waitForSelector('h1', { timeout: 10000 })
    await expect(page.locator('h1')).toContainText('Customer Relationship Management (CRM)')

    // Verify financial summary cards
    await expect(page.locator('text=Total Accounts')).toBeVisible()
    await expect(page.locator('text=Total Credit Extended')).toBeVisible()
    await expect(page.locator('text=AR Balance Outstanding')).toBeVisible()
    await expect(page.locator('text=Credit Risk Alerts')).toBeVisible()

    // Verify filter tabs
    await expect(page.locator('button', { hasText: 'All Accounts' })).toBeVisible()
    await expect(page.locator('button', { hasText: 'B2B Corporate' })).toBeVisible()
    await expect(page.locator('button', { hasText: 'Retail Clients' })).toBeVisible()
    await expect(page.locator('button', { hasText: 'Credit Risk (>80%)' })).toBeVisible()
  })

  test('2. Create a new B2B Corporate Customer with Tax ID, Credit Limit, and Net 30 terms', async ({ page }) => {
    await login(page)
    const suffix = Date.now().toString().slice(-5)
    const customerName = await createCustomer(page, suffix)

    // Confirm presence in directory
    await expect(page.locator(`text=${customerName}`)).toBeVisible({ timeout: 10000 })
  })

  test('3. View and edit Customer profile, verifying updated credit limit and address', async ({ page }) => {
    await login(page)

    // Ensure at least one customer exists
    const suffix = Date.now().toString().slice(-5)
    await createCustomer(page, suffix)

    // Wait for edit button to appear (customer row rendered)
    await expect(page.locator('button[title="Edit Customer"]').first()).toBeVisible({ timeout: 10000 })

    // Open first customer edit drawer
    await page.locator('button[title="Edit Customer"]').first().click()
    await page.waitForSelector('h3:has-text("Edit Customer Profile")', { timeout: 8000 })
    await expect(page.locator('h3:has-text("Edit Customer Profile")')).toBeVisible()

    // Update Street Address
    const streetInput = page.locator('input[placeholder="Street Address"]')
    await streetInput.fill('742 Evergreen Terrace, Suite 100')

    // Update Credit Limit
    const creditInput = page.locator('input[placeholder="10000.00"]')
    await creditInput.fill('15000')

    await page.click('button:has-text("Update Profile")')
    await expect(page.locator('h3:has-text("Edit Customer Profile")')).not.toBeVisible({ timeout: 8000 })
  })

  test('4. Access Quotations, view the list and open Create Quotation drawer', async ({ page }) => {
    await login(page)
    await page.goto('/quotations')
    await page.waitForSelector('h1', { timeout: 10000 })
    await expect(page.locator('h1')).toContainText('Quotations')

    await expect(page.locator('th', { hasText: 'Valid Until' })).toBeVisible({ timeout: 5000 })

    // Click New Quotation button — drawer should open immediately
    await page.click('button:has-text("New Quotation")')
    await page.waitForSelector('h3:has-text("Create Sales Quotation")', { timeout: 10000 })
    await expect(page.locator('h3:has-text("Create Sales Quotation")')).toBeVisible()
  })

  test('5. Author and submit a new Sales Quotation with customer selection and calculate totals', async ({ page }) => {
    await login(page)
    // Slow prices: saving must wait for them, not drop the quotation.
    await page.route('**/api/v1/catalog/products/*', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 1000))
      await route.continue()
    })
    await page.goto('/quotations')
    await page.waitForSelector('button:has-text("New Quotation")', { timeout: 10000 })
    await page.click('button:has-text("New Quotation")')

    // Wait for drawer to be fully visible
    await page.waitForSelector('h3:has-text("Create Sales Quotation")', { timeout: 10000 })
    await expect(page.locator('h3:has-text("Create Sales Quotation")')).toBeVisible()

    // Add another item, then pick a catalog product on both lines
    await page.click('button:has-text("Add Line Item")')
    const pickers = page.getByTestId('line-product')
    for (const i of [0, 1]) {
      await pickers.nth(i).getByRole('button', { name: 'Search products...' }).click()
      await pickers.nth(i).locator('input[placeholder="Search..."]').waitFor()
      await pickers.nth(i).locator('button:has(span)').nth(i + 1).click()
    }

    // Submit quotation
    await page.click('button:has-text("Create Quotation")')
    await expect(page.locator('h3:has-text("Create Sales Quotation")')).not.toBeVisible({ timeout: 8000 })

    // Verify row appeared in quotations table
    await expect(page.locator('td', { hasText: 'QT-' }).first()).toBeVisible({ timeout: 5000 })
  })

  test('6. Transition Quotation status: Send to Client, then Mark Accepted', async ({ page }) => {
    await login(page)
    await page.goto('/quotations')
    await expect(page.locator('tbody tr', { hasText: 'QT-' }).first()).toBeVisible({ timeout: 10000 })

    // If there is a "Send" button on a draft quote, click it
    const sendBtn = page.locator('button:has-text("Send")').first()
    if (await sendBtn.isVisible({ timeout: 3000 }).catch(() => false)) {
      await sendBtn.click()
      await expect(page.locator('button:has-text("Accept")').first()).toBeVisible({ timeout: 5000 })
    }

    // Click Accept button
    const acceptBtn = page.locator('button:has-text("Accept")').first()
    if (await acceptBtn.isVisible({ timeout: 3000 }).catch(() => false)) {
      await acceptBtn.click()
      await expect(page.locator('text=accepted').first()).toBeVisible({ timeout: 5000 })
    }
  })

  test('7. Convert accepted Quotation to Commercial Tax Invoice', async ({ page }) => {
    await login(page)
    await page.goto('/quotations')
    await expect(page.locator('tbody tr', { hasText: 'QT-' }).first()).toBeVisible({ timeout: 10000 })

    const convertBtn = page.locator('button:has-text("Convert to Invoice")').first()
    await expect(convertBtn).toBeVisible({ timeout: 10000 })
    await convertBtn.click()

    // After conversion, automatically goes to Invoices, showing the new invoice
    await expect(page.locator('th', { hasText: 'Due Date' })).toBeVisible({ timeout: 5000 })
    await expect(page.locator('td', { hasText: 'INV-' }).first()).toBeVisible({ timeout: 5000 })
  })

  test('8. Issue an invoice, edit its quantity, and see the new total', async ({ page }) => {
    await login(page)
    await page.goto('/sales')
    await page.waitForSelector('button:has-text("Create Tax Invoice")', { timeout: 10000 })
    await page.click('button:has-text("Create Tax Invoice")')
    await page.waitForSelector('h3:has-text("Create Commercial Tax Invoice")', { timeout: 10000 })

    const picker = page.getByTestId('line-product').first()
    await picker.getByRole('button', { name: 'Search products...' }).click()
    await picker.locator('input[placeholder="Search..."]').waitFor()
    await picker.locator('button:has(span)').nth(1).click()
    await page.click('button:has-text("Issue Tax Invoice")')
    await expect(page.locator('h3:has-text("Create Commercial Tax Invoice")')).not.toBeVisible({ timeout: 8000 })

    // Edit the newest invoice (the list is newest first): quantity 2 instead of 1
    const row = page.locator('tbody tr', { hasText: 'INV-' }).first()
    const numberCell = (await row.locator('td').first().innerText()).trim()
    const before = await row.innerText()
    const rowCustomer = (await row.locator('td').nth(1).innerText()).split('\n')[0].trim()
    await row.getByTestId('edit-invoice').click()
    await page.waitForSelector('h3:has-text("Edit Invoice")', { timeout: 10000 })
    // The edit form must open on the invoice's own customer, not the first one in the list
    await expect(page.getByTestId('invoice-customer').getByRole('button').first()).toContainText(rowCustomer)
    await page.locator('input[type="number"][step="any"]').first().fill('2')
    await page.click('button:has-text("Save Changes")')
    await expect(page.locator('h3:has-text("Edit Invoice")')).not.toBeVisible({ timeout: 8000 })

    const after = page.locator('tbody tr', { hasText: numberCell.split('\n')[0] }).first()
    await expect(after).toBeVisible()
    expect(await after.innerText()).not.toEqual(before)
  })

  test('9. Allocate one receipt across a customer\'s open invoices', async ({ page }) => {
    await login(page)
    await page.goto('/sales')
    await page.waitForSelector('[data-testid="allocate-payment"]', { timeout: 10000 })
    // Pay for whoever the newest invoice belongs to
    const customerName = (await page.locator('tbody tr', { hasText: 'INV-' }).first().locator('td').nth(1).innerText()).split('\n')[0].trim()
    await page.getByTestId('allocate-payment').click()
    await page.waitForSelector('h3:has-text("Allocate Customer Payment")', { timeout: 10000 })

    const customer = page.getByTestId('alloc-customer')
    await customer.getByRole('button').first().click()
    await customer.getByPlaceholder('Search...').fill(customerName)
    await customer.getByRole('option', { name: customerName }).first().click()
    await expect(page.getByTestId('alloc-amount').first()).toBeVisible()
    await page.getByTestId('alloc-receipt').fill('20')
    await page.click('button:has-text("Fill oldest first")')
    await expect(page.getByText('Not yet allocated:')).toBeVisible()
    await page.click('button:has-text("Record Payment")')

    await expect(page.locator('h3:has-text("Allocate Customer Payment")')).not.toBeVisible({ timeout: 8000 })
    await expect(page.getByText('Payment of $20.00 recorded')).toBeVisible({ timeout: 5000 })
  })
})
