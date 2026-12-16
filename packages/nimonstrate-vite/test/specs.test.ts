import { describe, expect, it } from 'vitest'
import nimonstrate, { SPEC_PATH, TEST_PATH, specWrapper } from '../src/plugin'

type Hooks = { resolveId: (source: string) => string | null; load: (id: string) => string | null }
const plugin = nimonstrate() as unknown as Hooks

describe('the virtual spec modules', () => {
  it('resolve the Playwright import and node:url onto the one client module', () => {
    expect(plugin.resolveId('@playwright/test')).toBe(TEST_PATH)
    expect(plugin.resolveId('node:url')).toBe(TEST_PATH)
    expect(plugin.resolveId(`${TEST_PATH}?import`)).toBe(TEST_PATH)
    expect(plugin.resolveId('vue')).toBeNull()
    expect(plugin.resolveId('url')).toBeNull()
  })

  it('make a runner entry of a path relative to the project root, query dropped', () => {
    expect(plugin.resolveId(`${SPEC_PATH}e2e/shop.spec.ts?channel=1&token=t`)).toBe(`${SPEC_PATH}e2e/shop.spec.ts`)
    expect(plugin.load(`${SPEC_PATH}e2e/shop.spec.ts`)).toBe('import "/e2e/shop.spec.ts"\n')
    expect(plugin.load('/src/main.ts')).toBeNull()
  })

  it('answer a navigation with the page that boots the client', () => {
    expect(specWrapper()).toContain(`import { boot } from '${TEST_PATH}'`)
    expect(specWrapper()).toContain('boot(location.pathname + location.search)')
  })
})
