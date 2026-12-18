---
title: "Architecture"
description: "How the nimon binary drives the browser, keeps a session daemon, records and composes video, and serves the mcp."
tags: nimon, architecture, chromedp, cdp, bidi, daemon, ffmpeg
order: 4
---
Go CLI with chromedp for Chromium based browsers and a WebDriver BiDi client for Firefox based ones, a vanilla TypeScript overlay embedded with `go:embed`, ffmpeg for encoding.

## Repo layout

```
main.go  justfile  go.mod  pnpm-workspace.yaml
nimonstrate/
  root.go config.go output.go style.go banner.go
  browser.go browsercache.go defaultbrowser.go attach.go session.go driver.go bidi.go gecko.go registry.go daemon.go ipc.go detach_unix.go detach_windows.go
  overlay.go input.go target.go page.go commands.go run.go evaluate.go expect.go settle.go resize.go storage.go download.go login.go mode.go
  record.go recordcmd.go compose.go video.go service.go story.go journal.go tests.go runner.go channel.go stage.go pr.go auto.go
  chart.go explore.go features.go review.go security.go noauth.go prep.go site.go routes.go data.go design.go network.go report.go pagestore.go store.go
  plugin.go skill.go mcp.go doctor.go tools.go completion.go version.go
  skill/nimon/SKILL.md
  skill/nimon-pr/SKILL.md
  overlay/dist/              embedded
packages/
  nimonstrate-vite/          one npm package: the overlay IIFE the binary embeds, and the Vite plugin
```

## Why chromedp and not Playwright

1. Playwright means Node beside the binary and breaks the one binary plugin install.
2. Playwright's built in video is fixed size VP8 at low quality.
3. What Playwright adds is its locator engine, auto waiting and test runner; the overlay resolver chains and filters locators the same way, every action waits for its target, and `tests run` runs markdown test files and Playwright style `.ts` scripts on parallel headless workers (see the target grammar in [cli.md](./cli.md) and [story.md](./story.md)).
4. `go-rod` is acceptable; chromedp wins on low level cdproto control.

## Browser

1. `NIMON_BROWSER`, default `Brave`: a browser name, one of those listed on the [front page](./index.md), found in `/Applications` or `~/Applications`, or on `PATH` on Linux, or a path to a `.app` or an executable; a `.app` resolves to `Contents/MacOS/<name>`. The binary is launched directly, never with `open -a`.
2. Flags in a Chromium based browser: `--user-data-dir=<tmp>/nimon/profiles/<NIMON_PROFILE>`, or `<store>/profiles/<NIMON_PROFILE>` for a stored profile, `--remote-debugging-port=0`, `--no-first-run`, `--no-default-browser-check`, `--disable-session-crashed-bubble`, `--hide-crash-restore-bubble`, `--disable-infobars`, `--disable-background-timer-throttling`, `--disable-renderer-backgrounding`, `--disable-backgrounding-occluded-windows`, `--window-size` of the viewport plus 88px of height, `--headless=new` when headless, then `NIMON_BROWSER_ARGS`, then `about:blank`.
3. The ws url is read from `DevToolsActivePort` in the profile dir, or in its `User Data` folder where Dia keeps it.
4. A non default profile dir avoids Chrome 136's block on remote debugging of the default profile, runs beside the user's own Brave, and keeps logins between runs.

## Two drivers

1. Every page command goes through one driver interface: evaluate, resolve an element, mouse, keys, navigate, capture, tabs, cookies, interception, screencast and downloads.
2. One driver implements it over the DevTools protocol with chromedp, for every Chromium based browser. The other implements it over WebDriver BiDi on a websocket client of its own, for Zen, Firefox and the browsers built on it.
3. A Firefox based browser is launched with `--profile`, `--no-remote` and `--remote-debugging-port 0`. An attach reads the port of a running one from its `--remote-debugging-port` argument, or from `WebDriverBiDiServer.json` in its profile dir, which the browser writes whenever its remote agent starts, at launch or while it runs.
4. Such a browser takes one automation session on one connection: the first nimon session holds it and the others go through it. Every connection nimon opens ends its session with `session.end` before the socket closes, the tab listing of `attach` included, so no session is left behind. A browsing context id lives only as long as the session that saw it, so the daemon finds the attached tab again by its url in its own session.
5. What differs there: `emulate` is refused, a request body is not captured while a response body is, `scroll` moves the page by script, and a recording is screenshots taken on a timer instead of a screencast.

## Daemon

1. `nimon open` spawns `nimon serve` in the background, one per session; the session name defaults to the repo root's folder name and a short hash of its path.
2. The daemon holds the browser connection, the screencast, the cursor position and the recording timeline.
3. It listens on `~/.nimon/run/<session>.sock`. Every other command and `nimon mcp` is a thin client over it.
4. It exits when the browser closes, after `NIMON_IDLE` (30m) with no command, or when the `--owner` process exits. Same pattern as tide's `daemon.go` and `ipc.go`.

## Input: the cursor is not the OS mouse

1. Go computes a curved, eased path; duration follows distance (Fitts like), scaled by `NIMON_CURSOR_SPEED`.
2. It dispatches `Input.dispatchMouseEvent` mouseMoved at about 60 Hz, then pressed and released. These are trusted events, so hover and CSS states fire, and the OS pointer never moves.
3. The overlay draws the cursor where the last trusted mousemove landed: one source of truth, no drift.
4. mousedown shows a ripple or pulse.
5. Keys go through `Input.dispatchKeyEvent` and `insertText`. The overlay renders keycaps, chords as `⌘ K`. Typing delay from config.

## Overlay

1. Injected with `Page.addScriptToEvaluateOnNewDocument` and `worldName: "nimonstrate"`: an isolated world, the page cannot tamper with it and CSP does not apply.
2. Renders in a closed shadow root inside a `popover="manual"` host, so it sits in the top layer above every z-index; re-raised when a modal `<dialog>` opens.
3. `pointer-events: none`, excluded from snapshots on request.
4. Draws the cursor, click ripples, keycaps, captions, the target resolver, the tag parser and set of marks.
5. When the Vite plugin's main world runtime is present the two talk over `CustomEvent` on `document`.

## Spotlight dimming

Live in the overlay: an SVG mask with a rounded hole around the target, with padding, radius, easing and dim opacity from config. Agent screenshots see it too.

## Zoom, applied in post

1. `zoom` writes a camera keyframe on the timeline: rect, scale, ease, duration. The page is never transformed, so layout, `position: fixed` and coordinates stay exact.
2. Capture runs at deviceScaleFactor 2 (`NIMON_BROWSER_SCALE`) so up to 2x zoom stays sharp. A headless session opens at 1 when the scale is not set, and `record start` raises it to 2 until `record stop`.

## Recording pipeline

1. `Page.startScreencast` sends JPEG frames with timestamps to `<tmp>/nimon/sessions/<session>/<host>/recordings/<YYYYMMDD-HHMMSS>-<slug>/frames/`, which `record export` moves to `<store>/<host>/recordings/`, indexed in `frames.json` beside `timeline.json` with steps, captions, camera and redactions.
2. At `record stop` the Go compositor pads to constant fps by repeating the last frame (screencast only sends on change), applies the camera crop and scale with easing, and pixelates `[data-nim-redact]` and `NIMON_RECORD_REDACT` regions in 14px cells.
3. Frames pipe into ffmpeg through image2pipe: mp4 as h264, yuv420p, `+faststart`; chapters from the captions; the gif from the composed mp4 in one filtergraph, split into palettegen and paletteuse, at `NIMON_GIF_FPS` and `NIMON_GIF_WIDTH`.
4. `record export <id> --format gif --no-zoom` re-renders from the kept frames.
5. Beside the video: `frames.json`, `timeline.json`, `steps.json`, `console.json`, `network.json` and `report.md`.

## Service under test

1. `.nimon/services.json` lists services: name, command, cwd, env, ready (an http url probe or `log:<regex>`), timeout.
2. `service up` reuses a healthy service, otherwise starts it; pids and logs in `.nimon/run/`.
3. A typical app is three services: its database, its api and its web watch build.
4. `tests run` of a `.ts` script brings the services up when no dev server answers the plugin's `/@nimonstrate/test`, the way Playwright's webServer does.

## Channel

1. A daemon opens a loopback WebSocket `ws://127.0.0.1:<port>/channel` and a token the first time a spec runs, and serves `/@nimonstrate/test` and `/@nimonstrate/spec/<path>` over http on the same port.
2. Messages follow Playwright's protocol shape: a request `{id, guid, method, params}`, an answer `{id, result}` or `{id, error}`; the guid `page` runs `method` as the daemon op of that name, the guid `runner` says the runner is `ready`, reports a `step`, the end of a test with `done` and `closed` after `afterAll`. The daemon pushes `run` and `close` to a runner as events, `{guid, method, params}` with no id, as Playwright's server sends events to its client.
3. A spec runs in one runner tab per file, opened beside the tab under test in the worker's own context and kept until a test fails or the worker ends; the daemon records each call as a step of the test's trace.
4. The esbuild bundle is the one new Go dependency, used only when no frontend engine serves the project.
5. On the same port `/@nimonstrate/node` answers the synchronous `fs` calls of test code and its environment, only for files inside the project and only with the token, and the `fetch` op sends test code's requests from the daemon as Node would.
6. A Firefox based browser behind a proxy that answers no `Server: httpd.js`, such as `slyb remote serve`, is recognised by a websocket upgrade at `/session`.
