---
name: nimonstrate
description: Drive a real browser through a feature or a fix with the nimonstrate cli and record it. Use when a page has to be seen rather than asserted, when a flow is to be recorded to mp4 or gif, when a process written in natural language is to be run as a test, or when a project's settings, services or scenarios for nimonstrate are to be read or written.
---

# nimonstrate

`nimonstrate` opens a real browser on this machine with its own profile, runs the service under test, drives a drawn cursor and keyboard through a feature, and records it with click, keystroke and spotlight illustrations and zoom. The cursor is not the OS mouse; the OS pointer never moves.

## Boundaries

1. The cli reaches the browser over the DevTools protocol and nothing else. The service under test is the project's own; `nimonstrate` starts and stops it, it never changes it.

2. Nothing is posted anywhere. A recording and a report stay on disk under `.nimonstrate/` until a person publishes them.

3. The agent driving the cli is the model. The cli resolves targets by tag, role, text, label, css, a numbered mark from the last snapshot, or raw coordinates, in that order, and never guesses.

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

A key ending in `_SECRET`, `_TOKEN`, `_KEY` or `_PASSWORD` is refused in the project file.

The parts: `browser`, `base`, `routes`, `services`, `cursor`, `keys`, `typing`, `focus`, `zoom`, `caption`, `record`, `gif`, `scenario`, `tag`, `ai`, `output`.

## Standalone or in a project

4. With no `.nimonstrate/` folder the cli drives any url: `NIMONSTRATE_BASE_URL` or a full url to `open`, targets by role, text, label, css, marks or coordinates.

5. A project's `.nimonstrate/config.env` adds the services the cli starts, the route map the pr skill uses, and `.nimonstrate/scenarios/`. A project that runs the Vite plugin adds `data-nim` tags, the clickable index and the manifest.

## Tooling

```
nimonstrate doctor                 browser, ffmpeg, claude, gh and the config files
nimonstrate skill get|install      this skill and nimonstrate-pr
nimonstrate plugin install         the claude plugin: both skills and the mcp server
nimonstrate mcp                    every command as a tool on stdio
nimonstrate completion --auto
nimonstrate version
```

`--json` prints json instead of a table; `--no-banner`, `--no-color` and `--verbose` do what they say.
