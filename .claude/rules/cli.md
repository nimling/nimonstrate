# The nimon cli

The cli is built to the cli rules, `~/Projects/samna/.claude/skills/cli/references/rules.md`, through the `cli-writer` agent. This file is what a change here must carry.

1. Source: `nimonstrate/`. Entry: `main.go`, through `Run` in `nimonstrate/root.go` into `cli.Execute`. The command table: `rootCmd` in `nimonstrate/root.go`, one area file per command group (`commands.go`, `prep.go`, `security.go`). Recipes: `just check`, `just build`, `just install`, `just skill`, `just plugin`.
2. A new or changed command updates, in the same commit:
   2.1. its Short, usage and one example;
   2.2. its MCP annotation (`mcp: read|write|destructive`) or the reason it is not a tool;
   2.3. the bundled skill `nimonstrate/skill/nimon/SKILL.md` where the change is something a caller must know;
   2.4. the test that pins its flags, json output and exit code.
3. Output, exit codes, config, credentials and the MCP server come from the shared module. A change to any of them is made there, released, and pinned here; never patched locally.
4. Release: `just deploy [patch|minor|major]` (sbump on `NIMON_VERSION` in `.env`, which `just build` and `just install` stamp into the binary, then it follows the Check, Release and docs workflows of the tag with `--workflow`), then `just install` and `just plugin`. The plugin version moves with it; `nimon plugin status` reads clean after install.
5. Check: `~/Projects/samna/.claude/skills/cli/scripts/audit.sh nimon` passes before the release.
   5.1. Output is `cli.Output`, wired in `output.go`: `printValue` hands a list to the shared renderer as a paged envelope, so `--limit` and `--cursor` page a local list and the hint line is the shared one.
