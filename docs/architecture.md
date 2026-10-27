# Architecture

Go CLI with chromedp, a vanilla TypeScript overlay embedded with `go:embed`, ffmpeg for encoding.

## Repo layout

```
main.go  justfile  go.mod  pnpm-workspace.yaml
nimonstrate/
  root.go config.go output.go style.go banner.go exit.go
  browser.go session.go daemon.go ipc.go overlay.go input.go target.go page.go commands.go
  record.go recordcmd.go compose.go service.go story.go tests.go pr.go auto.go
  plugin.go skill.go mcp.go doctor.go completion.go version.go
  skill/nimon/SKILL.md
  skill/nimon-pr/SKILL.md
  overlay/dist/              embedded
packages/
  nimonstrate-vite/          one npm package: the overlay IIFE the binary embeds, and the Vite plugin
```

## Why chromedp and not Playwright

1. Playwright means Node beside the binary and breaks the one binary plugin install.
2. Playwright's built in video is fixed size VP8 at low quality.
3. What Playwright adds is its locator engine, auto waiting and test runner; the overlay resolver chains and filters locators the same way, every action waits for its target, and `tests run` runs markdown test files on parallel headless workers (see the target grammar in [cli.md](cli.md) and [story.md](story.md)).
4. `go-rod` is acceptable; chromedp wins on low level cdproto control.

## Browser

1. `NIMON_BROWSER`, default `/Applications/Brave Browser.app`; a `.app` resolves to `Contents/MacOS/<name>`. The binary is launched directly, never with `open -a`.
2. Flags: `--user-data-dir=~/.nimon/profiles/<NIMON_PROFILE>`, `--remote-debugging-port=0`, `--no-first-run`, `--no-default-browser-check`, window size from the viewport.
3. The ws url is read from `DevToolsActivePort` in the profile dir.
4. A non default profile dir avoids Chrome 136's block on remote debugging of the default profile, runs beside the user's own Brave, and keeps logins between runs.

## Daemon

1. `nimon open` spawns `nimon serve` in the background, one per session; the session name defaults to a hash of the repo root.
2. The daemon holds the CDP connection, the screencast, the cursor position and the recording timeline.
3. It listens on `~/.nimon/run/<session>.sock`. Every other command and `nimon mcp` is a thin client over it.
4. It exits when the browser closes or after an idle timeout. Same pattern as tide's `daemon.go` and `ipc.go`.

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
2. Capture runs at deviceScaleFactor 2 (`NIMON_BROWSER_SCALE`) so up to 2x zoom stays sharp.

## Recording pipeline

1. `Page.startScreencast` sends JPEG frames with timestamps to `.nimon/recordings/<ts>-<slug>/frames/`, beside `timeline.json` with steps, captions, camera and redactions.
2. At `record stop` the Go compositor pads to constant fps by repeating the last frame (screencast only sends on change), applies the camera crop and scale with easing, and blurs `data-nim-redact` regions.
3. Frames pipe into ffmpeg through image2pipe: mp4 as h264, yuv420p, `+faststart`; gif as two pass palettegen and paletteuse at the configured fps and width.
4. `record export <id> --format gif --no-zoom` re-renders from the kept frames.
5. Beside the video: `steps.json`, console and network error logs, key screenshots, `report.md`.

## Service under test

1. `.nimon/services.json` lists services: name, command, cwd, env, ready (an http url probe or `log:<regex>`), timeout.
2. `service up` reuses a healthy service, otherwise starts it; pids and logs in `.nimon/run/`.
3. For nimployer: the docker database, the api on 4200, the web watch build.
