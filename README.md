# nimon

**Drive a real browser through a feature, and keep what you find.** `nimon` opens a real browser on your machine, walks a page or a whole site with a drawn cursor and keyboard, and writes down what it sees: the features, the data, the design, the security weaknesses, and a recording. One Go binary, no Node or Python to run it, and every model-driven step goes through the `claude` cli so no API key lives in the tool.

It is a scraper, a UI tester, a demo recorder, a page prepper and a frontend security auditor in one, and it stores everything per domain as markdown you can read, diff and recreate from.

```
nimon open https://example.com/
nimon explore site https://example.com/      # one markdown file per feature, with a how-to
nimon collect site                           # tables, lists and readable text as data
nimon review site                            # bugs, each with steps and a screenshot or gif
nimon security site https://example.com/     # frontend audit of a site you own
nimon design system https://example.com/     # a DESIGN.md read from the live styles
nimon report https://example.com/            # one document of it all, with a regression diff
```

## Install

Needs Go, `ffmpeg`, a Chromium browser, and the `claude` cli for the model-driven commands. `pnpm` builds the overlay.

```
git clone git@github.com:nimling/nimonstrate.git
cd nimonstrate
just build && just install        # builds the overlay, the binary, puts nimon on your PATH
nimon plugin install              # installs the Claude Code plugin: the skills and the mcp server
nimon doctor                      # checks the browser, ffmpeg, claude, gh and the config
```

`nimon doctor` tells you what is missing and how to get it.

## How it works

`nimon open` launches the machine's default browser (or the first Chromium one, or `NIMON_BROWSER`) on its own profile, with a session daemon behind it. Every other command is a thin client of that daemon, so the browser stays open across commands. `nimon attach <url>` finds a tab you already have open and drives that one instead, when it exposes a DevTools port.

The cursor is drawn by an overlay injected into an isolated world; the OS pointer never moves. Clicks and keys are trusted events, so hover and focus states fire. Zoom and spotlight dimming are illustrated for recordings and applied when the video is composed, so coordinates stay exact.

Targets resolve in a fixed order: a `data-nim` handle, a role and name, a label, visible text, a css selector, a numbered mark from the last `look`, or raw coordinates. `nimon run` batches many commands into one call so an agent does a whole step at once.

## What it produces

Everything a page produces is stored per host under `<store>/<host>/`, where the store is the project's `.nimon` folder or `~/.nimon` outside a project:

| Folder | Written by | What it holds |
|---|---|---|
| `features/` | `explore` | one markdown file per capability, frontmatter for where it is and what it does, with a how-to |
| `data/` | `collect` | tables, lists, definition lists and readable text, with the component and selector each came from |
| `security/` | `security` | findings: readable secrets, access-control risks, missing headers, each with a verify-and-fix step |
| `bugs/` | `review` | defects with steps, expected, actual, and a screenshot or gif |
| `design/`, `DESIGN.md` | `design` | element images with computed tokens, and the host's design system in the impeccable format |
| `prep/` | `prep` | a readiness score: search, embed, app and accessibility |
| `stories/` | `story` | repeatable flows, recorded by doing them, replayed with a video |
| `recordings/` | `record` | frames, timeline, mp4 and gif with chapter markers |
| `downloads/` | export triggers | files a page downloads, saved automatically with a source sidecar |
| `report.md` | `report` | one document of it all, with what changed since the last run |

Every file opens with frontmatter naming `host`, `page`, `route` and `url`, so any one of them says which site and page it belongs to, and can be used to recreate the thing elsewhere.

## The command surface

- **Session**: `open`, `attach`, `browsers`, `status`, `close`, `service`, `resize`, `pace`, `still`, `mode`, `login`
- **Drive**: `go`, `click`, `move`, `drag`, `scroll`, `type`, `press`, `select`, `upload`, `wait`, `expect`, `dialog`, `run`, `download`
- **See**: `look`, `shot`, `inspect`
- **Illustrate and record**: `caption`, `focus`, `zoom`, `overlay`, `record`
- **Chart and describe**: `chart`, `explore`, `collect`, `prep`, `design`, `report`
- **Test**: `story`, `tests`, `pr prepare`, `auto`
- **Audit your own app**: `security`, with `security noauth` behind `--authorized`
- **Model**: `site` (the learned host model), `page` (everything stored about a page)
- **Tooling**: `doctor`, `skill`, `plugin`, `mcp`, `completion`, `version`, `config`

`nimon help` prints the full manual. `--json` on any command prints json; `--no-banner`, `--no-color` and `--verbose` do what they say.

## Scraper craft

Every walk learns a site model, `<host>/site.json`, with no model call: a fingerprint per page, the regions whose controls repeat across pages, a census of the css classes that mark buttons, fields, links and rows, and a stable selector per named control. A region shared across pages is written once; a page unchanged since the last visit is skipped; a changed page tells the model only what differs. `explore`, `review`, `collect`, `prep` and `security` run with an instant cursor by default for speed; `--natural` keeps the motion. Waiting for the page to go still stays on, because it is what makes a read correct.

## Security auditing

`nimon security` audits the frontend of a site you own or are authorized to test, before an attacker does. It detects and reports, it does not exploit: it never logs in as another user or replays a request with a swapped id. It flags secrets a script can read, object ids to verify for broken authorization, privileged UI gated only in the browser, missing response headers and weak cookie flags, and exposures like source maps and forms over http. `security noauth`, behind `--authorized`, refetches the captured API calls with no credentials to flag unauthenticated endpoints; it still touches no other user's data. To test authorization between two accounts, `login` as one, note an object's id, `login` as the other, and request it by hand.

## Model-driven work

`auto "<goal>"` hands the goal to the `claude` cli with the `nimon` skill and lets it drive the session until it answers DONE or BLOCKED. `explore`, `review` and `chart describe` call the `claude` cli to name and describe what the DOM walk found. The cli is a dependency; it carries the login, so no API key is stored in `nimon`.

## Architecture

- **The Go binary** is the whole agent surface: the cli, the session daemon over a unix socket, the chromedp driver, the recorder and compositor, and the mcp server. `nimonstrate/` holds it.
- **The overlay and Vite plugin** are one npm package, `@nimling/nimonstrate-vite`, in `packages/nimonstrate-vite/`. The overlay is built to an IIFE the Go binary embeds; the plugin adds `data-nim` test tags, a clickable index and a manifest to a Vue or Svelte project.
- **The plugin** installs both skills, `nimon` and `nimon-pr`, and the mcp server, so Claude Code drives every command as a tool.

See [docs/](docs/) for the cli reference, the overlay contract, the story and vite-plugin formats, and [docs/landscape.md](docs/landscape.md) for how nimon compares to the other browser-agent and scraping tools. [docs/plan.md](docs/plan.md) is the original build plan.

## Configuration

Every setting is a `NIMON_` variable, resolved flag first, then the environment, then `<repo>/.nimon/config.env`, then `~/.nimon/config.env`, then the default.

```
nimon config get                 every setting and its layer
nimon config get cursor          one part
nimon config put KEY=value       write the installed config
nimon config put --project KEY=value   write the committed project config
```

A key ending in `_SECRET`, `_TOKEN`, `_KEY` or `_PASSWORD` is refused in the project file.

## Development

```
just check       # the gate: fmt, vet, the overlay type check and tests, the Go tests
just build       # build the overlay and the binary
just install     # build and put nimon on your PATH
```

The overlay has a vitest suite; the Go side has unit tests for the config layering, the resolver grammar, the site model and the security checks. CI runs the gate and a headless smoke on Linux.
