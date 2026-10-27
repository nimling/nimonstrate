---
title: "The nimon-pr skill"
description: "How the nimon-pr skill reads what a pull request claims, finds where the change is reached and tries it in the browser, recorded."
tags: nimon, pull request, skill, claude, recording
order: 7
gate: samna-developer
---
Shipped in the same plugin. Reads what a pull request claims, runs it, and tries it by point and click and keyboard, recorded.

## Flow

1. Read the intent. `gh pr view <n> --json title,body,url,headRefName,files,commits,labels`, `gh pr diff <n>`, linked issues; for a commit or a range, `git show` and `git log` in the checkout. `nimon pr prepare <n|sha|from..to>` writes `.nimon/pr/<key>/context.md`, the claimed behaviour, acceptance criteria, commits and changed files, beside `diff.patch`.
1.1. Identify the surface. `surface.md` beside it classifies the change as feature, fix or no surface, and for every changed file with a surface names the route through `NIMON_ROUTES`, else from the project's router file when no glob matches, the tagged tests from the manifest, and where the story starts: `data-nim-start` from the manifest when the file is tagged, else that route. When no route maps to a file, add a glob to `NIMON_ROUTES` or crawl the navigation with `nimon look` or `nimon routes` from `NIMON_BASE_URL`. Each surface becomes one proposed story, prose only, under `.nimon/pr/<key>/stories/`, which the user keeps, edits or drops before anything runs.
2. Get the code in the repo's own checkout. `gh pr checkout <n>`, then `git merge origin/main`. Never a worktree, never a clone, never a rebase.
3. Bring the app up. `nimon service up`, `nimon open <first route>`, `nimon record start --name pr-<n>`.
4. Exercise the change. Run the tagged tests for the changed files first, then `story resolve` and `story run --mp4 --gif` each kept story. Then explore what the description claims in a snapshot, act and verify loop by click and keyboard: `caption` for each step of intent, `focus` and `zoom` on the changed region, the keyboard paths (Tab, Enter, Esc) covered. Optionally the same flow on `main` for a before and after.
5. Collect evidence. `inspect console|network`, failed expects, screenshots of anything off.
6. Finish. `record stop --mp4 --gif`, then `report.md` with the verdict (works, broken, could not verify), the steps, the evidence and the video paths.
7. Post only on the user's explicit word, through the `github` and `martin` skills. GitHub has no asset upload for comments, so the gif goes to a draft release asset or an orphan `nimonstrate-media` branch and is linked.
