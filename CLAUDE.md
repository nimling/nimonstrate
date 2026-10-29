# nimonstrate

The `nimon` cli: one Go binary built from `nimonstrate/` that drives a real browser, the overlay built from `packages/nimonstrate-vite`, the `nimon` and `nimon-pr` skills embedded from `nimonstrate/skill/`, an mcp server and a Claude plugin generated from the same binary, on `github.com/nimling/nimbody/cli`. `.nimpress/` is the reference published gated under tools on developer.samna.io by `docs.yml` on every tag, `docs/plan.md` the original build plan; the `Check` and `Release` workflows run on the tag.

## Commands

1. `just overlay`: installs and builds the vite package and copies `overlay.js` into `nimonstrate/overlay/dist`.
2. `just build`: the overlay, then the binary into `bin/nimon` with the version from `NIMON_VERSION` stamped in.
3. `just install`: `scripts/install-cli.sh`, the binary onto `PATH`.
4. `just test`: the Go tests shuffled and the vite package tests. `just lint`, `just vet`, `just fmt`, `just tidy`; `just check` is overlay, fmt, vet, lint and test.
5. `just skill`, `just plugin`, `just completion`: build, then install the skills, the plugin or shell completion from the binary. `just version` prints it.
6. `just deploy [patch|minor|major]`: sbump on `NIMON_VERSION`, tag and push, following the workflows; then `just install` and `just plugin`.

## Conventions

1. Every step runs through a recipe; `~/.claude/rules/tools.md`.
2. One change reaches every surface in the same change: the cobra command, the mcp tool, the skill and `.nimpress/cli.md`. How, and in which order, is `.claude/rules/surfaces.md`.
3. Checks a command scores, such as `prep`, run without a model; a model pass goes through the `claude` cli, never an api key.
4. Output, exit codes, config, credentials and the mcp server come from the shared cli module; a change there is released and pinned, never patched here.
5. Code, files, git and stack rules are `~/.claude/rules/` and are not restated here.

## Rules

1. `.claude/rules/surfaces.md`: `nimonstrate/**`, `.nimpress/**`, how a command, a flag or a check is added or changed so the cli, the mcp server, the plugin, the skills and the docs stay in step, and how the installed copy is refreshed.
2. `.claude/rules/cli.md`: every session, what a change to the `nimon` cli must carry against the shared `cli` formula.

## Skills

1. `nimonstrate/skill/nimon` and `nimonstrate/skill/nimon-pr`: embedded in the binary and installed at user level by `just skill`; the one copy.
2. User level, invoked by name: `cli` for the formula, `nimon` and `nimon-pr` once installed, `git`, `github`, `review`.
