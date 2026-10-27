---
title: "Landscape"
description: "What other browser agent, testing and scraping tools do, and what nimon takes from each."
tags: nimon, playwright, browser agents, scraping, comparison
order: 8
gate: samna-developer
---
What other tools do that nimon does or should do, read in October 2026, and what each one teaches. nimon is one Go binary that drives a real browser over CDP with no model of its own; everything below that needs a model, nimon hands to the claude cli, and everything it can do mechanically it does mechanically.

## Browser agents

1. **browser-use**, github.com/browser-use/browser-use, Python, MIT. An LLM drives a real browser from the DOM and the accessibility tree over CDP, self healing selectors, the largest community. Lesson: the element index it builds, numbered interactive elements with role and text, is what `look` and `look marks` are; its `web-ui` shows the value of a replayable run log, which `record` and `steps.json` give.
2. **Stagehand**, github.com/browserbase/stagehand, TypeScript, MIT, Go and Python too. `act`, `extract` and `observe` primitives, cacheable and deterministic once resolved, Playwright grade locators, an MCP server. Lesson: resolve prose into a cached action once and replay it with no model, which is exactly a nimon story with its fenced block; `observe` is `look`; keep the resolved form beside the prose.
3. **Skyvern**, github.com/Skyvern-AI/skyvern, Python, AGPL. Vision first, survives layout changes that break selector bots, strong on forms. Lesson: when the DOM gives no name, fall to the screenshot with marks, which `look marks` and `ref=` do; never start there.
4. **Midscene.js**, github.com/web-infra-dev/midscene, ByteDance, MIT. `aiTap`, `aiInput`, `aiQuery`, `aiAssert` on Playwright and Puppeteer, pure vision, YAML tests, an HTML report replayable step by step. Lesson: `aiAssert` on holistic conditions, nothing overlaps, no broken image, is what the `review` pass asks; a report a person replays is `report.md` beside the mp4.
5. **Magnitude**, github.com/magnitudedev/magnitude, vision with a tiny model for execution and a bigger one for planning. Lesson: two tiers, cheap for the step and smart for the plan, is why nimon keeps every mechanical step out of the model and sends the model only what changed.
6. **Playwright MCP**, github.com/microsoft/playwright-mcp, and **chrome-devtools-mcp**, github.com/ChromeDevTools/chrome-devtools-mcp. The accessibility snapshot as the page representation, one tool per action. Lesson: a text snapshot before any image; nimon's `look` is that, and `run` batches what those make one call each.

## Crawlers and extraction

7. **Firecrawl**, github.com/firecrawl/firecrawl, AGPL core, 177k stars. Crawl to markdown, a Map endpoint for site structure, structured extraction during crawl, robots.txt respect. Lesson: the site map first, then pages, is `site learn` then `explore scan`; respect robots on public hosts, which `prep` reads and the crawl should honour.
8. **Crawl4AI**, github.com/unclecode/crawl4ai, Apache 2.0. Clean markdown for RAG, JSON schema extraction without a model, boilerplate removal. Lesson: strip what repeats across pages, which the site model's shared regions do, and offer a no model schema path, which `chart page --json` and the feature frontmatter are.
9. **Jina Reader**, github.com/jina-ai/reader, Apache 2.0. Any url to clean text, image captioning, link dedupe. Lesson: dedupe links by path and drop fragments and files before crawling, which the crawl every site walk shares now does: `chart site`, `collect site`, `security site`, `prep site`, `site learn` and the discovery of `explore site` and `review site`.
10. **ScrapeGraphAI**, github.com/ScrapeGraphAI/Scrapegraph-ai, MIT, and **llm-scraper**, github.com/mishushakov/llm-scraper. Extraction by prompt or by schema instead of selectors. Lesson: selectors still matter for speed and determinism; learn them once per host and keep them, which `site selectors` holds.
11. **Lightpanda**, github.com/lightpanda-io/browser, a headless browser written for agents, a fraction of Chrome's memory. Lesson: a cheap headless target for CI scans; `NIMON_BROWSER` could point at it if it accepts Chrome's launch flags.
12. **AgentQL**, github.com/tinyfish-io/agentql. Semantic queries over the page. Lesson: the `role=`, `text=`, `label=` grammar covers the same ground without a model.

## Testing and audits

13. **axe-core**, github.com/dequelabs/axe-core, and **Lighthouse**, github.com/GoogleChrome/lighthouse. The accessibility and performance audits everyone cites. Lesson: nimon's mechanical checks in `review` and `prep` are a subset; axe rules are the reference list to grow them from, and Lighthouse's metadata, SEO and PWA audits map onto `prep`.
14. **Passmark**, **Shortest**, **Auto Playwright**, from github.com/tugkanboz/awesome-ai-testing. Natural language tests on Playwright with caching and self healing. Lesson: the same shape as stories; the cache of resolved steps is the whole economy.
15. **BackstopJS**, **Lost Pixel**, **Argos**: visual regression by pixel diff. Lesson: a fingerprint diff on structure, which `site diff` does, catches most regressions for no pixels; pixels are the fallback `shot` keeps.
16. **Readability** and **trafilatura**: main content extraction. Lesson: the words count per region and the shared region filter already separate content from chrome.

## What nimon has that these do not together

17. One binary, no Node, no Python, attaches to a tab a person already has open, a drawn cursor and a composed video with zoom, a read mode the session enforces, a site model with fingerprints, shared regions, class census and learned selectors, feature files with a how to, bug files with evidence, a prep score, and every model step routed through the claude cli with only the delta.

## Sources

- https://gist.github.com/kevinmichaelchen/9d77b8a681238cc45297dff969686175
- https://www.firecrawl.dev/blog/best-browser-agents
- https://www.joinmassive.com/blog/browser-use-vs-stagehand-vs-skyvern-choosing-an-agent-browser-framework
- https://www.digitalapplied.com/blog/open-source-browser-computer-use-agents-2026
- https://github.com/tugkanboz/awesome-ai-testing
- https://midscenejs.com/introduction
- https://huggingface.co/blog/lynn-mikami/magnitude-open-source-ai-agents-web-testing
- https://github.com/h4ckf0r0day/awesome-ai-web-scraping
- https://github.com/firecrawl/firecrawl
- https://blog.apify.com/jina-ai-vs-firecrawl/
- https://webcrawlerapi.com/blog/best-open-source-web-crawlers
