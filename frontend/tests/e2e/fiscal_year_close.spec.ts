import { test, expect } from '@playwright/test'

test('a fiscal year is closed from settings after confirmation, oldest first', async ({ page }) => {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  await page.fill('input[type="email"]', 'admin@invostar.local')
  await page.fill('input[type="password"]', 'Invostar@2026')
  await page.click('button[type="submit"]')
  await expect(page).not.toHaveURL(/\/login/, { timeout: 15000 })
  const token = (await page.context().cookies()).find((c) => c.name === 'invostar_access_token')?.value
  const headers = { Authorization: `Bearer ${token}` }

  // Two years before every existing one, so nothing earlier is open and no real entry is locked.
  const existing: { start_date: string }[] = (await (await page.request.get('/api/v1/settings/fiscal-years', { headers })).json()).data
  const older = Math.min(2000, ...existing.map((y) => Number(y.start_date.slice(0, 4)))) - 2
  for (const year of [older, older + 1]) {
    const res = await page.request.post('/api/v1/settings/fiscal-years', {
      headers,
      data: { name: `FY ${year}`, start_date: `${year}-01-01`, end_date: `${year}-12-31` },
    })
    expect(res.status()).toBe(201)
  }

  await page.goto('/settings/fiscal-years')
  await page.waitForLoadState('networkidle')
  const card = (year: number) => page.getByTestId('fiscal-year').filter({ has: page.getByRole('heading', { name: `FY ${year}`, exact: true }) })
  const confirm = page.getByRole('button', { name: 'Close Year Permanently' })

  // The newer one is refused, with the reason on its card.
  await card(older + 1).getByRole('button', { name: 'Close Year' }).click()
  await expect(page.getByText(/cannot be undone/)).toBeVisible()
  await confirm.click()
  await expect(card(older + 1).getByRole('alert')).toContainText(`close "FY ${older}" first`)

  // Cancelling changes nothing.
  await card(older).getByRole('button', { name: 'Close Year' }).click()
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(confirm).toBeHidden()
  await expect(card(older).getByText('Year Closed')).toBeHidden()

  await card(older).getByRole('button', { name: 'Close Year' }).click()
  await confirm.click()
  await expect(card(older).getByText('Year Closed')).toBeVisible()
  await expect(card(older).getByText('Hard Close')).toHaveCount(12)
  await expect(card(older).getByRole('button')).toHaveCount(0)
})
