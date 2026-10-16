# PR test skill (`nimonstrate-pr`)

Shipped in the same plugin. Reads what a pull request claims, runs it, and tries it by point and click and keyboard, recorded.

## Flow

1. Read the intent. `gh pr view <n> --json title,body,files,headRefName,baseRefName,commits`, `gh pr diff <n>`, linked issues; for a commit or a range, `git show` and `git log` in the checkout. `nimonstrate pr prepare <n|sha|from..to>` writes `.nimonstrate/pr/<key>/context.md`: the claimed behaviour, acceptance criteria and changed files.
1.1. Identify the surface. `surface.md` beside it classifies the change as feature, fix or no surface, and for every changed file with a surface names the route through `NIMONSTRATE_ROUTES`, the tagged tests from the manifest, and the navigation path that reaches the route: `data-nim-start` from the manifest when the Vite plugin runs, else the project's router file, else a crawl of the navigation with `snapshot --a11y` from `NIMONSTRATE_BASE_URL`. Each surface becomes one proposed scenario, prose only, under `.nimonstrate/pr/<key>/scenarios/`, which the user keeps, edits or drops before anything runs.
2. Get the code in the repo's own checkout. `gh pr checkout <n>`, then `git merge origin/main`. Never a worktree, never a clone, never a rebase.
3. Bring the app up. `nimonstrate service up`, `nimonstrate open <first route>`, `nimonstrate record start --name pr-<n>`.
4. Exercise the change. Run the tagged tests for the changed files first, then `scenario resolve` and `scenario run --mp4 --gif` each kept scenario. Then explore what the description claims in a snapshot, act and verify loop by click and keyboard: `caption` for each step of intent, `focus` and `zoom` on the changed region, the keyboard paths (Tab, Enter, Esc) covered. Optionally the same flow on `main` for a before and after.
5. Collect evidence. `inspect console|network`, failed expects, screenshots of anything off.
6. Finish. `record stop --mp4 --gif`, then `report.md` with the verdict (works, broken, could not verify), the steps, the evidence and the video paths.
7. Post only on the user's explicit word, through the `github` and `martin` skills. GitHub has no asset upload for comments, so the gif goes to a draft release asset or an orphan `nimonstrate-media` branch and is linked.
