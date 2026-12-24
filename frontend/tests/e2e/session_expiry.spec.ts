import { test, expect } from '@playwright/test'
test('revoked session goes to login', async ({ page, context }) => {
  await page.goto('/login'); await page.waitForLoadState('networkidle')
  await page.fill('input[type="email"]', 'admin@invostar.local')
  await page.fill('input[type="password"]', 'Invostar@2026')
  await page.click('button[type="submit"]')
  await page.waitForURL(u => !u.pathname.includes('/login'), { timeout: 20000 })
  // The session dies server-side: no access token, and a refresh token the server rejects
  const base = new URL(page.url()).origin
  await context.clearCookies({ name: 'invostar_access_token' })
  await context.addCookies([{ name: 'invostar_refresh_token', value: 'revoked.token', url: base }])
  await page.goto('/'); await page.waitForLoadState('networkidle')
  await expect(page).toHaveURL(/\/login/, { timeout: 10000 })
})
