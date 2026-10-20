import { test, expect } from '@playwright/test'

test.describe('Authentication & User Profile Security (Group 1)', () => {
  test('1. Unauthenticated users are redirected from / to /login', async ({ page }) => {
    // Clear cookies/storage to ensure clean state
    await page.context().clearCookies()
    await page.goto('/')
    await expect(page).toHaveURL(/\/login/)
    await expect(page.locator('h1')).toContainText('Welcome to Invostar')
  })

  test('2. Login page renders all required UI elements and toggles mode', async ({ page }) => {
    await page.goto('/login')

    // Check branding and inputs
    await expect(page.locator('h1')).toContainText('Welcome to Invostar')
    await expect(page.locator('input[type="email"]')).toBeVisible()
    await expect(page.locator('input[type="password"]')).toBeVisible()
    await expect(page.locator('button[type="submit"]')).toContainText('Sign In')

    // Check Cashier PIN toggle
    const pinTab = page.locator('button', { hasText: 'Cashier PIN' })
    await expect(pinTab).toBeVisible()
    await pinTab.click()
    await expect(page.locator('input[inputmode="numeric"]')).toBeVisible()
    await expect(page.locator('button[type="submit"]')).toContainText('Open POS Terminal')

    // Switch back to Staff Email mode
    const emailTab = page.locator('button', { hasText: 'Staff Email' })
    await emailTab.click()
    await expect(page.locator('input[type="email"]')).toBeVisible()
  })

  test('3. Shows error banner upon submitting invalid credentials', async ({ page }) => {
    await page.goto('/login')
    await page.fill('input[type="email"]', 'admin@invostar.local')
    await page.fill('input[type="password"]', 'WrongPassword123!')
    await page.click('button[type="submit"]')

    // Verify error banner appears
    const errorBanner = page.locator('.bg-red-50, .text-red-700')
    await expect(errorBanner).toBeVisible({ timeout: 5000 })
    await expect(errorBanner).toContainText('Invalid email or password')
  })

  test('4. Forgot password request flow and success confirmation', async ({ page }) => {
    await page.goto('/forgot-password')
    await expect(page.locator('h1')).toContainText('Reset Your Password')

    await page.fill('input[type="email"]', 'admin@invostar.local')
    await page.click('button[type="submit"]')

    // Check success confirmation card
    await expect(page.locator('text=Recovery Instructions Sent')).toBeVisible({ timeout: 5000 })
    await expect(page.locator('text=Back to Sign In')).toBeVisible()
  })

  test('5. Reset password page displays NIST password strength meter', async ({ page }) => {
    await page.goto('/reset-password?token=test-sample-token-12345678')
    await expect(page.locator('h1')).toContainText('Set New Password')

    // Test password strength meter dynamically updates
    const newPwdInput = page.locator('input[placeholder="Minimum 8 characters"]')
    await newPwdInput.fill('abc')
    await expect(page.locator('text=Strength:')).toContainText('Weak')

    await newPwdInput.fill('StrongPass@2026!')
    await expect(page.locator('text=Strength:')).toContainText('Strong')
  })

  test('6. Successful authentication, dashboard access, profile management, and sign out', async ({ page }) => {
    await page.goto('/login')

    // Submit valid master admin credentials
    await page.fill('input[type="email"]', 'admin@invostar.local')
    await page.fill('input[type="password"]', 'Invostar@2026')
    await page.click('button[type="submit"]')

    // Should navigate away from /login to dashboard
    await expect(page).not.toHaveURL(/\/login/, { timeout: 10000 })
    await expect(page.locator('header')).toBeVisible()

    // Navigate to profile page
    await page.goto('/profile')
    await expect(page.locator('h1')).toContainText('User Profile & Security')
    await expect(page.locator('text=Single-Device Protection')).toBeVisible()

    // Test profile update
    const nameInput = page.locator('input[placeholder="e.g. Alex Vance"]')
    await expect(nameInput).toBeVisible()
    await nameInput.fill('Master Admin Chief')
    await page.click('button:has-text("Save Profile Changes")')

    await expect(page.locator('text=Profile updated successfully')).toBeVisible({ timeout: 5000 })

    // Test Sign Out
    await page.goto('/')
    // Open user dropdown in header
    const profileTrigger = page.locator('header button.rounded-full')
    await profileTrigger.click()

    const signOutBtn = page.locator('button:has-text("Sign Out")')
    await expect(signOutBtn).toBeVisible()
    await signOutBtn.click()

    // Should be redirected to /login
    await expect(page).toHaveURL(/\/login/, { timeout: 8000 })
  })
})
