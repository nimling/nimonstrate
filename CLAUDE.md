# nimonstrate

The `nimon` cli: one Go binary in `nimonstrate/` that drives a real browser, the overlay built from `packages/nimonstrate-vite`, the `nimon` and `nimon-pr` skills embedded from `nimonstrate/skill/`, an mcp server and a Claude plugin generated from the same binary. `README.md` is the user view, `.nimpress/` the reference published gated under tools on developer.samna.io, `docs/plan.md` the original build plan.

1. Every step runs through a `just` recipe: `just build`, `just check`, `just install`, `just plugin`, `just skill`.
2. One change reaches every surface in the same change: the cobra command, the mcp tool, the skill, `.nimpress/cli.md` and the README. How, and in which order, is `.claude/rules/surfaces.md`.
3. Checks a command scores, such as `prep`, run without a model; a model pass goes through the `claude` cli, never an api key.

## Index

1. `.claude/rules/surfaces.md`: how a command, a flag or a check is added or changed so the cli, the mcp server, the plugin, the skills and the docs stay in step, and how the installed copy is refreshed.
2. `.claude/rules/cli.md`: what a change to the `nimon` cli must update, against the shared `cli` formula and `github.com/nimling/nimbody/cli`.
