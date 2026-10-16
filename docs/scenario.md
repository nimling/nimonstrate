# Scenarios

The test writing surface, what a spec file is to Playwright. A scenario is a process written in natural language, with the commands that carry it out kept under each step, so one file is both the process a person reads and the test the binary replays.

## File

`.nimonstrate/scenarios/<name>.md`, `NIMONSTRATE_SCENARIO_DIR`. Markdown, so the same file is the documentation of the process.

```
# Apply a coupon at checkout

Start: /checkout
Services: nimployer

1. Enter the coupon SUMMER25 in the coupon field.
   ```
   type label="Coupon" SUMMER25
   ```
2. Apply it and confirm the discount shows.
   ```
   click role=button[name="Apply"]
   expect text="Discount applied"
   ```
3. Zoom on the order total.
   ```
   zoom nim=checkout.total
   ```
```

1. The title is the name of the process. `Start` is the route the run opens, `Services` the services `service up` brings up first.
2. A step is one numbered line of prose. Its fenced block holds the cli commands that carry it out, one per line, in the grammar of [cli.md](cli.md). The prose is the caption narrated at that step in the recording.
3. A step with no fenced block is unresolved. `scenario run` refuses an unresolved step with `--strict`, the CI mode. Without `--strict` the run stops at it and prints the step, so the agent resolves it.
4. A step may delegate to a tagged test, `tests run checkout/coupon`, when the project carries the Vite plugin. Tags are the form embedded in a project, scenarios the form that also works standalone against any url.

## Commands

```
scenario new <name> [--start route]        write the skeleton
scenario list [--unresolved]               name, title, start, steps, resolved count
scenario resolve <name>                    print the next unresolved step and the snapshot the agent resolves it from
scenario run <name...> [--strict --mp4 --gif --no-record]
scenario check [name...]                   every target in every block still resolves on its route
```

5. `scenario run` is deterministic and needs no model: `service up`, `open <start>`, `record start --name <name>`, then each block, then `record stop`. One recording per scenario, `steps.json` and `report.md` beside it.
6. Resolving is the agent's work, driven by the skill: read the prose, `snapshot --a11y` or `--marks`, pick the target by the resolver order in [vite-plugin.md](vite-plugin.md), write the block back into the file. Playwright codegen records a person's clicks into code; this records an agent's resolution of prose into commands, and the prose stays.
7. `scenario check` is the stale net: a target that no longer resolves names the scenario, the step and the target, non zero exit.

## Where the processes come from

8. A person writes the prose by hand, as a test case.
9. `pr prepare` proposes them from a pull request, a commit or a range, one unresolved scenario per surface it finds. See [pr-skill.md](pr-skill.md).
10. `scenario new` from the mcp, when an agent is asked in conversation to record a process.
