---
name: nimon
description: Drive a real browser through a feature or a fix with the nimon cli and record it to mp4 or gif, and write and run browser tests. Use when a page has to be seen rather than asserted, when a flow is to be recorded, when browser tests are to be written, recorded or run in parallel like Playwright tests, when a process written in natural language is to be run as a test, when tagged tests in a project's markup are to be run, when a page or a site is to be charted or its features written down, or when a project's nimon settings, services or stories are to be read or written, or when a native macOS app is to be verified, tested or its design checked, or when an Android phone, TV box or emulator is to be remote controlled, screenshotted or screen recorded over adb.
---

# nimon

`nimon` opens a real browser on this machine with its own profile, runs the service under test, drives a drawn cursor and keyboard through a feature, and records it with click, keystroke and spotlight illustrations and zoom. The cursor is not the OS mouse. One session per repository holds the browser; every command is a thin client of it, and `run` carries many commands in one call.

This file is the core. The flags and the behaviour of each command are in the files under `references/`, listed last; open the one the task needs. `nimon skill get references/<file>` prints one from the binary and `nimon <command> --help` the flags of one command.

## Working rules

1. A flow is one call. `nimon run '<line>' '<line>' …` carries every command of a step, in order, and is read once. It stops at the line that fails and exits with its code; `--keep-going` runs the rest. Click, wait, expect and shot go in one `run`, because a single `click` or `type` on its own is a wasted round trip. Through the mcp every command but the tooling is a tool, and `run` is the one to reach for.

```
nimon run 'caption "Apply the coupon"' 'type label="Coupon" SUMMER25' 'click role=button[name="Apply"]' 'expect css=#out text:"Discount applied"' 'shot'
```

2. A picture comes back inline. Under mcp the `shot`, `look marks` and `desktop shot` tools return their png in the result, the contact sheet for a `--burst`, and `run` returns the picture of every `shot` step, also when a later step fails, up to 20 pictures and 8 MB a call. Take a picture through the mcp tool, never through the cli followed by a Read of the file. A `close` line in the same `run` is safe: the pictures of the steps before it are moved to `<tmp>/nimon/runs/` first and live there for ten minutes.

3. Look before acting, in text. `look` lists every clickable with its role, name and ref, and costs no image. `look --find <words>` keeps only the elements whose role, name or link holds every word, so finding one control costs a line instead of the page. `look marks` adds a screenshot with the refs drawn, for a target with no name.

4. Evaluate a narrow expression. The result of `eval` is clipped at `NIMON_EVAL_MAX`, 4000 characters by default and 0 for no bound, and says how many were dropped; `--full` lifts the bound for one call. Ask for the value needed, never for a whole page.

5. Assert, do not assume. End a step with `expect`, retried until it holds, and read `inspect console` when something looks off.

6. Caption every step of intent before acting. The caption is what a viewer of the recording reads.

7. Poke around in read mode. When the ask is to look, learn or document, `mode read` first: the session then refuses typing, selecting, uploading, dragging, Enter and Space, a click at coordinates, and any click on a control whose name reads like save, create, delete, send or log out, while menus, tabs, links, disclosure controls and the navigation keys stay open. `mode post` when the ask is to fill forms and test them: typing, selecting, Enter and submitting are allowed, anything that reads like delete, pay, place order, sign out or deploy is refused, and each click or Enter that sends a non GET request or trips form validation waits for the page to answer and writes a post record to `<store>/<host>/network/<route>/post-<control>.md`, the click or press reply naming it. `mode write` only when the person asks for a change to be made.

8. What a session produces is testing data in a temp folder: its profile, shots, recordings and downloads are removed when the session closes, so a shot or a video is read before `close`. Only what is marked as stored is kept, in the store, `.nimonstrate/` of the working folder: `open --store` keeps the profile, `shot --store` a shot and `record export <id>` a recording. A command whose product is the video keeps it on its own: `story run`, `story stop` after `story start --video` or `--gif`, `auto --record` and `review --gif`. `nimon cache get` shows what is held and `nimon cache delete` removes the temp data no session uses.

9. A headless session opens at device scale 1 unless `--scale` or `NIMON_BROWSER_SCALE` is set, and a recording raises it to 2 while it runs.

10. One session and one profile for a task, reused for every look and closed at the end. `open` once, then `go <route|url>` for the next page and `go --reload` after a rebuild. `--new-browser` with a new `--profile` is for a task that has to be isolated from the running browser, and the reason is said when it is used. Keep track of the sessions, browsers and profiles you opened, and when the work is done end each of your sessions with `nimon close --session <name>`, which leaves the browser running. Close only what you opened: `nimon close --browser` quits a browser with every session that has a tab there, so it is for a browser you launched in which `nimon sessions` lists no one else's, and `close --all` ends every session on the machine.

10.1. A subagent that looks at pages gets rule 10 in its brief, with a `--session <name>` of its own to reuse.

11. Never post, publish or push anything. A plain recording stays in the temp folder of the session, and a kept one and the reports under `.nimonstrate/`, until a person moves them.

## Targets

In the order to prefer them:

```
nim=<handle>                  data-nim-name in the markup, stable across redesigns
role=button[name="Save"]      the aria role and name as look prints them; role=button alone takes the first; a pointer element with no role is generic
label=Email                   the control a label, aria-labelledby or aria-label names, never its placeholder
testid=search                 data-testid; placeholder="Search", alt="Logo" and title="Close" read those attributes
text=Apply                    a substring, any case, whitespace folded; text="Apply" exact; text=/^Ap/i a regex; text="Apply"i a literal substring; then the name look prints
css=#out                      a css selector; xpath=//main//h2 an xpath
ref=12                        a ref from the last look, recounted after a reload or rerender
@640,312                      viewport coordinates, the last resort
```

## Commands

Every command, under the reference that holds its flags.

### `references/session.md`

1. `open`: a session as a tab in the one browser running on the profile, launched only when none runs.
2. `attach`: drive a tab the person already has open.
3. `browsers`: every running browser with its remote port and profile.
4. `status`: the open session.
5. `close`: end the session and its tab.
6. `sessions`: every session on the machine.
7. `cache`: what nimon holds on this machine, and the sweep of it.
8. `service`: the services under test in `.nimon/services.json`.

### `references/actions.md`

9. `go`: open a route or a url, or move through the history of the tab.
10. `tabs`: the tabs of the session and the popups they opened.
11. `click`, `tap`, `move`, `drag`, `scroll`: the pointer on a target.
12. `type`, `press`, `fill`: text and keys.
13. `keyboard`, `mouse`: hold a key, or drive the mouse where the cursor is.
14. `check`, `uncheck`, `focus`, `blur`, `select`: the state of a control.
15. `upload`, `dialog`: a file input or chooser, and an alert, confirm or prompt.
16. `dispatch`: a DOM event on a target.
17. `wait`: for a target, a text, a url, idle or a page event.
18. `expect`: an assertion on a target or the page.
19. `eval`: javascript in the page.
20. `look`, `shot`, `inspect`: the page as text, as a png, and its console, requests and accessible names.
21. `routes`: the urls the tab bars of the page lead to.
22. `run`: several command lines in one call.
23. `mode`: read, post or write, the guard of rule 7; bare prints it.
24. `pace`, `still`, `resize`: the pace of the session, waiting for the page to go still, the viewport.
25. `download`, `downloads`: save a file a target triggers, and list the saved ones.
26. `login`: sign a test account in with a password from the environment.

### `references/emulation.md`

27. `emulate`: a device, media features and Playwright's context options.
28. `clock`: the time the page sees.
29. `init-script`: a script run before the page's own on every navigation.
30. `storage`, `cookies`: save, load and clear the signed in state and the cookies.

### `references/network.md`

31. `network`: wait for a request, mock or change it, record a HAR, and read the requests the session saw.
32. `request`: an http request sent from the session with its cookies.

### `references/recording.md`

33. `record`: start, stop, list and export a recording.
34. `video`: edit any video file.
35. `caption`, `spotlight`, `zoom`, `overlay`: what the recording shows over the page.

### `references/stories.md`

36. `story`: a repeatable flow written as prose steps with command lines, journaled, resolved, run and recorded.
37. `auto`: the claude cli drives the open session toward a goal.

### `references/tests.md`

38. `tests`: list, run and import tests in `.nimon.md` and Playwright `.ts` files, stories and tagged tests.
39. `history`: every step every session took in the project, exported as a test.

### `references/explore.md`

40. `chart`: a page or a site as text.
41. `explore`, `features`: one file per feature of a page or a site, and reading them.
42. `review`, `bugs`: tester and reader mode, one bug file per defect, and reading them.
43. `site`: the learned model of a host.

### `references/records.md`

44. `page`: everything stored about one page.
45. `report`: one document of everything on record for a host, with a regression diff.
46. `collect`, `data`: the data a page shows, as collections.

### The other references

47. `comment`: a note on a point, a region or an element that leads back to the code, in `references/comments.md`.
48. `prep`, `security`: how ready a page is for the outside world, and an audit of the frontend, in `references/checks.md`.
49. `design`: the visual system of a host or one element as tokens, in `references/design.md`.
50. `desktop`: a native macOS app, in `references/desktop.md`: windows and displays captured whole, by region, scaled or as a burst with a contact sheet, text read from the pixels, the accessibility tree, and clicks, held keys, drags and scrolls at points for an app with no tree.
51. `image`: any png, a browser `shot` included, `stats`, `diff` and `text` without a model: `image stats <png> [--region x,y,w,h --fail-blank]` gives size, mean luminance, near black and near white percent, the most common colour and its percent, dominant colours, edge density and `blank`; `image diff <before> <after> [more...] [--fail-still]` the percent changed, the boxes of the changed regions and each step of a series; `image text <png> [--find <s> --region]` the text with its boxes, in pixels; `image scan <png> --for <what> [--subject --grid CxR --mark <png> --fail-found]` has a local ollama model judge each tile found, clear, absent or unclear and boxes the found ones. In `references/images.md`.
52. `config`, `doctor`, `tools`, `skill`, `plugin`, `mcp`, `completion`, `version`, `help`: the tooling, in `references/settings.md`.
53. `pr`: `pr prepare <n|sha|from..to>` writes what a change claims and the surface it touches; the `nimon-pr` skill holds the flow.
54. `android`: an Android device or emulator over adb, in `references/android.md`: screenshot, screen recording to mp4 or gif past three minutes, tap, swipe, TV remote and gamepad keys, text, the UI tree, launch and stop, the foreground activity, logcat and apk install.
55. `account`, `platform`, `index`: a sign in on linkedin, reddit, x, facebook or a platform of your own, kept in the keychain and run without a window, the operations it may run there and the pages read as data, in `references/accounts.md`.

## References

| File | Open it when |
| --- | --- |
| [targets.md](references/targets.md) | a target needs chaining with `>>`, a filter, a role state, a frame, or an action reports why its target was not actionable |
| [session.md](references/session.md) | opening, attaching to or closing a browser, running several sessions or agents, choosing the browser, or finding where a file is kept and what the cache holds |
| [actions.md](references/actions.md) | a command that drives the page needs its flags: clicks, keys, forms, `wait`, the `expect` assertions, `look`, `shot`, pace, viewport, downloads, `login` |
| [emulation.md](references/emulation.md) | a device, a colour scheme, a locale, a fake clock, an init script, a saved sign in or cookies are needed |
| [network.md](references/network.md) | a request is to be awaited, asserted, mocked, replayed from a HAR, sent by hand or read back |
| [recording.md](references/recording.md) | a flow is to be recorded to mp4 or gif, illustrated with spotlight, zoom or a burst, or a video file edited |
| [stories.md](references/stories.md) | a story is written, resolved or run, or a goal is handed to `auto` |
| [tests.md](references/tests.md) | tests are written, exported from the history, imported from Playwright or run |
| [explore.md](references/explore.md) | a page or a site is charted, explored into feature files or reviewed into bug files |
| [records.md](references/records.md) | what is stored about a page or a host is read back, reported, or its data collected |
| [comments.md](references/comments.md) | feedback is pinned to a page, a native window or a picture, or read back |
| [checks.md](references/checks.md) | a page is scored with `prep` or audited with `security` |
| [design.md](references/design.md) | the design tokens of a host or one element are to be written down |
| [desktop.md](references/desktop.md) | a native macOS app is driven, asserted on or its design checked |
| [android.md](references/android.md) | an Android device or emulator is driven, screenshotted or recorded |
| [accounts.md](references/accounts.md) | a page behind a sign in is read, an account on linkedin, reddit, x, facebook or a platform of your own is added, signed in or run, or a platform is defined |
| [images.md](references/images.md) | a png is measured, compared or read for its text |
| [settings.md](references/settings.md) | a setting, a named config, the output flags, an exit code or a missing tool is in question |
