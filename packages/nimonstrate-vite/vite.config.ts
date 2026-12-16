import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { builtinModules } from 'node:module'
import { defineConfig } from 'vite'

const pkg = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf8')) as { version: string }
const external = ['vite', '@vue/compiler-core', 'magic-string', ...builtinModules, ...builtinModules.map((m) => `node:${m}`)]

const embedded = new URL('../../nimonstrate/overlay/dist/', import.meta.url)

export default defineConfig(({ mode }) => ({
  define: { __VERSION__: JSON.stringify(pkg.version) },
  plugins:
    mode === 'client'
      ? [
          {
            name: 'embed-client',
            writeBundle(_: unknown, bundle: Record<string, { type: string; code?: string }>) {
              mkdirSync(embedded, { recursive: true })
              writeFileSync(new URL('client.js', embedded), bundle['client.js'].code ?? '')
            },
          },
        ]
      : [],
  build:
    mode === 'client'
      ? {
          emptyOutDir: false,
          target: 'es2022',
          lib: { entry: 'src/client/index.ts', formats: ['es'], fileName: () => 'client.js' },
        }
      : mode === 'overlay'
      ? {
          emptyOutDir: true,
          target: 'es2022',
          lib: { entry: 'src/overlay/index.ts', formats: ['iife'], name: '__nimonstrate', fileName: () => 'overlay.iife.js' },
        }
      : {
          emptyOutDir: false,
          target: 'node20',
          lib: { entry: 'src/plugin.ts', formats: ['es'], fileName: () => 'plugin.js' },
          rollupOptions: { external },
        },
  test: {
    environment: 'jsdom',
    include: ['test/**/*.test.ts'],
  },
}))
