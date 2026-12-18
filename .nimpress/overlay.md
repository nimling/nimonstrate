---
title: "Overlay contract"
description: "The TypeScript overlay nimon injects into every page: its api, the target resolver and how clickables are indexed."
tags: nimon, overlay, typescript, targets, resolver
order: 5
---
One TypeScript package, `packages/nimonstrate-vite`, published as `@nimling/nimonstrate-vite`. It has two build entries: `dist/overlay.iife.js`, the overlay the Go binary embeds and injects into its isolated world ([architecture.md](./architecture.md)), and `dist/plugin.js`, the Vite plugin ([vite-plugin.md](./vite-plugin.md)), which injects the same overlay into the main world of a dev server. No workspace link: the Go side copies the built IIFE into `nimonstrate/overlay/dist/overlay.js` at build time.

## Global

The IIFE sets `globalThis.__nimonstrate`. Every box is viewport css pixels `{x, y, w, h}` of the top page, an element in a frame shifted by where the frame sits. Every call returns JSON serialisable data, or a promise of it that `Runtime.evaluate` awaits.

```
version: string
configure(options)              cursorSize, cursorStyle (arrow|dot|ring), cursorColor, click (ripple|pulse|none),
                                burst (none|confetti|emoji), burstWhen (click,keys), burstEmoji, keysShow, keysPosition, captionPosition, spotlightDim, spotlightPad, spotlightRadius, tagPrefix
show(visible: boolean)          the whole overlay; the Vite runtime starts hidden, the cli shows it
cursor(x, y)                    draw the cursor at the last trusted mouse position
press(x, y)                     the click illustration at a point
release()
burst(x, y, count)              count pieces of confetti or emoji from a point; press, key and typed call it when burstWhen names click or keys
key(label)                      a keycap such as "⌘ K" or "Enter", fades on its own; keysShow false draws none
typed(char)                     a keycap for one typed character
caption(text, ms)               narration; ms 0 keeps it until caption("", 0)
spotlight(box | null, {pad, radius, dim})   spotlight dimming with a rounded hole; null clears
resolve(target) -> hit | null   hit = {box, cx, cy, role, name, tag, href}; scrolls the element into view first
count(target) -> n              every match of a target, for expect count
state(target) -> state | null   {visible, enabled, editable, receives, covered}, what an action waits on
probe(target, what, arg) -> {found, value}   one property read for expect, async: text (arg inner for innerText), value, values, id, role, accessible-name, accessible-description, js-property, empty, in-viewport, indeterminate, attr, class, css, checked, visible, enabled, editable, focused
texts(target, inner) -> string[]   the text of every match, for text: and contain-text: with a list
crossing(target) -> {owner, rest, x, y} | null   the first cross origin iframe an enter-frame part reaches, for the driver to continue in that frame
offset(x, y)                    where this frame's viewport sits on the page, added to every box
aria(target) -> yaml | null     the aria snapshot of a target, or the body for page
matchAria(target, yaml) -> {found, matches, received}   toMatchAriaSnapshot
mask(targets, color) -> n       paint every match of each target over, kept while the overlay is hidden; mask([]) clears
prepareForScreenshots(disableAnimations, hideCaret)   cleanupScreenshots()   Playwright's screenshot preparation and its undo
element(target) -> Element | null   the element a target resolves to, for eval --on
locator(el) -> target           the first target that finds the element: test id, tag handle, role and name, label, placeholder, text, else css
codegen(on) -> boolean          record what a person clicks, fills, checks, selects and presses as command lines
snapshot({marks}) -> hit[]      every clickable with ref numbers 1..n; marks true draws the numbers; refs answer ref=N until the next snapshot, and a ref whose element left the document, or one asked after a reload, is recounted the same way
clear()                         removes marks
tests() -> test[]               parsed from the tag attributes in the document
a11y() -> {role, name, box, named}[]   every interactive element, named false when it has no accessible name
rects(selectors: string[]) -> box[]     the boxes of every element matching any selector, used for redaction
hide(hidden: boolean)           hides the overlay layer for a clean screenshot without losing state
raise()                         re-opens the popover host so it sits above a dialog opened since
chart() -> chart                the page as data: title, lang, meta description, headings, landmark regions with their headings, controls and forms, links with internal flag, images, measured design (theme, fonts, sizes, text and background colours, accents, radii, shadows, viewport, page size, top level layout) and counts
collect() -> collection[]       tables, definition lists and repeated components with the selector each came from
audit() -> signal[]             the frontend security signals of the page, for security
style(selector) -> design       the computed design tokens of one element
styleAt(x, y) -> design         the same for the element at a point
describe(target) -> target     the target of a comment: {selector, label, rect, text, source, styles, attrs, ancestors}
sourceOf(target) -> {file, line, column} | null   the line that wrote the element, from data-nim-src, then Svelte, Vue, data-source or data-v-file
targets() -> target[]          every visible element with its target, the map written beside a picture
```

## Targets

A target string is resolved by the overlay with the grammar in [cli.md](./cli.md). `@x,y` never reaches it; the cli handles coordinates.

## Clickable index

A MutationObserver keeps the index: `a[href]`, `button`, `input`, `select`, `textarea`, `summary`, `[role]` interactive roles, `[tabindex]`, `[contenteditable]`, elements with `<prefix>-click`, and elements whose computed `cursor` is `pointer`. An element with a non interactive role counts only when it is also a native control or has `tabindex`, `contenteditable` or `<prefix>-click`; `<input type=hidden>` never counts; a pointer element counts only within one viewport of the visible area and not when its parent is already `cursor: pointer`. Elements with `<prefix>-ignore` and elements inside the overlay host are never indexed. Open shadow roots are walked.

## Test parsing

`tests()` reads every element with `<prefix>` in the tag grammar of [vite-plugin.md](./vite-plugin.md).

Returns `[{id, start, steps: [{order, action, arg, expect, label, handle, css}]}]`, steps sorted by order, `css` a unique selector Go can hand back to `resolve`. `start` comes from `<prefix>-start` on any element of the test.

## Rendering

Inside the host of [architecture.md](./architecture.md), `position: fixed; inset: 0`: the cursor is an SVG, the ripple a scaled circle, keycaps a row of rounded boxes, the caption a pill, the dimming an SVG mask with a rounded hole. Transitions are CSS, so the screencast sees them, and the dimming shows in screenshots an agent takes.

