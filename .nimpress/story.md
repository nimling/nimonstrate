---
title: "Stories and test files"
description: "Processes written in natural language that nimon replays as tests, and markdown test files with fixtures, hooks and parallel workers."
tags: nimon, stories, tests, playwright, codegen
order: 3
---
The test writing surface, what a spec file is to Playwright. A story is a process written in natural language, with the commands that carry it out kept under each step, so one file is both the process a person reads and the test the binary replays. A test file is the same markdown with more than one test in it, hooks and fixtures.

## Why markdown first

1. nimon is one Go binary with no JavaScript engine of its own. A `.ts` spec runs as code in a runner tab of the browser, compiled by the project's own frontend engine or, with none, bundled by esbuild inside the binary; markdown stays the form that is also the documentation of the process.
2. The fenced lines are the cli grammar, the lines `run` takes, an agent writes and `story start` journals. A test file adds nothing to learn and every line in it can be tried alone in a terminal.
3. Markdown keeps the prose: the test is also the documentation of the process, which a yaml spec loses and which is the point of a story.
4. Stories already parse this shape. A test file is a story with `##` sections, so `story run` replays one as a demo and `tests run` runs the same file as tests; there is one format and one parser.

## File

A test file is `<name>.nimon.md`, or a Playwright style script, `<name>.spec.ts`, `<name>.test.ts` or `<name>.nimon.ts`, anywhere in the project. A story is `.nimon/<host>/stories/<name>.md`. All are found by `tests list` and `tests run`.

````
---
story: Shop home
base_url: http://localhost:5173
viewport: 1440x900
storage: admin
timeout: 10s
retries: 1
---

# Shop home

## Before each

1. Open Home.
   ```
   go /
   ```

## The breadcrumb opens the pages list

1. Click Pages in the breadcrumb, and the pages answer.
   ```
   click 'css=nav[aria-label=breadcrumb] >> role=link[name="Pages"]'
   network wait /api/pages --status 200
   expect page url:/pages
   ```
2. The list has a row for Home.
   ```
   expect 'role=row >> has-text=Home' visible
   ```

## Home fits a phone

```
resize mobile
expect page js:"document.documentElement.scrollWidth <= innerWidth"
```
````

1. The frontmatter holds the fixtures. `base_url` resolves every route of the file, `viewport` is set before each test, `storage` names a saved state loaded before each test, `timeout` is how long each action waits for its target and each expect for its assertion, `retries` how often a failed test is tried again. `start` is a route opened before each test, `services` the services `service up` brings up for `story run`, `host` the host the story belongs to, and `pace` the pace a run uses.
2. A `##` section is a test, named by its heading. `## Before all`, `## Before each`, `## After each` and `## After all` are hooks. Numbered steps outside any section are one more test, named by the title, which is what a plain story is.
3. A step is one numbered line of prose with a fenced block of command lines under it, one per line, in the grammar of [cli.md](./cli.md). A fenced block straight under a heading is a step with no prose. A line starting with `#` inside a block is a comment.
4. A step with no fenced block is unresolved. `story run` refuses it with `--strict`; without it the run stops there and prints the step, so the agent resolves it.
5. A step may delegate to a tagged test, `tests run checkout/coupon`, when the project carries the Vite plugin. Tags are the form embedded in a project, test files the form that also works standalone against any url.

## The Playwright style

A script is Playwright code and it runs as code.

```ts
import { test as base, expect } from '@playwright/test'
import { itemsURL } from './helpers'

const test = base.extend<{ shop: string }>({
  shop: async ({ page }, use) => {
    await page.goto('/')
    await use('Shop')
  },
})

test('loads the items', async ({ page, request, shop }) => {
  await expect(page.getByRole('heading', { name: shop })).toBeVisible()
  const loaded = page.waitForResponse((response) => response.url().endsWith(itemsURL) && response.status() === 200)
  await page.getByRole('button', { name: 'Load items' }).click()
  expect(await (await loaded).json()).toHaveLength(2)
  expect((await request.post(itemsURL, { data: { name: 'Milk' } })).status()).toBe(201)
})
```

1. `tests list` and `tests run` find `*.spec.ts`, `*.test.ts` and `*.nimon.ts` beside `*.nimon.md`; a `.spec.ts` or `.test.ts` counts only when it imports `@playwright/test`, so a unit test of another runner is left alone.
2. nimon compiles nothing in Go. With the Vite plugin the dev server serves the spec at `/@nimonstrate/spec/<path>`, with its imports, aliases and TypeScript, and resolves `@playwright/test` to `/@nimonstrate/test`. With no Vite, when `NIMON_BASE_URL` answers nothing at `/@nimonstrate/test`, the daemon serves the same two paths itself over http on the port of its channel and bundles the spec with esbuild. When no dev server runs, `tests run` brings up `.nimon/services.json` as `service up` does.
3. Each worker opens one runner tab per file beside the tab under test, in its own context, and loads `/@nimonstrate/spec/<path>?channel=<port>&token=<t>&worker=<n>`. The client collects the tests and says `ready`, then runs each test the daemon pushes to it as a `run` event, in sequence, and sends every call over `ws://127.0.0.1:<port>/channel` as `{id, guid, method, params}`, answered `{id, result}` or `{id, error}`, the split Playwright makes between its client and its server. The daemon runs a method as the op of the same name the commands use, `click`, `fill`, `expect`, `network.wait`, `request`, `eval` and the rest, so a script and a `.nimon.md` step end in one implementation of an action, a wait and an expect. A method with no op fails with its name.
4. Results, steps and failures come back over the same channel into the runner's results, retries, traces, `--grep`, reporters and exit code. As in Playwright, the tests of a file run in order on one worker, those under `test.describe.parallel` or `configure({ mode: 'parallel' })` on any worker, and after a failure in `test.describe.serial` the rest of the group is skipped. `beforeAll` runs once per file per worker, before the first test that needs it, and `afterAll` when the worker is done with the file; worker fixtures are shared across those tests, and every test gets a fresh `page` and context, cleared as a `.nimon.md` test is. A failed test closes its runner tab, running `afterAll`, and the next test or the retry opens a fresh one that runs `beforeAll` again. Test fixtures used in a `beforeAll` or `afterAll` live for that hook alone; `page` and `context` there fail with Playwright's message. `test.skip`, `test.fixme` and a runtime `test.skip()` report `skipped`.
5. What the client implements: `test`, `describe` (`serial`, `parallel`, `configure`), `beforeAll`, `beforeEach`, `afterEach`, `afterAll`, `skip`, `fixme`, `fail`, `slow`, `only`, `step`, `use` (`baseURL`, `viewport`), `extend` with test and worker fixtures, and the fixtures `page`, `context`, `request`, `baseURL` and `desktop`; `expect` with every matcher of the expect op, `.not`, `.soft`, `expect.poll` and `toPass`; `Page` with `goto`, `locator`, the `getBy*` methods, `waitForResponse` and `waitForRequest` by url or predicate, `waitForURL`, `evaluate`, `keyboard`, `mouse`, `on('console')` and `on('pageerror')`; `Locator` with chaining, `filter`, `nth`, `first`, `last`, its actions and reads; `Response`, `Request` and `APIRequestContext` over the request op; `fileURLToPath` from `node:url`. `locator.and`, `locator.or` and an option the engine has no op for fail with their name.
6. A project type checks its specs by mapping `@playwright/test` to `@nimling/nimonstrate-vite/test` in `tsconfig` `paths`; the declarations are trimmed from Playwright's own and carry what the client implements.
7. The `desktop` fixture drives a native macOS app through the `desktop` ops: `desktop.window('Calculator').getByRole('button', { name: '7' }).click()`, `getByText`, `getByLabel`, `fill`, `type`, `press` with any key or chord `press` takes, such as `Meta+Shift+K`, `menu`, and `expect(...).toBeVisible()`, `toBeEnabled()`, `toHaveText()`, the whole title or value with whitespace folded, and `toContainText()`, a substring, both taking a RegExp, retried. A test that uses only `desktop` needs no page. In a `.nimon.md`, `desktop ...` lines run as steps.

### A Playwright config

With a `playwright.config.ts`, `.mts`, `.js` or `.mjs` at the project root, `tests run` reads it the way Playwright does, through a runner tab, so its imports, `process.env` and `defineConfig` and `devices` from `@playwright/test` work.

8. `testDir`, `testMatch` and `testIgnore`, for the config and per project, pick the files: a glob matched as `**/<glob>` against the absolute path, or a RegExp; without a `testMatch` the default `**/*.@(spec|test).?(c|m)[jt]s?(x)`. Every script under the folders named is a candidate, so a spec that imports `./fixtures` rather than `@playwright/test` is found.
9. `projects` run in the order their `dependencies` allow: a project waits for the ones it depends on, and when one of those failed its tests are `skipped`. Naming a file runs the projects its projects depend on in full, as Playwright does. A test of a project is listed as `[<project>] › <file> › <title>`.
10. `timeout` is the test timeout and the action timeout, `expect.timeout` the timeout of every `expect`, `retries` the retries when `--retries` is not given, and `use` merged with a project's `use` gives `baseURL` and `viewport`. `devices` holds the desktop entries with their viewport. `use.baseURL` is the base url of the run when `NIMON_BASE_URL` is not set.
11. `globalSetup` and `globalTeardown` are modules whose default export runs once, in a runner tab, before every project and after the last one; a teardown that fails is a failed result of its own.
12. `webServer` is started as `service up` starts a service, from the config's folder with its `env`, when its `url` or `port` does not answer, reused when it does and `reuseExistingServer` is set, refused when it is not, and stopped when the run ends.

### Node in the runner

Playwright runs test code in Node and nimon in a runner tab of the browser, so the runner gives that code what it reads from Node.

13. `fs` and `node:fs` (`readFileSync` and the other sync calls with the utf8 encoding), `path` and `node:path`, `url` and `node:url` resolve to the client module. `fs` reaches the daemon over a synchronous request to `/@nimonstrate/node`, held to files inside the project.
14. `process.env` is the environment `tests run` runs with and `process.cwd()` the project root; `Buffer` decodes and encodes base64 and utf8; `import.meta.url` in a module of the test is its `file:` url.
15. `fetch` in test code goes through the daemon's `fetch` op, with no CORS and no cookies of the page, as in Node.
16. `page.on('request' | 'response' | 'requestfinished' | 'requestfailed')` with `headers()` and the whole body, `page.waitForFunction`, `testInfo.file`, `testInfo.attach` with a body, written beside the trace, and `setInputFiles` with `{ name, mimeType, buffer }`.

`tests import <spec|dir>... [--out <dir> --base-url <url>]` converts Playwright specs into `.nimon.md` files, the cleaner form to keep, and prints per file the tests it wrote and every line that did not map. `history export <id> --as test` writes the same style from a recorded session, `--as playwright` a `.spec.ts` Playwright runs too, and `--as nimon.md` markdown, so a check an agent did is exported rather than written by hand.

## Running

```
tests list [file|dir|story]... [--grep <re>]
tests run [file|dir|story|tag-id]... [--workers N --retries N --grep <re> --reporter list,junit,json --output <dir> --trace on|off|failure --video --headed --update-snapshots --port <n>]
story run <name>... [--strict --mp4 --gif --no-record --every <interval> --speed --typing]
```

6. `tests run` with no argument runs every `*.nimon.md` and `*.nimon.ts` in the project and every story. Each worker is a private context, its own cookies and storage, in the one browser running on the profile, which is launched headless when none runs (`--headed` launches it with a window); `--workers` is half the cpus by default. Before every test the worker clears cookies and the storage of every origin it visited, removes mocked routes, opens a blank page, sets the viewport and loads the `storage` state; `## Before all` runs once per worker and file, then `start`, `## Before each`, the test and `## After each`, which runs even when the test failed. Actions are instant and wait for their target to be attached, visible, still, enabled and the one a click would hit; a test run is always at the fast pace, whatever pace a session or the config asks for.
7. A failed test runs again up to `--retries` times, the file's `retries` by default, and passes as `flaky` when a retry passes. The run exits 1 when any test failed.
8. Every test writes `<output>/<test>/trace.json`, each command with its section, step, time, result and output; `--trace on` adds a screenshot after every command, `failure`, the default, one at the failing command; `--video` records each test to mp4 with the recorder. `<output>` is by default the temp folder `<tmp>/nimon/test-results/<folder>-<hash>`, which the next run in that working folder writes over and `cache delete` removes; `--output <dir>` keeps the results where named, and a video is moved beside its trace. `--reporter junit` writes `junit.xml`, `json` writes `results.json`, `list` prints the results, a table on a terminal and json in a pipe.
9. `--grep` keeps the tests whose `title › test` or file matches. `--update-snapshots` writes every `expect ... screenshot:<name>` baseline instead of comparing.

9.1. `--port <n>` runs in a browser that already listens on that remote port on loopback, the way `attach --port` takes it: WebDriver BiDi for Zen, Firefox and the browsers built on it, the DevTools protocol for a Chromium based one. Each worker opens a private context of its own, a user context over BiDi and a browser context over DevTools, and its tab and the runner tabs of `.ts` specs open inside it. nimon never launches, quits or restarts that browser; when the run ends, passes, fails or is interrupted, it closes only the contexts and tabs it made. This is how tests run in Slyb: `slyb remote create`, then `slyb remote serve --port <n>` shares its one BiDi session and `tests run --port <n>` uses it. Without `--port` a run is as above.
10. `story run` replays one story as a recorded demo: `service up`, `open <start>`, `record start`, each step captioned and its block run, `record stop`, the recording kept under `<store>/<host>/recordings`, and `last_run`, `last_result` and `video` written back.

## Writing one

```
story start <name> [--codegen --video --gif]   journal every command run in this session; --codegen also writes what a person does in the browser
story stop [--file tests/<name>.nimon.md --gif]   write the story, to .nimon/<host>/stories or to a test file
story new <name> [step]... [--start <route> --services a,b]   write the skeleton
story resolve <name>                           the next unresolved step and the snapshot to resolve it from
story check [name...]                          every target in every block still resolves on its route
```

11. Codegen: `story start <name> --codegen` records every click, fill, check, select and Enter or Escape a person makes in the session's browser as a command line with the best locator for its element, `testid`, `nim`, role and name, label, placeholder, text, then css, each one checked to find that element first. `story stop --file tests/<name>.nimon.md` writes it as a test file; captions made while recording start its steps.
12. Resolving is the agent's work, driven by the skill: read the prose, `look` or `look marks`, pick the target by the order in [cli.md](./cli.md), write the block back into the file. Playwright codegen records a person's clicks into code; this records them, or an agent's resolution of prose, into command lines, and the prose stays.
13. `story check` is the stale net: a target that no longer resolves names the story, the step and the target, non zero exit.

## Where the processes come from

14. A person writes the prose by hand, as a test case.
15. `pr prepare` proposes them from a pull request, a commit or a range, one unresolved story per surface it finds. See [pr-skill.md](./pr-skill.md).
16. `story new` from the mcp, when an agent is asked in conversation to record a process.
