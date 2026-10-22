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
   5.1. 2026-10-22 on nimbody v1.10.0: every audit rule passes, 99 tools, each new command with an example and its flags and annotation pinned in `network_test.go`. Still off the formula: `style.go` keeps `logo`, the banner truecolour `cli.Style` does not carry; there is no `just deploy` recipe.
