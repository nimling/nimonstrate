import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { manifestFile, scanManifest, writeManifest } from '../src/manifest'

describe('scanManifest', () => {
  it('maps files to tests and tests to files', () => {
    const root = mkdtempSync(join(tmpdir(), 'nimonstrate-'))
    mkdirSync(join(root, 'src', 'pages'), { recursive: true })
    writeFileSync(
      join(root, 'src', 'pages', 'Checkout.vue'),
      `<template>
  <input data-nim="checkout/coupon#1 type:'SUMMER25'" data-nim-name="checkout.coupon" data-nim-start="/checkout">
  <button :class="x" data-nim="checkout/coupon#2 click -> text:'Discount applied'">Apply</button>
</template>`,
    )
    writeFileSync(
      join(root, 'src', 'Menu.svelte'),
      `<button on:click={open}
  data-nim='menu#1 click; checkout/coupon zoom'>Menu</button>`,
    )
    writeFileSync(join(root, 'src', 'plain.ts'), 'export const x = 1\n')
    const manifest = scanManifest(root, 'data-nim')
    expect(manifest.files).toEqual({
      'src/Menu.svelte': [
        { test: 'menu', order: 1, handle: null, start: null },
        { test: 'checkout/coupon', order: null, handle: null, start: null },
      ],
      'src/pages/Checkout.vue': [
        { test: 'checkout/coupon', order: 1, handle: 'checkout.coupon', start: '/checkout' },
        { test: 'checkout/coupon', order: 2, handle: null, start: null },
      ],
    })
    expect(manifest.tests).toEqual({
      menu: { files: ['src/Menu.svelte'], start: null },
      'checkout/coupon': { files: ['src/Menu.svelte', 'src/pages/Checkout.vue'], start: '/checkout' },
    })
    const file = writeManifest(root, manifest)
    expect(file).toBe(manifestFile(root))
    expect(JSON.parse(readFileSync(file, 'utf8'))).toEqual(manifest)
  })
})
