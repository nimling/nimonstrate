# Stories and auto

```
story start <name> [--codegen --video --gif]   journal every command run in this session; --codegen also writes what a person clicks, fills, checks, selects and presses, with the best locator
story stop [--gif --file <path>]               write the story to .nimon/<host>/stories/<name>.md, or to a test file
story new <name> [--start <route>] "step" ...   write one by hand, prose only
story list [--unresolved] | resolve <name> | check [name]...
story run <name>... [--mp4 --gif --speed 2 --typing 80ms --every 30m --strict --no-record]
```

A story is a repeatable flow in `.nimon/<host>/stories/<name>.md`: frontmatter, a title, `Start:`, `Services:`, then numbered prose steps, each with a fenced block of command lines, the same lines `run` takes. The prose is the caption. `resolve` prints the next prose only step with a `look`; write its block into the file.

`story run` replays it with no model, captions each step, records it, keeps the recording under `<store>/<host>/recordings`, and writes `last_run`, `last_result` and `video` back into the frontmatter; `--every` repeats it until interrupted. Establish a story by doing it: `story start`, caption, act with `run`, `story stop`.

## Model driven

```
auto "<goal>" [--max-steps 25] [--model] [--record] [--post]
```

`auto` hands the goal to the claude cli in print mode with this skill, allowed to run `nimon` and to Read screenshots. The claude cli is a dependency; it carries the login. Prefer a story when the steps are known. `--post` runs it in post mode and points the model at the post records. `--record` records the run and keeps the recording under `<store>/<host>/recordings`.
