import { test, expect } from '@playwright/test'

test.describe('Public pages smoke tests', () => {
  test('home page renders without runtime errors', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))

    await page.goto('/')
    await expect(page).toHaveTitle(/Toan6789|Toán/i)
    expect(errors).toEqual([])
  })

  test('about page renders without affiliate content', async ({ page }) => {
    await page.goto('/about')
    await expect(page.locator('body')).toBeVisible()
    await expect(page.getByText(/Affiliate/i)).toHaveCount(0)
  })

  test('register page renders voucher field and ignores ?ref= query param', async ({ page }) => {
    await page.goto('/register?ref=GT123456')
    const voucherInput = page.locator('#voucherCode')
    await expect(voucherInput).toBeVisible()
    await expect(voucherInput).toHaveValue('')
  })

  test('login page renders email and password fields', async ({ page }) => {
    await page.goto('/login')
    await expect(page.locator('input[type="password"]')).toBeVisible()
    await expect(page.getByRole('button', { name: /Đăng nhập/i })).toBeVisible()
  })
})
