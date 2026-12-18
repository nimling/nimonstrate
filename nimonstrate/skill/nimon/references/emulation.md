# Emulation, time and state

```
emulate [--device <name|list>] [--color-scheme light|dark --motion reduce|no-preference --forced-colors active|none] [--user-agent --locale --timezone-id --geolocation lat,lon --permissions --offline --http-credentials u:p --extra-http-headers n:v --java-script-enabled --is-mobile --has-touch --device-scale-factor] | --clear
clock install [time] | fastForward <ticks> | runFor <ticks> | pauseAt <time> | resume | setFixedTime <time> | setSystemTime <time>
init-script <file|code> | --clear
storage save <name|file.json> | load <name|file.json> | clear
cookies get [url]... | set <json|file> | clear [--name --domain --path]
```

`emulate` sets the media features the page styles by, so a dark scheme, reduced motion or forced colors layout can be driven and shot; it holds for the tab until `--clear`.

`emulate --device "iPhone 13"` takes the viewport, screen, user agent, scale, mobile and touch of Playwright's table, `--device list` prints the names, and `--user-agent`, `--locale`, `--timezone-id`, `--geolocation` with `--permissions geolocation`, `--offline`, `--http-credentials`, `--extra-http-headers`, `--java-script-enabled=false`, `--is-mobile`, `--has-touch` and `--device-scale-factor` are Playwright's context options, the same flags `open` takes. `clock install` fakes the page's time from a time on and `fastForward`, `runFor`, `pauseAt`, `resume`, `setFixedTime` and `setSystemTime` move it, as `page.clock` does; every call is replayed on the next navigation. `init-script` runs a file or code before the page's own scripts on every navigation.

`storage save <name>` keeps the cookies and the local storage and IndexedDB of every origin the session visited, as Playwright's `storageState`, in `~/.nimon/storage/<name>.json` or at a path ending `.json`; `load` replaces the cookies and storage of the session with them, and `open --storage-state` loads one as it opens. `cookies get|set|clear` read, add and clear cookies in Playwright's shape.
