# Network

```
network wait <url-pattern> [--method --status 200 --body <path>=<value>]
network route <url-pattern> [--status --body --file --times] | [--abort --error-code] | [--continue] | [--fetch] | [--har <file> --not-found abort|fallback]   [--override-url --override-method --override-header n=v --override-post-data]   network unroute [pattern]
network har record <file> [--content embed|attach|omit --mode full|minimal --url <pattern>] | stop
request get|post|put|patch|delete <url> [--data <json> --header <k:v> --status 200]
network log [--since <seq>] [--match /api] [--full]   the requests the open session saw; --full prints headers and bodies sent and received
network clear                                      forget them
network page [route|url] [--out]                load a page and write every request it makes to <store>/<host>/network/<route>/page.md
network list|show|export [route|url] [--out]       the page traffic and post records on record
```

`network wait` waits for a request made since the last action, asserts its status, and returns what was sent and received as `request_body` and `response_body` json, whole and unredacted, where what is stored on disk stays redacted and cut at 64 KB; `--body data.id=7` keeps waiting past a request whose response body does not hold the value at that dotted path, `/regex/` for the value, repeatable, the way Playwright's `waitForResponse` takes a predicate.

`request get|post|put|patch|delete <url>` sends the request from the session, as Playwright's `page.request` does: the cookies of the session go with it, the origin of the open page is sent as Origin, a cookie the answer sets is kept, a redirect is followed, the url resolves against the base url like `go`, `--data` is a json body, `--header name:value` repeats, and `--status` fails the command unless the status matches and prints the start of the body; it prints `method`, `url`, `status` and `response_body`, and in read mode only `get` runs.

`network route` answers matching requests until `network unroute`: with a mock (`--status`, `--body` or `--file`, `--content-type`, `--header`), with `--abort` and a Playwright `--error-code`, with `--continue` after the changes of `--override-url`, `--override-method`, `--override-header name=value` (the headers sent are these alone) and `--override-post-data`, with `--fetch` which sends the request on from the session, cookies and all, and answers with the real response changed by `--status`, `--body`, `--header` and `--content-type`, or with `--har <file>` which replays a HAR, `--not-found abort|fallback` saying what a request the file lacks does; `--times n` lets the route go after n requests; a mock to another origin carries the CORS headers Playwright adds.

`network har record <file>` writes every request of the session with its headers, cookies, post data and content to a HAR file when `network har stop` runs, or to a `.zip` with the content attached; `--url` keeps one pattern, `--content embed|attach|omit` and `--mode full|minimal` as Playwright's `recordHar`.

The session keeps the last 400 fetch, xhr, beacon and document requests: method, url, headers, body sent, status, headers and body received for text types, time. `Authorization`, `Cookie`, `Set-Cookie`, api key and csrf headers, and body fields named like password, secret, token, api key, card number, cvc or pin are replaced with `<redacted>` when captured, so nothing secret reaches a record. A record is markdown with frontmatter `network`, `kind` (page or post), `host`, `page`, `route`, `url`, `requests`, and for a post `control` and `result` (sent, failed or invalid), then Steps, Sent and received, one heading per request, and for a post the Page response: the url, the title, every alert, status, toast or dialog text and every invalid field with its validation message. `index.md` lists them.
