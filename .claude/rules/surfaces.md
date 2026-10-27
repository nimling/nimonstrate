---
description: Keeping the cli, mcp server, plugin, skills and docs in step
paths:
  - "nimonstrate/**"
  - ".nimpress/**"
  - "README.md"
---

# Surfaces

`nimon` has five surfaces and one source. The cobra command tree in `nimonstrate/` is the source; everything else is derived from it or describes it.

## What is derived and what is written

1. **cli**: the cobra commands and flags, one file per area (`prep.go`, `security.go`, `review.go`). The `Short` line and the flag usage strings are the text every other surface shows.
2. **mcp server**: `nimon mcp` (`mcp.go`, `cli.MCPCommand` from `github.com/nimling/nimbody/cli`) serves every leaf command but the tooling as a tool, its `Short` as the description and its flags as the input schema. A command that only observes and its verb does not say so carries `Annotations: map[string]string{"mcp": "read"}`. A new command or flag needs no other mcp code; a vague `Short` or flag usage is a vague tool.
3. **daemon ops**: a command that works on the open page registers an op in `ops["<name>"]` inside the area file's `init`, called from the cli with `call("<name>", payload, &result)`. The daemon is the running binary, so a changed op only takes effect after the session is closed and reopened on the new build.
4. **skills**: `nimonstrate/skill/nimon/SKILL.md` and `nimonstrate/skill/nimon-pr/SKILL.md`, embedded into the binary by `skill.go` as one tree served by `cli.SkillTreeCommand`. They are written by hand: the command list line and the paragraph that explains the command.
5. **plugin**: `nimon plugin install|desktop|status` (`plugin.go`, `cli.PluginCommand` with `Tree`) writes the plugin manifest, every skill under `nimonstrate/skill/` and the mcp server entry, and registers it with `claude`; the plugin version hashes the whole skill tree. It carries what the binary carries, nothing more.
6. **docs**: `.nimpress/cli.md` holds the command reference lines and the other `.nimpress/` pages the explanations, published gated (`gate: samna-developer`) under `tools/nimon` on developer.samna.io by the `docs.yml` workflow on every tag; `README.md` holds the feature list. All are written by hand, and a change worth a release note adds `.nimpress/changelog/vX.Y.Z.md`.

## Changing a command, a flag or a check

1. Change the cobra command, its `Short`, its flags and, when the page is involved, its op, in the area file. No parallel command and no companion file.
2. Update the command's line and paragraph in `nimonstrate/skill/nimon/SKILL.md`, and in `nimon-pr` when that skill uses it.
3. Update the matching line in `.nimpress/cli.md`, and the README feature list when the change is a capability a user would look for.
4. `just check`: overlay, fmt, vet, lint and tests.
5. `just build`, then `just install` to put the new binary on `PATH`.
6. `just plugin` to rewrite the plugin and its skills from the new binary. A Claude Code session picks the new mcp tools up after `/mcp` reconnects or the session restarts.
7. Close any open session (`nimon close`) and reopen it, so the daemon runs the new ops.
8. Run the changed command once against a real page and read the stored file before calling it done.

## Never

1. Edit the generated plugin directory by hand; it is rewritten on every `just plugin`.
2. Leave a flag or a check out of the skill paragraph; the skill is how an agent learns the command exists.
3. Score a check with a model; scored checks are deterministic, a model pass is a separate, named step.
