---
title: "The nimon-pr skill"
description: "How the nimon-pr skill reads what a pull request claims, finds where the change is reached and tries it in the browser, recorded."
tags: nimon, pull request, skill, claude, recording
order: 7
---
Shipped in the same plugin as the `nimon` skill. It reads what a pull request, a commit or a range claims, finds where the change is reached, and tries it by point and click and keyboard, recorded. The commands are in [cli.md](./cli.md).

## Flow

1. Read the intent. `nimon pr prepare <n|sha|from..to>` writes `.nimon/pr/<key>/context.md`, the claimed behaviour, the acceptance criteria read from the checklist in the body, the commits and the changed files, beside `diff.patch`. `gh pr view` and `git log` add what it leaves out.
2. Identify the surface. `surface.md` beside it classifies the change as feature, fix or no surface, and for every changed file with a surface names the routes, the tagged tests from the manifest and where the story starts. A route comes from `NIMON_ROUTES`, else from the project's router file. When none maps, add a glob to `NIMON_ROUTES` or crawl the navigation with `nimon look` or `nimon routes` from `NIMON_BASE_URL`. Each surface is one proposed story, prose only, under `.nimon/pr/<key>/stories/`, which the user keeps, edits or drops before anything runs.
3. Get the code in the repo's own checkout: `gh pr checkout <n>`, then `git merge origin/main`. Never a worktree, never a clone, never a rebase.
4. Bring the app up: `nimon service up`, `nimon open <first route>`, `nimon record start --name pr-<n>`. When the surface is unclear, `nimon explore page <route>` writes the features of the page as files to read.
5. Exercise the change. Run the tagged tests for the changed files first, then `story resolve` and `story run --mp4 --gif` for each kept story. Then try what the description claims in a look, act and verify loop, one `run` per intent: `caption`, the actions, `expect`, `spotlight` and `zoom` on the changed region, the keyboard paths (Tab, Enter, Esc) covered.
6. Collect evidence: `inspect console|network`, failed expects, screenshots of anything off.
7. Finish. `record stop --mp4 --gif`, then `record export <id>` keeps the recording in the store, since a recording is temp data until exported. Write `report.md` with the verdict (works, broken, could not verify), the steps, the evidence and the video paths.
8. Post only on the user's explicit word.
