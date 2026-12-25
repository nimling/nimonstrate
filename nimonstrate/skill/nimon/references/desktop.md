# Native macOS apps

```
desktop windows [app]                       the windows on screen with id, app, title, layer and frame, of one app when it is named
desktop shot [app] [--window | --display <n>] [--region x,y,w,h] [--max-side <px>] [--out]   a png of one window as it is rendered, or of a whole display
desktop shot <app> --burst <n> [--interval 200ms] [--fail-still]     numbered frames, their contact sheet, and what changed between them
desktop shot <app> [--stats --against <png> --fail-blank --fail-still --blank-share 99.5 --tolerance 8 --min-share 0.1]
desktop text <app> [--find <s|/re/>] [--region x,y,w,h]             the text read from the pixels, with its box in window points
desktop tree <app> [--window --depth]       the accessibility tree the app reports: role, subrole, identifier, title or value, frame, enabled, focused
desktop click <app> <target|@x,y> [--ocr --button --double --hold --modifiers]   a role:name or a text of the tree, a point, or a text read from the pixels
desktop press <app> <keys> [--hold <d>] [--repeat <n>] [--background]   a key or a chord, held for --hold
desktop type <app> <text>                   key events sent to the app process, into the focused element
desktop move <app> <x,y> [--steps <n>]      desktop drag <app> <x,y> <x,y> [--button --hold --steps --modifiers]
desktop scroll <app> <dx,dy> [--at x,y]     the wheel over the window, a positive dy scrolls down
desktop focus <app>                         bring the window to the front
desktop menu <app> <menu> <item>            an item of the menu bar by the menu title and the item title
desktop design <app> [--window --tokens <file> --step 4 --interval 500ms]   deterministic design checks of one window, exit 1 on a finding
desktop expect <app> <target> [--text <s|/re/> --visible --enabled]   assert on the tree, exit 1 when it does not hold
```

`desktop` verifies and tests a native macOS app with no browser session and no daemon; `--window <title>` picks the window whose title holds it, the frontmost window of the app by default. macOS only. The first call compiles an embedded Swift helper with `swiftc` and keeps it; without `swiftc` the call says so. Accessibility and Screen Recording permission are needed for the app that runs nimon, the terminal or the editor, and a missing one is named with the pane to switch it on in, never reported as an empty tree. A sleeping display is named too: an app answers no accessibility window while the display is asleep, so a desktop command refuses until it is awake.

A target is `role:name`, such as `button:Save`, the name matched exact first, then as a substring, and last against the exact value of an element whose title differs, or a text matched the same way against the title or the value of an element. `shot` captures by window id, so the app is not brought forward. `tree` is the layout the app reports. `click` uses the press action of the element, and an element with none gets a mouse event at its centre, which needs the window in front. A press the app does not complete, AXError -25204, is tried again on the element found anew until `--timeout`, and the error after that names -25204. `expect` exits 1 when the element is not in the tree, does not hold the `--text`, is not `--visible` inside the window or is not `--enabled`.

`design` takes no model and checks clipped text, overlapping siblings, controls under 24 pt, gaps between siblings off `--step`, edges or centres of neighbours 1 to 3 pt apart, text contrast under 4.5:1 sampled from the render, and `motion`: it reads the system reduce motion setting, and with it on the window is captured twice `--interval` apart, 500ms by default, and a render that changed is a finding with the share of pixels that changed; with it off the check is listed as skipped, never as a finding. `--tokens <file>` is a json of `colors` (`#rrggbb`), `radii`, `sizes` and `spacing` (pt): gaps are then held to the spacing tokens and a sampled colour more than 8 of 255 from every colour token is a finding. The `radii` and `sizes` tokens are read and not checked. The tree, the png and the findings are written under `<store>/<app>/design`, and `design` exits 1 on a finding.

## Seeing and driving an app with no accessibility tree

A game, a canvas or a Metal view reports no elements, so it is read from its pixels and driven by points. Every point, region and box of `shot`, `text`, `click @x,y`, `move`, `drag` and `scroll` is in points from the top left corner of the window; `tree`, `design` and the `x`, `y` of an input reply are screen coordinates. The `scale` of a shot reply is png pixels per point, so a pixel of the picture divided by it, plus the origin of `--region`, is a point to click.

`shot --region` keeps one part of the window, such as the view under the title bar, and `--max-side 1200` brings a retina capture down to that longer side. `--display 1` takes the whole main display and no app. `--stats` adds what `image stats` prints, `--fail-blank` exits 1 on a blank or solid render, and `--burst 9 --interval 150ms` writes `<file>-01.png` to `-09.png` and `<file>.png`, a numbered contact sheet of them, which is the picture returned: read motion and animation from that one image, and `motion` and `frames` from the json. An interval shorter than one capture runs as fast as the capture allows, and `at_ms` says when each frame was taken. To see whether an input did anything, take a shot, send the input, then `shot --against <first png> --fail-still` with the same `--region` and `--max-side`; `diff` carries the share and the boxes of what changed, in pixels of the png.

`text` reads the window with the macOS Vision framework: each line with its confidence, `box`, `cx` and `cy`. `--find <words>` keeps the lines holding them, boxed to the match, and exits 1 when none does. `click <app> "New game" --ocr` clicks the one line that is that text, or the one holding it, and refuses with the candidates when several do.

`press` takes `Enter`, `w`, `Shift+w`, `Meta+S` or a modifier alone, `--hold 2s` keeps it down, up to 30s, as a game needs to walk. `press`, `move`, `drag`, `scroll`, `click @x,y` and every click with `--ocr`, `--button`, `--double`, `--hold` or `--modifiers` bring the window to the front first, send real mouse and keyboard events, and send nothing when the window does not come to the front or another one covers the point. `press --background` sends the key to the process without raising it, which games ignore. `type` sends characters and suits text fields, not game controls; `press` carries the key code. These need the Accessibility permission.
