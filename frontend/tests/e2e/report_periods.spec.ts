import { test, expect, type Page } from '@playwright/test'

async function login(page: Page) {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  await page.fill('input[type="email"]', 'admin@invostar.local')
  await page.fill('input[type="password"]', 'Invostar@2026')
  await page.click('button[type="submit"]')
  await expect(page).not.toHaveURL(/\/login/, { timeout: 15000 })
  const token = (await page.context().cookies()).find((c) => c.name === 'invostar_access_token')?.value
  expect(token, 'access token cookie').toBeTruthy()
  return { Authorization: `Bearer ${token}` }
}

test.describe('Report periods', () => {
  test('profit and loss can be limited to one fiscal year', async ({ page }) => {
    const headers = await login(page)
    // A year long before any entry; a rerun finds it already there (409).
    const created = await page.request.post('/api/v1/settings/fiscal-years', {
      headers,
      data: { name: 'FY 2001', code: 'FY2001', start_date: '2001-01-01', end_date: '2001-12-31' },
    })
    expect([200, 201, 409]).toContain(created.status())

    await page.goto('/reports')
    await page.waitForLoadState('networkidle')
    await page.getByRole('button', { name: /Double-Entry Financials/ }).click()

    await page.getByRole('button', { name: 'All time' }).click()
    const answer = page.waitForResponse((r) => r.url().includes('/financial/pnl?fiscal_year_id='))
    await page.getByRole('option', { name: /FY 2001/ }).click()
    const response = await answer
    expect(response.status()).toBe(200)
    expect((await response.json()).data.period).toBe('FY 2001')
    await expect(page.getByText('No revenue or expenses were posted in this fiscal year.')).toBeVisible()

    await page.getByRole('button', { name: 'FY 2001' }).click()
    await page.getByRole('option', { name: 'All time' }).click()
    await expect(page.getByText('were posted in this fiscal year')).toBeHidden()
  })

  test('the balance sheet can be read as of a past date', async ({ page }) => {
    await login(page)
    await page.goto('/reports')
    await page.waitForLoadState('networkidle')
    await page.getByRole('button', { name: /Double-Entry Financials/ }).click()
    const date = page.locator('input[type="date"]')
    const answer = page.waitForResponse((r) => r.url().includes('/financial/balance-sheet?as_of=2001-01-31'))
    await date.fill('2001-01-31')
    expect((await answer).status()).toBe(200)
    await expect(page.getByText('No balances had been posted by this date.')).toBeVisible()
    await date.fill('')
    await expect(page.getByText('had been posted by this date')).toBeHidden()
  })

  test("the home page counts today's POS orders only", async ({ page }) => {
    const headers = await login(page)
    const daily = (await (await page.request.get('/api/v1/reports/sales/daily', { headers })).json()).data
    await page.goto('/')
    await expect(page.getByText("Today's POS Orders")).toBeVisible()
    await expect(page.getByRole('heading', { name: `${daily.pos_order_count} Orders`, exact: true })).toBeVisible()
  })
})
