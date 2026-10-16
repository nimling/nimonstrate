# Vite plugin

Vanilla TypeScript, works with Vue and Svelte. Lives in `packages/nimonstrate-vite` beside the overlay, see [overlay.md](overlay.md).

```
nimonstrate({ prefix: 'data-nim', overlay: true, autoTag: true,
            a11y: 'report' | 'augment' | false, strip: true, failOnLeak: true })
```

## In dev (`apply: 'serve'`)

1. `transformIndexHtml` injects the virtual module `/@nimonstrate/runtime`, the main world half of `packages/overlay`: `window.__nimonstrate = { tests(), find(), clickables(), a11y() }` and a MutationObserver keeping a clickable index from native interactive elements, roles, `tabindex` and `cursor: pointer`.
2. The overlay cursor stays hidden unless the CLI sets the session flag, so a person on the dev server sees nothing.
3. Compile time hints catch a `div` with a click handler the runtime cannot see. Vue: a `compilerOptions.nodeTransforms` entry adds `data-nim-click` to elements with `@click`. Svelte: a `preprocess` markup step does the same for `onclick` and `on:click`.
4. Manifest: a static scan maps source file to test ids and handles, served at `/@nimonstrate/manifest.json` and written to `.nimonstrate/manifest.json`. The PR skill goes from changed files to tests to run with it.
5. a11y: `report` (default) lists interactive elements with no accessible name, shown by `nimonstrate inspect a11y`. `augment` (opt in, dev only) sets `aria-label` from `data-nim-label`; off by default because dev and prod would differ.

## On build

1. Vue: a nodeTransform drops static and bound props starting with the prefix.
2. Svelte: a preprocessor removes them with magic-string.
3. `.html`: removed in `transformIndexHtml`.
4. `generateBundle` scans the emitted chunks for the prefix and fails when `failOnLeak` is set, which catches `setAttribute` calls and object spread binds no static pass can strip.
5. No runtime ships in the build. Test data exists only locally.

## Tag grammar

One attribute plus four helpers.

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
data-nim-start  = route a test starts at, on any element of the test or as NIMONSTRATE_ROUTES
data-nim-redact = blurred in recordings
data-nim-ignore = never treated as clickable or marked
```

Example:

```
<input  data-nim="checkout/coupon#1 type:'SUMMER25'" data-nim-label="Enter a coupon">
<button data-nim="checkout/coupon#2 click -> text:'Discount applied'">
<aside  data-nim="checkout/coupon#3 zoom">
```

`tests run` executes the steps in order, waits for each step's element so a test may cross routes, narrates the captions, puts the spotlight on each target and asserts each expect clause.

One parser in `packages/overlay`, shared by the CLI injected world and the Vite runtime; Go receives JSON from it.

## AI fallback

Order: tags, role and name, text and label, css, set of marks ref, raw coordinates.

1. `snapshot --marks` draws numbered boxes over every clickable from the overlay's index, saves a PNG, and returns `[{ref, role, name, box}]`.
2. The calling agent reads the image and runs `click ref=12`; with nothing indexed (canvas, odd widgets) it runs `click @x,y` from the screenshot.
3. `--a11y` is the cheaper text only mode.
4. No embedded model: the agent driving the cli is the AI. `nimonstrate auto "<goal>"` runs the `claude` cli in print mode with this skill, so the login is Claude Code's own and no api key exists in the tool.
