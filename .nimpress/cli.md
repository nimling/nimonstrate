---
title: "The nimon cli"
description: "Every nimon command and flag, the target grammar, the store layout and the config keys."
tags: nimon, cli, commands, flags, config, targets, mcp
order: 2
---
`<store>` below is the store folder, `.nimonstrate/` of the working folder, `NIMON_STORE`; what it holds is under Where things live.

## Commands

```
nimon
  open [route|url] [--session --profile --store --headless --viewport WxH --scale --owner <pid> --idle 30m --isolated --new-browser --new-tab --focus --device <name> --storage-state <name|file> and the context options of emulate]   the session's one tab in the one browser running on the profile, found by its DevTools port and launched only when none runs: the tab the session name held last, else one no live session holds, else a new background tab; --new-browser and --new-tab opt out of reuse, --isolated opens the tab in a private context; focus is never taken unless --focus. The profile is a temp one, removed when its sessions are closed and no browser runs on it, unless stored: --store keeps it under <store>/profiles/<name> and it opens by name from any directory
  attach [url] [--port n --pid n --tab id --title text --index n --relaunch]   drive a tab the person already has open, in whatever browser holds it: a Chromium based browser over the DevTools protocol, a Firefox based one over WebDriver BiDi, found by the port in its arguments or in its profile
  browsers                                                       every running browser, its remote port and profile, remembered in ~/.nimon/browsers.json
  close [--browser --all --stale]                                ends the session and its tab, the browser keeps running; --browser quits it; --all every session and browser; --stale the dead, orphaned and idle sessions and the stray browsers older than NIMON_IDLE
  status | sessions | doctor                                     the open session; every session with state, daemon and owner pid, profile, browser pid, last use, and stray browsers; the browser path, ffmpeg, claude, gh and the config files
  tools | tools install [ffmpeg|claude|gh ...]                  the browser, ffmpeg, claude and gh, each with the command that installs it; install: brew installs every one missing or the ones named
  cache get | cache delete [--profiles --disk-cache --shots --recordings --strays] [--stored] [--legacy] [--plan]   get: one row per kind and place with count and size: the temp data, each store folder with its path, and legacy; delete: remove the temp data no session uses and quit aged stray browsers, and print what was removed and the bytes freed; a kind flag narrows the run to that kind and also takes it from every store; --stored takes everything kept in every store; --legacy only the legacy data; never a profile a browser runs on; --plan prints what would go and stops
  service up|down|status [name...] | logs <name>                the services in .nimon/services.json: start, stop, probe, print a log
  go <route|url> | --back | --forward | --reload                 a route is resolved against NIMON_BASE_URL; history moves settle
  tabs [--use <n|id|url>] [--close <n|id|url>]                   the session's tabs and the ones they opened; drive or close one
  emulate [--device <name|list>] [--color-scheme --motion --forced-colors] [--user-agent --locale --timezone-id --geolocation lat,lon[,acc] --permissions --offline --http-credentials user:pass --extra-http-headers name:value --java-script-enabled --is-mobile --has-touch --device-scale-factor] | --clear   Playwright's table of 207 devices and every context option; on Firefox a missing BiDi command is named and refused
  click <target> [--double --right --button left|right|middle --count --delay --modifiers --position x,y --force --trial]   --modifiers holds Alt, Control, ControlOrMeta, Meta or Shift, --position is from the element's top left corner, --force skips the waits, --trial stops before the click; a target that matches nothing lists the closest controls by role and name
  tap <target> [--position --modifiers --force --trial]          a touch on the target
  focus <target>   blur <target>                                  move keyboard focus to a target, or drop it
  dispatch <target> <event> [--init <json>]                       a DOM event of the class Playwright picks for its type
  keyboard down|up <key>                                          hold a key, such as Shift, until up; clicks and keys between carry it
  mouse down|up [--button --click-count] | mouse move <x> <y> [--steps] | mouse wheel <dx> <dy>   the mouse where the cursor is
  fill <target> <value>   check <target>   uncheck <target>     clear and fill a field; check or uncheck only when it is not already
  move <target|@x,y>   drag <from> <to>   scroll [target] --by <dy>
  type [target] <text> [--delay]   press <keys>                  one real key event per character, as pressSequentially; without a target type goes into whatever has focus; keys such as "Meta+K" or "Enter"
  select <target> [value]... [--label <l>]... [--index <n>]...   several for a multiple select
  upload <target> <file>... | upload --chooser <file>...         --chooser answers the file chooser the page opens next, or the one open now
  dialog [text] [--text --accept --dismiss]                       with none open, arms the answer for the next one
  wait <target|--text|--url|--idle|--gone|--event popup|dialog|filechooser|websocket|websocket.frame|websocket.close|worker|worker.close> [--timeout]   --event waits for the page to raise it since the last action
  expect <target|page> [assertion] [--not --timeout --ignore-case --use-inner-text --message]   retried until it holds; assertions: visible, hidden, enabled, disabled, editable, checked, checked:indeterminate, unchecked, focused, empty, in-viewport[:ratio], text:, contain-text:, value:, values:<json array>, id:, role:, accessible-name:, accessible-description:, js-property:<name>=<json>, attr:<n>[=<v>], class:, contain-class:, css:<p>=<v>, count<op><n>, url:, title:, aria:<yaml|@file>, js:<expr>, console:<s>, screenshot:<name> [--mask --threshold --max-diff-pixels --max-diff-ratio --animations disabled]; /regex/ for any string; text: is the whole text and contain-text: a part, each taking a json array matched in order over every match; url: and title: match in full, a route resolved against the base url; aria: matches the aria snapshot as toMatchAriaSnapshot; console: is true when a console line or page error since the console was cleared contains it, and a test run clears it at the start of every test
  eval <expression|function> [--on <target>] [--full]            javascript in the page, or a function called with the element; a result over NIMON_EVAL_MAX characters is clipped and says how many were dropped, under json as {result, dropped, hint}; --full prints all of it
  storage save <name|file.json> | load <name|file.json> | clear   Playwright's storageState, cookies and the local storage and IndexedDB of every origin visited, in ~/.nimon/storage/<name>.json or a path; load replaces the session's own state
  cookies get [url]... | set <json|file> | clear [--name --domain --path]   the cookies in Playwright's shape
  clock install [time] | fastForward <ticks> | runFor <ticks> | pauseAt <time> | resume | setFixedTime <time> | setSystemTime <time> | uninstall   Playwright's page.clock; time is milliseconds or a date, ticks milliseconds or mm:ss or hh:mm:ss
  init-script <file|code> | --clear                                 run a script before the page's own on every navigation, Playwright's addInitScript
  network wait <url-pattern> [--method --status --request --body <path>=<value>]   a request since the last action, its status asserted, its request_body and response_body returned whole as json; --body keeps waiting past a response whose body does not hold the value at the dotted path, repeatable
  request get|post|put|patch|delete <url> [--data <json> --header <k:v> --status]   sent from the session with its cookies and the page origin, the cookies the answer sets are kept, redirects followed; prints method, url, status and response_body, --status fails unless it matches
  --as <name>                                                      in a test, on any line that prints json: keep the result for the rest of the test, read it in later lines as ${name.path}, a dotted path into the json; reset per test but for those set in ## Before all, which every test of the file reads; an unbound ${x} fails the step except in eval and js:, where it is left for the page; refused outside a test
  network route <url-pattern> [--status --body --file --content-type --header --method --times] | [--abort --error-code] | [--continue] | [--fetch] | [--har <file> --not-found abort|fallback]   mock, fail, let through changed, send on and change the real response, or replay a HAR; with --continue and --fetch the changes go in --override-url, --override-method, --override-header name=value and --override-post-data
  network unroute [pattern]                                       remove the route with this pattern, or every route
  network har record <file> [--content embed|attach|omit --mode full|minimal --url <pattern>] | stop   Playwright's recordHar, to a HAR file or a .zip
  network log [--since --match --full] | network clear            the requests the session saw, sent and received, credentials redacted
  network page [route|url] [--out]                                every request a page makes, to <store>/<host>/network/<route>/page.md
  network list|show|export [route|url]                            the page traffic and post records on record
  spotlight <target> [--dim --pad --radius --for] | spotlight off | --off
  zoom <target|x,y,w,h> [--scale --duration] | zoom reset | --reset   a camera move on the recording timeline, applied when the video is composed
  caption <text> [--for]   overlay keys|cursor|all on|off | overlay burst confetti|emoji|off [--when click,keys --emoji]
  look [--find <words>] | look marks [--clean]                    the clickables as text; marks adds a numbered screenshot with its map beside it; --find keeps the elements whose role, name or link holds every word
  look aria [target]                                              the aria snapshot of the page or a target, the YAML Playwright prints
  shot [target] [--file <path> | --store] [--pad --clean]        a png of the page, or clipped to one element; it lands in the temp folder of the session and is gone when the session closes, --store keeps it under <store>/<host>/shots and --file writes it where named; a json map beside it holds one target per visible element, so a point on it still resolves
  inspect console|network|a11y|clear
  run <command>... | - [--keep-going]                            several commands in one call, stops at the first failure unless --keep-going; the picture of every shot step is returned, also from a failed run, and a close line inside it moves them to <tmp>/nimon/runs/<run> first, removed after ten minutes
  auto "<goal>" [--max-steps --model --record --post]            the claude cli drives the session with the nimon skill; --record keeps its recording under <store>/<host>/recordings; --post in post mode
  tests list [file|dir|story]... [--grep] | tests list --tags [--route --check]   the tests of `*.nimon.md`, `*.spec.ts`, `*.test.ts` and `*.nimon.ts` files and stories, or the data-nim tags of the page
  tests run [file|dir|story|tag-id]... [--workers --retries --grep --reporter list,junit,json --output --trace on|off|failure --video --headed --update-snapshots --port <n>]   --port runs in the browser already on that loopback port, as attach --port; story.md
  tests import <playwright spec|dir>... [--out --base-url]       Playwright specs into .nimon.md tests, every line that does not map listed by number
  history list [--session --project] | show <id> | export <id> --as nimon.md|test|playwright [--file --name]   every step of every session, recorded on its own; export writes a recorded check as a test
  story new <name> [step]... [--start <route> --services a,b] | list [--unresolved] | resolve <name> | check [name...]
  story run <name>... [--strict --mp4 --gif --no-record --every 30m --speed --typing]
  story start <name> [--codegen --video --gif] | stop [--file --gif]   repeatable flows per host, recorded by doing them; story.md
  record start [--name] | stop [--mp4 --gif --no-zoom] | status | list | export <id> [--format mp4|gif|mp4,gif --no-zoom]   a recording lands in the temp folder of its session and is gone when the session closes; export keeps it: it moves to <store>/<host>/recordings and is composed again; story run, story stop of a story started with --video, auto --record and review --gif keep theirs the same way; every frame keeps a json map beside it
  video edit <file> [--audio --follow-cursor --sample 5 --view 5cm|180px --zoom-out auto|<s>|none --cursor --out]   any video: replace the sound, the camera follows the OS cursor and zooms out at the first scene change
  chart page|site|describe [route|url] [site: --depth 2 --max 30 --out]   the page as text; site walks the links; describe adds prose by the claude cli
  explore page|site|list|scan [route|url] [--out --design --force --no-data --security; site: --depth 2 --max 30; scan: --depth 0 --max 500]   one markdown file per feature with frontmatter and a how to, described by the claude cli in read mode; list and scan are mechanical, no model
  explore site|scan [--repo <dir> --stored]   discovery first into <store>/<host>/routes.json, then the pages; site takes --parallel 3, pages in parallel tabs
  features list|show|export [route|url]                          the feature files on record, per page or all, as one document with export
  review page|site [route|url] [--gif --no-shot --design --out --write|--post]   tester mode: features plus one bug file per defect with evidence, deduplicated and at most 40 per page, design judged against DESIGN.md, and evaluation.md; --post fills and submits every form
  review site [--parallel 3 --repo <dir> --stored --depth 2 --max 30]   discovery first, then N pages at once in tabs of the session's browser, 1 with --write or --post unless given; never leaves the start host, exit 4 when a page lands on a login; a lost browser is reopened and the page retried; non zero when a page fails
  review read [route|url] [--prompt --depth 0 --max 10 --out]   reader mode: clicks, scrolls and opens sub pages in read mode, judges from its own shots, writes reviews/<route>.md and with --depth reviews/index.md
  bugs list|show|export [route|url]                              the bug files on record, severity first
  comment create [@x,y|x,y,w,h|target] <text> [--image <file> | --app <app> --window <title>] [--type fix|task --runner <url>] | get <id> | list [route|url] | delete <id>   Comments below
  collect page|site [route|url] [--out; site: --depth 0 --max 200]   tables, definition lists and repeated components as markdown with where each came from
  data list|show|export [route|url]                              the collections on record
  account list | show <name> | add <name> --platform <name> [--user-env --pass-env|--pass-stdin --browser auto --mode read --pause 3s --operations a,b --local] | set <name> | remove <name> [--profile]   accounts on platforms: settings in ~/.nimon/accounts.yaml or the local .nimon/accounts.yaml, username and password in the OS keychain, the session cookies sealed in ~/.nimon/accounts/<name>.session with the key in the keychain
  account login <name>... [--headed --wait 5m] | status <name> | open <name> [url] | close <name>   sign in headless from the login in the profile, the kept session or the keychain; when that cannot finish, or with --headed, the login pages open as tabs of one browser nothing drives, to sign in by hand and quit; every account is a tab, account-<name>, of the one browser the session accounts holds
  account run <name> <operation> [arg=value]...                  an operation of the platform in the account's headless session: a read writes <store>/<host>/data, a post runs through auto and needs the account's mode to allow it; a signed out account gets its kept session back and the operation runs once more
  platform list | show <platform>                                linkedin, reddit, x and facebook built in, your own under .nimon/platforms/<name>/platform.yaml: login, pages and operations
  index [url] [--account <name>] [--page <name>]                 read the open page with the reader its platform has for it, as json and into <store>/<host>/data
  security page|site [route|url] [--out; site: --depth 0 --max 200]   audit your own frontend: readable secrets, access-control risks, missing headers
  security apis | list|show|export [route|url] | noauth [--authorized]   the same-origin API calls the session has seen; the findings on record, severity first; refetch the seen API calls with no credentials and flag any that still return data
  design system|element [url|target]                              DESIGN.md from live styles, or one element as image plus tokens
  desktop windows [app]                                           the windows on screen with id, app, title, layer and frame; macOS only, no session; every desktop command refuses while the display is asleep
  desktop shot [app] [--window | --display n] [--region --max-side --out --burst n --interval 200ms --stats --against <png> --fail-blank --fail-still]   a png of one window as it is rendered, captured by window id without bringing the app forward, with the tree as a json map beside it, or of a whole display; --burst writes numbered frames and a contact sheet with what changed between them; the fail flags exit 1 on a blank render or on no change
  desktop text <app> [--window --find <s|/re/> --region]          the text read from the pixels by the macOS Vision framework, with boxes in window points; exit 1 when --find matches nothing
  desktop tree <app> [--window --depth]                           the accessibility tree the app reports for the window: role, subrole, identifier, title or value, frame, enabled, focused
  desktop click <app> <target|@x,y> [--window --ocr --button --double --hold --modifiers]   a role:name or a text of the tree, by its press action or a mouse event at its centre; @x,y a point of the window; --ocr a text read from the pixels
  desktop press <app> <keys> [--window --hold --repeat --background]   a key or a chord, held for --hold, the window brought forward first
  desktop move <app> <x,y> [--steps] | drag <app> <x,y> <x,y> [--button --hold --steps --modifiers] | scroll <app> <dx,dy> [--at x,y] | focus <app>   the mouse at points of the window, which is brought forward first and must be uncovered
  desktop type <app> <text> [--window]                            type into the focused element as key events sent to the app process
  desktop menu <app> <menu> <item> [--window]                     pick an item of the menu bar by the menu title and the item title
  desktop design <app> [--window --tokens <file> --step 4 --interval 500ms]   clipped text, overlap, controls under 24 pt, spacing off the step, edges 1 to 3 pt off, text contrast under 4.5, motion between two captures --interval apart with reduce motion on in the system, skipped with it off, and with --tokens colour and spacing off a token; no model, exit 1 on a finding
  desktop expect <app> <target> [--window --text --visible --enabled]   assert the element is in the tree, holds the text, is visible or enabled; exit 1 when it does not hold
  android devices | connect <host:port>                           the devices adb knows, and one added over TCP; every android command takes --serial or ANDROID_SERIAL, the only ready device by default; no session
  android shot [--out --region x,y,w,h --max-side px]             a png of the screen, its scale in png pixels per screen pixel
  android tree [--depth]                                          the uiautomator tree; a screen that never goes idle has none
  android tap <target|@x,y> [--hold] | swipe <x,y> <x,y> [--duration]   an id, text, description or class:name of the tree, or screen pixels; --hold is a long press
  android press <key>... [--long --repeat] | type <text>          TV remote, media and gamepad keys or any KEYCODE_ name; printable ASCII text
  android launch <package[/activity]> | stop <package> | activity   start and force stop an app, and the one in the foreground
  android logcat [tag:priority]... [--grep re --lines n --follow d]   the last lines, or new ones for a while
  android install <apk> [--downgrade --grant]                     adb install -r, a write a protected config asks about
  android record start [--name --size --bit-rate] | status | stop [--mp4 --gif] | export <id> [--format]   screenrecord on the device in three minute parts joined by ffmpeg; export keeps it under <store>/android-<serial>/recordings
  image stats <png> [--region --fail-blank --blank-share --tolerance]   size, luminance, black, white and top colour percent, dominant colours, edge density and blank, of any png, no model
  image diff <before> <after> [more...] [--region --fail-still --min-share --tolerance]   percent changed, boxes of the changed regions and each step; exit 1 on no change with --fail-still
  image text <png> [--find <s|/re/> --region]                     the text in a picture with boxes in pixels, macOS only
  image scan <png> [more...] --for <what> [--subject --grid CxR --region --zoom --model --host --mark <png> --fail-found]   a local ollama vision model judges each tile found, clear, absent or unclear; --mark boxes the found ones, --fail-found exits 1; not a scored check
  report [url]                                                    one document of features, data, prep, security and bugs, recurring findings rolled up, changes since last run
  resize <WxH|mobile|tablet|desktop|wide>                         set the viewport so the page relayouts
  download <target>   downloads                                  save a triggered download in the temp folder of the session, and list them
  login --pass-env VAR [--user --user-env --user-field --pass-field --submit]   sign a test account in, password from the environment
  routes                                                         the urls behind the page's tab bar buttons
  page show [route|url] [--only feature,shared,data,security,bug,review,prep,story,chart,recording] | files [route|url]   everything stored about a page, as one document or a file list
  pace [fast|human] [--instant on|off --speed --typing --settle --hold]   still [--for]   the pace, and wait for the page to go still
  site show|learn|diff|selectors [url] [learn: --depth 0 --max 500]   the host model: fingerprints, shared regions, class census, selectors, versions, cached diff
  prep page|site [route|url] [--viewport mobile,tablet,desktop,wide|WxH --a11y --previews=false --out; site: --depth 2 --max 30]   search, share preview, embed, AI, app, accessibility and content readiness, scored; accessibility with text contrast under 4.5 (3 for large text) on the composited background and controls under 24 by 24 css px, --a11y listing each finding with selector, box and number; a preview image per platform; version detection
  mode [read|post|write]                                         read refuses everything that changes state; post fills and submits forms, refuses deletes, payments and sign outs, and writes each submit with what was sent and received; write allows everything
  pr prepare <n|sha|from..to>                                    context.md, surface.md, diff.patch and proposed stories under .nimon/pr/<key>/
  config get | list | set [--to <name>|--local] key=value... | use <name> | init [name] | local on|off | path
  plugin install [--project]|desktop|status   skill get [file]|install [--project]   mcp   completion [--auto --skill]   version   help
  global: --session --base-url --timeout --pace fast|human --config --env --global --plan --yes --no-color --no-banner --verbose
```

`help` with no arguments prints the embedded skill as the manual.

Every command that prints data takes the shared `cli.Output` flags of `github.com/nimling/nimbody/v2/cli`: `--json`, `--raw`, `--plain`, `--fields a,b.c`, `--sort <field>[:desc]`, `--jq <expr>`, `--template <go template>|@file`, and on a list `--limit <n>` and `--cursor <offset>`; a truncated list ends with a line on stderr naming the next `--cursor`. A table on a terminal, json in a pipe and under mcp. Exit codes: 0 ok, 1 failed, 2 rejected or usage, 3 refused, 4 not authenticated, 130 interrupted.

## Pace

Every command runs at the fast pace unless asked: the drawn cursor jumps, text lands at once, and an action waits only for its target, no settling and no hold. `record start`, and with it `story run` and `story start --video`, switches the session to the human pace, the moving cursor, typing key by key, settling and holding on each result, and back to fast at `record stop`. `--pace human`, `NIMON_PACE=human` or `pace human` asks for it without a recording; `tests run` always runs fast.

## History

Every command a session runs, through the cli or the mcp, by an agent or a person, is appended to `<store>/history/<date>/<session>.jsonl`: when, the session, the project, the command with its arguments, whether it passed, its exit code and how long it took. A value typed into a password field, or a field named like password, secret, token or pin, is stored as `<secret>`. Tooling, `history` and `cache` themselves, `sessions`, `browsers` and the batch `run` are left out, since `run` records each of its lines. `history list` shows the sessions newest first, `history show <id>` their steps, and `history export <id>` writes the passing steps that act or assert as a test: `--as nimon.md`, `--as test` for a Playwright style `.nimon.ts`, or `--as playwright` for a `.spec.ts`; skipped and unmapped steps are listed. `NIMON_HISTORY_DAYS` is how long a project keeps it, and how long a daemon log in `~/.nimon/run/` is kept.

## Comments

A comment finds its way back to the code from a picture, the live page or a native window, and is written as a note in the shape lcp-inspect posts, so an agent at the other end reads it the same way.

1. Where: `@x,y` a point, `x,y,w,h` a region, any target of the grammar below, or nothing for the whole page. On the live page the point and the target resolve through the overlay; on a native window (`--app`, `--window`) through the accessibility tree, a target being `role:name` or a text as `desktop click` takes it; on a picture (`--image`) through the json map beside it, in css pixels of the page, or window points for a `desktop shot`.
2. Maps: `shot`, `look marks`, every recording frame and `desktop shot` write `<picture>.json` beside the image, one target per visible element, so a point on an old picture still resolves.
3. The note: `kind` (`element`, `region` or `page`), `type` (`fix` or `task`), `text`, `url`, `route`, `title`, `viewport` `{w, h, dpr}`, `target`, `rect`, `shot`, `images`, `picks`, `logs`; a target is `{selector, label, rect, text, source{file, line, column}, styles, attrs, ancestors}`. `id` and `at` name it in the store, `matches` holds the reverse lookup, `posted` the id the runner gave it and `unposted` why it was not posted.
4. Source: `data-nim-src` on the element or an ancestor ([vite-plugin.md](./vite-plugin.md)), then Svelte's `__svelte_meta.loc`, Vue's `__vueParentComponent.type.__file`, then `data-source` or `data-v-file`.
5. Reverse lookup, when the target has no source: the project's source files are searched for its `id`, `data-nim-name`, `aria-label`, `aria-labelledby`, `title` and explicit `role`, and its text; on a native window for its identifier, title and role, which finds SwiftUI `.accessibilityIdentifier` and `.accessibilityLabel`, AppKit `NSAccessibility` identifiers, Kotlin `contentDescription` and `testTag`, Flutter `Key`, Qt `objectName` and GTK ids and names. A line scores one per value it holds as a whole word, a role alone never counts, a line naming an accessibility api ranks first among equals, and the best 20 are `matches` as `{file, line, score, agrees, code}`. `node_modules`, build output and dot folders are skipped.
6. Store: `<store>/<host>/comments/<route>/<id>.md`, frontmatter `comment`, `kind`, `type`, `page`, `route`, `url`, `target`, `source`, `shot`, `posted`, then the text and the note as json; the shot `<id>.png` and a window capture `<id>.window.png` sit beside it with their maps. `get` and `list` print the notes as json, `delete` removes the note, its shot and their maps.
7. Posting: the runner, `--runner`, `http://localhost:4600` by default, is asked for its projects at `/__lcp/repos`; the one whose root is this project, or whose urls hold the page origin, takes the note at `POST /r/<name>/__lcp/notes`, with the shot and the images as data urls. A runner that does not answer, has no such project or answers 401 leaves the note stored locally with `unposted` saying why.
8. In a test: `comment create ...` is a `.nimon.md` line, and `page.comment(target, text)` and `desktop.window(app).comment(target, text)` in a `.spec.ts` send the same `comment` op.

## Target grammar

One resolver in the overlay, picked by the prefix before `=`; a bare target or an unknown prefix is text:

| Form | Example |
|---|---|
| tag handle | `nim=checkout.coupon` |
| test step | `step=coupon#2` |
| role and name | `role=button[name="Save"]`, the aria role of the element and its accessible name, searched first among what look lists; `[exact]` for an exact name, `[level=2]` for a heading level, `[checked]`, `[checked=false]`, `[checked=mixed]`, `[pressed]`, `[expanded=false]`, `[selected]` and `[disabled]` for a state, a bare option meaning true; elements hidden from the accessibility tree (aria-hidden, display none, visibility hidden) are left out unless `[include-hidden]` is given; an option the role does not take or an unknown one is an error; a pointer element with no role is `generic` |
| text | bare `Apply` or `text=Apply`: a case insensitive substring of the text of the element with whitespace folded, the innermost element that holds it, exact value ranked first; `text="Apply"` matches exactly; `text=/^Ap/i` is a regular expression; `text="Apply"i` is a literal substring and `text="Apply"s` an exact match; then the exact name look shows, then its substring, so an icon button answers to its aria-label |
| label | `label=Email`, the control a label, aria-labelledby or aria-label names, matched like text and never by placeholder |
| test id | `testid=search`, `data-testid` |
| placeholder, alt, title | `placeholder="Search pages"`, `alt="Logo"`, `title="Close"`: exact then substring |
| css | `css=.foo`, through open shadow roots |
| xpath | `xpath=//main//h2` |
| snapshot ref | `ref=12` from the last snapshot, recounted the same way when the page has reloaded or rerendered since |
| raw coordinates | `@640,312`, handled by the cli and never sent to the overlay |

A target chains with `>>`: each part searches inside what the part before it matched, through open shadow roots, `css=nav >> role=link[name="Pages"]`. A part may instead filter what came before: `nth=<i>` (from 0, negative from the end), `first`, `last`, `visible`, `has-text=<str>`, `has-not-text=<str>`, `has=<target>`, `has-not=<target>`, so `css=li.row >> has-text=Alerts >> role=button`; `has-text` and `has-not-text` read their value like text. A part `enter-frame` steps into the iframe the part before matched, `css=iframe#pay >> enter-frame >> role=button[name="Pay"]`: a same origin frame through the overlay, a cross origin one through the browser's frame context. `expect <target> count<op><n>` counts every match of any target.

An action waits for its target to be attached, visible, still, enabled and the element a click would hit, up to `--timeout`. Visible is a non empty box without `visibility: hidden`; still is the same box over two animation frames; editable honours `readonly` and `aria-readonly`. A click tests the hit target again at the mouse event, in the page, and when another element would receive it no event reaches the page and the click is tried again until the timeout.

## Config

`cli.Settings` from `github.com/nimling/nimbody/v2/cli`, yaml, the same shape as every other Nimtech and Samna cli.

1. Home: `~/.nimon/config.yaml`, mode 600, one block per named config under `configs:` and the `default:` name.
2. Local: `.nimon/config.yaml`, found by walking up from the working directory, takes over with its values and its `use:` config until `--global` or `config local off`. A secret is refused there.
3. Precedence: flag, then `NIMON_*` env, then `--env <file>` layers (repeatable, every key loaded), then local, then the named config picked by `--config`, `NIMON_CONFIG`, `use:`, `default:`, then the built in default.
4. `config get` prints the active config and every value with its layer. A key is the `NIMON_` name lowercased without the prefix.
5. A `protected: "true"` config guards every write: the plan is printed and `yes` asked for, `--yes` confirms in a pipe, `--plan` prints and stops.

### Where things live

1. Temp data, `<tmp>/nimon/`: what a session produces, `profiles/<name>`, `disk-cache/<name>-<hash>`, `sessions/<session>/<host>/shots|recordings|downloads`, `runs/<run>` and `test-results/<folder>-<hash>`. A session's data is removed when it closes, except the pictures a `run` returned before a `close` line of its own, which wait in `runs/<run>` for ten minutes. A temp profile and its disk cache go once no browser runs on the profile and no session uses it. The next test run in a folder writes over its `test-results`, and `cache delete` removes them.
2. The store, `.nimonstrate/` of the working folder, or the current directory outside a project: only what is marked to keep. `profiles/<name>` from `open --store`, `<host>/shots` from `shot --store`, `<host>/recordings` from `record export`, `history/`, and what `explore`, `chart`, `collect`, `design`, `security`, `review`, `prep` and `network` write under `<host>/<kind>/`, with `<host>/report.md` and `<host>/site.json`. The store carries a `.gitignore` of `*`, and `.nimonstrate/` is added to the repo `.gitignore` on first write, so nothing in it reaches git.
3. Project source, `.nimon/` of the project, stays tracked: `config.yaml`, `services.json`, `manifest.json`, `snapshots/` and `<host>/stories/`. `.nimon/run/` and `.nimon/pr/` are added to `.gitignore` on first write.
4. The home folder, `~/.nimon/`: `config.yaml`, `run/` with the session registry, sockets and daemon logs, `storage/` with the saved states, `plugin/`, `completions/`, `browsers.json` and `stores.json`, the pointers to every store folder and stored profile.
5. Legacy: profiles and per host folders an older build left in `~/.nimon/`, and disk caches in `~/Library/Caches/nimon/`, are never read and never removed on their own. `open --profile <name>` on a name that exists only there is refused and names `cache get` and `open --store`; with `--store` the profile moves into the store with its sign ins, unless a browser still runs on it. `cache get` counts them as the kind `legacy` and `cache delete --legacy` removes them.

### Keys

| Key | Default |
|---|---|
| `NIMON_BROWSER` | the default browser of the machine; a browser name as the [front page](./index.md) lists them, found where it installs, or a path to a .app or an executable |
| `NIMON_PROFILE` | `default` |
| `NIMON_NEW_BROWSER` | `false`; launch a browser of its own instead of reusing the running one, `open --new-browser` |
| `NIMON_NEW_TAB` | `false`; open a tab of its own, closed with the session, instead of driving a tab no live session holds, `open --new-tab` |
| `NIMON_HEADLESS` | `false` |
| `NIMON_VIEWPORT` | `1440x900` |
| `NIMON_BROWSER_SCALE` | `2`, and `1` for a headless session when neither `--scale` nor this key is set; a recording raises it to `2` while it runs |
| `NIMON_BROWSER_ARGS` | |
| `NIMON_BASE_URL` | the base a route resolves against, `--base-url` |
| `NIMON_ROUTES` | glob to route, e.g. `web/src/pages/settings/**=/settings`, used by the PR skill |
| `NIMON_SESSION` | one per repository |
| `NIMON_SERVICES` | `.nimon/services.json`, a json array of `{name, command, cwd, env, ready, timeout}` |
| `NIMON_CURSOR_SIZE` | `24` |
| `NIMON_CURSOR_STYLE` | `arrow`; `arrow`, `dot` or `ring` |
| `NIMON_CURSOR_COLOR` | the overlay's `#111111` |
| `NIMON_CURSOR_SPEED` | `1`; 0.5 slower, 2 faster, `pace --speed` |
| `NIMON_CURSOR_CLICK` | `ripple`; `ripple`, `pulse` or `none` |
| `NIMON_BURST` | `none`; `none`, `confetti` or `emoji`; a burst rising from each click or keystroke |
| `NIMON_BURST_WHEN` | `click`, `keys` or `click,keys`; default `click` |
| `NIMON_BURST_EMOJI` | the emoji an emoji burst picks from; default `🎉✨⭐💥🚀` |
| `NIMON_KEYS_SHOW` | `true` |
| `NIMON_KEYS_POSITION` | `bottom`; `top` or `bottom` |
| `NIMON_PACE` | `fast`; `human` paces like a recording, `--pace`, `pace human` |
| `NIMON_HISTORY_DAYS` | `30`; how many days of `history` and of daemon logs are kept |
| `NIMON_EVAL_MAX` | `4000`; the characters `eval` prints before it clips, `eval --full` lifts it for one call; `0` unbounded |
| `NIMON_TYPING_DELAY` | `40ms` at the human pace, `pace --typing` |
| `NIMON_TIMEOUT` | `5s`; how long an action waits for its target and an expect for its assertion, `--timeout` |
| `NIMON_IDLE` | `30m`; a session with no command this long closes, `open --idle`; a browser on a nimon profile that no session holds and that ran longer is quit when the next session opens |
| `NIMON_SETTLE` | `4s` at the human pace, 0 at the fast one; the longest an action waits for the page to go still, `pace --settle`, `still --for` |
| `NIMON_RECORD_HOLD` | `400ms`; how long a recording holds on each settled result, `pace --hold` |
| `NIMON_UPDATE_SNAPSHOTS` | `false`; write `expect ... screenshot:` baselines instead of comparing, `tests run --update-snapshots` |
| `NIMON_SPOTLIGHT_DIM` | `0.6` |
| `NIMON_SPOTLIGHT_PAD` | `12` |
| `NIMON_SPOTLIGHT_RADIUS` | `8` |
| `NIMON_ZOOM_SCALE` | `1.8` |
| `NIMON_ZOOM_DURATION` | `600ms` |
| `NIMON_CAPTION_POSITION` | `bottom`; `top` or `bottom` |
| `NIMON_RECORD_FPS` | `30` |
| `NIMON_RECORD_FORMAT` | `mp4,gif` |
| `NIMON_STORE` | `.nimonstrate`; the store folder, absolute or relative to the project root, or to the current directory outside a project |
| `NIMON_RECORD_REDACT` | comma separated css selectors pixelated in every recording |
| `NIMON_GIF_FPS` | `12` |
| `NIMON_GIF_WIDTH` | `960` |
| `NIMON_TAG_PREFIX` | `data-nim` |
| `NIMON_SCAN_MODEL` | `qwen3.5:9b`; the ollama vision model of `image scan`, `--model` |
| `OLLAMA_HOST` | `http://localhost:11434`; the ollama server of `image scan`, `--host`; `http://` is added when it has no scheme |
| `NIMON_OUTPUT` | `table` or `json`; with `NIMON_NO_COLOR`, `NIMON_NO_BANNER`, `NIMON_VERBOSE` |

## Plugin and mcp

`plugin` is `cli.PluginCommand` from the same module. `plugin install` writes `~/.nimon/plugin/.claude-plugin/plugin.json` and `marketplace.json` with `skills/nimon/SKILL.md` and `skills/nimon-pr/SKILL.md`, sets `mcpServers.nimon` to the binary's own resolved path with the argument `mcp`, then runs `claude plugin marketplace add|update` and `claude plugin install|update nimon@nimon --scope user|project`. The version is the build version plus a sha of the manifest and the whole skill tree; `plugin status` compares it with every installed copy, and `plugin desktop` adds the mcp server to Claude Desktop.

`skill get [file]` prints the nimon skill, or a file of the tree such as `references/stories.md` or `nimon-pr/SKILL.md`, and `skill install [--project]` writes both; the tree is embedded in the binary. `nimon mcp` serves every leaf command as a tool taking its args and flags, annotated read, write or destructive from its verb or its `mcp` annotation, linked to the live run view `ui://nimon/run`. Tooling commands (`config`, `login`, `skill`, `plugin`, `mcp`, `completion`, `version`, `help`) are never tools.
