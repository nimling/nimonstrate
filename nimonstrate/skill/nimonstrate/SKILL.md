---
name: nimonstrate
description: Drive a real browser through a feature or a fix with the nimonstrate cli and record it to mp4 or gif. Use when a page has to be seen rather than asserted, when a flow is to be recorded, when a process written in natural language is to be run as a test, when tagged tests in a project's markup are to be run, or when a project's settings, services or scenarios for nimonstrate are to be read or written.
---

# nimonstrate

`nimonstrate` opens a real browser on this machine with its own profile, runs the service under test, drives a drawn cursor and keyboard through a feature, and records it with click, keystroke and spotlight illustrations and zoom. The cursor is not the OS mouse; the OS pointer never moves. One session per repository holds the browser; every command is a thin client of it.

## Boundaries

1. The cli reaches the browser over the DevTools protocol and nothing else. The service under test is the project's own; `nimonstrate` starts and stops it, it never changes it.

2. Nothing is posted anywhere. A recording and its report stay on disk under `.nimonstrate/recordings/` until a person publishes them.

3. The agent driving the cli is the model. The cli resolves a target by tag, role, text, label, css, a numbered mark from the last snapshot, or raw coordinates, in that order, and never guesses. `auto` is the one command that calls a model itself.

## Configuration

Every setting is a `NIMONSTRATE_` variable. They resolve highest first: a flag, then the process environment, then `--env <file>`, then `<repo>/.nimonstrate/config.env` found by walking up to the git root, then `~/.nimonstrate/config.env`, then the built in default.

```
nimonstrate config get             every setting, its value and its layer
nimonstrate config get BASE_URL    one bare value, the prefix may be dropped
nimonstrate config get cursor      the settings of one part
nimonstrate config put KEY=value   write ~/.nimonstrate/config.env
nimonstrate config put --project KEY=value   write <repo>/.nimonstrate/config.env, committed
nimonstrate config path [--project]
```

A key ending in `_SECRET`, `_TOKEN`, `_KEY` or `_PASSWORD` is refused in the project file. The parts: `browser`, `base`, `routes`, `services`, `cursor`, `keys`, `typing`, `focus`, `zoom`, `caption`, `record`, `gif`, `scenario`, `tag`, `ai`, `output`.

## Standalone or in a project

4. With no `.nimonstrate/` folder the cli drives any url: `NIMONSTRATE_BASE_URL` or a full url to `open`, targets by role, text, label, css, marks or coordinates.

5. A project's `.nimonstrate/config.env` adds `NIMONSTRATE_BASE_URL`, `NIMONSTRATE_ROUTES` and the services the cli starts; `.nimonstrate/services.json` lists them; `.nimonstrate/scenarios/` holds the processes. A project that runs the Vite plugin `@nimling/nimonstrate-vite` adds `data-nim` tags, the clickable index and `.nimonstrate/manifest.json`.

## The session

```
nimonstrate open [route|url] [--profile --headless --viewport WxH --scale]
nimonstrate status | close
nimonstrate service up|down|status|logs [name]
```

`open` launches the browser on `NIMONSTRATE_PROFILE` and the session daemon, or attaches to the open one, then goes to the route. A route is resolved against `NIMONSTRATE_BASE_URL`. `--session <name>` or `NIMONSTRATE_SESSION` names a second session beside the first; each needs its own `--profile`, because one browser owns a profile.

`service up` reads `.nimonstrate/services.json`, a json array of `{name, command, cwd, env, ready, timeout}` where `ready` is an http url that answers below 500 or `log:<regex>` matched against the service log. A ready service is reused, not restarted. Logs and pids live under `.nimonstrate/run/`.

## Driving

```
go <route|url>
click <target> [--button right]  dblclick <target>  rightclick <target>  hover <target>  move <target|@x,y>
drag <from> <to>   scroll [target] --by <dy>
type [target] <text> [--delay 40ms]   press <keys>        Enter, Tab, Escape, Meta+K, Ctrl+Shift+P
select <target> <value>   upload <target> <file>...   dialog [text] [--dismiss]
wait <target> | --text <t> | --url <part> | --gone <target> | --idle   [--timeout 10s]
expect <target> visible|hidden|text:<str>|value:<str>|url:<str>|count<op><n>
```

A target is one of:

```
nim=<handle>                  data-nim-name in the markup, the stable form
step=<test>#<n>               a step of a tagged test
role=button[name="Save"]      role and accessible name, role=button alone matches the first
text="Apply"                  visible text, exact first then substring
label="Email"                 the control a label names
css=#out                      a css selector
ref=12                        a mark from the last snapshot
@640,312                      viewport coordinates
```

`click` moves the drawn cursor along a curved path and sends trusted mouse events, so hover styles fire. `type` clicks the target first and types one key at a time with a keycap for each. `press` draws the chord.

## Seeing

```
snapshot [--marks] [--a11y] [--clean]   a png and the clickable elements; --marks numbers them, --a11y is text only
shot [file] [--clean]                   a png
inspect console|network|a11y            console lines and exceptions, failed requests, elements lacking a name
```

Prefer `snapshot --a11y` to read a page: it costs no image. Use `--marks` when a target has no name and `ref=<n>` is the only handle. A screenshot token is the most expensive thing in a run.

## Illustrating

```
caption <text> [--for 2s]              narration on the page, kept until the next caption
focus <target> [--dim --pad --radius --for]  |  focus off       spotlight dimming around a target
zoom <target|x,y,w,h> [--scale 1.8 --duration 600ms]  |  zoom reset   a camera keyframe, applied when the video is composed
overlay keys|cursor|all on|off
```

Caption every step of intent before acting; the caption is what a viewer reads. `zoom` never transforms the live page: the camera is applied in post, so coordinates stay exact.

## Recording

```
record start [--name <name>]
record stop [--mp4] [--gif] [--no-zoom]      NIMONSTRATE_RECORD_FORMAT picks the formats when neither flag is given
record status | list | export <id> --format mp4,gif [--no-zoom]
```

A recording is a folder under `NIMONSTRATE_RECORD_DIR`: the frames, `timeline.json`, `steps.json`, `console.json`, `network.json`, `report.md` and the videos. Elements matching `NIMONSTRATE_RECORD_REDACT` or carrying `data-nim-redact` are pixelated in every frame. `export` composes again from the kept frames.

## Tests and scenarios

```
tests list [--route <r>] [--check]       the tests tagged with data-nim on the page, --check flags stale steps
tests run <id>...                        run them in order, narrating each label and asserting each expect
scenario new <name> [--start <route>] [--services a,b] "step one" "step two"
scenario list [--unresolved]
scenario resolve <name>                  the next prose only step and the elements on its page
scenario run <name>... [--strict --mp4 --gif --no-record]
scenario check [name]...                 every target in every block still resolves
```

A scenario is `.nimonstrate/scenarios/<name>.md`: a title, `Start:`, `Services:`, and numbered prose steps, each with a fenced block of cli commands that carry it out. The prose is the caption; the block is what `run` replays with no model. A step with no block is unresolved: `resolve` prints it with a snapshot, the agent writes the commands into the file, `run` replays them. `--strict` refuses an unresolved step, the CI mode.

## Charting a page

```
chart [route|url] [--crawl --depth 2 --max 30 --out <dir>] [--describe]
```

`chart` walks the DOM and writes the page as text: every landmark region with its headings, forms, fields and controls, the outline, the internal and external links, and the measured design, theme, fonts, type sizes, colours, accents, radii, shadows and top level layout. One page prints to stdout; `--crawl` follows internal links breadth first and writes one markdown file per page plus `index.md` under `.nimonstrate/chart/`. The text is what an agent reads to describe features and design, or to find where a change is reached. `--describe` adds Features and Design prose written by the `claude` cli from the chart and a clean screenshot.

## Model driven

```
auto "<goal>" [--max-steps 25] [--model] [--record]
```

`auto` hands the goal to the `claude` cli in print mode, allowed to run `nimonstrate` commands and to read screenshots, and it drives the open session with this skill until it answers DONE or BLOCKED. The `claude` cli is a dependency: it carries the login, no api key is needed. Every step costs tokens; prefer a scenario when the steps are known.

## Tooling

```
nimonstrate doctor                 browser, ffmpeg and claude, which are required, gh and the config files
nimonstrate skill get|install      this skill and nimonstrate-pr
nimonstrate plugin install         the claude plugin: both skills and the mcp server
nimonstrate mcp                    every command as a tool on stdio
nimonstrate completion --auto
nimonstrate version
```

`--json` prints json instead of a table; `--no-banner`, `--no-color` and `--verbose` do what they say. A refused action exits 3, a rejected argument 2, a failure 1.
