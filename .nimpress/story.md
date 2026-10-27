---
title: "Stories and test files"
description: "Processes written in natural language that nimon replays as tests, and markdown test files with fixtures, hooks and parallel workers."
tags: nimon, stories, tests, playwright, codegen
order: 3
gate: samna-developer
---
The test writing surface, what a spec file is to Playwright. A story is a process written in natural language, with the commands that carry it out kept under each step, so one file is both the process a person reads and the test the binary replays. A test file is the same markdown with more than one test in it, hooks and fixtures.

## Why markdown first

1. nimon is one Go binary with no Node runtime, so it never runs a `.ts` spec as code. The Playwright style `*.nimon.ts` below is read by nimon, not executed, and covers a small surface; markdown is the full one.
2. The fenced lines are the cli grammar, the lines `run` takes, an agent writes and `story start` journals. A test file adds nothing to learn and every line in it can be tried alone in a terminal.
3. Markdown keeps the prose: the test is also the documentation of the process, which a yaml spec loses and which is the point of a story.
4. Stories already parse this shape. A test file is a story with `##` sections, so `story run` replays one as a demo and `tests run` runs the same file as tests; there is one format and one parser.

## File

A test file is `<name>.nimon.md`, or `<name>.nimon.ts` in the Playwright style, anywhere in the project. A story is `<store>/<host>/stories/<name>.md`. All are found by `tests list` and `tests run`.

````
---
story: Hvergel home
base_url: http://localhost:8090
viewport: 1440x900
storage: admin
timeout: 10s
retries: 1
---

# Hvergel home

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

```ts
import { test, expect } from '@playwright/test'

test.use({ baseURL: 'http://localhost:8090' })

test.describe('Hvergel home', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/')
  })

  test('the breadcrumb opens the pages list', async ({ page }) => {
    const crumb = page.locator('nav[aria-label=breadcrumb]').getByRole('link', { name: 'Pages' })
    await crumb.click()
    await expect(page).toHaveURL(/\/pages$/)
    await expect(page.getByRole('row').filter({ hasText: 'Hvergel' })).toBeVisible()
  })
})
```

A `<name>.nimon.ts` file is read line by line into the same tests a `.nimon.md` holds, so it runs on the same runner, auto waiting and expect engine; nimon never needs Playwright. What it reads:

1. `test(name, async ({ page }) => {...})`, `test.describe`, `test.skip`, `test.beforeEach`, `test.afterEach`, `test.beforeAll`, `test.afterAll` and `test.use({ baseURL })`; imports are ignored.
2. Locators: `page.getByRole(role, { name, exact, level })`, `getByText`, `getByLabel`, `getByPlaceholder`, `getByTestId`, `getByAltText`, `getByTitle`, `locator(css or xpath)`, chained, with `first()`, `last()`, `nth(i)` and `filter({ hasText, hasNotText, has, hasNot, visible })`, and `const name = <locator>`.
3. Actions: `click()`, `click({ button: 'right' })`, `dblclick`, `hover`, `fill`, `clear`, `type`, `pressSequentially`, `press`, `check`, `uncheck`, `selectOption`, `setInputFiles`, `waitFor`; `page.goto`, `page.keyboard.press|type`, `page.setViewportSize`, `page.waitForURL`, `page.waitForLoadState`, `page.waitForTimeout`.
4. Assertions, retried: `expect(locator)` with `.not` and `toBeVisible`, `toBeHidden`, `toBeEnabled`, `toBeDisabled`, `toBeEditable`, `toBeChecked`, `toBeFocused`, `toBeAttached`, `toHaveText`, `toContainText`, `toHaveValue`, `toHaveCount`, `toHaveAttribute`, `toHaveClass`, `toHaveCSS`, `toHaveScreenshot`, with `{ timeout }`; `expect(page)` with `toHaveURL` and `toHaveTitle`; `expect(await page.evaluate(() => ...)).toBeTruthy()`.
5. Anything else, a helper function, a loop, a value read into a variable, a mouse move, a template string with `${}`, is not guessed: the run refuses the file naming every such line, and `tests import` keeps them as a list in the imported file.

`tests import <spec|dir>... [--out <dir> --base-url <url>]` converts Playwright specs into `.nimon.md` files, the cleaner form to keep, and prints per file the tests it wrote and every line that did not map. `history export <id> --as test` writes the same style from a recorded session, `--as playwright` a `.spec.ts` Playwright runs too, and `--as nimon.md` markdown, so a check an agent did is exported rather than written by hand.

## Running

```
tests list [file|dir|story]... [--grep <re>]
tests run [file|dir|story|tag-id]... [--workers N --retries N --grep <re> --reporter list,junit,json --output <dir> --trace on|off|failure --video --headed --update-snapshots]
story run <name>... [--strict --mp4 --gif --no-record --every <interval> --speed --typing]
```

6. `tests run` with no argument runs every `*.nimon.md` and `*.nimon.ts` in the project and every story. Each worker is a private context, its own cookies and storage, in the one browser running on the profile, which is launched headless when none runs (`--headed` launches it with a window); `--workers` is half the cpus by default. Before every test the worker clears cookies and the storage of every origin it visited, removes mocked routes, opens a blank page, sets the viewport and loads the `storage` state; `## Before all` runs once per worker and file, then `start`, `## Before each`, the test and `## After each`, which runs even when the test failed. Actions are instant and wait for their target to be attached, visible, still, enabled and the one a click would hit; a test run is always at the fast pace, whatever pace a session or the config asks for.
7. A failed test runs again up to `--retries` times, the file's `retries` by default, and passes as `flaky` when a retry passes. The run exits 1 when any test failed.
8. Every test writes `<output>/<test>/trace.json`, each command with its section, step, time, result and output; `--trace on` adds a screenshot after every command, `failure`, the default, one at the failing command; `--video` records each test to mp4 with the recorder. `<output>` is `<store>/test-results`, ignored by git. `--reporter junit` writes `junit.xml`, `json` writes `results.json`, `list` prints the results, a table on a terminal and json in a pipe.
9. `--grep` keeps the tests whose `title › test` or file matches. `--update-snapshots` writes every `expect ... screenshot:<name>` baseline instead of comparing.
10. `story run` replays one story as a recorded demo: `service up`, `open <start>`, `record start`, each step captioned and its block run, `record stop`, and `last_run`, `last_result` and `video` written back.

## Writing one

```
story start <name> [--codegen --video --gif]   journal every command run in this session; --codegen also writes what a person does in the browser
story stop [--file tests/<name>.nimon.md --gif]   write the story, to the store or to a test file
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
