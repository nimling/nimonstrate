---
title: "Vite plugin"
description: "@nimling/nimonstrate-vite tags Vue and Svelte markup with data-nim attributes, injects the overlay in dev and strips the tags from a build."
tags: nimon, vite, vue, svelte, data-nim, tags
order: 6
---
Vanilla TypeScript, works with Vue and Svelte. Lives in `packages/nimonstrate-vite` beside the overlay, see [overlay.md](./overlay.md).

```
nimonstrate({ prefix: 'data-nim', overlay: true, autoTag: true,
            a11y: 'report' | 'augment' | false, strip: true, failOnLeak: true })
```

## In dev (`apply: 'serve'`)

1. `transformIndexHtml` injects the virtual module `/@nimonstrate/runtime`, the full overlay IIFE (`dist/overlay.iife.js`) started hidden: `globalThis.__nimonstrate` with the api in [overlay.md](./overlay.md), and its MutationObserver keeping the clickable index.
2. The overlay cursor stays hidden unless the CLI sets the session flag, so a person on the dev server sees nothing.
3. Compile time hints catch a `div` with a click handler the runtime cannot see. Vue: the plugin adds a `compilerOptions.nodeTransforms` entry to `vite:vue` that adds `data-nim-click` to elements with `@click`. Svelte: add `nimonstrate.sveltePreprocess()` to `preprocess` in `svelte.config`, which does the same for `onclick` and `on:click`.
4. Source: the same Vue transform and Svelte preprocessor add `data-nim-src="<file relative to the root>:<line>:<column>"` to every native element, never to a component, a slot or a `svelte:` element, so the overlay's `sourceOf` and a `nimon comment` find the line that wrote the element, see [cli.md](./cli.md) Comments. Dev only: the build pass below drops it with every other `data-nim` attribute and the leak check fails a build that still holds one.
5. Manifest: a static scan maps source file to test ids and handles, served at `/@nimonstrate/manifest.json` and written to `.nimon/manifest.json`. The PR skill goes from changed files to tests to run with it.
6. a11y: `report` (default) adds nothing; `nimon inspect a11y` lists the interactive elements with no accessible name whatever the setting. `augment` (opt in, dev only) sets `aria-label` from `data-nim-label`; off by default because dev and prod would differ.

## On build

1. Vue: a nodeTransform drops static and bound props starting with the prefix.
2. Svelte: `nimonstrate.sveltePreprocess()`, once added to `svelte.config`, removes them with magic-string.
3. `.html`: removed in `transformIndexHtml`.
4. `generateBundle` scans the emitted chunks and string assets for the prefix and fails the build when `strip` and `failOnLeak` are both set, which catches `setAttribute` calls and object spread binds no static pass can strip.
5. No runtime ships in the build. Test data exists only locally.

## Tag grammar

One attribute plus four helpers, and the source the plugin adds.

```
data-nim        = clause *( ";" clause )
clause         = test [ "#" order ] [ action ] [ "->" expect ]
test           = id ( "/" id )*                    e.g. checkout/coupon
action         = "click" | "dblclick" | "hover" | "focus" | "type:" str
               | "press:" keys | "select:" str | "check" | "uncheck" | "spot" | "zoom"
expect         = "visible" | "hidden" | "text:" str | "value:" str | "url:" str | "count" op n
str            = quoted '...' or a bare token
data-nim-name   = stable handle for nim=<name>
data-nim-label  = caption narrated at that step
data-nim-start  = route a test starts at, on any element of the test
data-nim-redact = pixelated in recordings
data-nim-ignore = never treated as clickable or marked
data-nim-src    = file:line:column that wrote the element, added in dev by the plugin
```

Example:

```
<input  data-nim="checkout/coupon#1 type:'SUMMER25'" data-nim-label="Enter a coupon">
<button data-nim="checkout/coupon#2 click -> text:'Discount applied'">
<aside  data-nim="checkout/coupon#3 zoom">
```

`tests run <id>` executes the steps in order, waits for each step's element so a test may cross routes, narrates the captions, puts the spotlight on each target and asserts each expect clause.

One parser in `packages/nimonstrate-vite/src/overlay/tags.ts`, shared by the CLI injected world and the Vite runtime; Go receives JSON from it.

## Specs as code

The plugin serves the runner of a `*.spec.ts`, `*.test.ts` or `*.nimon.ts` file in dev, the way Playwright's webServer and test runner pair, and nothing in a build.

1. `/@nimonstrate/spec/<path relative to the project root>` is a virtual runner entry that imports the spec through Vite, so Vite does the TypeScript, the project's aliases and its imports, on demand. A navigation to it (Accept text/html) answers the runner page that boots the client.
2. `/@nimonstrate/test` is the virtual client module; `@playwright/test` resolves to it, and in the modules a runner entry reaches `fs`, `path` and `url`, with their `node:` names, resolve to it too and `import.meta.url` becomes the module's `file:` url. The runner entry re-exports the module, its default export included, so a Playwright config loads through Vite as well. It holds `test`, `expect`, `Page`, `Locator`, `APIRequestContext`, `defineConfig`, `devices` and the Node calls the runner gives, and sends every call to the daemon over the channel.
3. `@nimling/nimonstrate-vite/test` exports Playwright compatible type declarations, trimmed from Playwright 1.62.1 to what the client implements. Map `@playwright/test` to it in `tsconfig` `paths` and `tsc` checks a spec. The runtime of the same import is the client module.
4. A project with no Vite gets the same two paths from the daemon, bundled with esbuild; see [story.md](./story.md).

## AI fallback

Order: tags, role and name, text and label, css, set of marks ref, raw coordinates.

1. `look marks` draws numbered boxes over every clickable from the overlay's index, saves a PNG, and returns `[{ref, role, name, box}]`.
2. The calling agent reads the image and runs `click ref=12`; with nothing indexed (canvas, odd widgets) it runs `click @x,y` from the screenshot.
3. `look` and `inspect a11y` are the cheaper text only modes.
4. No embedded model: the agent driving the cli is the AI. `nimon auto "<goal>"` runs the `claude` cli in print mode with this skill, so the login is Claude Code's own and no api key exists in the tool.
