<div align="center">
  <img src="./logo.svg" alt="nimon" width="200" height="200" />

  <h1>nimon</h1>

  <span><i>Drive a real browser through a feature or a fix, and hand the review an mp4 or gif of it, from a terminal or from an agent over mcp.</i></span>

  [![Check](https://github.com/nimling/nimonstrate/actions/workflows/check.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/check.yml)
  [![Release](https://github.com/nimling/nimonstrate/actions/workflows/release.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/release.yml)
  [![Docs](https://github.com/nimling/nimonstrate/actions/workflows/docs.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/docs.yml)
</div>

<div align="center">

  [About](#about) · [Features](#features) · [Installation](#installation) · [Usage](#usage) · [Examples](#examples)

</div>

## About

Showing that a feature or a fix works usually means clicking through it by hand and screen recording the result; `nimon` drives a real browser on your machine, Chromium or Firefox based, through it with a drawn cursor and keyboard, asserts what it sees, and composes the run into an mp4 or gif for the review. Unlike the browser agents and test runners it sits beside, it is one Go binary with no Node or Python runtime, it attaches to a tab you already have open, its commands are also mcp tools shipped with two skills as a Claude Code plugin, and every model-driven step goes through the `claude` cli, so no API key lives in the tool. What it finds on the way, the features, the data, the design system, the frontend security weaknesses, the bugs and the recordings, is stored per domain under `<store>/<host>/` as markdown with frontmatter naming the host, page and route, so a feature, a bug or a component can be recreated in another project from the file alone.

The reference lives in [.nimpress/](.nimpress/): the full [cli reference](.nimpress/cli.md), [stories and test files](.nimpress/story.md), the [architecture](.nimpress/architecture.md), the [overlay contract](.nimpress/overlay.md), the [vite plugin](.nimpress/vite-plugin.md), the [nimon-pr skill](.nimpress/pr-skill.md), the [landscape](.nimpress/landscape.md) comparing it to other tools, and a [changelog](.nimpress/changelog/) per release.

## Features

1. **Records with a drawn cursor and real intent**. `record start` captures the page as a screencast and `record stop --mp4 --gif` composes it with ffmpeg: the captions become chapters in the mp4, `zoom` writes a camera move applied in the composition so the live page and its coordinates never move, `focus` dims everything but the target, and an element carrying `data-nim-redact` or matching `NIMON_RECORD_REDACT` is pixelated. Clicks and keys are trusted browser events, so hover and focus states fire and the OS pointer never moves, the cursor travels a curved, eased path, and `overlay burst` throws confetti or a splash of emoji on each click or keystroke.

2. **One call per step of intent**. `run` carries every command line of a step in one call and stops at the first failure with its exit code. Targets resolve by `nim=` handle, role and name, label, test id, placeholder, text, css, xpath, a numbered `look` mark or `@x,y`, chain with `>>` and filter with `has-text`, `nth` or `visible`, and every action waits up to `--timeout` for its target to be visible, still, enabled and the element a click would hit.

3. **One browser, many tabs**. Sessions, commands, test workers and agents share the one browser running on a profile, each in a tab or a private context of its own, and leave the browser running when done; nimon never takes focus unless `open --focus` asks. `attach <url>` drives a tab you already have open, in a Chromium based browser over the DevTools protocol or in Zen, Firefox and the browsers built on it over WebDriver BiDi; otherwise nimon launches Brave, or the browser `nimon config set browser=<name|path>` names, on its own profile, and saves any triggered download into the store instead of a native save dialog.

4. **An mcp server and a Claude Code plugin from the same binary**. `nimon mcp` serves the commands as tools over stdio, each command's `Short` its description and its flags its input schema, and `shot` and `look marks` return their screenshot inline. `nimon plugin install` registers the plugin with the `nimon` and `nimon-pr` skills and the mcp server; `nimon-pr` reads what a pull request claims through `pr prepare`, finds where the change is reached and tries it in the browser, recorded, and `auto "<goal>"` hands a goal to the `claude` cli with the nimon skill.

5. **Writes and runs browser tests the way Playwright does, from one binary**. A test file is markdown, `tests/home.nimon.md`, with fixtures in the frontmatter, one test per section and before and after hooks, its steps the same command lines the cli takes; `expect` retries text, value, count, attribute, class, css, url, title, javascript and screenshot assertions, and `eval`, `network wait`, `network route` and `storage save|load` cover scripting, mocking and signing in. `tests run` runs the files on parallel workers, private contexts of the one running browser, with retries, a trace per test and junit and json reports; the same tests can be written as `.nimon.ts` in a small Playwright style, `tests import` converts Playwright specs and names every line it cannot map, `story start --codegen` turns what you click into a test file, and a story in plain language is replayed by `story run` with no model.

6. **Fast unless filming, and every step on record**. Commands run at full speed, with no drawn cursor motion, typing delay or settling, and switch to the human pace only while a recording runs or when asked with `--pace human`; tests always run fast. Every step a session takes, by an agent or a person, through the cli or the mcp, is kept in the project history with secrets masked, and `history export` turns a recorded check into a `.nimon.md`, a Playwright style `.nimon.ts` or a Playwright `.spec.ts`, so no test is written by hand.

7. **Charts a whole site into feature files**. `explore` walks every same-origin link and writes one markdown file per capability, with a stable selector and a how-to; `explore scan` and `explore list` do it without a model, and `explore page` and `explore site` let the claude cli name and describe each feature and add the flows and states the DOM walk cannot see.

8. **Collects data and describes the design**. `collect` pulls tables, definition lists, repeated components and the readable text, with the component and selector each came from, without a model; `design system` reads the live computed styles into a `DESIGN.md` of colours, type, shapes and components, and `design element` saves one element as a clipped image with its tokens, the reverse of building a design system.

9. **Audits a frontend you own**. `security` detects readable secrets, access-control risks, missing headers and weak cookies, each with a verify-and-fix step, without exploiting anything; `security noauth` refetches the API calls the session saw with no credentials, behind an explicit `--authorized`, and reports those that still answer with data.

10. **Fills and submits forms, and shows what went over the wire**. `mode read` refuses anything that looks like it changes state; `mode post`, or `--post` on `review` and `auto`, lets the agent fill and submit every form while deletes, payments and sign outs stay refused, and writes each submit with the steps, every request sent and received with credentials redacted, and how the page responded. `network` reads the same capture on its own: the live log, a page's traffic, and the records on file.

11. **Judges design and content against the project's own system**. `review page` runs the mechanical checks, then lets the claude cli test the page like a person and file one bug per defect with evidence: a `design` bug for a colour, font or spacing off the project's `DESIGN.md` and `PRODUCT.md` when they exist, a broken or overlapping region or a known anti-pattern, and a `content` bug for placeholder, untranslated, contradictory or invented text.

12. **Reviews a whole site in one browser**. `review site` and `explore site` discover every page first, from the walk and optionally from the repository's file router with `--repo`, store the list in `routes.json` for `--stored` reruns, then test `--parallel` pages at once, each in its own tab of the one browser, sharing its sign in. The run stays on the start host and stops with exit 4 when a page lands on a login, a tab that dies mid run is reopened and its page retried, and a run that cannot finish exits non zero naming the pages not done.

13. **Reads a page the way a person would**. `review read --prompt "<what to judge>"` lets the claude cli click, scroll, open menus and sub pages in read mode and judge from its own screenshots what the page is and says, whether the point lands, how the presentation reads and how the flow between pages feels, each claim grounded in a shot, into `reviews/<route>.md`.

14. **Preps a page for search, sharing, AI and everyone**. `prep` scores search metadata and keywords, what link unfurlers and AI crawlers read without javascript, the share image against each platform's limits, json-ld, llms.txt and robots.txt verdicts per bot, and accessibility and aria with a selector per finding, and renders the link as it unfurls on Google, Slack, Facebook, X, LinkedIn, Discord, iMessage and WhatsApp.

15. **Learns each host and only re-reads what changed**. A per-host model keeps page fingerprints, shared regions, a css class census and learned selectors in `site.json`, so shared chrome is written once under `_shared`, an unchanged page is skipped unless `--force`, and `report` gathers the features, data, prep, security and bugs of a host into one document that names what is new or gone since the last run.

16. **Sets up the machine it runs on**. `nimon tools` lists the browser, ffmpeg, claude and gh with the command that installs each one missing, `nimon tools install` runs Homebrew for every one missing or only those named, `nimon doctor` adds the config files, and `nimon plugin install` hands the two skills and the mcp server to Claude Code from the same binary.

17. **Edits any video**. `video edit <file>` works on a video from anywhere, a macOS screen recording included, with no browser session: `--audio` replaces the sound, `--follow-cursor` finds the OS cursor and lets the camera follow it at `--view`, and `--zoom-out auto` returns to the full frame at the first scene change.

## Installation

[![Download nimon](https://img.shields.io/badge/Download-nimon_for_macOS_and_Linux-6966da?style=for-the-badge&logo=github&logoColor=white&labelColor=1d1d33)](https://github.com/nimling/nimonstrate/releases/latest)

Download the archive for your machine from the [latest release](https://github.com/nimling/nimonstrate/releases/latest): `nimon-darwin-arm64` for Apple silicon, `nimon-darwin-amd64` for an Intel Mac, `nimon-linux-amd64` or `nimon-linux-arm64` for Linux. Each archive holds the one `nimon` binary. Put it on your `PATH`, let `nimon tools install` fetch ffmpeg, claude and gh, then register the Claude Code plugin with its two skills and the mcp server.

```sh
curl -LO https://github.com/nimling/nimonstrate/releases/latest/download/nimon-darwin-arm64.tar.gz
tar -xzf nimon-darwin-arm64.tar.gz
xattr -d com.apple.quarantine nimon 2>/dev/null || true
sudo mv nimon /usr/local/bin/nimon
nimon tools install
nimon plugin install
nimon doctor
```

Every `v*` tag runs the [Release](.github/workflows/release.yml) workflow, which builds the overlay, runs the tests, cross compiles the four binaries and attaches them with a `checksums.txt` to the GitHub release.

### Requirements

1. A **browser**, which nimon never installs. Chromium based, driven over the DevTools protocol: Brave, Chrome and Edge with their Beta, Nightly, Dev and Canary channels, Chromium, Thorium, Arc, Dia, Vivaldi, Opera, Opera GX, Comet, Helium and Yandex. Firefox based, driven over WebDriver BiDi: Zen, Firefox with Developer Edition and Nightly, LibreWolf, Waterfox and Floorp. `nimon config set browser=<name|path>` picks it; Safari and other WebKit browsers serve no remote protocol and are not driven.
2. **ffmpeg** for composing mp4 and gif recordings; without it a recording stays as frames.
3. The **`claude` cli** for the model-driven commands, `auto` and the describe passes in `explore`, `review` and `chart`, which carries the login so no API key lives in `nimon`.
4. **gh** for `pr prepare`.

`nimon tools` shows which are present and `nimon tools install` installs the missing ones with [Homebrew](https://brew.sh); `nimon doctor` runs the same checks and adds the global and project config files.

## Usage

`nimon open` starts a session daemon that holds the browser tab, and every other command is a thin client of it, so the browser stays open across commands. Record a feature with one `run` per step of intent, then compose the video:

```sh
nimon open http://localhost:5173/checkout
nimon record start --name apply-coupon
nimon run 'caption "Apply the coupon"' \
          'type label="Coupon" SUMMER25' \
          'click role=button[name="Apply"]' \
          'expect css=#out text:"Discount applied"' \
          'zoom css=#out'
nimon record stop --mp4 --gif
nimon close
```

The recording is a folder under `<store>/localhost-5173/recordings/` with `apply-coupon.mp4`, `apply-coupon.gif`, the frames, `timeline.json`, `steps.json`, `console.json`, `network.json` and a `report.md` of the steps. `nimon look` lists what can be clicked, as text, and `nimon look marks` adds a screenshot with each target numbered for `ref=<n>`.

Walk a site and read back what was found:

```sh
nimon open https://example.com/               # launch or attach, go to the route
nimon explore site https://example.com/       # one markdown file per feature, with a how-to
nimon collect site                            # tables, lists and readable text as data
nimon design system https://example.com/      # a DESIGN.md read from the live styles
nimon report https://example.com/             # one document of it all, with a regression diff
```

Everything lands under `<store>/<host>/`, where the store is the project's `.nimon` folder or `~/.nimon` outside a project: `features/`, `data/`, `design/`, `security/`, `bugs/`, `prep/`, `stories/`, `recordings/`, `downloads/` and `report.md`. `nimon help` prints the full manual; `nimon page show <url>` gathers everything stored about one page.

### Technologies

`nimon` is one Go binary that drives the browser over the DevTools protocol or WebDriver BiDi, plus one TypeScript package, `packages/nimonstrate-vite`, carrying the overlay it embeds and a Vite plugin.

1. **Go**. One static binary per platform holding the cli, the session daemon on a unix socket, the recorder and compositor and the mcp server, with the overlay and the two skills embedded by `go:embed`. [docs](https://go.dev/doc/)

2. **Cobra**. The command tree the other surfaces are derived from: a command's `Short` and flags are both its help and its mcp tool. [docs](https://cobra.dev/)

3. **chromedp** and **cdproto**. Drive any Chromium browser over the Chrome DevTools Protocol with no external driver, so `nimon` launches or attaches to a real browser directly. [docs](https://pkg.go.dev/github.com/chromedp/chromedp)

4. **WebDriver BiDi**. The protocol Zen, Firefox and the browsers built on it are driven over, on a websocket client inside the binary, so they need no geckodriver. [docs](https://w3c.github.io/webdriver-bidi/)

5. **nimbody**. The shared cli module that gives `nimon` its output, exit codes, layered config, mcp server and Claude Code plugin. [docs](https://github.com/nimling/nimbody)

6. **TypeScript**. The overlay: the drawn cursor, click ripples, keycaps, captions, the spotlight and the target resolver, in a closed shadow root of an isolated world the page cannot reach. [docs](https://www.typescriptlang.org/docs/)

7. **Vite**. Builds the overlay to the single IIFE the Go binary embeds, and the `@nimling/nimonstrate-vite` Vite plugin adds `data-nim` tags, a clickable index and a manifest to a Vue or Svelte project. [docs](https://vite.dev/)

8. **ffmpeg**. Encodes the composed frames to an h264 mp4 with the captions as chapters, and renders the gif from it with a generated palette. [docs](https://ffmpeg.org/documentation.html)

9. **The Anthropic `claude` cli**. Runs the model-driven passes in print mode, so the describe, review and `auto` steps need no API key in the tool. [docs](https://code.claude.com/docs/en/overview)

10. **Model Context Protocol**. `nimon mcp` serves the commands as tools over stdio to Claude Code or any other mcp host. [docs](https://modelcontextprotocol.io/)

## Examples

1. **Try a pull request and record it for the review.** `pr prepare` writes what the pull request claims, the surface it changes and the proposed stories under `.nimon/pr/<key>/`; `service up` starts the app from `.nimon/services.json`, and the change is tried on a recording. In Claude Code the `nimon-pr` skill runs this flow from the pull request number.

   ```sh
   nimon pr prepare 42
   nimon service up
   nimon open http://localhost:5173/checkout
   nimon record start --name pr-42
   nimon run 'caption "The coupon applies"' 'type label="Coupon" SUMMER25' 'click role=button[name="Apply"]' 'expect css=#out text:"Discount applied"' 'focus css=#out' 'zoom css=#out'
   nimon record stop --mp4 --gif
   ```

2. **Record a repeatable flow as a story.** `story start` journals the commands you run and each caption starts a step; `story stop` writes the story, and `story run` replays it with a video and writes the result back.

   ```sh
   nimon story start apply-coupon --gif
   nimon run 'caption "Enter the coupon"' 'type label="Coupon" SUMMER25'
   nimon run 'caption "Apply it"' 'click role=button[name="Apply"]'
   nimon story stop
   nimon story run apply-coupon --every 30m
   ```

3. **Test a page on every change.** Write `tests/home.nimon.md`, or record one with `story start home --codegen` and `story stop --file tests/home.nimon.md`, or bring Playwright specs over with `tests import`, then run every test file on parallel workers with reports and traces.

   ```sh
   nimon tests import e2e --out tests --base-url http://localhost:5173
   nimon tests list
   nimon tests run --workers 4 --retries 1 --reporter list,junit,json --trace on
   ```

4. **Document and audit a logged-in app.** `attach` or `open` the page, then run the full pass. Features, data, design, a security audit and a report land under `<store>/<host>/`, and any export the app triggers is saved into `downloads/`.

   ```sh
   nimon open https://dash.example.com/
   nimon explore site --security --design
   nimon collect site
   nimon security site
   nimon report
   ```

A feature file and a bug file carry `host`, `page`, `route` and `url` frontmatter, so a feature, a bug with its screenshot, or a captured element with its design tokens can be read and recreated in another project. The [Check](.github/workflows/check.yml) workflow drives the coupon flow above against [test/smoke.html](test/smoke.html) headless on every push to main and every pull request. The cli reference is in [.nimpress/cli.md](.nimpress/cli.md) and the comparison to other browser-agent and scraping tools is in [.nimpress/landscape.md](.nimpress/landscape.md).
