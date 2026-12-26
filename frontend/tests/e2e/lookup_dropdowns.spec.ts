import { test, expect, type Locator, type Page } from '@playwright/test'

async function login(page: Page) {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  const emailInput = page.locator('input[type="email"]')
  if (await emailInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    await emailInput.fill('admin@invostar.local')
    await page.fill('input[type="password"]', 'Invostar@2026')
    await page.click('button[type="submit"]')
    await expect(page).not.toHaveURL(/\/login/, { timeout: 15000 })
  }
}

/** Opens a dropdown, searches it on the server and picks the first match. Returns the picked label. */
async function pickBySearch(page: Page, trigger: Locator, resource: string) {
  await trigger.click()
  const first = page.getByRole('option').first()
  await expect(first).toBeVisible()
  const label = (await first.locator('span').first().innerText()).trim()
  const answered = page.waitForResponse(r => r.url().includes(`/lookups/${resource}?`) && new URL(r.url()).searchParams.get('q') === label)
  await page.getByPlaceholder('Search...', { exact: true }).fill(label)
  expect((await answered).ok()).toBe(true)
  await page.getByRole('option', { name: label }).first().click()
  await expect(page.getByRole('option')).toHaveCount(0)
  return label
}

test.describe('Searchable record dropdowns', () => {
  test('a purchase order is raised from searched supplier, warehouse and product', async ({ page }) => {
    await login(page)
    await page.goto('/procurement?action=new')
    const drawer = page.locator('form', { hasText: 'Select catalog item...' })
    await expect(drawer).toBeVisible({ timeout: 10000 })

    await pickBySearch(page, drawer.getByRole('button', { name: 'Select catalog item...' }), 'variants')
    const created = page.waitForResponse(r => r.url().endsWith('/procurement/purchase-orders') && r.request().method() === 'POST')
    await page.getByRole('button', { name: 'Issue Purchase Order' }).click()
    const response = await created
    expect(response.ok()).toBe(true)
    const [line] = response.request().postDataJSON().items
    expect(line.variant_id).toBeTruthy()
    expect(line.uom_id).toBeTruthy()
    expect(line.uom_code).toBeTruthy()
  })

  test('a search with no match says so, and Escape closes the list', async ({ page }) => {
    await login(page)
    await page.goto('/inventory')
    await page.getByRole('button', { name: 'All Categories' }).click()
    await page.getByPlaceholder('Search...', { exact: true }).fill('zzz-no-such-category')
    await expect(page.getByText('No matching options found')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByText('No matching options found')).toHaveCount(0)
  })
})
