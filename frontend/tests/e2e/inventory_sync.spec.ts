import { test, expect } from '@playwright/test'

test.describe('Inventory & Stock Synchronization with Session, Branch Switcher & Sidebars', () => {
  // Relative to Playwright's baseURL, so API setup hits the same stack as the browser.
  const apiBase = '/api/v1'

  test('1. Session hydration, header profile, branch switcher, sidebar sub-navigation, and CRUD + ledger persistence', async ({ page, request }) => {
    const unauthorizedResponses: string[] = []
    const pageErrors: string[] = []

    page.on('response', (res) => {
      if (res.url().includes('/api/v1') && res.status() === 401) {
        unauthorizedResponses.push(`${res.status()} ${res.url()}`)
      }
    })
    page.on('pageerror', (err) => {
      pageErrors.push(err.message)
    })

    // 1. Authenticate as Master SuperAdmin
    await page.goto('/login')
    await page.fill('input[type="email"]', 'admin@invostar.local')
    await page.fill('input[type="password"]', 'Invostar@2026')
    await page.click('button[type="submit"]')
    await expect(page).not.toHaveURL(/\/login/, { timeout: 10000 })
    await expect(page.locator('header')).toBeVisible()

    // 2. Verify Header Profile & Branch Switcher are hydrated from real DB session (no stale defaults)
    const branchSwitcherBtn = page.locator('header button[title="Switch active operational branch"]')
    await expect(branchSwitcherBtn).toBeVisible()
    await expect(branchSwitcherBtn).toContainText('Downtown Flagship Store')

    const profileTrigger = page.locator('header button.rounded-full')
    await profileTrigger.click()
    await expect(page.locator('header')).toContainText(/Master (SuperAdmin|Admin Chief)/)
    await expect(page.locator('header')).toContainText('admin@invostar.local')
    await expect(page.locator('header')).not.toContainText('Alex Vance')
    await profileTrigger.click()

    // Extract auth token from cookie/API to provision an isolated second branch & warehouse for multi-branch testing
    const loginRes = await request.post(`${apiBase}/auth/login`, {
      data: { email: 'admin@invostar.local', password: 'Invostar@2026' },
    })
    expect(loginRes.ok()).toBeTruthy()
    const loginJson = await loginRes.json()
    const token = loginJson.data.tokens.access_token
    const headers = { Authorization: `Bearer ${token}` }

    const suffix = Date.now().toString().slice(-4)
    const secondBranchName = `Sync West Outlet ${suffix}`
    const secondBranchCode = `BR-SYNC-${suffix}`
    const brCreateRes = await request.post(`${apiBase}/settings/branches`, {
      headers,
      data: { name: secondBranchName, code: secondBranchCode, phone: '+1-555-0100' },
    })
    expect(brCreateRes.ok()).toBeTruthy()
    const secondBranchId = (await brCreateRes.json()).data.id

    const secondWarehouseName = `West Receiving Hub ${suffix}`
    const whCreateRes = await request.post(`${apiBase}/settings/warehouses`, {
      headers,
      data: { name: secondWarehouseName, code: `WH-SYNC-${suffix}`, branch_id: secondBranchId },
    })
    expect(whCreateRes.ok()).toBeTruthy()
    const secondWarehouseId = (await whCreateRes.json()).data.id

    try {
      // 3. Navigate from Dashboard Quick Action -> Stock Transfers (?action=new opens drawer)
      const transferQuickLink = page.locator('a:has-text("Inter-Branch Stock Transfer")')
      await expect(transferQuickLink).toBeVisible()
      await expect(transferQuickLink).toHaveAttribute('href', '/inventory/transfers?action=new')
      await transferQuickLink.click()

      await expect(page).toHaveURL(/\/inventory\/transfers/)
      await expect(page.locator('h1')).toContainText('Inter-Warehouse Stock Transfers')
      await expect(page.locator('h3:has-text("New Stock Transfer Order")')).toBeVisible({ timeout: 5000 })
      // Close the auto-opened drawer before testing navigation
      await page.getByRole('button', { name: 'Cancel', exact: true }).click()
      await expect(page.locator('h3:has-text("New Stock Transfer Order")')).toBeHidden()

      // 4. Verify Expandable AppSidebar shows Inventory sub-navigation
      const mainSidebar = page.locator('aside').first()
      await expect(mainSidebar.locator('a:has-text("Products Catalog")')).toBeVisible()
      await expect(mainSidebar.locator('a:has-text("Stock Balances")')).toBeVisible()
      await expect(mainSidebar.locator('a:has-text("Stock Transfers")')).toBeVisible()
      await expect(mainSidebar.locator('a:has-text("Stock Ledger")')).toBeVisible()

      // 5. Test Branch Switcher sync across Stock Balances
      await mainSidebar.locator('a:has-text("Stock Balances")').click()
      await expect(page).toHaveURL(/\/inventory\/stock/)
      await expect(page.locator('h1')).toContainText('Multi-Warehouse Stock Balances')
      await expect(page.locator('table tbody tr').first()).toBeVisible({ timeout: 5000 })
      const downtownRowCount = await page.locator('table tbody tr:has(td:nth-child(2))').count()
      expect(downtownRowCount).toBeGreaterThan(0)

      // Open interactive Branch Switcher and switch to newly created branch
      await branchSwitcherBtn.click()
      await page.locator(`header button:has-text("${secondBranchName}")`).click()
      await expect(branchSwitcherBtn).toContainText(secondBranchName)
      // Since the newly created branch warehouse has no stock yet, scoped Stock Matrix updates dynamically
      await expect(page.locator('text=No stock records matching current branch or filter criteria.')).toBeVisible({ timeout: 5000 })

      // Switch back to Downtown Flagship Store cleanly
      await branchSwitcherBtn.click()
      await page.locator('header button:has-text("Downtown Flagship Store")').click()
      await expect(branchSwitcherBtn).toContainText('Downtown Flagship Store')
      await expect(page.locator('table tbody tr:has(td:nth-child(2))').first()).toBeVisible({ timeout: 5000 })

      // 6. Navigate to Products Catalog -> Create, View, Edit, Print Barcode, Archive Product
      await mainSidebar.locator('a:has-text("Products Catalog")').click()
      await expect(page).toHaveURL(/\/inventory\/?$/)
      await expect(page.locator('h1')).toContainText('Product Catalog Master')

      await page.click('button:has-text("New Product")')
      await expect(page.locator('h3:has-text("New Catalog Product")')).toBeVisible()

      const testSku = `SYNC-SKU-${suffix}`
      const testProdName = `Sync Test Item ${suffix}`
      await page.fill('input[placeholder="e.g. Classic Cotton Crewneck T-Shirt"]', testProdName)
      await page.fill('input[placeholder="e.g. TSHIRT-01"]', testSku)
      await page.fill('input[placeholder="e.g. 890103001245"]', `89099${suffix}`)

      // Set opening stock = 20
      const openingStockInput = page.locator('label:has-text("Opening Stock")').locator('..').locator('input')
      await openingStockInput.fill('20')

      await page.click('button:has-text("Save Product")')
      await expect(page.locator(`text=Product "${testProdName}" added to catalog.`)).toBeVisible({ timeout: 8000 })

      // Verify in table + View Details drawer + Edit + Print Modal
      await page.fill('input[placeholder="Search by product, SKU, or barcode..."]', testSku)
      await expect(page.locator(`table button:has-text("${testProdName}")`)).toBeVisible({ timeout: 5000 })

      // View Details
      await page.locator('button[title="View Details"]').first().click()
      await expect(page.locator(`h3:has-text("${testProdName}")`)).toBeVisible({ timeout: 5000 })
      await expect(page.locator('text=Main Central Warehouse')).toBeVisible()
      // Close View drawer via Edit Product button -> test Edit drawer
      await page.click('button:has-text("Edit Product")')
      await expect(page.locator('h3:has-text("Edit Product Master")')).toBeVisible()
      await page.locator('button:has-text("Save Changes")').click()
      await expect(page.locator(`text=Updated "${testProdName}".`)).toBeVisible({ timeout: 5000 })

      // Print Barcode Preview modal
      await page.locator('button[title="Print"]').first().click()
      await expect(page.locator('h3:has-text("Barcode Label Preview")')).toBeVisible()
      await page.locator('button:has-text("Close")').click()
      await expect(page.locator('h3:has-text("Barcode Label Preview")')).toBeHidden()

      // 7. Record Stock Adjustment on our newly created item & verify persistence after reload
      await mainSidebar.locator('a:has-text("Stock Balances")').click()
      await expect(page).toHaveURL(/\/inventory\/stock/)
      await page.fill('input[placeholder="Search by SKU, item, or warehouse..."]', testSku)
      const stockRow = page.locator(`table tbody tr:has-text("${testSku}")`)
      await expect(stockRow).toBeVisible({ timeout: 5000 })
      await stockRow.locator('button:has-text("Adjust")').click()

      await expect(page.locator('h3:has-text("Record Stock Adjustment")')).toBeVisible()
      const deltaInput = page.locator('input[placeholder="e.g. -5 for damage, 10 for surplus"]')
      await deltaInput.fill('-3')
      await page.fill('input[placeholder*="Cycle count variance"]', 'E2E damaged box audit')
      await page.click('button:has-text("Post Adjustment")')
      await expect(page.locator('text=New warehouse balance: 17')).toBeVisible({ timeout: 5000 })

      // Reload page to confirm PostgreSQL persistence and zero 401 session wipe
      await page.reload()
      await expect(page).toHaveURL(/\/inventory\/stock/)
      await page.fill('input[placeholder="Search by SKU, item, or warehouse..."]', testSku)
      await expect(page.locator(`table tbody tr:has-text("${testSku}")`)).toContainText('17')

      // 8. Create -> Dispatch -> Receive Stock Transfer between Main Central Warehouse and West Receiving Hub
      await mainSidebar.locator('a:has-text("Stock Transfers")').click()
      await expect(page).toHaveURL(/\/inventory\/transfers/)

      await page.click('button:has-text("New Stock Transfer")')
      await expect(page.locator('h3:has-text("New Stock Transfer Order")')).toBeVisible()

      // Select Destination Warehouse -> secondWarehouseName via BaseSelect
      const destLabel = page.locator('label:has-text("Destination Target Warehouse")').locator('..')
      await destLabel.locator('button').first().click()
      await destLabel.locator(`.max-h-56 button:has-text("${secondWarehouseName}")`).click()

      // Select our testSku in Line 1 BaseSelect
      const skuSelectWrap = page.locator('label:has-text("SKU / Product Variant")').locator('..')
      await skuSelectWrap.locator('button').first().click()
      await skuSelectWrap.locator('input[placeholder="Search..."]').fill(testSku)
      await skuSelectWrap.locator(`.max-h-56 button:has-text("${testSku}")`).first().click()

      await page.fill('input[placeholder="e.g. 10"]', '5')
      await page.fill('input[placeholder="e.g. Weekly store replenishment shipment"]', `E2E Transfer ${suffix}`)
      await page.click('button:has-text("Create Draft Transfer")')
      await expect(page.locator('text=Draft transfer TRF-')).toBeVisible({ timeout: 5000 })

      // Dispatch transfer
      const trfRow = page.locator(`table tbody tr:has-text("${testSku}")`).first()
      await trfRow.locator('button:has-text("Dispatch")').click()
      await expect(page.locator('text=dispatched cleanly')).toBeVisible({ timeout: 5000 })
      await expect(trfRow).toContainText('In-Transit')

      // Receive Stock with verification drawer (full 5 units)
      await trfRow.locator('button:has-text("Receive Stock")').click()
      await expect(page.locator('h3:has-text("Receive Stock")')).toBeVisible()
      await page.click('button:has-text("Confirm Receipt")')
      await expect(page.locator('text=received cleanly')).toBeVisible({ timeout: 5000 })
      await expect(trfRow).toContainText('Completed')

      // 9. Verify Stock Movement Ledger reflects initial stock, adjustment (-3), transfer_out (-5), and transfer_in (+5)
      await mainSidebar.locator('a:has-text("Stock Ledger")').click()
      await expect(page).toHaveURL(/\/inventory\/ledger/)
      await expect(page.locator('h1')).toContainText('Immutable Stock Movement Ledger')

      // Toggle off Active Branch filter so we see both warehouses' ledger entries!
      const ledgerBranchToggle = page.locator('label:has-text("Active Branch")').locator('..').locator('..').locator('button[role="switch"]')
      if ((await ledgerBranchToggle.getAttribute('aria-checked')) === 'true') {
        await ledgerBranchToggle.click()
      }

      await page.fill('input[placeholder="Search SKU, product, warehouse..."]', testSku)
      await expect(page.locator(`table tbody tr:has-text("${testSku}")`).first()).toBeVisible({ timeout: 5000 })
      const ledgerTableText = await page.locator('table tbody').innerText()
      expect(ledgerTableText).toContain('Adjustment')
      expect(ledgerTableText).toContain('Transfer Out')
      expect(ledgerTableText).toContain('Transfer In')

      // Archive our temporary test product cleanly via Catalog UI
      await mainSidebar.locator('a:has-text("Products Catalog")').click()
      await page.fill('input[placeholder="Search by product, SKU, or barcode..."]', testSku)
      await expect(page.locator(`table button:has-text("${testProdName}")`)).toBeVisible({ timeout: 5000 })
      await page.locator('button[title="Delete"]').first().click()
      await expect(page.locator('h3:has-text("Archive Product")')).toBeVisible()
      await page.click('button:has-text("Confirm")')
      await expect(page.locator(`text=Product "${testProdName}" archived.`)).toBeVisible({ timeout: 5000 })

      expect(unauthorizedResponses).toEqual([])
      expect(pageErrors).toEqual([])
    } finally {
      // Soft-deactivate temporary warehouse and branch created for the multi-branch E2E scenario
      await request.delete(`${apiBase}/settings/warehouses/${secondWarehouseId}`, { headers }).catch(() => null)
      await request.delete(`${apiBase}/settings/branches/${secondBranchId}`, { headers }).catch(() => null)
    }
  })
})
