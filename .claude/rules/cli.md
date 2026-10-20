# The nimon cli

The cli is built to the `cli` skill in `~/.claude/skills/cli`. This file is what a change here must carry.

1. Source: `nimonstrate/`. Entry: `main.go`, through `Run` in `nimonstrate/root.go` into `cli.Execute`. The command table: `rootCmd` in `nimonstrate/root.go`, one area file per command group (`commands.go`, `prep.go`, `security.go`). Recipes: `just check`, `just build`, `just install`, `just skill`, `just plugin`.
2. A new or changed command updates, in the same commit:
   2.1. its Short, usage and one example;
   2.2. its MCP annotation (`mcp: read|write|destructive`) or the reason it is not a tool;
   2.3. the bundled skill `nimonstrate/skill/nimon/SKILL.md` where the change is something a caller must know;
   2.4. the test that pins its flags, json output and exit code.
3. Output, exit codes, config, credentials and the MCP server come from the shared module. A change to any of them is made there, released, and pinned here; never patched locally.
4. Release: `just deploy` (sbump). The plugin version moves with it; `nimon plugin status` reads clean after install.
5. Check: `~/.claude/skills/cli/scripts/audit.sh nimon` passes before the release.
   5.1. 2026-10-20 on nimbody v1.7.0: every audit rule passes. Still off the formula: `look` is not a tool because `cli.Tools` skips a runnable command that has children (`look marks`); `skill get` prints only the nimon skill and the plugin hash covers only it, the nimon-pr skill rides in through the install hooks in `plugin.go` and `skill.go`; `cli.Style` has no accent, warn or logo colour so `style.go` keeps its own; there is no `just deploy` recipe.
