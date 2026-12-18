# Tests

```
tests list [file|dir|story]... [--grep] | tests list --tags [--route <r>] [--check]
tests run [file|dir|story|tag-id]... [--workers 4 --retries 1 --grep <re> --reporter list,junit,json --trace on|off|failure --video --headed --update-snapshots --port <n> --output <dir>]
```

A test file is `<name>.nimon.md`, `<name>.spec.ts`, `<name>.test.ts` or `<name>.nimon.ts`. A `.ts` file is Playwright code that runs as code: `import { test, expect } from '@playwright/test'`, `test.extend` fixtures, `page`, `request`, `desktop`, `waitForResponse` with a predicate, `expect` with `.not`, `.soft`, `expect.poll` and `toPass`, local imports and the project's aliases.

nimon compiles nothing itself: the Vite dev server of the project does it through the plugin (`/@nimonstrate/spec/<path>`, `@playwright/test` resolved to `/@nimonstrate/test`), brought up from `.nimon/services.json` when it does not run, and a project with no Vite is bundled by the binary with esbuild; the test code sends each call over a loopback WebSocket `/channel` to the daemon, which runs it on the same ops the commands use, so `expect` retries and auto waiting are the same. A call nimon has no op for fails with its name.

The client has Playwright's `page.route`, `context.route`, `route.fulfill`, `route.continue`, `route.fallback`, `route.abort` and `route.fetch`, `routeFromHAR`, `page.clock`, `page.waitForEvent`, `page.on` for `dialog`, `filechooser`, `popup`, `websocket` and `worker`, `exposeFunction`, `exposeBinding`, `addInitScript`, `emulateMedia`, `setExtraHTTPHeaders`, the cookie, permission and storage state methods of the context, the full `devices` table, and `test.use` with the context options and `storageState`; a popup is driven after `popup.bringToFront()`, the session driving one tab at a time.

With a `playwright.config.ts` at the root, `tests run` reads it as Playwright does: `projects` with `testDir`, `testMatch`, `testIgnore` and `dependencies` run in dependency order, `globalSetup` and `globalTeardown` run once, `webServer` is started when its url does not answer and stopped after, and `timeout`, `expect.timeout`, `retries` and `use` apply; naming one file still runs the projects it depends on.

Test code runs in a runner tab but reads Node: `fs` (sync, inside the project), `path`, `url`, `process.env`, `Buffer`, `import.meta.url` as a `file:` url, and a `fetch` sent from the daemon with no CORS. A `.spec.ts` or `.test.ts` is found only when it imports `@playwright/test`; a project type checks them by mapping that import to `@nimling/nimonstrate-vite/test` in `tsconfig` `paths`. `beforeAll` runs once per file per worker and `afterAll` when the worker is done with the file or a test failed, as in Playwright.

The `desktop` fixture drives a native macOS app by `desktop.window('Calculator').getByRole('button', { name: '7' }).click()`, `press` with any key or chord, and `expect(...).toBeVisible/toBeEnabled/toHaveText/toContainText`, and a `desktop ...` line runs in a `.nimon.md` test the same way.

A test file is `<name>.nimon.md` in the project: the story format with fixtures in the frontmatter, `base_url`, `viewport`, `storage`, `timeout` and `retries`, one test per `## <name>` section and the hooks `## Before all`, `## Before each`, `## After each` and `## After all`; a fenced block straight under a heading needs no numbered prose.

`tests run --port <n>` runs in the browser already listening on that loopback port instead, BiDi or DevTools as `attach --port` detects it, each worker in a private context of its own that the run closes, and never launches, quits or restarts that browser; this is how tests run in Slyb after `slyb remote serve --port <n>`.

`tests run` runs every test file and story, or those named, on `--workers` private contexts of the one running browser, launched headless when none runs: each test starts signed out on a blank page at the viewport with the `storage` state loaded, actions are always at the fast pace, a failed test is retried, and every test writes `trace.json` under `--output`, by default the `test-results/` temp folder that the next run in the working folder writes over, with a screenshot per step with `--trace on`, junit and json reports beside it. It exits 1 when a test failed.

In a test, any line that prints json takes `--as <name>`, which keeps its result for the rest of that test, and a later line reads it as `${name.path}`, a dotted path into the json where a number indexes an array, such as `request post /api/code --data '{"name":"Door"}' --status 201 --as code` then `request get /api/code/${code.response_body.data.id}`; the runner substitutes before the line is parsed, an unknown name or path fails the step naming it, except that an unbound `${x}` is left as it is in an `eval` line and a `js:` assertion for the JavaScript of the page, values set in a test reset per test while values set under `## Before all` stay readable by every test of that file on that worker, and `--as` outside a test is refused.

Write tests by doing: `story start <name> --codegen`, click through the page, `story stop --file tests/<name>.nimon.md`. `.nimpress/story.md` in the nimonstrate repository has the format.

Tagged tests come from `data-nim` attributes the Vite plugin reads.

## History and exporting

```
history list [--session <name> --project <name>]       every recorded session of the project, newest first
history show <id>                                     its steps: when, the command, ok, exit code, time
history export <id> --as nimon.md|test|playwright [--file tests/<name>.nimon.md]
tests import <playwright spec|dir>... [--out <dir> --base-url <url>]
```

Every command a session runs is recorded on its own into the project history, `<store>/history/<date>/<session>.jsonl`, through the cli or the mcp, with a password or secret field stored as `<secret>`. Never write a test by hand: do the check with nimon commands, then `history export <id> --as nimon.md --file tests/<name>.nimon.md`, which keeps the passing steps that act or assert and names what it skipped; `--as test` writes a Playwright style `.nimon.ts`, `--as playwright` a `.spec.ts`. `tests import` turns Playwright specs into `.nimon.md` tests and lists every line it could not map.
