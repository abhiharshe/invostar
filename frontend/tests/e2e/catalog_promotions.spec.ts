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

test.describe('Catalog Categories, Product Groups & Promotions Management (E2E)', () => {
  test.beforeEach(async ({ page }) => {
    await login(page)
  })

  test('1. Product Categories: View KPI cards, open BaseDrawer, create & edit category', async ({ page }) => {
    await page.goto('/inventory/categories')
    await page.waitForLoadState('domcontentloaded')

    // Page header and KPI cards check
    await expect(page.locator('h1')).toContainText('Product Categories')
    await expect(page.locator('text=Total Categories')).toBeVisible()
    await expect(page.locator('text=Active Categories')).toBeVisible()
    await expect(page.locator('text=Top-Level Groups')).toBeVisible()
    await expect(page.locator('text=Linked Products').first()).toBeVisible()

    // Open Create Category BaseDrawer
    const newCategoryBtn = page.locator('button:has-text("New Category")')
    await expect(newCategoryBtn).toBeVisible()
    await newCategoryBtn.click()

    // Drawer should slide in from the right
    const drawerTitle = page.locator('h3:has-text("New Product Category")')
    await expect(drawerTitle).toBeVisible({ timeout: 5000 })

    const suffix = Date.now().toString().slice(-4)
    const categoryName = `Audio & Wireless ${suffix}`
    const categoryCode = `CAT-AUD-${suffix}`

    // Fill form inside drawer
    await page.fill('input[placeholder="e.g. Apparel, Dairy, Electronics"]', categoryName)
    await page.fill('input[placeholder="e.g. CAT-APP (auto-generated if empty)"]', categoryCode)

    // Submit drawer form
    const createBtn = page.locator('button:has-text("Create Category")')
    await createBtn.click()

    // Drawer closes and success banner appears
    await expect(drawerTitle).not.toBeVisible({ timeout: 10000 })
    await expect(page.locator('text=/Category .* created successfully/')).toBeVisible({ timeout: 5000 })

    // Verify row appears in categories table
    const categoryRow = page.locator(`tr:has-text("${categoryName}")`)
    await expect(categoryRow).toBeVisible()
    await expect(categoryRow).toContainText(categoryCode)
    await expect(categoryRow).toContainText('Active')

    // Test Edit Category in BaseDrawer
    const editBtn = categoryRow.locator('button[title="Edit Category"]')
    await editBtn.click()

    const editDrawerTitle = page.locator('h3:has-text("Edit Product Category")')
    await expect(editDrawerTitle).toBeVisible({ timeout: 5000 })

    const updatedName = `${categoryName} Pro`
    await page.fill('input[placeholder="e.g. Apparel, Dairy, Electronics"]', updatedName)
    await page.click('button:has-text("Save Changes")')

    await expect(editDrawerTitle).not.toBeVisible({ timeout: 10000 })
    await expect(page.locator(`tr:has-text("${updatedName}")`)).toBeVisible()
  })

  test('2. Product Groups & BOM: View metric counters, open BaseDrawer, create composite bundle', async ({ page }) => {
    await page.goto('/inventory/groups')
    await page.waitForLoadState('domcontentloaded')

    // Page header and KPI cards check
    await expect(page.locator('h1')).toContainText('Product Groups & Combos')
    await expect(page.locator('text=Total Groups')).toBeVisible()
    await expect(page.locator('text=Active Combos')).toBeVisible()
    await expect(page.locator('text=Auto-Explode POS')).toBeVisible()
    await expect(page.locator('text=Ready to Assemble')).toBeVisible()

    // Open Create Product Group BaseDrawer
    const newGroupBtn = page.locator('button:has-text("New Product Group")')
    await expect(newGroupBtn).toBeVisible()
    await newGroupBtn.click()

    // Drawer should slide in
    const drawerTitle = page.locator('h3:has-text("New Product Group / Combo")')
    await expect(drawerTitle).toBeVisible({ timeout: 5000 })

    const suffix = Date.now().toString().slice(-4)
    const groupName = `Streaming Essentials Kit ${suffix}`
    const groupSku = `GRP-STREAM-${suffix}`

    await page.fill('input[placeholder="e.g. Gamer Bundle Special"]', groupName)
    await page.fill('input[placeholder="e.g. GRP-GAMER-01"]', groupSku)

    // Pricing and selling price
    const priceInput = page.locator('input[placeholder="0.00"]')
    if (await priceInput.isVisible()) {
      await priceInput.fill('79.99')
    }

    // A group needs at least one component
    await page.getByText('Select product...').click()
    await page.getByPlaceholder('Search...').locator('xpath=../following-sibling::div').locator('button').first().click()

    // Submit group creation
    const submitBtn = page.locator('button:has-text("Create Group")')
    await submitBtn.click()

    // Drawer closes and feedback appears
    await expect(drawerTitle).not.toBeVisible({ timeout: 10000 })
    await expect(page.locator('text=/Product group .* created successfully/')).toBeVisible({ timeout: 5000 })

    // Verify bundle appears in the groups table
    const groupRow = page.locator(`tr:has-text("${groupName}")`)
    await expect(groupRow).toBeVisible()
    await expect(groupRow).toContainText(groupSku)
  })

  test('3. Promotions & Coupons: View tabs, open BaseDrawer, configure discount campaign & claimable coupon', async ({ page }) => {
    await page.goto('/inventory/promotions')
    await page.waitForLoadState('domcontentloaded')

    // Page header and KPI cards check
    await expect(page.locator('h1')).toContainText('Promotions & Coupons')
    await expect(page.locator('text=Total Campaigns')).toBeVisible()
    await expect(page.locator('text=Active Offers')).toBeVisible()
    await expect(page.locator('text=Claimable Coupons')).toBeVisible()

    // Verify Tab switching
    const couponsTab = page.locator('button:has-text("Coupon Codes (")')
    await expect(couponsTab).toBeVisible()
    await couponsTab.click()
    await expect(page.locator('table thead')).toContainText('Coupon Code')

    const campaignsTab = page.locator('button:has-text("Discount Campaigns")')
    await campaignsTab.click()
    await expect(page.locator('table thead')).toContainText('Campaign & Type')

    // Open Create Promotion Campaign BaseDrawer
    const newPromoBtn = page.locator('button:has-text("New Promotion")')
    await expect(newPromoBtn).toBeVisible()
    await newPromoBtn.click()

    const drawerTitle = page.locator('h3:has-text("Create Promotion Campaign")')
    await expect(drawerTitle).toBeVisible({ timeout: 5000 })

    const suffix = Date.now().toString().slice(-4)
    const promoName = `Autumn Mega Sale ${suffix}`
    const couponCode = `AUTUMN${suffix}`

    await page.fill('input[placeholder="e.g. Summer Kickoff 15% Off"]', promoName)

    // Dates
    const today = new Date().toISOString().split('T')[0]
    const nextMonth = new Date(Date.now() + 30 * 86400000).toISOString().split('T')[0]
    await page.locator('input[type="date"]').first().fill(today)
    await page.locator('input[type="date"]').nth(1).fill(nextMonth)

    // Discount percentage
    const discountInput = page.locator('input[placeholder="e.g. 15"]')
    if (await discountInput.isVisible()) {
      await discountInput.fill('15')
    }

    // Optional coupon code
    const promoCouponInput = page.locator('input[placeholder="Leave blank for automatic discount"]')
    if (await promoCouponInput.isVisible()) {
      await promoCouponInput.fill(couponCode)
    }

    // Submit campaign
    const submitBtn = page.locator('button:has-text("Create Campaign")')
    await submitBtn.click()

    await expect(drawerTitle).not.toBeVisible({ timeout: 10000 })
    await expect(page.locator('text=/Promotion .* created successfully/')).toBeVisible({ timeout: 5000 })

    // Verify campaign is listed
    await expect(page.locator(`tr:has-text("${promoName}")`)).toBeVisible()

    // Check Coupon Codes tab for attached code
    await couponsTab.click()
    await expect(page.locator(`tr:has-text("${couponCode}")`)).toBeVisible({ timeout: 5000 })
  })
})
