import { describe, expect, it } from 'vitest'
import nimonstrate, { SPEC_PATH, TEST_PATH, specWrapper } from '../src/plugin'

type Resolved = { id: string; external?: boolean } | null
type Hooks = {
  config: (config: object, env: { command: string }) => void
  resolveId: (this: { resolve: (source: string, importer?: string) => Promise<Resolved> }, source: string, importer?: string) => Promise<string | Resolved>
  load: (id: string) => string | null
  transform: (code: string, id: string) => string | null
}

const plugin = nimonstrate() as unknown as Hooks
plugin.config({}, { command: 'serve' })
const files: Record<string, string> = { './helpers': '/project/e2e/helpers.ts', '/e2e/shop.spec.ts': '/project/e2e/shop.spec.ts', './vendor': '/project/node_modules/x/index.js' }
const context = { resolve: async (source: string) => (files[source] ? { id: files[source] } : null) }
const resolve = (source: string, importer?: string) => plugin.resolveId.call(context, source, importer)

describe('the virtual spec modules', () => {
  it('resolve the Playwright import onto the one client module, and the node built-ins only for runner modules', async () => {
    expect(await resolve('@playwright/test')).toBe(TEST_PATH)
    expect(await resolve(`${TEST_PATH}?import`)).toBe(TEST_PATH)
    expect(await resolve('node:fs', '/project/src/main.ts')).toBeNull()
    expect(plugin.load(`${SPEC_PATH}e2e/shop.spec.ts`)).toContain('export * from "/e2e/shop.spec.ts"')
    expect(await resolve('/e2e/shop.spec.ts', `${SPEC_PATH}e2e/shop.spec.ts`)).toEqual({ id: '/project/e2e/shop.spec.ts' })
    for (const builtin of ['fs', 'node:fs', 'path', 'node:path', 'url', 'node:url']) expect(await resolve(builtin, '/project/e2e/shop.spec.ts')).toBe(TEST_PATH)
    expect(await resolve('./helpers', '/project/e2e/shop.spec.ts')).toEqual({ id: '/project/e2e/helpers.ts' })
    expect(await resolve('vue', '/project/src/main.ts')).toBeNull()
  })

  it('make a runner entry of a path relative to the project root that re-exports the module, default included', async () => {
    expect(await resolve(`${SPEC_PATH}e2e/shop.spec.ts?channel=1&token=t`)).toBe(`${SPEC_PATH}e2e/shop.spec.ts`)
    expect(plugin.load(`${SPEC_PATH}playwright.config.ts`)).toBe('export * from "/playwright.config.ts"\nimport * as spec from "/playwright.config.ts"\nexport default spec.default\n')
    expect(plugin.load('/src/main.ts')).toBeNull()
  })

  it('give a runner module its file url and leave app modules alone', async () => {
    await resolve('./helpers', '/project/e2e/shop.spec.ts')
    expect(plugin.transform('const here = import.meta.url', '/project/e2e/helpers.ts?v=1')).toBe('const here = "file:///project/e2e/helpers.ts"')
    expect(plugin.transform('const here = import.meta.url', '/project/src/main.ts')).toBeNull()
  })

  it('answer a navigation with the page that boots the client', () => {
    expect(specWrapper()).toContain(`import { boot } from '${TEST_PATH}'`)
    expect(specWrapper()).toContain('boot(location.pathname + location.search)')
  })
})
