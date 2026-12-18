# Settings, tooling and output

The settings live in `~/.nimon/`: `config.yaml` with one block per named config, beside the run sockets, the plugin, completions and the pointers to the stores. Every setting has a yaml key, the `NIMON_<KEY>` name lowercased without the prefix, `base_url` for `NIMON_BASE_URL`. Values resolve the flag, the process environment, `--env <file>` dotenv layers (every key in the file is loaded), a local `.nimon/config.yaml` found by walking up from the working directory, then the named config, picked by `--config`, `NIMON_CONFIG`, the local `use:`, then `default:`, then the built in default. A local `.nimon/` takes over until `--global` or `nimon config local off`.

```yaml
default: dev
configs:
  dev:
    base_url: http://localhost:5173
    viewport: 1440x900
  prd:
    base_url: https://app.example.com
    protected: "true"
```

```
config get | list | set [--to <name>|--local] key=value... | use <name> | init [name] | local on|off | path
```

`nimon config set --to dev base_url=http://localhost:5173` writes a named config, `nimon config init dev` pins this directory to it, and `nimon config set --local cursor_size=32` writes the local `.nimon/config.yaml`. On a `protected` config every write prints its plan and asks for `yes`, a pipe or an mcp call needs `--yes`, and `--plan` prints the plan and stops.

## Tooling

```
doctor | tools | tools install [ffmpeg|claude|gh ...] | skill get|install | plugin install|desktop|status | mcp | completion --auto | version | help
```

`nimon tools` shows whether the browser, ffmpeg, claude and gh are on the path, each missing one with the command that installs it; `nimon tools install` installs every one missing with Homebrew, or only those named, and prints the status again. A browser is never installed: Brave, Chrome and Edge with their Beta, Nightly, Dev and Canary channels, Chromium, Thorium, Arc, Dia, Vivaldi, Opera, Opera GX, Comet, Helium, Yandex, Zen, Firefox with Developer Edition and Nightly, LibreWolf, Waterfox or Floorp, or the one `browser` names. `doctor` runs the same checks plus the config files.

`--no-banner`, `--no-color`, `--verbose`. Exit 4 is not authenticated, 3 refused, 2 rejected or an unknown command, 1 failed, 130 interrupted. A table on a terminal, json in a pipe and under mcp, with no colour; `--json` forces json, `--raw` keeps the list envelope, `--plain` prints tab separated lines. Shape any output with `--fields a,b.c`, `--sort field[:desc]`, `--jq <expr>` or `--template <go template>`; a list takes `--limit <n>` and `--cursor <offset>`, and a truncated one ends with a line naming the next cursor. What is kept of a page lands under `<store>/<host>/`: `recordings`, `shots`, `chart`, `features`; `NIMON_STORE` moves the root.
