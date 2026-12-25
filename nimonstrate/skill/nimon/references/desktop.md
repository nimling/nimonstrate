# Native macOS apps

```
desktop windows [app]                       the windows on screen with id, app, title, layer and frame, of one app when it is named
desktop shot <app> [--window --out]         a png of one window as it is rendered
desktop tree <app> [--window --depth]       the accessibility tree the app reports: role, subrole, identifier, title or value, frame, enabled, focused
desktop click <app> <target>                a role:name or a text of the tree, by its press action or a mouse event at its centre
desktop type <app> <text>                   key events sent to the app process, into the focused element
desktop menu <app> <menu> <item>            an item of the menu bar by the menu title and the item title
desktop design <app> [--window --tokens <file> --step 4 --interval 500ms]   deterministic design checks of one window, exit 1 on a finding
desktop expect <app> <target> [--text <s|/re/> --visible --enabled]   assert on the tree, exit 1 when it does not hold
```

`desktop` verifies and tests a native macOS app with no browser session and no daemon; `--window <title>` picks the window whose title holds it, the frontmost window of the app by default. macOS only. The first call compiles an embedded Swift helper with `swiftc` and keeps it; without `swiftc` the call says so. Accessibility and Screen Recording permission are needed for the app that runs nimon, the terminal or the editor, and a missing one is named with the pane to switch it on in, never reported as an empty tree. A sleeping display is named too: an app answers no accessibility window while the display is asleep, so a desktop command refuses until it is awake.

A target is `role:name`, such as `button:Save`, the name matched exact first, then as a substring, and last against the exact value of an element whose title differs, or a text matched the same way against the title or the value of an element. `shot` captures by window id, so the app is not brought forward. `tree` is the layout the app reports. `click` uses the press action of the element, and an element with none gets a mouse event at its centre, which needs the window in front. A press the app does not complete, AXError -25204, is tried again on the element found anew until `--timeout`, and the error after that names -25204. `expect` exits 1 when the element is not in the tree, does not hold the `--text`, is not `--visible` inside the window or is not `--enabled`.

`design` takes no model and checks clipped text, overlapping siblings, controls under 24 pt, gaps between siblings off `--step`, edges or centres of neighbours 1 to 3 pt apart, text contrast under 4.5:1 sampled from the render, and `motion`: it reads the system reduce motion setting, and with it on the window is captured twice `--interval` apart, 500ms by default, and a render that changed is a finding with the share of pixels that changed; with it off the check is listed as skipped, never as a finding. `--tokens <file>` is a json of `colors` (`#rrggbb`), `radii`, `sizes` and `spacing` (pt): gaps are then held to the spacing tokens and a sampled colour more than 8 of 255 from every colour token is a finding. The `radii` and `sizes` tokens are read and not checked. The tree, the png and the findings are written under `<store>/<app>/design`, and `design` exits 1 on a finding.
