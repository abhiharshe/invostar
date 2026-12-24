import { test, expect } from '@playwright/test'

async function login(page: any) {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  await page.fill('input[type="email"]', 'admin@invostar.local')
  await page.fill('input[type="password"]', 'Invostar@2026')
  await page.click('button[type="submit"]')
  await expect(page).not.toHaveURL(/\/login/, { timeout: 15000 })
}

test.describe('System settings has its own sidebar and layout', () => {
  test('settings pages show the settings menu, not the app menu, and Back to app returns', async ({ page }) => {
    await login(page)
    await page.goto('/settings/branches')
    await page.waitForLoadState('networkidle')

    const settingsNav = page.getByTestId('settings-nav')
    await expect(settingsNav).toBeVisible()
    for (const label of ['Organization Profile', 'Branches & Stores', 'Roles & Permissions', 'Security & Audit Logs']) {
      await expect(settingsNav.getByRole('link', { name: label })).toBeVisible()
    }
    // The app menu is not on this page
    await expect(page.getByRole('link', { name: 'B2B Sales & Orders' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Web POS Terminal' })).toHaveCount(0)

    // Moving between settings pages keeps the settings sidebar
    await settingsNav.getByRole('link', { name: 'Warehouses' }).click()
    await expect(page).toHaveURL(/\/settings\/warehouses/)
    await expect(page.getByTestId('settings-nav')).toBeVisible()

    // Back to the app shows the app menu with a single System Settings link
    await page.getByTestId('settings-back').click()
    await expect(page).toHaveURL(/localhost:\d+\/$/)
    await expect(page.getByRole('link', { name: 'B2B Sales & Orders' })).toBeVisible()
    await expect(page.getByTestId('settings-nav')).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'System Settings' })).toHaveCount(1)
    await expect(page.getByRole('link', { name: 'Branches & Stores' })).toHaveCount(0)
  })
})
