# @nimling/nimonstrate-vite

The Vite plugin and the browser overlay of nimonstrate. The plugin serves the overlay on a dev server, scans test tags into a manifest and strips the tags on build. The overlay is the same file the `nimon` binary embeds.

## Install and wire

1. `pnpm add -D @nimling/nimonstrate-vite`
2. In `vite.config.ts`: `import nimonstrate from '@nimling/nimonstrate-vite'` and add `nimonstrate()` to `plugins`.
3. Options with their defaults: `prefix: 'data-nim'`, `overlay: true`, `autoTag: true`, `a11y: 'report'` (or `'augment'` or `false`), `strip: true`, `failOnLeak: true`.
4. Vue: pass the node transform to the Vue plugin, `vue({ template: { compilerOptions: { nodeTransforms: [nimonstrate.vueNodeTransform('data-nim')] } } })`. The plugin also pushes it into `vite:vue` when it finds that plugin's options, so the explicit line is the fallback.
5. Svelte: pass the preprocessor, `svelte({ preprocess: [nimonstrate.sveltePreprocess('data-nim')] })`.
6. The same transform and preprocessor add `<prefix>-click` to elements with a click handler under `vite serve` and remove every attribute starting with the prefix under `vite build`. A second argument `'tag'`, `'strip'` or `'off'` forces one mode.

## Exports

7. `.` is the plugin, `nimonstrate(options)` as default export, with `nimonstrate.vueNodeTransform(prefix)` and `nimonstrate.sveltePreprocess(prefix)` on it, and `parseTags`, `scanManifest`, `stripMarkup`, `vueNodeTransform` and `sveltePreprocess` as named exports.
8. `./overlay` is `dist/overlay.iife.js`, the overlay runtime that sets `globalThis.__nimonstrate`. It starts hidden unless `globalThis.__nimonstrateVisible === true` before it loads; `__nimonstrate.show(true)` shows it.
8.1. `./test` is the test client a `.nimon.ts` or an imported Playwright spec imports: `test`, `expect`, `defineConfig` and `devices`, with the Playwright shaped types. `nimon tests run` runs the file; there is no Node test runner behind it.

## Dev server and build

9. Under `vite serve` the plugin injects `<script src="/@nimonstrate/runtime">` into the html, serves the overlay there, and serves `/@nimonstrate/manifest.json`.
10. The manifest is a static scan of `src/**/*.{vue,svelte,html,ts,js}` for `<prefix>="..."`, `<prefix>-name="..."` and `<prefix>-start="..."`, written to `<root>/.nimon/manifest.json` on server start and on every change to those files. Shape: `{files: {path: [{test, order, handle, start}]}, tests: {id: {files, start}}}`.
11. `a11y: 'augment'` injects a script after the runtime that copies `<prefix>-label` to `aria-label` on elements without an accessible name. `'report'` needs nothing in the plugin; the overlay's `a11y()` lists the unnamed elements.
12. Under `vite build` with `strip` on, the Vue transform, the Svelte preprocessor and `transformIndexHtml` drop every attribute starting with the prefix, and no runtime ships.
13. With `failOnLeak` on, `generateBundle` reads every chunk and every text asset and fails the build naming the file and the first line still carrying the prefix, which catches a `setAttribute` call or a spread bind the static pass cannot strip.
