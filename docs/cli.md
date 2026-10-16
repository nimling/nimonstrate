# CLI

## Commands

```
nimonstrate
  open [route|url] [--session --profile --headless --viewport WxH --scale]   launch or attach browser and daemon
  close | status | doctor                                        doctor: browser path, ffmpeg, claude, gh
  service up|down|status|logs [name]
  go <route|url>                                                 route resolved against NIMONSTRATE_BASE_URL
  click|dblclick|rightclick|hover <target> [--duration]
  move <target|@x,y>   drag <from> <to>   scroll <target|--by dy>
  type <target> <text> [--delay]   press <keys>                  e.g. "Meta+K", "Enter"
  select <target> <value>   upload <target> <file>...   dialog [text] [--dismiss]
  wait <target|--text|--url|--idle|--gone> [--timeout]
  expect <target> visible|hidden|text:<str>|value:<str>|url:<str>|count<op><n>   the expect grammar of vite-plugin.md, non zero on failure
  focus <target> [--dim --pad --for] | focus off                 spotlight dimming
  zoom <target|x,y,w,h> [--scale --duration] | zoom reset
  caption <text> [--for]   overlay keys|cursor|all on|off
  snapshot [--marks] [--a11y] [--clean]                          screenshot path and numbered element map
  shot [file] [--clean]   inspect console|network|a11y
  auto "<goal>" [--max-steps --model --record]                   a model drives the session from marked screenshots
  tests list [--route --file] | tests run <id...>                data-nim tags
  scenario new <name> [--start] | list [--unresolved] | resolve <name>
           | run <name...> [--strict --mp4 --gif --no-record] | check [name...]     scenario.md
  record start [--name] | stop [--mp4 --gif] | status | list | export <id> --format mp4|gif [--no-zoom]
  chart [route|url] [--crawl --depth --max --out] [--describe]    the page as text: regions, forms, controls, links, design
  pr prepare <n|sha|from..to>                                    context.md, surface.md and proposed scenarios under .nimonstrate/pr/<key>/
  config get [KEY|part] | put KEY=value... [--project] (alias set) | path
  plugin install [--project]   skill get|install [--project]   mcp   completion   version   help
```

`help` with no arguments prints the embedded skill as the manual, as `nimp help` does.

## Target grammar

One resolver in the overlay, tried in this order:

| Form | Example |
|---|---|
| tag handle | `nim=checkout.coupon` |
| test step | `step=coupon#2` |
| role and name | `role=button[name="Save"]` |
| text | `text="Apply"` |
| label | `label="Email"` |
| css | `css=.foo` |
| snapshot ref | `ref=12` from the last snapshot |
| raw coordinates | `@640,312` |

## Config

Dotenv, the same shape as `~/.config/nimp/config.env` and `.nimployer.env`.

1. Global: `~/.nimonstrate/config.env`, mode 600, may hold secrets.
2. Project: `<repo>/.nimonstrate/config.env`, committed, found by walking up to the git root. Secret keys are refused there with a non zero exit naming the file and the key.
3. Precedence: flag, then `NIMONSTRATE_*` env, then `--env` file, then project, then global, then the built in default.
4. `config get` prints setting, value and source; `config get KEY` prints the bare value. `config put KEY=value [--project]`, alias `set`.
5. `.nimonstrate/run/`, `.nimonstrate/recordings/` and `.nimonstrate/pr/` are added to `.gitignore` on first write; `config.env` and `scenarios/` stay tracked.

Keys:

| Key | Default |
|---|---|
| `NIMONSTRATE_BROWSER` | `/Applications/Brave Browser.app` |
| `NIMONSTRATE_PROFILE` | `default` |
| `NIMONSTRATE_HEADLESS` | `false` |
| `NIMONSTRATE_VIEWPORT` | `1440x900` |
| `NIMONSTRATE_BROWSER_SCALE` | `2` |
| `NIMONSTRATE_BROWSER_ARGS` | |
| `NIMONSTRATE_BASE_URL` | |
| `NIMONSTRATE_ROUTES` | glob to route, e.g. `web/src/pages/settings/**=/settings`, used by the PR skill |
| `NIMONSTRATE_SESSION` | one per repository |
| `NIMONSTRATE_SERVICES` | `.nimonstrate/services.json`, a json array of `{name, command, cwd, env, ready, timeout}` |
| `NIMONSTRATE_CURSOR_SIZE` | `24` |
| `NIMONSTRATE_CURSOR_STYLE` | `arrow`, `dot` or `ring` |
| `NIMONSTRATE_CURSOR_COLOR` | |
| `NIMONSTRATE_CURSOR_SPEED` | |
| `NIMONSTRATE_CURSOR_CLICK` | `ripple`, `pulse` or `none` |
| `NIMONSTRATE_KEYS_SHOW` | `true` |
| `NIMONSTRATE_KEYS_POSITION` | |
| `NIMONSTRATE_TYPING_DELAY` | |
| `NIMONSTRATE_FOCUS_DIM` | `0.6` |
| `NIMONSTRATE_FOCUS_PAD` | |
| `NIMONSTRATE_FOCUS_RADIUS` | |
| `NIMONSTRATE_ZOOM_SCALE` | `1.8` |
| `NIMONSTRATE_ZOOM_DURATION` | |
| `NIMONSTRATE_ZOOM_EASE` | |
| `NIMONSTRATE_CAPTION_POSITION` | |
| `NIMONSTRATE_RECORD_FPS` | `30` |
| `NIMONSTRATE_RECORD_FORMAT` | `mp4,gif` |
| `NIMONSTRATE_RECORD_DIR` | `.nimonstrate/recordings` |
| `NIMONSTRATE_SCENARIO_DIR` | `.nimonstrate/scenarios` |
| `NIMONSTRATE_RECORD_REDACT` | css list blurred in every recording |
| `NIMONSTRATE_GIF_FPS` | `12` |
| `NIMONSTRATE_GIF_WIDTH` | `960` |
| `NIMONSTRATE_TAG_PREFIX` | `data-nim` |
| `NIMONSTRATE_AI_MODE` | `off`, `marks` or `coords`; default `marks` |
| `NIMONSTRATE_AI_MODEL` | `claude-opus-5-5`, what `auto` drives with |
| `NIMONSTRATE_OUTPUT` | `table` or `json`; with `NIMONSTRATE_NO_COLOR`, `NIMONSTRATE_NO_BANNER`, `NIMONSTRATE_VERBOSE` |

## Plugin install

As `samna plugin install`:

1. Writes `~/.nimonstrate/plugin/.claude-plugin/plugin.json` and `marketplace.json`, and `skills/nimonstrate/SKILL.md` and `skills/nimonstrate-pr/SKILL.md`.
2. Version is the build version plus a sha of the manifest and skills.
3. `mcpServers.nimonstrate = {command: <own resolved executable>, args: ["mcp"]}`.
4. Runs `claude plugin marketplace add|update` and `claude plugin install|update nimonstrate@nimonstrate --scope user|project`.

`skill get|install [--project]` embeds the skills with `//go:embed`. `nimonstrate mcp` serves every command as one generic tool over stdio, taking args and flags, as tide's `mcp.go`.
