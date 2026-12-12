import { test, expect } from '@playwright/test'

test.describe('Auth guard and exam flow', () => {
  test('unauthenticated access to protected student and dashboard routes redirects to login', async ({ page }) => {
    await page.goto('/student')
    await expect(page).toHaveURL(/\/login/)

    await page.goto('/dashboard')
    await expect(page).toHaveURL(/\/login/)
  })

  test('upgrade page renders VIP packages cleanly', async ({ page }) => {
    await page.goto('/upgrade')
    await expect(page.locator('body')).toBeVisible()
    await expect(page.getByText(/VIP/i).first()).toBeVisible()
  })
})
