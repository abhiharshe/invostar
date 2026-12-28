import { test, expect } from '@playwright/test'

test.describe('System Settings, Dynamic RBAC & Multi-Location (Group 2)', () => {
  test.beforeEach(async ({ page }) => {
    // Authenticate as Master SuperAdmin
    await page.goto('/login')
    await page.fill('input[type="email"]', 'admin@invostar.local')
    await page.fill('input[type="password"]', 'Invostar@2026')
    await page.click('button[type="submit"]')
    await expect(page).not.toHaveURL(/\/login/, { timeout: 10000 })
  })

  test('1. Access Settings Overview Hub and verify navigation category cards', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.locator('h1')).toContainText('System Settings & Administration')

    // Verify all domain cards are visible in main content area
    const main = page.locator('main')
    await expect(main.locator('h2', { hasText: 'Organization Profile' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'Branches & Store Outlets' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'Warehouses & Locations' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'POS Terminals & Printers' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'Dynamic RBAC & Roles' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'Staff & User Accounts' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'Units of Measure (UOM)' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'Fiscal Years & Periods' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'System Preferences' })).toBeVisible()
    await expect(main.locator('h2', { hasText: 'Security & Audit Logs' })).toBeVisible()
  })

  test('2. View and update Organization Legal Profile', async ({ page }) => {
    await page.goto('/settings/organization')
    await expect(page.locator('h1')).toContainText('Organization Profile')

    const nameInput = page.locator('input[placeholder="e.g. Invostar Commercial Group"]')
    await expect(nameInput).toBeVisible()
    await nameInput.fill('Invostar Global Enterprise')

    const taxInput = page.locator('input[placeholder="e.g. 27AAAAA0000A1Z5"]')
    await taxInput.fill('27AABCI9999Z1Z8')

    await page.click('button:has-text("Save Changes")')
    await expect(page.locator('text=Organization profile updated successfully')).toBeVisible({ timeout: 5000 })
  })

  test('3. Create and list a new Store Branch', async ({ page }) => {
    await page.goto('/settings/branches')
    await expect(page.locator('h1')).toContainText('Branches & Store Outlets')

    await page.click('button:has-text("Add New Branch")')

    const suffix = Date.now().toString().slice(-4)
    const branchName = `Midtown Outlet ${suffix}`
    const branchCode = `STR-${suffix}`

    // Modal drawer inputs
    await page.fill('input[placeholder="e.g. Uptown Retail Outlet"]', branchName)
    await page.fill('input[placeholder="e.g. STORE-02"]', branchCode)
    await page.fill('input[placeholder="+1-555-0199"]', '+1-555-0144')

    await page.click('button:has-text("Create Branch")')
    await expect(page.locator('text=Branch created successfully')).toBeVisible({ timeout: 5000 })
    await expect(page.locator(`text=${branchName}`)).toBeVisible()
  })

  test('4. Create and list a new Warehouse storage facility', async ({ page }) => {
    await page.goto('/settings/warehouses')
    await expect(page.locator('h1')).toContainText('Warehouses & Storage Locations')

    await page.click('button:has-text("Add Warehouse")')

    const suffix = Date.now().toString().slice(-4)
    const whName = `Midtown Hub ${suffix}`
    const whCode = `WH-${suffix}`

    await page.fill('input[placeholder="e.g. Central Distribution Hub"]', whName)
    await page.fill('input[placeholder="e.g. WH-02"]', whCode)

    await page.click('button:has-text("Create Warehouse")')
    await expect(page.locator('text=Warehouse created successfully')).toBeVisible({ timeout: 5000 })
    await expect(page.locator(`text=${whName}`)).toBeVisible()
  })

  test('5. Create Dynamic RBAC custom role with interactive Permission Matrix', async ({ page }) => {
    await page.goto('/settings/roles')
    await expect(page.locator('h1')).toContainText('Dynamic RBAC Roles & Permissions')

    await page.click('button:has-text("Create Custom Role")')

    const suffix = Date.now().toString().slice(-4)
    const roleName = `Floor Supervisor ${suffix}`

    await page.fill('input[placeholder="e.g. Regional Inventory Auditor"]', roleName)
    await page.fill('input[placeholder="Brief summary of job responsibilities"]', 'Floor supervisor with POS override and catalog management')

    // Select domain permissions
    const domainToggle = page.locator('text=Toggle Domain').first()
    await domainToggle.click()

    await page.click('button:has-text("Create Custom Role")')
    await expect(page.locator('text=Custom role created successfully')).toBeVisible({ timeout: 5000 })
    await expect(page.locator(`text=${roleName}`)).toBeVisible()
  })

  test('6. Add a new staff user and assign custom role', async ({ page }) => {
    await page.goto('/settings/users')
    await expect(page.locator('h1')).toContainText('Staff & User Accounts')

    await page.click('button:has-text("Add Staff Member")')

    const uniqueId = Date.now().toString().slice(-4)
    const staffName = `Sarah Jenkins ${uniqueId}`
    const uniqueEmail = `sarah.${uniqueId}@invostar.local`

    await page.fill('input[placeholder="e.g. Rachel Adams"]', staffName)
    await page.fill('input[placeholder="rachel.adams@invostar.io"]', uniqueEmail)
    await page.fill('input[placeholder="Minimum 8 characters"]', 'StaffPassword@2026')

    // The default role may still be loading, so choose one, as a person would.
    await page.getByRole('button', { name: /^(Select Role|Organization Owner|SuperAdmin|.*Manager|Cashier)/i }).last().click()
    await page.getByRole('option').filter({ hasText: 'Cashier' }).first().click()
    await page.click('button:has-text("Create Staff User")')
    await expect(page.locator('text=Staff member created successfully')).toBeVisible({ timeout: 5000 })
    await expect(page.locator(`text=${staffName}`).first()).toBeVisible()
  })

  test('7. View and save 4-tier System Preferences', async ({ page }) => {
    await page.goto('/settings/system')
    await expect(page.locator('h1')).toContainText('System Preferences & Configuration')

    const footerInput = page.locator('input[placeholder="Thank you for shopping at Invostar!"]')
    await expect(footerInput).toBeVisible()
    await footerInput.fill('Thank you for shopping with Invostar Retail!')

    await page.click('button:has-text("Save Preferences")')
    await expect(page.locator('text=System configuration preferences saved successfully')).toBeVisible({ timeout: 5000 })
  })
})
