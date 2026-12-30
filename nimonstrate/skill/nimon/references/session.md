# Sessions, browsers and the store

```
open [route|url] [--profile --store --headless --viewport WxH --scale --owner <pid> --idle 30m --isolated --new-browser --new-tab --focus]   a tab in the one browser running on the profile, launched only when none runs, then go to the route
attach [url] [--port n] [--pid n] [--tab id] [--title text] [--index n] [--relaunch]   drive a tab the person already has open, whatever browser holds it
browsers                                 every running browser, its remote port and profile, remembered in ~/.nimon/browsers.json
status | close [--browser --all --stale]  close ends the session and its tab, the browser keeps running; --browser quits it, --stale closes the dead, orphaned and idle sessions and the stray browsers older than NIMON_IDLE, --all every session and browser
sessions                                 every session on the machine: state, daemon and owner pid, profile, browser pid, last use, and browsers no session holds
cache get | cache delete [--profiles --disk-cache --shots --recordings --strays] [--stored] [--legacy] [--plan]   what nimon holds per kind in temp, in each store folder and as legacy; delete removes the temp data no session uses, stored data only when a kind flag or --stored names it, legacy only with --legacy
service up|down|status|logs [name]      .nimon/services.json: {name, command, cwd, env, ready, timeout}
```

One browser runs per profile and every session is a tab in it: `open`, every command that opens a session for itself, `tests run` and every agent reuse the running instance, found through its DevTools port, whatever session or process launched it, headless or not, and launch one only when none runs. Reuse is on by default and set per run: `--new-browser` (`new_browser`, `NIMON_NEW_BROWSER`) launches a browser of its own instead of attaching to the running one, on a `--profile` no running browser holds, and `--new-tab` (`new_tab`, `NIMON_NEW_TAB`) opens a tab of its own, closed with the session, instead of driving an existing one. A session keeps one tab: `open` and `go` in the same session navigate it. A new session drives, in this order, the tab its name held last time, any tab no live session holds, and only when every tab is held a new tab in the background, which it leaves open on close so the next session reuses it. Two live sessions never share a tab: with several agents at once each gets its own, so the tab count settles at the most sessions that ran together. Reusing a free tab also takes one a person opened by hand in that browser; `--new-tab` or `--isolated` leaves every existing tab alone. nimon never brings the browser or a tab to the front, so it never takes focus; `open --focus` does when asked, and a tab in a background window still renders and resizes as if focused. Closing a session closes its tab and leaves the browser running for the next one; `close --browser` or `close --all` quits it.

Never launch a second browser: use the default session, or `--session <name>` for a second tab, `--isolated` for a tab with its own cookies and storage; `--new-browser` with another `--profile` is the explicit exception.

The browser is the default browser of the machine unless `browser` names another, `nimon config set browser=Zen`, a name Brave, Chrome and Edge with their Beta, Nightly, Dev and Canary channels, Chromium, Thorium, Arc, Dia, Vivaldi, Opera, Opera GX, Comet, Helium, Yandex, Slyb, Zen, Firefox with Developer Edition and Nightly, LibreWolf, Waterfox or Floorp, or a path to a .app or an executable.

A route resolves against `NIMON_BASE_URL`. `ready` is an http url answering below 500 or `log:<regex>`. A ready service is reused. `--session` or `NIMON_SESSION` names a second session.

Every session is registered in `~/.nimon/run/<session>.json`; a second session on a profile a live session already holds opens as a new tab in that browser instead of a second browser, and closing it closes only its tab. A session ends itself after `--idle` (`NIMON_IDLE`, 30m, 0 never) with no command and no tab of another session in its browser, when the `--owner` process exits, or when its browser dies; ending it closes its tab and leaves the browser running.

A command that has to open a session for itself, `chart`, `explore`, `review`, `collect`, `prep`, `security`, `design` and `site`, opens it owned by its own process, headless at scale 1 unless `NIMON_BROWSER_SCALE` is set, and closes it when it ends, also on an error or an interrupt; `open` first to keep one. A launch drops the profile's restored tabs, so a reused profile starts with one tab. `sessions` shows what is open; `close --stale` cleans up the sessions of runs that were killed.

Several agents in one repository share its default session and so its tab: give each its own `--session <name>`.

## Cleanup

nimon cleans up on its own, when a session opens and when one closes: a browser on a nimon profile that no session holds and that ran longer than `NIMON_IDLE` is quit before the next session opens; the temp data of a session that is closed or dead is removed, and a temp profile and the browser disk cache of any profile once no browser runs on it and no session uses it; a pointer to a store folder that is gone is dropped. `cache delete --plan` lists what would go.

## Where files are

The temp folder is `<tmp>/nimon/`: a profile under `profiles/<name>`, the browser disk cache under `disk-cache/`, the shots, recordings and downloads of a session under `sessions/<session>/<host>/`, and the results of `tests run` under `test-results/`. The store is the folder `.nimonstrate/` at the project root or the current directory (`NIMON_STORE`), which ignores itself in git: a stored profile, with its sign ins, lives under `<store>/profiles/<name>` and opens by name from any directory; a stored shot under `<store>/<host>/shots`, while `shot --file` writes where named; a kept recording under `<store>/<host>/recordings`; what explore, collect, chart, prep, review, security, network, comment, site, report and history write is stored by nature under `<store>/<host>/`.

Stories, `services.json`, `config.yaml` and the screenshot baselines under `snapshots/` are project source and stay in `.nimon/`. `~/.nimon/` holds only the config, the run registry, the browsers list and `stores.json`, the pointers to every store and stored profile. Profiles and per host folders an older build left in `~/.nimon/` are legacy: a session never opens one in place, `open --profile <name>` on a name that exists only there is refused, `open --profile <name> --store` moves it into the store with its sign ins and opens it, `cache get` counts them and `cache delete --legacy` removes them.

## A tab the person has open

When the person names a url they already have open, `attach` it rather than `open` it: the page, its login and its state are theirs. `attach` reads every browser process; a browser with a remote port, started with `--remote-debugging-port` or by `nimon open`, is asked for its tabs and the one showing the url becomes the session, a Chromium based browser over the DevTools protocol, Zen, Firefox and the browsers built on it over WebDriver BiDi. A Chromium based browser without a port is found through its tabs on macOS and named.

A Firefox based browser must be available for remote control before `attach`: listening on a loopback remote port, which nimon reads from its `--remote-debugging-port` argument or from `WebDriverBiDiServer.json` in its profile; one without is named as running without a remote port and nimon cannot ask it for its tabs. It takes one automation session at a time and nimon ends its own; a port whose session another client holds is reported with that port, not worked around.

nimon never quits a browser the person is using unless `--relaunch` is given, which quits one without a port and starts it again with one on the same profile, tabs restored, waiting up to 90 seconds for a large session and reporting progress. When the caller already knows the browser and the tab, `attach --port <port>` (loopback remote port) or `--pid <pid>` names the browser and no other process is read; one session on it finds the tab and drives it.

The tab is the url, and among several tabs showing it `--title <text>` keeps those whose title holds the text and `--index <n>` takes the nth in tab order. `--tab <id>` names a Chromium based tab by its DevTools target id from `/json/list`; a Firefox based browser has no id that outlives a session, so there only url, title and index name a tab. Safari speaks no remote protocol and is only named.

Zen, Firefox and the browsers built on it, LibreWolf, Waterfox and Floorp, take one automation session on one connection. The first nimon session on such a browser holds it and every other session, `open` or `attach`, goes through that one, so closing the holding session ends the others. Every command runs there as in a Chromium browser, with four differences: `emulate` runs the options BiDi has a command for and refuses the others naming the missing command, a request body is not captured while a response body is, `scroll` moves the page by script, and a tab nimon opens itself is in the default container while an attached tab keeps its own.
