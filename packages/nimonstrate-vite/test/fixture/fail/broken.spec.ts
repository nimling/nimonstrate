import { test, expect } from '@playwright/test'

test('the heading says something else', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Shop' })).toHaveText('Wrong', { timeout: 500 })
})
