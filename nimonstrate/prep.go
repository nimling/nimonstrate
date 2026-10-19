package nimonstrate

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/spf13/cobra"
)

const a11yScript = `(() => {
	const q = (s) => Array.from(document.querySelectorAll(s));
	const ids = {};
	for (const el of q('[id]')) ids[el.id] = (ids[el.id] || 0) + 1;
	const duplicateIds = Object.values(ids).filter((n) => n > 1).length;
	const named = (el) => !!((el.getAttribute('aria-label') || '').trim() || (el.textContent || '').trim() || (el.getAttribute('title') || '').trim() || (el.querySelector && el.querySelector('img[alt]')));
	const unnamedButtons = q('button, a[href], [role="button"], [role="link"]').filter((el) => !named(el)).length;
	const labelled = (el) => {
		if ((el.getAttribute('aria-label') || '').trim() || el.getAttribute('aria-labelledby') || (el.getAttribute('title') || '').trim()) return true;
		if (el.id && document.querySelector('label[for="' + CSS.escape(el.id) + '"]')) return true;
		return !!el.closest('label');
	};
	const unlabelledFields = q('input:not([type=hidden]):not([type=submit]):not([type=button]), select, textarea').filter((el) => !labelled(el)).length;
	const vp = (document.querySelector('meta[name=viewport]') || {}).content || '';
	const zoomBlocked = /user-scalable\s*=\s*no|maximum-scale\s*=\s*1(\D|$)/i.test(vp);
	const skipLink = q('a[href^="#"]').slice(0, 3).some((a) => /skip|hopp/i.test(a.textContent || ''));
	const lang = document.documentElement.lang || '';
	const langValid = /^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$/.test(lang);
	return { duplicateIds, unnamedButtons, unlabelledFields, zoomBlocked, skipLink, langValid };
})()`

const headScript = `(() => {
	const q = (s) => Array.from(document.querySelectorAll(s));
	const meta = {};
	for (const m of q('meta[name], meta[property], meta[http-equiv]')) {
		const key = m.getAttribute('name') || m.getAttribute('property') || m.getAttribute('http-equiv');
		if (key && !(key in meta)) meta[key] = m.getAttribute('content') || '';
	}
	const links = q('link[rel]').map((l) => ({ rel: l.getAttribute('rel'), href: l.href, type: l.getAttribute('type') || '', sizes: l.getAttribute('sizes') || '', hreflang: l.getAttribute('hreflang') || '', media: l.getAttribute('media') || '' }));
	const jsonld = q('script[type="application/ld+json"]').map((s) => { try { return JSON.parse(s.textContent || ''); } catch { return { invalid: true }; } });
	const h1 = q('h1').map((h) => (h.textContent || '').trim()).filter(Boolean);
	const images = q('img');
	const bodyText = (document.body && document.body.innerText) || '';
	const versionAttr = q('[data-version], [data-app-version], [data-build]').map((e) => e.getAttribute('data-version') || e.getAttribute('data-app-version') || e.getAttribute('data-build')).filter(Boolean);
	const globals = ['__APP_VERSION__', 'APP_VERSION', '__VERSION__', 'VERSION', '__BUILD__'].map((k) => [k, globalThis[k]]).filter(([, v]) => typeof v === 'string' || typeof v === 'number').map(([k, v]) => k + '=' + v);
	const next = globalThis.__NEXT_DATA__ && globalThis.__NEXT_DATA__.buildId ? 'next:' + globalThis.__NEXT_DATA__.buildId : '';
	const footer = q('footer, [role="contentinfo"]').map((f) => (f.innerText || '').trim()).join(' ');
	return {
		title: document.title, lang: document.documentElement.lang || '', charset: document.characterSet,
		meta, links, jsonld, h1, imageCount: images.length, imagesWithoutAlt: images.filter((i) => !i.getAttribute('alt')).length,
		words: bodyText.split(/\s+/).filter(Boolean).length,
		versionAttr, globals, next, footer: footer.slice(0, 600),
		noscript: !!document.querySelector('noscript'),
		scripts: q('script[src]').length, stylesheets: q('link[rel="stylesheet"]').length,
		forms: q('form').length, iframes: q('iframe').length,
	};
})()`

type headInfo struct {
	Title            string            `json:"title"`
	Lang             string            `json:"lang"`
	Charset          string            `json:"charset"`
	Meta             map[string]string `json:"meta"`
	Links            []headLink        `json:"links"`
	JSONLD           []map[string]any  `json:"jsonld"`
	H1               []string          `json:"h1"`
	ImageCount       int               `json:"imageCount"`
	ImagesWithoutAlt int               `json:"imagesWithoutAlt"`
	Words            int               `json:"words"`
	VersionAttr      []string          `json:"versionAttr"`
	Globals          []string          `json:"globals"`
	Next             string            `json:"next"`
	Footer           string            `json:"footer"`
	Noscript         bool              `json:"noscript"`
	Scripts          int               `json:"scripts"`
	Stylesheets      int               `json:"stylesheets"`
	Forms            int               `json:"forms"`
	Iframes          int               `json:"iframes"`
}

type headLink struct {
	Rel      string `json:"rel"`
	Href     string `json:"href"`
	Type     string `json:"type"`
	Sizes    string `json:"sizes"`
	Hreflang string `json:"hreflang"`
	Media    string `json:"media"`
}

type check struct {
	Area   string `json:"area"`
	Check  string `json:"check"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

type prepReport struct {
	Route    string  `json:"route"`
	URL      string  `json:"url"`
	Version  string  `json:"version,omitempty"`
	Score    int     `json:"score"`
	Checks   []check `json:"checks"`
	Markdown string  `json:"-"`
}

var versionPattern = regexp.MustCompile(`(?i)\b(?:v(?:ersion)?\.?\s*)?(\d+\.\d+(?:\.\d+)?(?:[-+][0-9A-Za-z.]+)?)\b`)

func (s *Session) head() (headInfo, error) {
	var info headInfo
	if err := chromedp.Run(s.ctx, chromedp.Evaluate(headScript, &info)); err != nil {
		return headInfo{}, err
	}
	return info, nil
}

func detectVersion(info headInfo) string {
	for _, key := range []string{"version", "app-version", "build", "generator"} {
		if value := info.Meta[key]; value != "" {
			if match := versionPattern.FindStringSubmatch(value); match != nil {
				return match[1]
			}
			if key != "generator" {
				return value
			}
		}
	}
	if len(info.VersionAttr) > 0 {
		return info.VersionAttr[0]
	}
	for _, global := range info.Globals {
		_, value, _ := strings.Cut(global, "=")
		return value
	}
	if info.Next != "" {
		return info.Next
	}
	if match := regexp.MustCompile(`(?i)(?:version|versjon|build|release|v)\s*:?\s*v?(\d+\.\d+(?:\.\d+)?(?:[-+][0-9A-Za-z.]+)?)`).FindStringSubmatch(info.Footer); match != nil {
		return match[1]
	}
	return ""
}

func fetchStatus(target string) (int, http.Header, string) {
	client := &http.Client{Timeout: 8 * time.Second}
	response, err := client.Get(target)
	if err != nil {
		return 0, nil, ""
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return response.StatusCode, response.Header, string(body)
}

func prepPage(s *Session, c chart) (prepReport, error) {
	info, err := s.head()
	if err != nil {
		return prepReport{}, err
	}
	report := prepReport{Route: c.Route, URL: c.URL, Version: detectVersion(info)}
	add := func(area string, name string, ok bool, detail string) {
		state := "ok"
		if !ok {
			state = "missing"
		}
		report.Checks = append(report.Checks, check{Area: area, Check: name, State: state, Detail: detail})
	}
	warn := func(area string, name string, detail string) {
		report.Checks = append(report.Checks, check{Area: area, Check: name, State: "warn", Detail: detail})
	}
	parsed, _ := url.Parse(c.URL)
	origin := ""
	if parsed != nil && parsed.Scheme != "" && parsed.Host != "" {
		origin = parsed.Scheme + "://" + parsed.Host
	}

	add("search", "title", strings.TrimSpace(info.Title) != "", info.Title)
	if n := len([]rune(info.Title)); n > 60 {
		warn("search", "title length", strconv.Itoa(n)+" characters, over 60")
	}
	description := info.Meta["description"]
	add("search", "meta description", description != "", description)
	if n := len([]rune(description)); description != "" && (n < 50 || n > 160) {
		warn("search", "description length", strconv.Itoa(n)+" characters, outside 50 to 160")
	}
	add("search", "lang", info.Lang != "", info.Lang)
	add("search", "one h1", len(info.H1) == 1, strings.Join(info.H1, " | "))
	canonical := ""
	var hreflang []string
	var icons []headLink
	manifest := ""
	var oembed []headLink
	for _, link := range info.Links {
		switch {
		case link.Rel == "canonical":
			canonical = link.Href
		case link.Rel == "alternate" && link.Hreflang != "":
			hreflang = append(hreflang, link.Hreflang)
		case link.Rel == "alternate" && strings.Contains(link.Type, "oembed"):
			oembed = append(oembed, link)
		case strings.Contains(link.Rel, "icon"):
			icons = append(icons, link)
		case link.Rel == "manifest":
			manifest = link.Href
		}
	}
	add("search", "canonical", canonical != "", canonical)
	robotsMeta := info.Meta["robots"]
	if strings.Contains(strings.ToLower(robotsMeta), "noindex") {
		warn("search", "robots meta", "noindex: the page asks not to be indexed")
	} else {
		add("search", "robots meta", true, orDefault(robotsMeta, "none, indexable by default"))
	}
	if origin != "" {
		status, _, body := fetchStatus(origin + "/robots.txt")
		add("search", "robots.txt", status == 200, strconv.Itoa(status))
		if status == 200 && strings.Contains(strings.ToLower(body), "disallow: /\n") {
			warn("search", "robots.txt", "Disallow: / blocks every crawler")
		}
		sitemapStatus, _, _ := fetchStatus(origin + "/sitemap.xml")
		add("search", "sitemap.xml", sitemapStatus == 200, strconv.Itoa(sitemapStatus))
		if len(hreflang) > 0 {
			add("search", "hreflang", true, strings.Join(hreflang, ", "))
		}
		pageStatus, headers, _ := fetchStatus(c.URL)
		add("search", "server render", pageStatus == 200 && info.Words > 0, "status "+strconv.Itoa(pageStatus)+", "+strconv.Itoa(info.Words)+" words in the rendered page")
		if headers != nil {
			frame := headers.Get("X-Frame-Options")
			csp := headers.Get("Content-Security-Policy")
			ancestors := ""
			for _, directive := range strings.Split(csp, ";") {
				if strings.Contains(strings.TrimSpace(directive), "frame-ancestors") {
					ancestors = strings.TrimSpace(directive)
				}
			}
			switch {
			case strings.EqualFold(frame, "DENY") || strings.Contains(ancestors, "'none'"):
				add("embed", "iframe embedding", false, "blocked: "+orDefault(frame, ancestors))
			case strings.EqualFold(frame, "SAMEORIGIN") || strings.Contains(ancestors, "'self'"):
				warn("embed", "iframe embedding", "same origin only: "+orDefault(frame, ancestors))
			default:
				add("embed", "iframe embedding", true, "no X-Frame-Options or frame-ancestors, any site may embed it")
			}
			add("embed", "content type", strings.Contains(headers.Get("Content-Type"), "text/html"), headers.Get("Content-Type"))
			if cache := headers.Get("Cache-Control"); cache != "" {
				add("embed", "cache control", true, cache)
			}
		}
	}
	og := 0
	for _, key := range []string{"og:title", "og:description", "og:image", "og:url", "og:type"} {
		if info.Meta[key] != "" {
			og++
		}
	}
	add("embed", "open graph", og >= 4, strconv.Itoa(og)+" of 5 tags: og:title, og:description, og:image, og:url, og:type")
	if image := info.Meta["og:image"]; image != "" && origin != "" {
		status, _, _ := fetchStatus(absolute(origin, image))
		add("embed", "og:image reachable", status == 200, image+" → "+strconv.Itoa(status))
	}
	tw := 0
	for _, key := range []string{"twitter:card", "twitter:title", "twitter:description", "twitter:image"} {
		if info.Meta[key] != "" {
			tw++
		}
	}
	add("embed", "twitter card", tw >= 2, strconv.Itoa(tw)+" of 4 tags")
	add("embed", "oembed discovery", len(oembed) > 0, strconv.Itoa(len(oembed))+" alternate links of type oembed")
	add("embed", "json-ld", len(info.JSONLD) > 0, strconv.Itoa(len(info.JSONLD))+" blocks")
	for _, block := range info.JSONLD {
		if block["invalid"] == true {
			warn("embed", "json-ld", "a block does not parse as json")
		}
	}
	add("app", "web manifest", manifest != "", manifest)
	if manifest != "" && origin != "" {
		status, _, body := fetchStatus(absolute(origin, manifest))
		var parsedManifest struct {
			Name    string `json:"name"`
			Icons   []any  `json:"icons"`
			Theme   string `json:"theme_color"`
			Start   string `json:"start_url"`
			Display string `json:"display"`
		}
		if status == 200 && json.Unmarshal([]byte(body), &parsedManifest) == nil {
			add("app", "manifest icons", len(parsedManifest.Icons) > 0, strconv.Itoa(len(parsedManifest.Icons))+" icons, name "+strconv.Quote(parsedManifest.Name)+", display "+parsedManifest.Display)
		} else {
			add("app", "manifest reachable", false, strconv.Itoa(status))
		}
	}
	sizes := []string{}
	apple := false
	for _, icon := range icons {
		if strings.Contains(icon.Rel, "apple-touch-icon") {
			apple = true
		}
		if icon.Sizes != "" {
			sizes = append(sizes, icon.Sizes)
		}
	}
	add("app", "favicon", len(icons) > 0, strconv.Itoa(len(icons))+" icon links, sizes "+strings.Join(sizes, " "))
	if origin != "" && len(icons) == 0 {
		status, _, _ := fetchStatus(origin + "/favicon.ico")
		add("app", "favicon.ico", status == 200, strconv.Itoa(status))
	}
	add("app", "apple touch icon", apple, "")
	add("app", "theme color", info.Meta["theme-color"] != "", info.Meta["theme-color"])
	add("app", "viewport", info.Meta["viewport"] != "", info.Meta["viewport"])
	add("app", "charset", strings.EqualFold(info.Charset, "UTF-8"), info.Charset)
	var a11y struct {
		DuplicateIDs     int  `json:"duplicateIds"`
		UnnamedButtons   int  `json:"unnamedButtons"`
		UnlabelledFields int  `json:"unlabelledFields"`
		ZoomBlocked      bool `json:"zoomBlocked"`
		SkipLink         bool `json:"skipLink"`
		LangValid        bool `json:"langValid"`
	}
	_ = chromedp.Run(s.ctx, chromedp.Evaluate(a11yScript, &a11y))
	add("a11y", "unique ids", a11y.DuplicateIDs == 0, strconv.Itoa(a11y.DuplicateIDs)+" duplicate id values; an id must be unique for a label or aria reference to resolve")
	add("a11y", "buttons have a name", a11y.UnnamedButtons == 0, strconv.Itoa(a11y.UnnamedButtons)+" buttons or links a screen reader cannot announce")
	add("a11y", "fields have a label", a11y.UnlabelledFields == 0, strconv.Itoa(a11y.UnlabelledFields)+" form fields with no label")
	add("a11y", "zoom allowed", !a11y.ZoomBlocked, boolText(a11y.ZoomBlocked, "the viewport blocks pinch zoom with user-scalable=no or maximum-scale=1", "zoom is not blocked"))
	add("a11y", "lang is valid", a11y.LangValid, orDefault(info.Lang, "no lang on the html element"))
	add("content", "images with alt", info.ImagesWithoutAlt == 0, strconv.Itoa(info.ImagesWithoutAlt)+" of "+strconv.Itoa(info.ImageCount)+" without")
	add("content", "words", info.Words >= 50, strconv.Itoa(info.Words))
	if info.Iframes > 0 {
		warn("content", "iframes", strconv.Itoa(info.Iframes)+" embedded frames")
	}
	if report.Version != "" {
		add("content", "version", true, report.Version)
	} else {
		warn("content", "version", "no version label found in meta, data attributes, globals or the footer")
	}

	ok, total := 0, 0
	for _, item := range report.Checks {
		if item.State == "warn" {
			continue
		}
		total++
		if item.State == "ok" {
			ok++
		}
	}
	if total > 0 {
		report.Score = ok * 100 / total
	}
	report.Markdown = prepMarkdown(report, c)
	return report, nil
}

func absolute(origin string, href string) string {
	if strings.HasPrefix(href, "http") {
		return href
	}
	if strings.HasPrefix(href, "//") {
		return "https:" + href
	}
	return origin + "/" + strings.TrimLeft(href, "/")
}

func orDefault(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func prepMarkdown(report prepReport, c chart) string {
	var out strings.Builder
	out.WriteString("---\nkind: prep\nhost: " + yamlString(hostSlug(c.URL)) + "\npage: " + yamlString(c.Title) + "\nroute: " + yamlString(report.Route) + "\nurl: " + yamlString(report.URL) + "\nscore: " + strconv.Itoa(report.Score) + "\n")
	if report.Version != "" {
		out.WriteString("version: " + yamlString(report.Version) + "\n")
	}
	out.WriteString("---\n\n")
	out.WriteString("# Prep of " + c.Title + "\n\n`" + report.Route + "`, score " + strconv.Itoa(report.Score) + " of 100")
	if report.Version != "" {
		out.WriteString(", version " + report.Version)
	}
	out.WriteString("\n")
	for _, area := range []string{"search", "embed", "app", "content"} {
		out.WriteString("\n## " + strings.ToUpper(area[:1]) + area[1:] + "\n\n")
		number := 0
		for _, item := range report.Checks {
			if item.Area != area {
				continue
			}
			number++
			mark := "ok"
			switch item.State {
			case "missing":
				mark = "missing"
			case "warn":
				mark = "warn"
			}
			line := strconv.Itoa(number) + ". **" + item.Check + "** " + mark
			if item.Detail != "" {
				line += ": " + item.Detail
			}
			out.WriteString(line + "\n")
		}
	}
	return out.String()
}

var prepViewports string

var prepCmd = &cobra.Command{
	Use:     "prep",
	Short:   "How ready a page is to be found, embedded and installed: search metadata, robots and sitemap, open graph and oembed, iframe policy, icons, manifest and version",
	GroupID: groupProject,
}

var prepPageCmd = &cobra.Command{
	Use:   "page [route|url]",
	Short: "Scan one page and print the report, written under <store>/<host>/prep",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return prep(cmd, args, false)
	},
}

var prepSiteCmd = &cobra.Command{
	Use:   "site [route|url]",
	Short: "Scan the page and every page it links to",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return prep(cmd, args, true)
	},
}

func prep(cmd *cobra.Command, args []string, site bool) error {
	if err := arrive(args); err != nil {
		return err
	}
	defer instantFor(cmd)()
	chartDepth, chartMax = exploreDepth, exploreMax
	first, err := chartNow(cmd, false)
	if err != nil {
		return err
	}
	pages := []chartOutput{first}
	if site {
		more, err := crawl(cmd, first)
		if err != nil {
			return err
		}
		pages = append(pages, more...)
	}
	dir, err := currentStore(exploreGlobal, "prep")
	if err != nil {
		return err
	}
	model, modelPath, err := loadSite(exploreGlobal, first.Chart.URL)
	if err != nil {
		return err
	}
	viewports := []string{""}
	if prepViewports != "" {
		viewports = nil
		for _, name := range strings.Split(prepViewports, ",") {
			if name = strings.TrimSpace(name); name != "" {
				viewports = append(viewports, name)
			}
		}
	}
	var reports []prepReport
	var index strings.Builder
	index.WriteString("# Prep\n\n")
	for _, page := range pages {
		if err := call("go", navigateRequest{Target: page.Chart.URL}, nil); err != nil {
			return err
		}
		for _, view := range viewports {
			suffix := ""
			route := page.Chart.Route
			if view != "" {
				if _, err := runOwn("resize", view); err != nil {
					return err
				}
				suffix = "-" + slugify(view)
				route = page.Chart.Route + " @" + view
			}
			var report prepReport
			if err := call("prep", nil, &report); err != nil {
				return err
			}
			report.Route = route
			report.Markdown = prepMarkdown(report, page.Chart)
			file := filepath.Join(dir, routeSlug(page.Chart.Route)+suffix+".md")
			if err := os.WriteFile(file, []byte(report.Markdown), 0o644); err != nil {
				return err
			}
			if report.Version != "" && view == "" {
				model.recordVersion(page.Chart.Route, report.Version, page.Chart.Fingerprint)
			}
			reports = append(reports, report)
			index.WriteString(strconv.Itoa(len(reports)) + ". [" + page.Chart.Title + "](" + filepath.Base(file) + ") `" + route + "`, score " + strconv.Itoa(report.Score) + orDefault(prefixed(", version ", report.Version), "") + "\n")
			cmd.Println(file + ": score " + strconv.Itoa(report.Score))
		}
		if prepViewports != "" {
			if _, err := runOwn("resize", "desktop"); err != nil {
				return err
			}
		}
	}
	if err := model.save(modelPath); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(index.String()), 0o644); err != nil {
		return err
	}
	if jsonFlag {
		return printValue(cmd.OutOrStdout(), reports)
	}
	if !site && prepViewports == "" {
		cmd.Print(reports[0].Markdown)
	}
	return nil
}

func boolText(flag bool, whenTrue string, whenFalse string) string {
	if flag {
		return whenTrue
	}
	return whenFalse
}

func prefixed(prefix string, value string) string {
	if value == "" {
		return ""
	}
	return prefix + value
}

func init() {
	ops["prep"] = func(s *Session, payload json.RawMessage) (any, error) {
		c, err := s.chart()
		if err != nil {
			return nil, err
		}
		return prepPage(s, c)
	}
	prepSiteCmd.Flags().IntVar(&exploreDepth, "depth", 2, "how many links deep the walk goes")
	prepSiteCmd.Flags().IntVar(&exploreMax, "max", 30, "the most pages the walk visits")
	for _, sub := range []*cobra.Command{prepPageCmd, prepSiteCmd} {
		sub.Flags().BoolVar(&exploreGlobal, "global", false, "write under ~/"+projectDirName+"/<host> even inside a project")
		sub.Flags().StringVar(&prepViewports, "viewport", "", "run each named viewport, comma separated: mobile, tablet, desktop, wide, or WxH")
	}
	prepCmd.AddCommand(prepPageCmd, prepSiteCmd)
	rootCmd.AddCommand(prepCmd)
}
