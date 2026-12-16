# nimon

A visual PR test and demo tool for agents. It opens a real browser on this machine, runs the service under test, drives a drawn cursor and keyboard through the feature, and records it with click, keystroke and spotlight illustrations and zoom.

Working name `nimon`, repo `nimling/nimonstrate`. This folder is the plan; the work continues in its own repo.

## Requirements

1. Repo `nimling/nimonstrate`.
2. On-device browser chosen by env, defaulting to Brave at `/Applications/Brave Browser.app`, with its own profile.
3. A CLI installed for agents as a Claude Code plugin with skills, the same way `tide`, `nimp`, `samna` and `nimpress` are installed.
4. `config get` and `config set` with named configs in `~/.nimon/config.yaml` and a local `.nimon/config.yaml` that takes over.
5. Opens the browser and runs the service under test.
6. A cursor that is not the OS mouse, sized as configured, with animated movement.
7. Click illustrations, keystroke and command illustrations, spotlight dimming and zoom.
8. Optional Vite plugin: own cursor, detects what is clickable, adds aria help, carries `data-*` tags saying what is tested as part of which test, and strips those tags on build so test data exists only locally.
9. Fully AI driven mode from page screenshots as the fallback.
10. A skill that reads a PR's intent, opens it in the browser and tries the feature or fix by point and click and keyboard input, recorded.
11. Given a pull request, a commit or a range, identify the surface it changes, whether it is a feature or a fix, the routes that show it and the navigation path that reaches them.
12. Processes written in natural language, listed, run as tests and recorded to mp4 or gif, with the same cli and the same test writing support a Playwright project has.
13. A chart of a page or a site: traverse it and write the functionality, the features and the design as text, from the DOM and the computed styles, with a model written description on request.
14. Attach to a tab the person already has open from its url, in whatever browser holds it: the browser processes are read, a Chromium browser with a DevTools port is asked for its tabs, the rest are found through their tabs and named.
15. A read mode the session enforces, so a walk through a page opens menus, tabs and dialogs but never saves, creates, deletes or sends; `explore` runs under it, writes one feature file per feature with a how to, into the project or a per host store, and `features` reads or exports them.
16. Everything a page produces is stored per domain: `<store>/<host>/recordings|shots|chart|features`, the store being the project's `.nimon` or `~/.nimon`.
17. A scraper with no model: `explore scan` follows every same host link as far as it goes and writes the mechanical feature files of every page. Browsers found on the machine are cached in `~/.nimon/browsers.json` so the next attach is faster.
18. A tester mode: `review page|site` writes the features and, beside them, one bug file per defect with steps, expected, actual and evidence as a png or a gif, from mechanical checks and a human like pass in read mode, with `evaluation.md` as the summary and `bugs` to read them back.
19. Scraper craft with no model: a site model per host with page fingerprints, regions shared across pages written once, a css class census for buttons, fields, links and rows, and a stable selector per control; unchanged pages are skipped and model prompts carry only what differs.
20. A cached diff per page and version tracking, and `prep`, the readiness scan: indexability, embedding, icons, manifest and metadata, scored. The landscape of comparable tools and what each teaches is [docs/landscape.md](docs/landscape.md).
21. Reading back: `page show` gathers every stored file of a page, all of which carry `host`, `page`, `route` and `url` in their frontmatter. Stories per host, recorded by doing them and replayed with a video and their last result written back, on a timer with `--every`. Every action waits for the page to go still, and `pace` sets cursor and typing speed.
22. Data collection with no model, as its own task or along the way with `explore`: tables, definition lists and repeated components, each a markdown file saying which page, region, component and selector it came from. Crawls follow single page app routes behind tab bar buttons. Scrapers and testers run with instant cursor and typing.
23. A frontend security audit of a site you own, `security page|site`, detection only and no model: secrets a script can read, object ids to check for broken authorization, privileged UI gated only in the browser, missing headers and cookie flags, each a finding with a verify and fix step. It never impersonates a user or replays a request with a swapped id. `explore --security` runs it alongside the charting, and `security noauth` refetches the seen API calls with no credentials to flag unauthenticated endpoints.
24. `report` rolls the features, data, prep, security and bugs of a host into one document, collapses findings that recur on every page, and names what changed since the last report, a regression gate after a deploy.
25a. Design capture, the reverse of the impeccable skill: `design system` reads a host's live styles into a DESIGN.md of colour, type, shape and component tokens, and `design element` saves a clipped image of one element with its computed tokens; `explore --design` and `review --design` do it per feature and per bug, so a feature or bug can be recreated in another project.
25. `resize` and `prep --viewport mobile,tablet,desktop` run across viewports to catch responsive bugs; `login` signs a test account in with the password from the environment; recordings carry chapter markers from their captions.
426. A file a page triggers to download is caught and saved under `<store>/<host>/downloads` with a sidecar naming its url and route, no native save dialog; `download <target>` triggers one and `downloads` lists them.

## Decisions

1. One Go binary, cobra, the shape of the other CLIs: thin `main.go` calling `nimonstrate.Run(args, stdout, stderr)`, a `justfile` with `build`, `install`, `check`, `skill`, `plugin`, version by ldflags. See [cli.md](docs/cli.md).
2. Browser driven over the DevTools protocol with chromedp, not Playwright: keeps one binary and the self registering plugin flow. See [architecture.md](docs/architecture.md).
3. The overlay is vanilla TypeScript built with Vite and pnpm, embedded in the binary with `go:embed`, injected into an isolated world the page cannot touch. Its api is [docs/overlay.md](docs/overlay.md).
4. The cursor follows trusted CDP mouse events, so the drawn cursor and the real event never drift and the OS pointer never moves.
5. Zoom is applied when the video is composed, never by transforming the live page, so coordinates stay exact.
6. Config is `cli.Settings` from `nimbody/cli`, as the other CLIs: named configs in `~/.nimon/config.yaml`, a local `.nimon/config.yaml`, `--env <file>` dotenv layers, `NIMON_*` keys in the environment, secrets refused in the local file.
7. Test tags in markup are the primary way to find elements; screenshots with numbered marks are the fallback. See [vite-plugin.md](docs/vite-plugin.md).
8. The PR skill works in the repo's own checkout: `gh pr checkout <n>`, `git merge origin/main`. Never a worktree, never a clone. See [pr-skill.md](docs/pr-skill.md).
9. Two artifacts, one repo. The Go binary is the whole agent surface: cli, mcp, skills, plugin install, driving and recording. The one npm package is the Vite plugin with the overlay runtime, needed only by a project that wants tags, the clickable index and the manifest. Nothing agent facing is npm: the plugin install hands Claude the binary's own path as the mcp command, and an npm cli would put Node and a registry fetch in that path.
10. Standalone and project bound are the same binary at two config layers. With no `.nimon/` folder it drives any url with role, text, label, css, marks and coordinates. A repo's `.nimon/config.yaml` adds the services it starts, the route map and the stories; the Vite plugin adds tags. Nothing in the binary assumes a repo.
11. Stories are the test writing surface: `.nimon/stories/<name>.md`, prose steps with the resolved commands under each, replayed without a model by `story run`. See [story.md](docs/story.md).

## Milestones

1. M0 scaffold: repo, root, help, banner, output, `config get|put` with layering, `skill`, `plugin install`, `completion`, `version`, `doctor`, `justfile`. Done.
2. M1 browser core: Brave launch with its profile, daemon and IPC, `open`, `close`, `status`, `go`, plain CDP `click`, `type`, `press`, `shot`. Done.
3. M2 overlay: embedded bundle in the isolated world, cursor on trusted events, ripple, keycaps, captions, `spotlight` dimming, target resolver, `snapshot --marks`. Done.
4. M3 recording: screencast to frames and timeline, compositor with camera zoom, redaction and constant fps, ffmpeg mp4 and gif, `record export`. Done.
5. M4: `service up|down` with readiness, the story file with `story new|list|run|check`, `expect`, the `mcp` server. Done.
6. M5: Vite plugin, tag grammar, `tests list|run`, manifest, strip and leak check. Done.
7. M6: the `nimon-pr` skill, `pr prepare <n|sha|range>` with `surface.md` and proposed stories, `story resolve`, `report.md`, media publishing. Done, media publishing stays with the github skill.
8. M7: `--headless` for CI, any Chromium browser by `NIMON_BROWSER`, Linux through the same launcher, `auto` through the `claude` cli, a dependency the doctor checks. Done; `.github/workflows/check.yml` runs the gate and a headless smoke on Linux with the recording as an artifact.

## Risks

1. Native UI is not in the screencast: native `<select>`, `alert`, `confirm` and file choosers. Handle `Page.javascriptDialogOpening` with an overlay stand in, drive selects with `select` and caption them.
2. Brave quirks: first run tab, Shields on localhost, Rewards popups. Seed profile prefs, `--no-first-run`, allowlist dev origins.
3. One process per profile: parallel sessions need separate profiles; `open` names the lock.
4. Top layer contention with page dialogs and popovers: re-raise the overlay on `toggle`.
5. Screencast frame rate drops on heavy pages; padding to constant fps hides stalls, fast animations may stutter.
6. Compositing 2x frames is CPU and disk heavy: frames are cleaned after export, long gifs are capped and mp4 suggested.
7. Tag stripping misses dynamic attributes: `failOnLeak` is the net. Stale tags are flagged by `tests list --tags --check`.
8. Secrets on screen from a logged in profile: `data-nim-redact`, a `NIMON_RECORD_REDACT` css list, never auto publish.
9. Iframes and shadow DOM need frame aware CDP and a resolver walking open shadow roots; closed roots fall back to coordinates.
10. Screenshot tokens cost agents: prefer tags and `--a11y`, marks only when needed.

## Files to model on

1. `~/Projects/samna/samna-developer/internal/samna/plugin.go` for plugin install.
2. `~/Projects/otg/tide_cli/tide/config.go` for config layering.
3. `~/Projects/otg/tide_cli/tide/mcp.go` for the mcp server.
4. `~/Projects/otg/tide_cli/tide/daemon.go` and `ipc.go` for the daemon.
5. `~/Projects/nimtech/nimployer/nimp-cli/nimp/root.go` and `skill.go`, plus the `web/` to `editor/dist` embed.
