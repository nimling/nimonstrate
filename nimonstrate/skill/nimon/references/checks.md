# Prep and security

```
prep page|site [route|url] [--a11y] [--previews=false] [--out]  how ready a page is to be found, shared, read by AI and used by everyone: a scored report and a share preview image under <store>/<host>/prep
```

`prep` scores a page for the outside world with no model, in seven areas.

Search: title 30 to 60 and description 70 to 160 characters, lang, one h1, canonical, robots meta and X-Robots-Tag, max-image-preview, meta keywords found in the page text, title terms in the h1, description or first 100 words, top terms and keyword density, crawlable links and generic link text, robots.txt with a Sitemap line, sitemap.xml and whether the page is listed in it, hreflang with x-default, http status and redirects.

Share preview: what unfurlers see in the server html without javascript, og:title, og:description, og:image, og:url, og:type and og:site_name, share title and description length, og:url against canonical, the share image fetched and measured, absolute https, 1200x630 at 1.91, png, jpeg or webp, under 600 KB for WhatsApp and 5 MB for X and LinkedIn, alt and declared dimensions, twitter:card, theme color; it renders the link as it unfurls on Google, Slack, Facebook, X, LinkedIn, Discord, iMessage and WhatsApp into `prep/previews/<route>.png`, `--previews=false` skips it.

Embed: iframe policy from X-Frame-Options and frame-ancestors, open graph, oembed discovery and its response, json-ld blocks, their types and the fields Google requires per type.

AI: llms.txt with one h1, a summary and links, llms-full.txt, robots.txt verdicts per bot for search crawlers, preview bots, answer engines and training crawlers, words readable without javascript, the head in the server html, ai.txt, tdmrep.json and noai.

App: manifest and icons, favicon, apple touch icon, theme color, viewport, charset.

Accessibility: unique ids, names on buttons and links, labels on fields, aria references that resolve, valid roles, no focus inside aria-hidden, no positive tabindex, alt on images and svg, titles on frames, heading levels that do not skip, lists that hold items, `text contrast`, the text colour against the effective background with translucent layers composited, under 4.5:1 or under 3:1 for large text, text over a background image not checked, `control size`, interactive elements under 24 by 24 css px, a link set inline in text aside, autoplay with sound, zoom, lang, landmarks and a skip link; each rule names its first element by selector, and `--a11y` lists every finding with its selector and, for `text contrast` and `control size`, its box and the number.

Content: alt attributes with decorative images counted apart, word count, iframes, version.

One file per page under `<store>/<host>/prep/` and `index.md`; `prep site` adds the titles, descriptions and share images shared between pages.

## Security

```
security page|site [route|url] [--depth --max --out]   audit the frontend, one file per finding
security list|show|export [route|url]                     the findings on record, severity first
security noauth [--authorized]                            refetch the seen API calls with no credentials
```

For auditing a site you own or are authorized to test, before an attacker does. It detects and reports, with no model: it never logs in as another user or replays a request with a swapped id. It flags secrets a script can read (JWTs, bearer tokens, API keys in `localStorage`, `sessionStorage`, JS-readable cookies, `window` globals and the DOM), access-control risks (object ids in links and forms, each with the verify step that only the server refusing the object is a control; privileged UI hidden only in the browser), missing response headers (CSP, HSTS, X-Frame-Options, nosniff) and `Set-Cookie` without HttpOnly, Secure or SameSite, and exposures (forms over http, source maps). A finding is `<store>/<host>/security/<route>/<name>.md` with frontmatter `finding`, `severity`, `area`, `host`, `page`, `route`, `url`, `where`, then What and Verify and fix; `index.md` ranks them. `explore --security` audits along the way. `page show` includes them.

`security noauth` is the one active check, gated behind `--authorized`: it refetches each same-origin API call the session has captured with every credential omitted, and reports any that still return data, which means the endpoint is not behind authentication. It never swaps an id and never reads another user's object. To test authorization between two accounts, `login` as one, note an object's id, `login` as the other, and request that id by hand.
