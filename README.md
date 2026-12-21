<div align="center">
  <img src="./logo.svg" alt="nimon" width="200" height="200" />

  <h1>nimon</h1>

  <span><i>Drive a real browser through a feature or a fix, and hand the review an mp4 or gif of it, from a terminal or from an agent over mcp.</i></span>

  [![Check](https://github.com/nimling/nimonstrate/actions/workflows/check.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/check.yml)
  [![Release](https://github.com/nimling/nimonstrate/actions/workflows/release.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/release.yml)
  [![Docs](https://github.com/nimling/nimonstrate/actions/workflows/docs.yml/badge.svg)](https://github.com/nimling/nimonstrate/actions/workflows/docs.yml)
</div>

<div align="center">

  [About](#about) · [Features](#features) · [Installation](#installation) · [Usage](#usage) · [Where things live](#where-things-live)

</div>

## About

`nimon` drives a real browser on your machine, Chromium or Firefox based, with a drawn cursor and keyboard, asserts what it sees, and composes the run into an mp4 or gif for the review. It is one Go binary with no Node or Python runtime. It attaches to a tab you already have open, its commands are also mcp tools shipped with two skills as a Claude Code plugin, and every step a model drives goes through the `claude` cli, so no API key lives in the tool.

The reference is in [.nimpress/](.nimpress/): the [cli reference](.nimpress/cli.md), [stories and test files](.nimpress/story.md), the [architecture](.nimpress/architecture.md), the [overlay contract](.nimpress/overlay.md), the [vite plugin](.nimpress/vite-plugin.md), the [nimon-pr skill](.nimpress/pr-skill.md), the [landscape](.nimpress/landscape.md) and a [changelog](.nimpress/changelog/) per release.

## Features

1. **Records a flow.** `record start` and `record stop --mp4 --gif` compose a screencast with captions as chapters, `zoom` and `focus` as camera moves, and redaction of marked elements. Clicks and keys are trusted browser events, and the OS pointer never moves.
2. **One call per step.** `run` carries every command line of a step in one call and stops at the first failure. Targets resolve by role and name, label, test id, text, css, xpath, a numbered `look` mark or `@x,y`, and every action waits for its target to be actionable.
3. **One browser, many tabs.** Sessions, test workers and agents share the one browser running on a profile, each in its own tab. `attach` drives a tab you already have open, over the DevTools protocol or WebDriver BiDi.
4. **An mcp server and a Claude Code plugin from the same binary.** `nimon mcp` serves the commands as tools; `shot`, `look marks` and `run` return their pictures in the result. `nimon plugin install` registers the plugin with the `nimon` and `nimon-pr` skills.
5. **Browser tests.** A test file is markdown, `tests/home.nimon.md`, or a small Playwright style `.nimon.ts`. `tests run` runs them on parallel workers with retries, traces and junit and json reports; `tests import` converts Playwright specs, and `history export` turns a recorded check into a test.
6. **Charts, collects and describes a site.** `explore` writes one markdown file per feature, `collect` pulls tables, lists and text, `design system` reads the live styles into a `DESIGN.md`, and `report` gathers a host into one document with what changed since the last run.
7. **Reviews and audits.** `review` files one bug per defect with evidence, `prep` scores search, sharing and accessibility, and `security` reports readable secrets, missing headers and weak cookies of a frontend you own, without exploiting anything.
8. **Guards what it changes.** `mode read` refuses anything that changes state; `mode post` fills and submits forms while deletes, payments and sign outs stay refused, and writes what went over the wire.
9. **Cleans up after itself.** What a session produces is temp data, removed when the session closes; `nimon cache get` shows what is held and `nimon cache delete` removes it.

## Installation

[![Download nimon](https://img.shields.io/badge/Download-nimon_for_macOS_and_Linux-6966da?style=for-the-badge&logo=github&logoColor=white&labelColor=1d1d33)](https://github.com/nimling/nimonstrate/releases/latest)

### Homebrew

The tap installs the binary for your machine with shell completion. Homebrew loads a formula from a tap outside its own only once the tap is trusted.

```sh
brew tap nimling/tap
brew trust nimling/tap
brew install nimling/tap/nimon
nimon tools install
nimon plugin install
nimon doctor
```

`brew upgrade nimon` follows each release: on every tag the Release workflow renders `Formula/nimon.rb` with `scripts/homebrew-formula.sh` and pushes it to [nimling/homebrew-tap](https://github.com/nimling/homebrew-tap).

### From the release

Download the archive for your machine from the [latest release](https://github.com/nimling/nimonstrate/releases/latest): `nimon-darwin-arm64`, `nimon-darwin-amd64`, `nimon-linux-amd64` or `nimon-linux-arm64`. Each holds the one `nimon` binary.

```sh
curl -LO https://github.com/nimling/nimonstrate/releases/latest/download/nimon-darwin-arm64.tar.gz
tar -xzf nimon-darwin-arm64.tar.gz
xattr -d com.apple.quarantine nimon 2>/dev/null || true
sudo mv nimon /usr/local/bin/nimon
nimon tools install
nimon plugin install
nimon doctor
```

### Requirements

1. A **browser**, which nimon never installs. Chromium based: Brave, Chrome, Edge, Chromium, Arc, Vivaldi, Opera and their channels. Firefox based: Zen, Firefox, LibreWolf, Waterfox and Floorp. `nimon config set browser=<name|path>` picks it. Safari and other WebKit browsers are not driven.
2. **ffmpeg** for composing mp4 and gif; without it a recording stays as frames.
3. The **`claude` cli** for the commands a model drives: `auto` and the describe passes in `explore`, `review` and `chart`.
4. **gh** for `pr prepare`.

`nimon tools` shows which are present and `nimon tools install` installs the missing ones with [Homebrew](https://brew.sh).

## Usage

`nimon open` starts a session daemon that holds the browser tab, and every other command is a thin client of it. Record a feature with one `run` per step, then compose the video:

```sh
nimon open http://localhost:5173/checkout
nimon record start --name apply-coupon
nimon run 'caption "Apply the coupon"' \
          'type label="Coupon" SUMMER25' \
          'click role=button[name="Apply"]' \
          'expect css=#out text:"Discount applied"' \
          'zoom css=#out'
nimon record stop --mp4 --gif
nimon record list
nimon record export <id>
nimon close
```

`record stop` composes the video in the temp folder of the session; `record export <id>` keeps it under `.nimonstrate/<host>/recordings/`. `nimon look` lists what can be clicked, as text, and `nimon look marks` adds a screenshot with each target numbered for `ref=<n>`.

Walk a site and read back what was found:

```sh
nimon open https://example.com/
nimon explore site https://example.com/
nimon collect site
nimon design system https://example.com/
nimon report https://example.com/
```

Run the tests of a project:

```sh
nimon tests import e2e --out tests --base-url http://localhost:5173
nimon tests run --workers 4 --retries 1 --reporter list,junit,json --trace on
```

`nimon help` prints the manual, and `nimon skill get references/<file>.md` prints one of its reference pages.

## Where things live

1. **Temp**, `<tmp>/nimon/`: profiles, disk caches, and the shots, recordings and downloads of each session. Removed when the session closes and no browser runs on the profile.
2. **The store**, `.nimonstrate/` in the working folder, never in git: only what is marked to keep. `open --store` keeps the profile, `shot --store` the png, `record export` the recording, and what `explore`, `collect`, `design`, `security`, `review`, `prep` and `report` write lands under `.nimonstrate/<host>/`.
3. **Project source**, `.nimon/`: stories, `services.json`, `config.yaml` and the screenshot baselines.
4. **Home**, `~/.nimon/`: only the config, the run registry and pointers to every store.

The module is built on [nimbody](https://github.com/nimling/nimbody) for output, exit codes, config, the mcp server and the plugin, on chromedp for the DevTools protocol, and on a WebDriver BiDi client of its own.
