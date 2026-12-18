# Driving the page

```
go <route|url> | --back | --forward | --reload
tabs [--use <n|id|url>] [--close <n|id|url>]
click <target> [--double --right --count <n> --delay --modifiers Shift,ControlOrMeta --position x,y --force --trial]
tap <target> [--position --modifiers --force --trial]   move <target|@x,y>      drag <from> <to>      scroll [target] --by <dy>
type [target] <text>                     press <keys>            Enter, Tab, Escape, Meta+K, Ctrl+Shift+P
keyboard down|up <key>                   mouse down|up [--button --click-count] | mouse move <x> <y> [--steps] | mouse wheel <dx> <dy>
fill <target> <value>                    check <target>          uncheck <target>          focus <target>      blur <target>
select <target> [value]... [--label <l>]... [--index <n>]...     upload <target> <file>... | upload --chooser <file>...  dialog [text] [--accept|--dismiss]
dispatch <target> <event> [--init <json>]
wait [target] | --text <t> | --url <part> | --gone <target> | --idle | --event popup|dialog|filechooser|websocket|worker    [--timeout 5s]
expect <target|page> [assertion] [--not --ignore-case --use-inner-text --message <m>]
                                         visible hidden enabled disabled editable checked checked:indeterminate unchecked focused empty in-viewport[:ratio]
                                         text:<s|json array> contain-text:<s|json array> value:<s> values:<json array> id:<s> role:<r>
                                         accessible-name:<s> accessible-description:<s> js-property:<name>=<json>
                                         attr:<n>[=<v>] class:<c> contain-class:<names> css:<p>=<v> count<op><n>
                                         url:<s> title:<s> aria:<yaml|@file> js:<expr> console:<s>
                                         screenshot:<name> [--mask <target>... --threshold --max-diff-pixels --max-diff-ratio --animations disabled]
eval <expression|function> [--on <target>] [--full]
look | look marks [--clean --find <words>] | look aria [target]   shot [target] [--file <path> | --store] [--pad --clean]   inspect console|network|a11y|clear
mode [read|post|write]                   the guard of the session; bare, the current mode
routes                                   click every button of the page's tab bars and list the same site urls they lead to, then return
run <command>... | - [--keep-going]      the batch; - reads lines from stdin
```

`go --back`, `--forward` and `--reload` move through the tab's own history and settle like `go`, also when the page comes back from the back forward cache, and refuse when there is no page that way. `tabs` lists the tabs this session drives and the ones they opened, a popup or a `target=_blank` link, never another session's or a person's; `--use` drives one by its number, an id prefix or part of its url, and `--close` shuts one after any `--use`, so `tabs --use 1 --close checkout` returns from a popup and closes it.

`click` takes Playwright's options: `--count` clicks, `--delay` between press and release, `--modifiers` held through it (Alt, Control, ControlOrMeta, Meta, Shift), `--position x,y` from the element's top left corner instead of its center, `--force` skips the waits and the hit check, `--trial` runs them and stops before the click; `tap` touches the target the same way. `type` with a target clicks it first and sends one real key event per character, as Playwright's `pressSequentially`. `fill` clears a field and inserts the value at once, typed into the field at the human pace; `check` and `uncheck` click only when the state differs. `focus` moves keyboard focus to a target and `blur` drops it. `dispatch` fires a DOM event of the class Playwright picks for its type, `--init` its init object as json. `keyboard down Shift` holds a key until `keyboard up Shift`, and every click and key between carries it; `mouse down`, `mouse up`, `mouse move <x> <y> --steps <n>` and `mouse wheel <dx> <dy>` drive the mouse where the cursor is. `select` picks every value given, matched by value or label, `--label` by label and `--index` by position, several on a multiple select. `look aria` prints the aria snapshot of the page or a target as the YAML Playwright prints.

`expect` retries until the assertion holds or `--timeout` passes; with no assertion it is `visible`, `page` targets the page, a `/regex/` works for any string, `text:` is the whole text with whitespace collapsed and `contain-text:` part of it, either one with a json array matched in order against every element the target matches, `--ignore-case` and `--use-inner-text` as in Playwright, `url:` and `title:` match in full with a route resolved against the base url and `*` globs in a url, `aria:` matches the aria snapshot as Playwright's `toMatchAriaSnapshot` does, partly, a name in /slashes/ a regex, and `--message` heads the failure, `js:` is a page expression that must be truthy, `console:<s>` holds when a console line or page error printed since the console was cleared matches, so `expect page 'console:/\[Vue warn\]|\[intlify\]/' --not` gates a page on clean console and a test run clears the console at the start of every test, `screenshot:<name>` compares with `.nimon/snapshots/<name>.png`, written on the first run and rewritten with `NIMON_UPDATE_SNAPSHOTS`, by Playwright's comparator: `--threshold` (0.2) per pixel, `--max-diff-pixels` and `--max-diff-ratio` how many may differ, `--mask <target>` paints a target over in #FF00FF and `--animations disabled` finishes the css animations first.

`eval` runs javascript in the page and prints what it returns; a function is called, `--on` calls it with the element.

`dialog --accept` or `--dismiss` with no dialog open answers the next one, `upload --chooser <file>` answers the next file chooser, and `wait --event popup` waits for the page to open a popup, which `tabs --use` then drives.

## Pace and settling

```
pace [fast|human] [--instant on|off --speed 0.5 --typing 80ms --settle 4s --hold 400ms]   bare, prints the session pace
still [--for 4s]                                             wait for the page to go still
resize <WxH|mobile|tablet|desktop|wide>                     set the viewport so the page relayouts
download <target>                            click a download trigger and save the file in the temp folder of the session, under downloads
downloads                                   the files the session has downloaded
login --pass-env VAR [--user --user-env --user-field --pass-field --submit]   sign in a test account
```

Everything runs at the fast pace by default: the cursor jumps, text lands at once, and an action waits only until its target is actionable, with no settling and no hold, because nothing is being filmed. `record start`, and so `story run` and `story start --video`, switches the session to the human pace, the moving cursor, typing key by key, settling until the page is still and holding on each result, and back at `record stop`. `--pace human`, `NIMON_PACE=human` or `pace human` asks for it without a recording; never ask for it to test, and `tests run` ignores it and stays fast. At the human pace every action also waits, up to the settle limit, until no finite animation or transition runs, no `aria-busy`, progressbar, spinner, loader or skeleton shows, images and fonts have loaded and the layout holds; `explore`, `review`, `collect`, `prep`, `site learn` and `chart site` are fast too.

`resize` relayouts the page at a size or a named viewport; `prep --viewport mobile,tablet,desktop` scores each and writes one file per size, which catches overflow and layout bugs that only show narrow. `login` fills a username and password form and submits, for signing a test account into your own app; the password is read from the environment variable `--pass-env` names, sent over the local session socket, never on the command line or stored, so two accounts can be driven to test authorization by hand.
