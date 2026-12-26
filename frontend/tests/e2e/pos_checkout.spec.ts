import { test, expect } from '@playwright/test'

// Helper: login as SuperAdmin
async function login(page: any) {
  await page.goto('/login')
  // Wait for hydration: typing before it finishes is wiped when the page hydrates.
  await page.waitForLoadState('networkidle')
  if (!page.url().includes('/login')) {
    return
  }
  const emailInput = page.locator('input[type="email"]')
  if (await emailInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    await emailInput.fill('admin@invostar.local')
    await expect(emailInput).toHaveValue('admin@invostar.local')
    await page.fill('input[type="password"]', 'Invostar@2026')
    await page.click('button[type="submit"]')
    await expect(page).not.toHaveURL(/\/login/, { timeout: 15000 })
  }
}

// Helper: open /pos and make sure a real cashier shift exists (opens one if the server has none)
async function openPos(page: any) {
  const active = page.waitForResponse((r: any) => r.url().includes('/api/v1/pos/sessions/active'), { timeout: 15000 })
  await page.goto('/pos')
  await page.waitForLoadState('domcontentloaded')
  const res = await active
  if (res.status() === 404) {
    await expect(page.getByText('Open Cashier Shift')).toBeVisible({ timeout: 10000 })
    const openBtn = page.getByRole('button', { name: 'Open Shift' })
    await expect(openBtn).toBeEnabled({ timeout: 10000 })
    await openBtn.click()
    await expect(page.getByText('Open Cashier Shift')).not.toBeVisible({ timeout: 10000 })
  }
}

// Tiles that go straight to the ticket: a product with several variants opens a picker instead (test 7).
const singleVariantTiles = (page: any) =>
  page.locator('div.grid button[type="button"]').filter({ hasNotText: /\d+ variants/ })

test.describe('POS High-Speed Checkout, Discounts, Cart Parking & Receipts (E2E)', () => {
  test.beforeEach(async ({ page }) => {
    await login(page)
  })

  test('1. POS Terminal Layout & Operational Controls', async ({ page }) => {
    await openPos(page)

    // Top register header verification
    await expect(page.locator('header')).toBeVisible()
    await expect(page.locator('text=INVOSTAR POS')).toBeVisible()
    await expect(page.locator('text=Downtown Flagship Store')).toBeVisible()

    // Engine status pill (Online Engine)
    await expect(page.locator('text=Online Engine')).toBeVisible()

    // Search bar with [F1] shortcut indicator
    const searchInput = page.locator('input[placeholder*="Scan barcode"]')
    await expect(searchInput).toBeVisible()

    // Cart Ticket is initially empty
    await expect(page.locator('text=Ticket is empty')).toBeVisible()

    // Quick Action Buttons
    await expect(page.locator('button:has-text("Disc [F4]")')).toBeVisible()
    await expect(page.locator('button:has-text("Hold [F8]")')).toBeVisible()
    await expect(page.locator('button:has-text("PAY [F9]")')).toBeVisible()
  })

  test('2. Cart Line Management: Add product, increment quantity, update subtotal', async ({ page }) => {
    await openPos(page)

    // Wait for catalog grid items to appear
    const productTiles = singleVariantTiles(page)
    await expect(productTiles.first()).toBeVisible({ timeout: 10000 })

    // Click first product to add to cart
    await productTiles.first().click()

    // Ticket is no longer empty; line item appears
    await expect(page.locator('text=Ticket is empty')).not.toBeVisible()

    // Quantity stepper
    const qtyInput = page.locator('input[type="number"][min="1"]').first()
    await expect(qtyInput).toHaveValue('1')

    // Click increment (+) button
    const plusBtn = qtyInput.locator('..').locator('button:has(i.ri-add-line)') // the stepper's own + button
    await plusBtn.click()
    await expect(qtyInput).toHaveValue('2')

    // Check Subtotal & Total Due banners are non-zero
    const totalDue = page.locator('span.font-mono:has-text("$")')
    await expect(totalDue.first()).toBeVisible()
  })

  test('3. Promotion & Discount Evaluation via [F4] Modal', async ({ page }) => {
    await openPos(page)

    // Add item to cart
    const productTiles = singleVariantTiles(page)
    await expect(productTiles.first()).toBeVisible({ timeout: 10000 })
    await productTiles.first().click()

    // Open Discount Modal [F4]
    const discBtn = page.locator('button:has-text("Disc [F4]")')
    await discBtn.click()

    // Verify modal header
    await expect(page.locator('text=Apply Discount / Coupon [F4]')).toBeVisible()

    // Apply 10% Quick Percent Discount
    const tenPctBtn = page.locator('button:has-text("10%")')
    await expect(tenPctBtn).toBeVisible()
    await tenPctBtn.click()

    // Picking a quick discount closes the dialog by itself.
    await expect(page.locator('text=Apply Discount / Coupon [F4]')).not.toBeVisible()

    // Verify Discount line appears under totals
    await expect(page.getByText('Discount', { exact: true })).toBeVisible()
  })

  test('4. Cart Parking [F8] and Memory Recall [F10]', async ({ page }) => {
    await openPos(page)

    // Add item to cart
    const productTiles = singleVariantTiles(page)
    await expect(productTiles.first()).toBeVisible({ timeout: 10000 })
    await productTiles.first().click()

    // Park Cart via [F8] Hold button
    const holdBtn = page.locator('button:has-text("Hold [F8]")')
    await holdBtn.click()

    // Ticket resets to empty
    await expect(page.locator('text=Ticket is empty')).toBeVisible({ timeout: 5000 })

    // Open Parked Carts modal via [F10] button in header
    const parkedHeaderBtn = page.locator('header button:has-text("Parked")')
    await parkedHeaderBtn.click()

    await expect(page.locator('text=Parked Carts [F10]')).toBeVisible()

    // Recall the parked cart
    const recallBtn = page.getByRole('button', { name: 'Resume' })
    await expect(recallBtn).toBeVisible()
    await recallBtn.click()

    // Active ticket restored
    await expect(page.locator('text=Ticket is empty')).not.toBeVisible()
  })

  test('5. Multi-Tender Payment [F9] and Thermal Receipt Generation', async ({ page }) => {
    await openPos(page)

    // Add item to cart
    const productTiles = singleVariantTiles(page)
    await expect(productTiles.first()).toBeVisible({ timeout: 10000 })
    await productTiles.first().click()

    // Open Payment Modal [F9]
    const payBtn = page.locator('button:has-text("PAY [F9]")')
    await payBtn.click()

    await expect(page.locator('text=Multi-Tender Payment')).toBeVisible()

    // Click "Exact Amount" cash quick tender
    const exactCashBtn = page.locator('button:has-text("Exact Cash")')
    await expect(exactCashBtn).toBeVisible()
    await exactCashBtn.click()

    // Recorded tender line appears
    await expect(page.locator('text=Recorded Tender Lines:')).toBeVisible()

    // Complete Checkout button is enabled
    const completeBtn = page.locator('button:has-text("Complete Checkout & Print Receipt")')
    await expect(completeBtn).toBeEnabled()
    await completeBtn.click()

    // Thermal Receipt Slip Preview Modal opens
    await expect(page.locator('text=80mm Thermal Receipt Preview')).toBeVisible({ timeout: 10000 })
    await expect(page.locator('#receipt-print')).toContainText(/Invostar (Commercial Group|Global Enterprise)/)
    await expect(page.locator('text=TOTAL DUE:')).toBeVisible()
    await expect(page.locator('text=HASH:')).toBeVisible()
    // The number comes from the server (POS-YYYYMMDD-XXXXXX); the old client-side fake started with ORD-.
    await expect(page.getByText(/POS-\d{8}-[0-9A-F]{6}/).first()).toBeVisible()

    // Close Receipt via "New Sale [Esc]"
    const newSaleBtn = page.locator('button:has-text("New Sale [Esc]")')
    await newSaleBtn.click()

    await expect(page.locator('text=80mm Thermal Receipt Preview')).not.toBeVisible()

    // Cart is fresh and empty for next checkout
    await expect(page.locator('text=Ticket is empty')).toBeVisible()
  })

  test('6. A sale the server rejects keeps the cart and shows the error', async ({ page }) => {
    await openPos(page)

    await page.route('**/api/v1/pos/orders', route =>
      route.fulfill({
        status: 409,
        contentType: 'application/json',
        body: JSON.stringify({ success: false, error: { code: 'INSUFFICIENT_STOCK', message: 'Insufficient stock for test item' } }),
      }),
    )

    const productTiles = singleVariantTiles(page)
    await expect(productTiles.first()).toBeVisible({ timeout: 10000 })
    await productTiles.first().click()
    await page.locator('button:has-text("PAY [F9]")').click()
    await page.locator('button:has-text("Exact Cash")').click()
    await page.locator('button:has-text("Complete Checkout & Print Receipt")').click()

    await expect(page.getByRole('alert').filter({ hasText: 'Insufficient stock for test item' })).toBeVisible({ timeout: 10000 })
    // No receipt, and the payment modal (with the tendered amount) is still open for a retry.
    await expect(page.locator('text=80mm Thermal Receipt Preview')).not.toBeVisible()
    await expect(page.locator('text=Recorded Tender Lines:')).toBeVisible()
    await page.unroute('**/api/v1/pos/orders')
  })

  test('7. A sale can be found in Receipts and refunded', async ({ page }) => {
    await openPos(page)

    await page.locator('input[placeholder*="Scan barcode"]').fill('Classic')
    await page.keyboard.press('Enter')
    // The T-shirt comes in several variants, so one has to be chosen before it is added.
    await expect(page.getByText('Ticket is empty')).toBeVisible()
    await page.getByTestId('variant-picker').getByRole('button').first().click()
    await page.keyboard.press('F9')
    await page.getByRole('button', { name: /exact cash/i }).click()
    await page.getByRole('button', { name: /complete checkout/i }).click()
    await page.getByRole('button', { name: /new sale/i }).click()

    await page.getByRole('button', { name: /receipts/i }).click()
    const drawer = page.getByRole('dialog')
    await drawer.getByRole('button', { name: /POS-/ }).first().click()
    await drawer.locator('input[type="number"]').first().fill('1')
    await drawer.getByPlaceholder(/coming back/i).fill('Wrong size')
    await drawer.getByRole('button', { name: /refund$/i }).click()

    await expect(page.getByText(/Refunded \$/)).toBeVisible({ timeout: 10000 })
    await expect(drawer.getByText(/returned 1/)).toBeVisible()
    await expect(drawer.getByRole('button', { name: /refund$/i })).toHaveCount(0)
  })

  test('8. Closing the shift reports variance and the open-shift prompt returns', async ({ page }) => {
    await openPos(page)

    await page.locator('button:has-text("Shift")').first().click()
    await page.locator('input[placeholder="Physical counted cash"]').fill('0')
    await page.getByRole('button', { name: /Close & Generate Z-Report/ }).click()

    await expect(page.getByText('Open Cashier Shift')).toBeVisible({ timeout: 10000 })
    await expect(page.getByText('Last shift closed')).toBeVisible()
  })
})
