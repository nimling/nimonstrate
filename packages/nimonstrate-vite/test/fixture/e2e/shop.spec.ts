import { test as base, expect } from '@playwright/test'
import { fileURLToPath } from 'node:url'
import { itemsURL, listed } from './helpers'

const test = base.extend<{ shop: string }>({
  shop: async ({ page }, use) => {
    await page.goto('/')
    await use('Shop')
  },
})

test.describe('shop', () => {
  test('loads the items', async ({ page, shop }) => {
    await expect(page.getByRole('heading', { name: shop })).toBeVisible()
    const loaded = page.waitForResponse((response) => response.url().endsWith(itemsURL) && response.status() === 200)
    await page.getByRole('button', { name: 'Load items' }).click()
    const response = await loaded
    expect(await response.json()).toEqual(listed(['Tea', 'Coffee']))
    await expect(page.getByRole('listitem')).toHaveCount(2)
    await expect(page.getByRole('listitem').first()).toHaveText('Tea')
  })

  test('creates an item through the api', async ({ request }) => {
    const created = await request.post(itemsURL, { data: { name: 'Milk' } })
    expect(created.status()).toBe(201)
    expect(await created.json()).toEqual({ name: 'Milk', id: 3 })
  })

  test('knows where it lives', async () => {
    expect(fileURLToPath('file:///tmp/shop.spec.ts')).toBe('/tmp/shop.spec.ts')
  })

  test.skip('is parked', async ({ page }) => {
    await page.goto('/')
  })
})
