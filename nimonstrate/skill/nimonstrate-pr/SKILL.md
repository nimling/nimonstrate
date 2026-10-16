---
name: nimonstrate-pr
description: Read what a pull request, a commit or a range claims, identify the surface it changes and where in the ui it is reached, then try the feature or fix by point and click and keyboard with the nimonstrate cli, recorded. Use when asked to test, verify, demo or record a pull request or a change in the browser.
---

# nimonstrate-pr

The flow a pull request goes through. Every step is a `nimonstrate` command; the `nimonstrate` skill is the cli.

## Flow

1. Read the intent. `nimonstrate pr prepare <n|sha|from..to>` writes `.nimonstrate/pr/<key>/context.md` with the claimed behaviour, the acceptance criteria read from the checklist in the body, the commits and the changed files, beside `diff.patch`. Read them; `gh pr view` and `git log` add what they leave out.

2. Identify the surface. `surface.md` beside it classifies the change as feature, fix or no surface, and for every changed file with a surface names the routes, the tagged tests from the manifest and the navigation path. When no route maps to a file, add a glob to `NIMONSTRATE_ROUTES` such as `web/src/pages/settings/**=/settings` or crawl the navigation with `snapshot --a11y`. Each surface is one proposed scenario, prose only, under `.nimonstrate/pr/<key>/scenarios/`. The user keeps, edits or drops them before anything runs.

3. Get the code in the repo's own checkout. `gh pr checkout <n>`, then `git merge origin/main`. Never a worktree, never a clone, never a rebase.

4. Bring the app up. `nimonstrate service up`, `nimonstrate open <first route>`, `nimonstrate record start --name pr-<n>`.

5. Exercise the change. The tagged tests for the changed files first, then `scenario resolve` and `scenario run --mp4 --gif` for each kept scenario. Then explore what the description claims in a snapshot, act and verify loop: `caption` for each step of intent, `focus` and `zoom` on the changed region, the keyboard paths covered.

6. Collect evidence. `inspect console|network`, failed expects, screenshots of anything off.

7. Finish. `record stop --mp4 --gif`, then `report.md` with the verdict, the steps, the evidence and the video paths.

8. Post only on the user's explicit word.
