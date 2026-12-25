import { test, expect } from '@playwright/test'

test.describe('Critical flows coverage', () => {
  test.describe('PayOS / VIP upgrade flow', () => {
    test('upgrade page loads packages without runtime errors', async ({ page }) => {
      const errors: string[] = []
      page.on('pageerror', (err) => errors.push(err.message))

      await page.goto('/upgrade')
      await expect(page.locator('body')).toBeVisible()
      await expect(page.getByText(/VIP/i).first()).toBeVisible()
      expect(errors).toEqual([])
    })
  })

  test.describe('Essay grading & appeals flow', () => {
    test('unauthenticated access to appeals dashboard redirects to login', async ({ page }) => {
      await page.goto('/dashboard/appeals')
      await expect(page).toHaveURL(/\/login/)
    })
  })

  test.describe('Mobile QR upload flow', () => {
    test('mobile upload page handles missing session gracefully', async ({ page }) => {
      const errors: string[] = []
      page.on('pageerror', (err) => errors.push(err.message))

      await page.goto('/mobile-upload')
      await expect(page.locator('body')).toBeVisible()
      expect(errors).toEqual([])
    })
  })
})
