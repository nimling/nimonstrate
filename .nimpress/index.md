---
title: nimonstrate
description: "Drive a real browser through a feature and keep what you find, features, data, design, security and a recording, stored per domain as markdown."
tags: nimon, nimonstrate, browser, testing, recording, scraping, claude
order: 1
lastUpdated: true
---

`nimon` is one Go binary that opens a real browser on your machine, Chromium or Firefox based, walks a page or a whole site with a drawn cursor and keyboard, and writes down what it sees as markdown: the features, the data, the design system, the frontend security weaknesses, the bugs and a recording. The same binary is an mcp server and ships the `nimon` and `nimon-pr` skills as a Claude Code plugin, and every model-driven step runs through the `claude` cli, so no API key lives in the tool.

**Repository**: [nimling/nimonstrate](https://github.com/nimling/nimonstrate) · **Download**: [latest release](https://github.com/nimling/nimonstrate/releases/latest)

## Install

1. Download `nimon-darwin-arm64.tar.gz` (Apple silicon), `nimon-darwin-amd64.tar.gz` (Intel Mac) or `nimon-linux-amd64.tar.gz` / `nimon-linux-arm64.tar.gz` from the latest release.
2. Unpack it onto your `PATH`, clearing the macOS quarantine flag on the way.
3. `nimon tools install` installs ffmpeg, claude and gh with Homebrew where they are missing.
4. `nimon plugin install` registers the plugin, its two skills and the mcp server with Claude Code.

```sh
curl -LO https://github.com/nimling/nimonstrate/releases/latest/download/nimon-darwin-arm64.tar.gz
tar -xzf nimon-darwin-arm64.tar.gz
xattr -d com.apple.quarantine nimon 2>/dev/null || true
sudo mv nimon /usr/local/bin/nimon
nimon tools install
nimon plugin install
nimon doctor
```

The browser is the one thing nimon never installs. A Chromium based browser is driven over the DevTools protocol: Brave, Chrome and Edge with their Beta, Nightly, Dev and Canary channels, Chromium, Thorium, Arc, Dia, Vivaldi, Opera, Opera GX, Comet, Helium and Yandex. A Firefox based one is driven over WebDriver BiDi: Slyb, Zen, Firefox with Developer Edition and Nightly, LibreWolf, Waterfox and Floorp. `nimon config set browser=<name|path>` picks it; Safari and other WebKit browsers serve no remote protocol and are not driven.

## What it does

A session produces temp data that goes when the session closes. Only what you mark to keep, and what the commands below write, lives in the store, `.nimonstrate/` of the working folder, as `<store>/<host>/<kind>/`; project source such as stories and services is `.nimon/`. The layout is in [cli.md](./cli.md).

| Area | Commands | What they leave |
|---|---|---|
| Drive | `open`, `attach`, `go`, `click`, `fill`, `type`, `press`, `run`, `look` | nothing; the session daemon keeps one tab open across commands |
| Chart | `explore page\|site`, `chart page\|site`, `features` | `features/`, one file per capability with a selector and a how-to |
| Data and design | `collect page\|site`, `design system\|element` | `data/`, `design/DESIGN.md` and clipped element images with their tokens |
| Audit | `security page\|site`, `security noauth --authorized`, `prep page\|site` | `security/` findings with a verify and fix step, `prep/` search, share, AI crawler and accessibility verdicts |
| Review | `review page\|site`, `review read`, `bugs` | `bugs/` with a screenshot each, `reviews/<route>.md` |
| Record | `record start\|stop\|export`, `caption`, `zoom`, `spotlight`, `story start\|stop\|run`, `video edit` | `recordings/` mp4 and gif with chapters once exported, stories in `.nimon/<host>/stories`, an edited mp4 beside the video |
| Test | `tests list\|run`, `expect`, `network route\|wait`, `storage save\|load` | junit and json reports and a trace per test, in a temp folder unless `--output` names one |
| Machine | `tools`, `tools install`, `doctor`, `plugin install`, `skill install` | nothing, it reads and sets up this machine |

`nimon help` prints the full manual and `nimon <command> --help` the flags of one command. A terminal gets a table, a pipe and the mcp get json.

## Pages

1. [The nimon cli](./cli.md): every command and flag, the target grammar, the store and the config keys.
2. [Stories and test files](./story.md): processes in natural language replayed as tests, and markdown test files.
3. [Architecture](./architecture.md): the binary, the session daemon, the recorder and the mcp server.
4. [Overlay contract](./overlay.md): the injected overlay, its api and the target resolver.
5. [Vite plugin](./vite-plugin.md): `data-nim` tags for Vue and Svelte, injected in dev and stripped from a build.
6. [The nimon-pr skill](./pr-skill.md): trying a pull request in the browser, recorded.
7. [Landscape](./landscape.md): what other browser tools do and what nimon takes from each.

## Releases

`just deploy [major|minor|patch]` bumps `NIMON_VERSION` in `.env` with sbump and pushes the `v*` tag. The tag runs the Release workflow, which builds the overlay, runs the tests, cross compiles the four binaries and attaches them with a `checksums.txt` to the GitHub release. `just install` and `just plugin` then refresh the local binary and the plugin.
