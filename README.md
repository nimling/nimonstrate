<div align="center">
  <img src="./logo.svg" alt="nimon" width="200" height="200" />

  <h1>nimon</h1>

  <span><i>Drive a real browser through a feature, and keep what you find: features, data, design, security and a recording, stored per domain as markdown.</i></span>

  <p>

[![Check](https://github.com/nimling/nimonstrate/actions/workflows/check.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/check.yml)
[![Release](https://github.com/nimling/nimonstrate/actions/workflows/release.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/release.yml)

  </p>

  <p>

[![Download nimon](https://img.shields.io/badge/Download-nimon_for_macOS_and_Linux-6966da?style=for-the-badge&logo=github&logoColor=white&labelColor=1d1d33)](https://github.com/nimling/nimonstrate/releases/latest)

  </p>
</div>

<div align="center">

[About](#about) · [Features](#features) · [Installation](#installation) · [Usage](#usage) · [Examples](#examples)

</div>

## About

`nimon` opens a real browser on your machine, walks a page or a whole site with a drawn cursor and keyboard, and writes down what it sees as readable markdown: the features, the data, the design system, the frontend security weaknesses, and a recording. It is a scraper, a UI tester, a demo recorder, a page prepper and a security auditor in one binary.

It is different from the browser-agent and scraping tools it sits beside in three ways: it is a single Go binary with no Node or Python runtime to drive it, every model-driven step goes through the `claude` cli so no API key is stored in the tool, and everything it finds is stored per domain under `<store>/<host>/` with frontmatter naming the host, page and route, so a feature, a bug or a component can be recreated in another project from the file alone. The help and explanations live in [.nimpress/](.nimpress/), published behind the developer login under [tools/nimon on developer.samna.io](https://developer.samna.io/tools/nimon): the full [cli reference](.nimpress/cli.md), [stories and test files](.nimpress/story.md), the [architecture](.nimpress/architecture.md), the [overlay contract](.nimpress/overlay.md), the [vite plugin](.nimpress/vite-plugin.md), the [nimon-pr skill](.nimpress/pr-skill.md), the [landscape](.nimpress/landscape.md) comparing it to other tools, and a changelog per release; [docs/plan.md](docs/plan.md) is the original build plan.

## Features

1. **Charts a whole site into feature files**. `explore` walks every same-origin link and single-page-app route and writes one markdown file per capability, with a stable selector and a how-to, so a page's functionality is captured without a model where it can be and described by one where it helps.

2. **Collects data and describes the design**. `collect` pulls tables, lists and readable text with the component and selector each came from; `design` reads the live computed styles into a `DESIGN.md` and saves clipped element images with their tokens, the reverse of building a design system.

3. **Audits a frontend you own**. `security` detects readable secrets, access-control risks, missing headers and weak cookies, each with a verify-and-fix step, without exploiting anything; `security noauth` flags unauthenticated endpoints behind an explicit `--authorized`.

4. **Records with a drawn cursor and real intent**. Clicks and keys are trusted events so hover and focus states fire, the OS pointer never moves, zoom and spotlight are applied when the video is composed so coordinates stay exact, captions become chapter markers in the mp4, and `overlay burst` throws confetti or a splash of emoji on each click or keystroke.

5. **Learns each host and only re-reads what changed**. A per-host model keeps page fingerprints, shared regions, a css class census and learned selectors, so shared chrome is written once, unchanged pages are skipped, and `report` names what is new or gone since the last run.

6. **One browser, many tabs**. Every session, command, test worker and agent opens a tab in the one browser running on its profile and leaves it running when done; a session drives one tab, the one its name held before or one no other session holds, opening a background tab only when every tab is taken, with `--new-browser` and `--new-tab` to opt out, and nimon never takes focus; `attach <url>` drives a tab you already have open; otherwise it launches Brave, or the Chromium browser `nimon config set browser=<name|path>` names, on its own profile, once, and routes any triggered download into the store instead of a native save dialog.

7. **Preps a page for search, sharing, AI and everyone**. `prep` scores search metadata and keywords, what link unfurlers and AI crawlers read without javascript, the share image against each platform's limits, json-ld, llms.txt and robots.txt verdicts per bot, and accessibility and aria with a selector per finding, and renders the link as it unfurls on Google, Slack, Facebook, X, LinkedIn, Discord, iMessage and WhatsApp.

8. **Fills and submits forms, and shows what went over the wire**. `mode post`, or `--post` on `review` and `auto`, lets the agent fill every form and submit it while deletes, payments and sign outs stay refused; each submit waits for the page to answer and writes a markdown record of the steps, every request sent and received with credentials redacted, and how the page responded. `network` reads the same capture on its own: the live log, a page's traffic, and the records on file.

9. **Judges design and content against the project's own system**. `review` reads the project's `DESIGN.md` and `PRODUCT.md` when they exist and files a `design` bug for a colour, font or spacing off the system, a component unlike its siblings, a broken or overlapping region, or a known anti-pattern, and a `content` bug for placeholder, untranslated, contradictory or invented text.

10. **Reviews a whole site in one browser**. `review site` and `explore site` discover every page first, from the walk and optionally from the repository's file router with `--repo`, store the list in `routes.json` for `--stored` reruns, then test `--parallel` pages at once, each in its own tab of the one browser, sharing its sign in. The run stays on the start host and stops with exit 4 when a page lands on a login. A browser that dies mid run is reopened on its profile and the page retried, a run that cannot finish exits non zero, and sessions a run opens close their tabs with it while the browser keeps running; `sessions` and `close --stale` show and clean what is left.

11. **Reads a page the way a person would**. `review read --prompt "<what to judge>"` lets the agent click, scroll, open menus and sub pages in read mode, take screenshots and look at them, then write what it thinks the page is and says, whether the point lands, what the product is, how the presentation reads, how intuitive it is and how the flow between pages feels, each claim grounded in a shot, to `reviews/<route>.md`; `--depth` reads the sub pages too and sums up the flow in `reviews/index.md`.

12. **Writes and runs browser tests the way Playwright does, from one binary**. A test file is markdown, `tests/home.nimon.md`, with fixtures in the frontmatter, one test per section and before and after hooks, its steps the same command lines the cli takes. Locators by role and name, text, label, placeholder, test id, css and xpath chain with `>>` and filter with `has-text`, `nth` and `visible`; every action waits for its target to be visible, still and enabled, and runs instantly; `expect` retries text, value, count, attribute, class, css, url, title, javascript and screenshot assertions; `eval`, `network wait`, `network route` and `storage save|load` cover scripting, mocking and signing in. `tests run` runs them on parallel workers, private contexts of the one running browser, with retries, a trace per test and junit and json reports, and `story start --codegen` turns what you click into a test file. The same tests can be written as `.nimon.ts` in a small Playwright style, and `tests import` converts Playwright specs, naming every line it cannot map.

13. **Fast unless filming, and every step on record**. Commands run at full speed, with no drawn cursor motion, typing delay or settling, and switch to the human pace only while a recording runs or when asked with `--pace human`; tests always run fast. Every step a session takes, by an agent or a person, through the cli or the mcp, is kept in the project history with secrets masked, and `history export` turns a recorded check into a `.nimon.md`, a Playwright style `.nimon.ts` or a Playwright `.spec.ts`, so no test is written by hand.

13. **Sets up the machine it runs on**. `nimon tools` lists the browser, ffmpeg, claude and gh with the command that installs each one missing, and `nimon tools install` runs Homebrew for every one missing or only those named; `nimon doctor` adds the config files, and `nimon plugin install` hands the two skills and the mcp server to Claude Code from the same binary.

## Installation

Download the archive for your machine from the [latest release](https://github.com/nimling/nimonstrate/releases/latest): `nimon-darwin-arm64` for Apple silicon, `nimon-darwin-amd64` for an Intel Mac, `nimon-linux-amd64` or `nimon-linux-arm64` for Linux. The repository is private, so the link and `gh release download` need a GitHub login with access to `nimling/nimonstrate`. Put `nimon` on your `PATH`, let `nimon tools install` fetch ffmpeg, claude and gh, then register the Claude Code plugin with its two skills and the mcp server.

```sh
gh release download --repo nimling/nimonstrate --pattern 'nimon-darwin-arm64.tar.gz'
tar -xzf nimon-darwin-arm64.tar.gz
xattr -d com.apple.quarantine nimon
sudo mv nimon /usr/local/bin/nimon
nimon tools install
nimon plugin install
nimon doctor
```

Every `v*` tag `just deploy` pushes runs the [Release](.github/workflows/release.yml) workflow, which builds the overlay, runs the tests, cross compiles the four binaries and attaches them with a `checksums.txt` to the GitHub release.

To build from a clone instead, `just build` builds the embedded overlay with pnpm and compiles the Go binary into `bin/`, and `just install` puts `nimon` on your `PATH`:

```sh
git clone git@github.com:nimling/nimonstrate.git
cd nimonstrate
just build && just install
nimon tools install
nimon plugin install
```

### Requirements

1. A **Chromium based browser**: Brave, Chrome, Edge, Arc, Chromium, Vivaldi, or any other `nimon config set browser=<name|path>` points at. nimon drives it over the DevTools protocol and never installs one.
2. **ffmpeg** for composing mp4 and gif recordings, the **`claude` cli** for the model-driven commands (`auto`, and the describe passes in `explore`, `review` and `chart`), which carries the login so no API key lives in `nimon`, and **gh** for `pr prepare`. `nimon tools` shows which are present and `nimon tools install` installs the missing ones with [Homebrew](https://brew.sh).
3. To build from a clone: **Go 1.26+**, **pnpm** and **just**.

`nimon doctor` runs the same checks as `nimon tools` and adds the global and project config files.

## Usage

Open a browser, walk a site, and read back what was found. Every command is a thin client of the session daemon `open` starts, so the browser stays open across commands.

```sh
nimon open https://example.com/               # launch or attach, go to the route
nimon explore site https://example.com/       # one markdown file per feature, with a how-to
nimon collect site                            # tables, lists and readable text as data
nimon design system https://example.com/      # a DESIGN.md read from the live styles
nimon report https://example.com/             # one document of it all, with a regression diff
```

Batch a whole step into one call with `run`, and target elements by handle, role, text, label, css, a numbered `look` mark or coordinates:

```sh
nimon run 'caption "Apply the coupon"' \
          'type label="Coupon" SUMMER25' \
          'click role=button[name="Apply"]' \
          'expect css=#out text:"Discount applied"'
```

Everything lands under `<store>/<host>/`, where the store is the project's `.nimon` folder or `~/.nimon` outside a project: `features/`, `data/`, `design/`, `security/`, `bugs/`, `prep/`, `stories/`, `recordings/`, `downloads/` and `report.md`. `nimon help` prints the full manual; `nimon page show <url>` gathers everything stored about one page.

### Technologies

`nimon` is one Go binary that drives the browser over the DevTools protocol, plus one npm package carrying the overlay it embeds and a Vite plugin.

1. **Go** with **Cobra**. The whole agent surface: the cli, the session daemon over a unix socket, the recorder and compositor, and the mcp server. [docs](https://cobra.dev/)

2. **chromedp** and **cdproto**. Drives any Chromium browser over the Chrome DevTools Protocol, no external driver, so `nimon` launches or attaches to a real browser directly. [docs](https://pkg.go.dev/github.com/chromedp/chromedp)

3. **TypeScript** and **Vite**. The overlay, built to a single IIFE the Go binary embeds with `go:embed`, and the `@nimling/nimonstrate-vite` plugin that adds `data-nim` tags, a clickable index and a manifest to a Vue or Svelte project. [docs](https://vite.dev/)

4. **ffmpeg**. Composes the screencast frames into mp4 and gif, applies the camera zoom and redaction, and writes chapter markers. [docs](https://ffmpeg.org/documentation.html)

5. **The Anthropic `claude` cli**. Runs the model-driven passes, so the describe, review and `auto` steps need no API key in the tool. [docs](https://docs.claude.com/en/docs/claude-code/overview)

## Examples

1. **Document and audit a logged-in app.** `attach` or `open` the page, then run the full pass. Features, data, design, a security audit and a report land under `~/.nimon/<host>/`, and any export the app triggers is saved into `downloads/`.

   ```sh
   nimon open https://dash.example.com/
   nimon explore site --security --design
   nimon collect site
   nimon security site
   nimon report
   ```

2. **Record a repeatable flow as a story.** `story start` journals the commands you run and each caption starts a step; `story stop` writes the story, and `story run` replays it with a video and writes the result back.

   ```sh
   nimon story start apply-coupon --gif
   nimon run 'caption "Enter the coupon"' 'type label="Coupon" SUMMER25'
   nimon run 'caption "Apply it" ' 'click role=button[name="Apply"]'
   nimon story stop
   nimon story run apply-coupon --every 30m
   ```

3. **Test a page on every change.** Write `tests/home.nimon.md`, or record one with `story start home --codegen` and `story stop --file tests/home.nimon.md`, then run every test file on parallel workers with reports and traces.

   ```sh
   nimon tests list
   nimon tests run --workers 4 --retries 1 --reporter list,junit,json --trace on
   ```

Each stored file carries `host`, `page`, `route` and `url` frontmatter, so a feature file, a bug with its screenshot, or a captured element with its design tokens can be read and recreated in another project. The cli reference is in [.nimpress/cli.md](.nimpress/cli.md) and the comparison to other browser-agent and scraping tools is in [.nimpress/landscape.md](.nimpress/landscape.md).
