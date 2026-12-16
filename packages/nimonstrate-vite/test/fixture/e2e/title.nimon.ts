import { test, expect } from '@playwright/test'

test.describe('title', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/')
  })

  test('names the page', async ({ page }) => {
    await expect(page).toHaveTitle('Shop')
    await test.step('the heading is there', async () => {
      await expect(page.getByRole('heading', { name: 'Shop' })).toBeVisible()
    })
  })
})
