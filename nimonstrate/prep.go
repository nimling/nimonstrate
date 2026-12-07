package nimonstrate

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	_ "golang.org/x/image/webp"
)

const a11yScript = `(() => {
	const q = (s) => Array.from(document.querySelectorAll(s));
	const visible = (el) => { const r = el.getBoundingClientRect(); const st = getComputedStyle(el); return r.width > 0 && r.height > 0 && st.visibility !== 'hidden' && st.display !== 'none'; };
	const path = (el) => {
		if (el.id) return '#' + CSS.escape(el.id);
		const parts = [];
		for (let node = el; node && node.nodeType === 1 && parts.length < 4; node = node.parentElement) {
			let part = node.tagName.toLowerCase();
			if (node.id) { parts.unshift('#' + CSS.escape(node.id)); break; }
			const cls = Array.from(node.classList).filter((c) => !/^s-|^svelte-|^v-|^_/.test(c)).slice(0, 2);
			if (cls.length) part += '.' + cls.map((c) => CSS.escape(c)).join('.');
			const parent = node.parentElement;
			if (parent) { const same = Array.from(parent.children).filter((c) => c.tagName === node.tagName); if (same.length > 1) part += ':nth-of-type(' + (same.indexOf(node) + 1) + ')'; }
			parts.unshift(part);
		}
		return parts.join(' > ');
	};
	const findings = [];
	const flag = (rule, el, detail) => { if (findings.length < 200) findings.push({ rule, selector: path(el), detail: (detail || '').slice(0, 160) }); };
	const ids = {};
	for (const el of q('[id]')) ids[el.id] = (ids[el.id] || 0) + 1;
	for (const el of q('[id]')) if (ids[el.id] > 1) flag('unique ids', el, 'id "' + el.id + '" is used ' + ids[el.id] + ' times');
	const nameOf = (el) => {
		const labelledby = (el.getAttribute('aria-labelledby') || '').split(/\s+/).filter(Boolean).map((id) => document.getElementById(id)).filter(Boolean).map((n) => n.textContent || '').join(' ').trim();
		return labelledby || (el.getAttribute('aria-label') || '').trim() || (el.textContent || '').trim() || (el.getAttribute('title') || '').trim() || ((el.querySelector && el.querySelector('img[alt]')) ? el.querySelector('img[alt]').getAttribute('alt') : '') || ((el.querySelector && el.querySelector('[aria-label]:not([aria-hidden="true"])')) ? el.querySelector('[aria-label]:not([aria-hidden="true"])').getAttribute('aria-label') : '');
	};
	for (const el of q('button, a[href], [role="button"], [role="link"], [role="tab"], [role="menuitem"]')) if (!nameOf(el)) flag('buttons have a name', el, el.outerHTML.slice(0, 120));
	const labelled = (el) => {
		if ((el.getAttribute('aria-label') || '').trim() || el.getAttribute('aria-labelledby') || (el.getAttribute('title') || '').trim()) return true;
		if (el.id && document.querySelector('label[for="' + CSS.escape(el.id) + '"]')) return true;
		return !!el.closest('label');
	};
	for (const el of q('input:not([type=hidden]):not([type=submit]):not([type=button]):not([type=reset]), select, textarea')) if (!labelled(el)) flag('fields have a label', el, el.outerHTML.slice(0, 120));
	for (const el of q('[aria-labelledby], [aria-describedby], [aria-controls], [aria-owns]')) {
		for (const attr of ['aria-labelledby', 'aria-describedby', 'aria-controls', 'aria-owns']) {
			for (const id of (el.getAttribute(attr) || '').split(/\s+/).filter(Boolean)) if (!document.getElementById(id)) flag('aria references resolve', el, attr + ' points at missing id "' + id + '"');
		}
	}
	const roles = new Set('alert alertdialog application article banner button cell checkbox columnheader combobox complementary contentinfo definition dialog directory document feed figure form grid gridcell group heading img link list listbox listitem log main marquee math menu menubar menuitem menuitemcheckbox menuitemradio meter navigation none note option presentation progressbar radio radiogroup region row rowgroup rowheader scrollbar search searchbox separator slider spinbutton status switch tab table tablist tabpanel term textbox timer toolbar tooltip tree treegrid treeitem generic'.split(' '));
	for (const el of q('[role]')) for (const role of el.getAttribute('role').split(/\s+/).filter(Boolean)) if (!roles.has(role)) flag('roles are valid', el, 'role "' + role + '" is not an ARIA role');
	const focusable = 'a[href], button:not([disabled]), input:not([disabled]):not([type=hidden]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"]), [contenteditable="true"]';
	for (const el of q('[aria-hidden="true"]')) { const inner = el.matches(focusable) ? [el] : Array.from(el.querySelectorAll(focusable)); for (const f of inner) if (visible(f)) flag('no focus inside aria-hidden', f, 'focusable element inside aria-hidden="true"'); }
	for (const el of q('[tabindex]')) if (parseInt(el.getAttribute('tabindex'), 10) > 0) flag('no positive tabindex', el, 'tabindex=' + el.getAttribute('tabindex') + ' breaks the natural tab order');
	for (const el of q('img')) if (!el.hasAttribute('alt')) flag('images have alt', el, el.getAttribute('src') || '');
	for (const el of q('svg[role="img"]')) if (!nameOf(el)) flag('images have alt', el, 'svg role=img without a name');
	for (const el of q('iframe')) if (!(el.getAttribute('title') || '').trim()) flag('frames have a title', el, el.getAttribute('src') || '');
	for (const el of q('video[autoplay]').filter((v) => !v.muted)) flag('no autoplay with sound', el, el.getAttribute('src') || '');
	let last = 0;
	for (const el of q('h1, h2, h3, h4, h5, h6')) { const level = +el.tagName[1]; if (last && level > last + 1) flag('heading levels do not skip', el, 'h' + last + ' then h' + level); last = level; }
	for (const el of q('ul, ol')) for (const child of Array.from(el.children)) if (!['LI', 'SCRIPT', 'TEMPLATE'].includes(child.tagName)) { flag('lists hold items', el, child.tagName.toLowerCase() + ' directly inside a list'); break; }
	const parse = (c) => { const m = c.match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: p[0], g: p[1], b: p[2], a: p.length > 3 ? p[3] : 1 }; };
	const boxOf = (el) => { const r = el.getBoundingClientRect(); return { x: r.x + scrollX, y: r.y + scrollY, w: r.width, h: r.height }; };
	const backdrop = (el) => { const layers = []; for (let node = el; node; node = node.parentElement) { const st = getComputedStyle(node); if (st.backgroundImage && st.backgroundImage !== 'none') return null; const c = parse(st.backgroundColor); if (!c || c.a === 0) continue; layers.push(c); if (c.a >= 1) break; } return layers; };
	const texts = [];
	for (const el of q('p, li, a, button, label, span, h1, h2, h3, h4, h5, h6, td, th, dd, dt')) {
		if (texts.length > 400) break;
		if (!visible(el) || !Array.from(el.childNodes).some((n) => n.nodeType === 3 && n.textContent.trim())) continue;
		const st = getComputedStyle(el);
		const color = parse(st.color); const backgrounds = backdrop(el);
		if (!color || !backgrounds) continue;
		texts.push({ selector: path(el), box: boxOf(el), text: (el.textContent || '').trim().slice(0, 40), color, backgrounds, size: parseFloat(st.fontSize), bold: parseInt(st.fontWeight, 10) >= 700 });
	}
	const controls = [];
	for (const el of q('a[href], button, input:not([type=hidden]), select, textarea, summary, [role="button"], [role="link"], [role="tab"], [role="menuitem"], [role="checkbox"], [role="radio"], [role="switch"]')) {
		if (controls.length > 400) break;
		if (!visible(el) || el.disabled) continue;
		const link = el.tagName === 'A' || el.getAttribute('role') === 'link';
		const inline = link && getComputedStyle(el).display === 'inline' && !!el.parentElement && Array.from(el.parentElement.childNodes).some((n) => n.nodeType === 3 && n.textContent.trim());
		controls.push({ selector: path(el), box: boxOf(el), inline });
	}
	const vp = (document.querySelector('meta[name=viewport]') || {}).content || '';
	const zoomBlocked = /user-scalable\s*=\s*no|maximum-scale\s*=\s*1(\D|$)/i.test(vp);
	const skipLink = q('a[href^="#"]').slice(0, 3).some((a) => /skip|hopp/i.test(a.textContent || ''));
	const lang = document.documentElement.lang || '';
	const langValid = /^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$/.test(lang);
	const landmarks = { main: q('main, [role=main]').length, nav: q('nav, [role=navigation]').length, banner: q('header:not(article header):not(section header), [role=banner]').length, contentinfo: q('footer:not(article footer):not(section footer), [role=contentinfo]').length };
	return { findings, texts, controls, zoomBlocked, skipLink, langValid, landmarks };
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
	const words = bodyText.split(/\s+/).filter(Boolean);
	const lower = bodyText.toLowerCase();
	const keywords = (meta.keywords || '').split(',').map((k) => k.trim()).filter(Boolean).map((k) => ({ term: k, hit: lower.includes(k.toLowerCase()) }));
	const counts = {};
	for (const w of words) { const t = w.toLowerCase().replace(/[^\p{L}\p{N}-]/gu, ''); if (t.length > 3) counts[t] = (counts[t] || 0) + 1; }
	const top = Object.entries(counts).sort((a, b) => b[1] - a[1]).slice(0, 12).map(([term, n]) => ({ term, n }));
	const anchors = q('a');
	const badAnchors = anchors.filter((a) => !a.getAttribute('href') || /^javascript:/i.test(a.getAttribute('href') || '')).length;
	const generic = anchors.filter((a) => /^(click here|here|read more|more|learn more|les mer|klikk her|mer)$/i.test((a.textContent || '').trim())).length;
	const versionAttr = q('[data-version], [data-app-version], [data-build]').map((e) => e.getAttribute('data-version') || e.getAttribute('data-app-version') || e.getAttribute('data-build')).filter(Boolean);
	const globals = ['__APP_VERSION__', 'APP_VERSION', '__VERSION__', 'VERSION', '__BUILD__'].map((k) => [k, globalThis[k]]).filter(([, v]) => typeof v === 'string' || typeof v === 'number').map(([k, v]) => k + '=' + v);
	const next = globalThis.__NEXT_DATA__ && globalThis.__NEXT_DATA__.buildId ? 'next:' + globalThis.__NEXT_DATA__.buildId : '';
	const footer = q('footer, [role="contentinfo"]').map((f) => (f.innerText || '').trim()).join(' ');
	return {
		title: document.title, lang: document.documentElement.lang || '', charset: document.characterSet,
		meta, links, jsonld, h1, imageCount: images.length, imagesWithoutAlt: images.filter((i) => !i.hasAttribute('alt')).length, decorativeImages: images.filter((i) => i.getAttribute('alt') === '').length,
		words: words.length, first100: words.slice(0, 100).join(' '), keywords, top, badAnchors, generic,
		versionAttr, globals, next, footer: footer.slice(0, 600),
		noscript: !!document.querySelector('noscript'),
		scripts: q('script[src]').length, stylesheets: q('link[rel="stylesheet"]').length,
		forms: q('form').length, iframes: q('iframe').length,
	};
})()`

const crawlerAgent = "Mozilla/5.0 (compatible; nimon-prep; +https://github.com/nimling/nimonstrate) facebookexternalhit/1.1 Twitterbot/1.0 Slackbot-LinkExpanding 1.0"

var (
	trainingBots = []string{"GPTBot", "ClaudeBot", "anthropic-ai", "Google-Extended", "CCBot", "Applebot-Extended", "Bytespider", "Amazonbot", "meta-externalagent", "cohere-ai"}
	answerBots   = []string{"OAI-SearchBot", "ChatGPT-User", "Claude-SearchBot", "Claude-User", "PerplexityBot", "Perplexity-User"}
	previewBots  = []string{"facebookexternalhit", "Twitterbot", "LinkedInBot", "Slackbot", "Discordbot", "WhatsApp"}
	searchBots   = []string{"Googlebot", "Bingbot", "DuckDuckBot", "Applebot"}
)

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
	DecorativeImages int               `json:"decorativeImages"`
	Words            int               `json:"words"`
	First100         string            `json:"first100"`
	Keywords         []struct {
		Term string `json:"term"`
		Hit  bool   `json:"hit"`
	} `json:"keywords"`
	Top []struct {
		Term string `json:"term"`
		N    int    `json:"n"`
	} `json:"top"`
	BadAnchors  int      `json:"badAnchors"`
	Generic     int      `json:"generic"`
	VersionAttr []string `json:"versionAttr"`
	Globals     []string `json:"globals"`
	Next        string   `json:"next"`
	Footer      string   `json:"footer"`
	Noscript    bool     `json:"noscript"`
	Scripts     int      `json:"scripts"`
	Stylesheets int      `json:"stylesheets"`
	Forms       int      `json:"forms"`
	Iframes     int      `json:"iframes"`
}

type headLink struct {
	Rel      string `json:"rel"`
	Href     string `json:"href"`
	Type     string `json:"type"`
	Sizes    string `json:"sizes"`
	Hreflang string `json:"hreflang"`
	Media    string `json:"media"`
}

const (
	a11yContrastFloor      = 4.5
	a11yContrastLargeFloor = 3.0
	a11yLargeText          = 24.0
	a11yLargeBoldText      = 18.66
	a11yControlFloor       = 24.0
)

type a11yFinding struct {
	Rule     string  `json:"rule"`
	Selector string  `json:"selector"`
	Detail   string  `json:"detail"`
	Box      *box    `json:"box,omitempty"`
	Number   float64 `json:"number,omitempty"`
}

type a11yColour struct {
	R float64 `json:"r"`
	G float64 `json:"g"`
	B float64 `json:"b"`
	A float64 `json:"a"`
}

type a11yText struct {
	Selector    string       `json:"selector"`
	Box         box          `json:"box"`
	Text        string       `json:"text"`
	Colour      a11yColour   `json:"color"`
	Backgrounds []a11yColour `json:"backgrounds"`
	Size        float64      `json:"size"`
	Bold        bool         `json:"bold"`
}

type a11yControl struct {
	Selector string `json:"selector"`
	Box      box    `json:"box"`
	Inline   bool   `json:"inline"`
}

type a11yInfo struct {
	Findings    []a11yFinding  `json:"findings"`
	Texts       []a11yText     `json:"texts"`
	Controls    []a11yControl  `json:"controls"`
	ZoomBlocked bool           `json:"zoomBlocked"`
	SkipLink    bool           `json:"skipLink"`
	LangValid   bool           `json:"langValid"`
	Landmarks   map[string]int `json:"landmarks"`
}

func (c a11yColour) over(below desktopColour) desktopColour {
	return desktopColour{R: c.R*c.A + below.R*(1-c.A), G: c.G*c.A + below.G*(1-c.A), B: c.B*c.A + below.B*(1-c.A)}
}

func a11yContrast(texts []a11yText) []a11yFinding {
	var findings []a11yFinding
	for _, text := range texts {
		background := desktopColour{R: 255, G: 255, B: 255}
		for index := len(text.Backgrounds) - 1; index >= 0; index-- {
			background = text.Backgrounds[index].over(background)
		}
		colour := text.Colour.over(background)
		need := a11yContrastFloor
		if text.Size >= a11yLargeText || (text.Bold && text.Size >= a11yLargeBoldText) {
			need = a11yContrastLargeFloor
		}
		if ratio := colour.contrast(background); ratio < need {
			frame := text.Box
			findings = append(findings, a11yFinding{Rule: "text contrast", Selector: text.Selector, Box: &frame, Number: round2(ratio), Detail: colour.hex() + " on " + background.hex() + " is " + ftoa(round2(ratio)) + ":1, needs " + strconv.FormatFloat(need, 'f', -1, 64) + ":1 at " + strconv.FormatFloat(text.Size, 'f', -1, 64) + " px" + boolText(text.Bold, " bold", "") + " for " + strconv.Quote(text.Text)})
		}
	}
	return findings
}

func a11yControls(controls []a11yControl) []a11yFinding {
	var findings []a11yFinding
	for _, control := range controls {
		if control.Inline || (control.Box.W >= a11yControlFloor && control.Box.H >= a11yControlFloor) {
			continue
		}
		frame := control.Box
		findings = append(findings, a11yFinding{Rule: "control size", Selector: control.Selector, Box: &frame, Number: round2(min(control.Box.W, control.Box.H)), Detail: ftoa(round2(control.Box.W)) + " x " + ftoa(round2(control.Box.H)) + " css px, under " + strconv.FormatFloat(a11yControlFloor, 'f', -1, 64) + " by " + strconv.FormatFloat(a11yControlFloor, 'f', -1, 64)})
	}
	return findings
}

type check struct {
	Area   string `json:"area"`
	Check  string `json:"check"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

type previewCard struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Image       string `json:"image"`
	ImageWidth  int    `json:"imageWidth"`
	ImageHeight int    `json:"imageHeight"`
	Site        string `json:"site"`
	Domain      string `json:"domain"`
	URL         string `json:"url"`
	Theme       string `json:"theme"`
	Card        string `json:"card"`
	Icon        string `json:"icon"`
}

type prepReport struct {
	Route    string        `json:"route"`
	URL      string        `json:"url"`
	Version  string        `json:"version,omitempty"`
	Score    int           `json:"score"`
	Checks   []check       `json:"checks"`
	Preview  previewCard   `json:"preview"`
	A11y     []a11yFinding `json:"a11y,omitempty"`
	Shot     string        `json:"shot,omitempty"`
	Markdown string        `json:"-"`
}

type serverHead struct {
	Title    string
	Meta     map[string]string
	Links    []headLink
	JSONLD   int
	Words    int
	HeadEnd  int
	Status   int
	Headers  http.Header
	Redirect int
}

type imageFacts struct {
	Status int
	Type   string
	Bytes  int
	Width  int
	Height int
	Final  string
}

var (
	versionPattern = regexp.MustCompile(`(?i)\b(?:v(?:ersion)?\.?\s*)?(\d+\.\d+(?:\.\d+)?(?:[-+][0-9A-Za-z.]+)?)\b`)
	metaTag        = regexp.MustCompile(`(?is)<meta\s[^>]*>`)
	linkTag        = regexp.MustCompile(`(?is)<link\s[^>]*>`)
	tagAttr        = regexp.MustCompile(`(?is)([a-z:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	titleTag       = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	ldTag          = regexp.MustCompile(`(?is)<script[^>]*application/ld\+json[^>]*>(.*?)</script>`)
	dropTags       = regexp.MustCompile(`(?is)<(script|style|noscript|template)[^>]*>.*?</(script|style|noscript|template)>`)
	anyTag         = regexp.MustCompile(`(?s)<[^>]+>`)
)

func (s *Session) head() (headInfo, error) {
	var info headInfo
	if err := s.pageEval(headScript, &info); err != nil {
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
	request, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return 0, nil, ""
	}
	request.Header.Set("User-Agent", crawlerAgent)
	client := &http.Client{Timeout: 8 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, ""
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return response.StatusCode, response.Header, string(body)
}

func attrs(tag string) map[string]string {
	out := map[string]string{}
	for _, match := range tagAttr.FindAllStringSubmatch(tag, -1) {
		value := match[2]
		if value == "" {
			value = match[3]
		}
		out[strings.ToLower(match[1])] = html.UnescapeString(value)
	}
	return out
}

func fetchServerHead(target string) serverHead {
	head := serverHead{Meta: map[string]string{}}
	redirects := 0
	request, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return head
	}
	request.Header.Set("User-Agent", crawlerAgent)
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { redirects++; return nil }}
	response, err := client.Do(request)
	if err != nil {
		return head
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	body := string(raw)
	head.Status, head.Headers, head.Redirect = response.StatusCode, response.Header, redirects
	head.HeadEnd = strings.Index(strings.ToLower(body), "</head>")
	if match := titleTag.FindStringSubmatch(body); match != nil {
		head.Title = strings.TrimSpace(html.UnescapeString(match[1]))
	}
	for _, tag := range metaTag.FindAllString(body, -1) {
		a := attrs(tag)
		key := a["property"]
		if key == "" {
			key = a["name"]
		}
		if key == "" {
			key = a["http-equiv"]
		}
		if key != "" {
			if _, seen := head.Meta[key]; !seen {
				head.Meta[key] = a["content"]
			}
		}
	}
	for _, tag := range linkTag.FindAllString(body, -1) {
		a := attrs(tag)
		head.Links = append(head.Links, headLink{Rel: a["rel"], Href: a["href"], Type: a["type"], Sizes: a["sizes"], Hreflang: a["hreflang"]})
	}
	head.JSONLD = len(ldTag.FindAllString(body, -1))
	text := anyTag.ReplaceAllString(dropTags.ReplaceAllString(body, " "), " ")
	head.Words = len(strings.Fields(html.UnescapeString(text)))
	return head
}

func fetchImage(target string) imageFacts {
	facts := imageFacts{}
	request, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return facts
	}
	request.Header.Set("User-Agent", crawlerAgent)
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return facts
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	facts.Status, facts.Type, facts.Bytes, facts.Final = response.StatusCode, response.Header.Get("Content-Type"), len(raw), response.Request.URL.String()
	if config, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
		facts.Width, facts.Height = config.Width, config.Height
	}
	return facts
}

func robotsVerdict(body string, agent string, path string) (string, bool) {
	type rule struct {
		allow bool
		path  string
	}
	groups := map[string][]rule{}
	var current []string
	inRules := false
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(strings.SplitN(raw, "#", 2)[0])
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if inRules {
				current, inRules = nil, false
			}
			current = append(current, strings.ToLower(value))
		case "allow", "disallow":
			inRules = true
			for _, name := range current {
				groups[name] = append(groups[name], rule{allow: key == "allow", path: value})
			}
		}
	}
	rules, explicit := groups[strings.ToLower(agent)]
	if !explicit {
		rules = groups["*"]
	}
	best, verdict := -1, "allowed"
	for _, r := range rules {
		if r.path == "" {
			continue
		}
		if strings.HasPrefix(path, strings.TrimSuffix(r.path, "*")) && len(r.path) >= best {
			if len(r.path) > best || r.allow {
				verdict = map[bool]string{true: "allowed", false: "blocked"}[r.allow]
			}
			best = len(r.path)
		}
	}
	return verdict, explicit
}

func pick(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func prepPage(s *Session, c chart, deepA11y bool) (prepReport, error) {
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
	note := func(area string, name string, detail string) {
		report.Checks = append(report.Checks, check{Area: area, Check: name, State: "note", Detail: detail})
	}
	parsed, _ := url.Parse(c.URL)
	origin, path := "", "/"
	if parsed != nil && parsed.Scheme != "" && parsed.Host != "" {
		origin = parsed.Scheme + "://" + parsed.Host
		path = orDefault(parsed.EscapedPath(), "/")
	}
	server := serverHead{Meta: map[string]string{}}
	if origin != "" {
		server = fetchServerHead(c.URL)
	}

	add("search", "title", strings.TrimSpace(info.Title) != "", info.Title)
	if n := len([]rune(info.Title)); n > 60 || (n > 0 && n < 30) {
		warn("search", "title length", strconv.Itoa(n)+" characters, aim for 30 to 60")
	}
	description := info.Meta["description"]
	add("search", "meta description", description != "", description)
	if n := len([]rune(description)); description != "" && (n < 70 || n > 160) {
		warn("search", "description length", strconv.Itoa(n)+" characters, aim for 70 to 160")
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
	xRobots := ""
	if server.Headers != nil {
		xRobots = server.Headers.Get("X-Robots-Tag")
	}
	switch {
	case strings.Contains(strings.ToLower(robotsMeta+" "+info.Meta["googlebot"]), "noindex"):
		warn("search", "robots meta", "noindex: the page asks not to be indexed")
	case strings.Contains(strings.ToLower(xRobots), "noindex"):
		warn("search", "robots meta", "X-Robots-Tag: "+xRobots)
	default:
		add("search", "robots meta", true, orDefault(robotsMeta, "none, indexable by default"))
		if !strings.Contains(robotsMeta, "max-image-preview:large") {
			note("search", "large image previews", "add max-image-preview:large to the robots meta to allow large images in search and Discover")
		}
	}
	if len(info.Keywords) > 0 {
		hits := 0
		var missing []string
		for _, keyword := range info.Keywords {
			if keyword.Hit {
				hits++
			} else {
				missing = append(missing, keyword.Term)
			}
		}
		add("search", "keywords in the text", hits*2 >= len(info.Keywords), strconv.Itoa(hits)+" of "+strconv.Itoa(len(info.Keywords))+" meta keywords appear in the page text"+prefixed(", missing: ", strings.Join(missing, ", ")))
	} else {
		note("search", "meta keywords", "none; Google ignores them, Bing and site search still read them")
	}
	if len(info.H1) > 0 && info.Title != "" {
		titleWords := strings.Fields(strings.ToLower(info.Title))
		shared := false
		for _, word := range titleWords {
			word = strings.Trim(word, ".,:;|-–—!?")
			if len(word) > 3 && strings.Contains(strings.ToLower(info.H1[0]+" "+description+" "+info.First100), word) {
				shared = true
				break
			}
		}
		add("search", "title terms in the content", shared, "a title word appears in the h1, the description or the first 100 words")
	}
	if len(info.Top) > 0 && info.Words > 0 {
		var top []string
		for _, term := range info.Top[:min(8, len(info.Top))] {
			top = append(top, term.Term+" "+strconv.Itoa(term.N))
		}
		note("search", "top terms", strings.Join(top, ", "))
		if share := info.Top[0].N * 100 / info.Words; share > 3 && info.Words > 200 {
			warn("search", "keyword density", info.Top[0].Term+" is "+strconv.Itoa(share)+"% of the words")
		}
	}
	add("search", "crawlable links", info.BadAnchors == 0, strconv.Itoa(info.BadAnchors)+" anchors without a real href")
	if info.Generic > 0 {
		warn("search", "link text", strconv.Itoa(info.Generic)+" links with generic text such as read more")
	}
	robotsBody := ""
	if origin != "" {
		status, _, body := fetchStatus(origin + "/robots.txt")
		add("search", "robots.txt", status == 200, strconv.Itoa(status))
		if status == 200 {
			robotsBody = body
			if verdict, _ := robotsVerdict(body, "*", "/"); verdict == "blocked" {
				warn("search", "robots.txt", "Disallow: / under * blocks every crawler")
			}
			add("search", "sitemap in robots.txt", strings.Contains(strings.ToLower(body), "sitemap: http"), "a Sitemap: line with an absolute url")
		}
		sitemapStatus, _, sitemapBody := fetchStatus(origin + "/sitemap.xml")
		add("search", "sitemap.xml", sitemapStatus == 200, strconv.Itoa(sitemapStatus))
		if sitemapStatus == 200 && strings.Contains(sitemapBody, "<sitemapindex") {
			listed := false
			for _, child := range regexp.MustCompile(`<loc>([^<]+)</loc>`).FindAllStringSubmatch(sitemapBody, -1) {
				if _, _, childBody := fetchStatus(strings.TrimSpace(child[1])); strings.Contains(childBody, ">"+c.URL+"<") || strings.Contains(childBody, ">"+strings.TrimSuffix(c.URL, "/")+"<") {
					listed = true
					break
				}
			}
			add("search", "listed in the sitemap", listed, c.URL)
		} else if sitemapStatus == 200 {
			add("search", "listed in the sitemap", strings.Contains(sitemapBody, ">"+c.URL+"<") || strings.Contains(sitemapBody, ">"+strings.TrimSuffix(c.URL, "/")+"<"), c.URL)
		}
		if len(hreflang) > 0 {
			hasDefault := false
			for _, lang := range hreflang {
				if lang == "x-default" {
					hasDefault = true
				}
			}
			add("search", "hreflang", hasDefault, strings.Join(hreflang, ", ")+boolText(hasDefault, "", ", no x-default"))
		}
		add("search", "http status", server.Status >= 200 && server.Status < 300, strconv.Itoa(server.Status)+boolText(server.Redirect > 1, ", "+strconv.Itoa(server.Redirect)+" redirects", ""))
		add("search", "server render", server.Status == 200 && info.Words > 0, "status "+strconv.Itoa(server.Status)+", "+strconv.Itoa(info.Words)+" words in the rendered page")
		if headers := server.Headers; headers != nil {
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

	sm := server.Meta
	missingServer := []string{}
	for _, key := range []string{"og:title", "og:description", "og:image", "og:url", "og:type", "og:site_name"} {
		if sm[key] == "" {
			missingServer = append(missingServer, key)
		}
	}
	add("preview", "open graph in the server html", len(missingServer) == 0, boolText(len(missingServer) == 0, "og:title, og:description, og:image, og:url, og:type and og:site_name are in the html unfurlers fetch", "missing without javascript: "+strings.Join(missingServer, ", ")))
	if server.HeadEnd > 300<<10 {
		warn("preview", "head position", "</head> ends after 300 KB, WhatsApp stops reading before it")
	}
	host := ""
	if parsed != nil {
		host = strings.TrimPrefix(parsed.Host, "www.")
	}
	card := previewCard{
		Title:       pick(sm["og:title"], sm["twitter:title"], server.Title, info.Title),
		Description: pick(sm["og:description"], sm["twitter:description"], sm["description"], description),
		Image:       pick(sm["og:image"], sm["og:image:url"], sm["twitter:image"], info.Meta["og:image"]),
		Site:        pick(sm["og:site_name"], host),
		Domain:      host,
		URL:         pick(sm["og:url"], c.URL),
		Theme:       pick(sm["theme-color"], info.Meta["theme-color"]),
		Card:        pick(sm["twitter:card"], info.Meta["twitter:card"]),
	}
	for _, icon := range icons {
		if card.Icon == "" || strings.Contains(icon.Rel, "apple-touch-icon") {
			card.Icon = icon.Href
		}
	}
	if n := len([]rune(card.Title)); n > 0 && (n < 30 || n > 70) {
		warn("preview", "share title length", strconv.Itoa(n)+" characters, LinkedIn cuts near 70 and short titles look empty")
	}
	if n := len([]rune(card.Description)); n > 0 && (n < 55 || n > 200) {
		warn("preview", "share description length", strconv.Itoa(n)+" characters, aim for 55 to 200")
	}
	if canonical != "" && sm["og:url"] != "" && strings.TrimSuffix(canonical, "/") != strings.TrimSuffix(sm["og:url"], "/") {
		warn("preview", "og:url matches canonical", sm["og:url"]+" against "+canonical)
	}
	if card.Image == "" {
		add("preview", "share image", false, "no og:image or twitter:image")
	} else if origin != "" {
		target := absolute(origin, card.Image)
		facts := fetchImage(target)
		card.Image, card.ImageWidth, card.ImageHeight = target, facts.Width, facts.Height
		add("preview", "share image reachable", facts.Status == 200 && strings.HasPrefix(facts.Type, "image/"), target+" → "+strconv.Itoa(facts.Status)+" "+facts.Type)
		add("preview", "share image is absolute https", strings.HasPrefix(pick(sm["og:image"], sm["twitter:image"]), "https://"), pick(sm["og:image"], sm["twitter:image"]))
		if facts.Width > 0 {
			ratio := float64(facts.Width) / float64(facts.Height)
			add("preview", "share image size", facts.Width >= 1200 && facts.Height >= 630, strconv.Itoa(facts.Width)+"x"+strconv.Itoa(facts.Height)+", ratio "+strconv.FormatFloat(ratio, 'f', 2, 64)+", aim for 1200x630 at 1.91")
			if ratio < 1.7 || ratio > 2.1 {
				warn("preview", "share image ratio", strconv.FormatFloat(ratio, 'f', 2, 64)+", wide cards crop it to 1.91 and X to 2")
			}
		}
		switch {
		case strings.Contains(facts.Type, "svg") || strings.Contains(facts.Type, "gif"):
			add("preview", "share image type", false, facts.Type+" is dropped by WhatsApp, LinkedIn and Facebook, use png, jpeg or webp")
		case facts.Type != "":
			add("preview", "share image type", true, facts.Type)
		}
		kb := facts.Bytes / 1024
		switch {
		case facts.Bytes > 5<<20:
			add("preview", "share image weight", false, strconv.Itoa(kb)+" KB, over the 5 MB X and LinkedIn limit")
		case facts.Bytes > 600<<10:
			warn("preview", "share image weight", strconv.Itoa(kb)+" KB, WhatsApp drops images over 600 KB")
		default:
			add("preview", "share image weight", true, strconv.Itoa(kb)+" KB")
		}
		add("preview", "share image alt", sm["og:image:alt"] != "" || sm["twitter:image:alt"] != "", pick(sm["og:image:alt"], sm["twitter:image:alt"]))
		add("preview", "share image dimensions declared", sm["og:image:width"] != "" && sm["og:image:height"] != "", "og:image:width and og:image:height let Facebook render on the first share")
	}
	switch card.Card {
	case "summary_large_image", "summary", "app", "player":
		add("preview", "twitter card", true, card.Card)
		if card.Card == "summary" && card.ImageWidth >= 600 {
			warn("preview", "twitter card", "summary with a wide image, summary_large_image shows it full width")
		}
	case "":
		add("preview", "twitter card", false, "no twitter:card, X falls back to a small summary")
	default:
		add("preview", "twitter card", false, card.Card+" is not a known card type")
	}
	add("preview", "theme color", card.Theme != "", orDefault(card.Theme, "Discord and Slack use it for the side bar"))
	report.Preview = card

	og := 0
	for _, key := range []string{"og:title", "og:description", "og:image", "og:url", "og:type"} {
		if info.Meta[key] != "" {
			og++
		}
	}
	add("embed", "open graph", og >= 4, strconv.Itoa(og)+" of 5 tags: og:title, og:description, og:image, og:url, og:type")
	add("embed", "oembed discovery", len(oembed) > 0, strconv.Itoa(len(oembed))+" alternate links of type oembed")
	if len(oembed) > 0 && origin != "" {
		status, _, body := fetchStatus(absolute(origin, oembed[0].Href))
		var parsedOembed struct {
			Type    string `json:"type"`
			Version string `json:"version"`
		}
		add("embed", "oembed response", status == 200 && json.Unmarshal([]byte(body), &parsedOembed) == nil && parsedOembed.Version == "1.0", strconv.Itoa(status)+" type "+parsedOembed.Type+" version "+parsedOembed.Version)
	}
	add("embed", "json-ld", len(info.JSONLD) > 0, strconv.Itoa(len(info.JSONLD))+" blocks, "+strconv.Itoa(server.JSONLD)+" in the server html")
	var types []string
	for _, block := range info.JSONLD {
		if block["invalid"] == true {
			add("embed", "json-ld parses", false, "a block does not parse as json")
			continue
		}
		for _, item := range jsonLDItems(block) {
			kind := jsonLDType(item)
			types = append(types, kind)
			if missing := jsonLDMissing(kind, item); len(missing) > 0 {
				add("embed", "json-ld "+kind, false, "missing "+strings.Join(missing, ", "))
			}
		}
	}
	if len(types) > 0 {
		note("embed", "json-ld types", strings.Join(types, ", "))
	}

	if origin != "" {
		status, headers, body := fetchStatus(origin + "/llms.txt")
		valid := status == 200 && strings.HasPrefix(strings.TrimSpace(body), "# ")
		detail := strconv.Itoa(status)
		if status == 200 {
			detail += ", " + headers.Get("Content-Type")
			if strings.Count("\n"+body, "\n# ") != 1 {
				valid = false
				detail += ", needs exactly one h1"
			}
			if !strings.Contains(body, "\n> ") {
				detail += ", no blockquote summary"
			}
			links := regexp.MustCompile(`\]\((https?://[^)]+)\)`).FindAllStringSubmatch(body, -1)
			detail += ", " + strconv.Itoa(len(links)) + " links"
		}
		add("ai", "llms.txt", valid, detail)
		fullStatus, _, _ := fetchStatus(origin + "/llms-full.txt")
		if fullStatus == 200 {
			add("ai", "llms-full.txt", true, "200")
		} else {
			note("ai", "llms-full.txt", strconv.Itoa(fullStatus))
		}
		if robotsBody != "" {
			verdicts := func(bots []string) (blocked []string, open []string) {
				for _, bot := range bots {
					verdict, explicit := robotsVerdict(robotsBody, bot, path)
					label := bot + boolText(explicit, "", " (by *)")
					if verdict == "blocked" {
						blocked = append(blocked, label)
					} else {
						open = append(open, label)
					}
				}
				return blocked, open
			}
			blocked, _ := verdicts(searchBots)
			add("ai", "search crawlers allowed", len(blocked) == 0, boolText(len(blocked) == 0, strings.Join(searchBots, ", "), "blocked: "+strings.Join(blocked, ", ")))
			blocked, _ = verdicts(previewBots)
			add("ai", "preview bots allowed", len(blocked) == 0, boolText(len(blocked) == 0, strings.Join(previewBots, ", "), "blocked: "+strings.Join(blocked, ", ")))
			blocked, _ = verdicts(answerBots)
			add("ai", "answer engines allowed", len(blocked) == 0, boolText(len(blocked) == 0, strings.Join(answerBots, ", ")+" may fetch the page to answer and cite", "blocked: "+strings.Join(blocked, ", ")))
			blocked, open := verdicts(trainingBots)
			note("ai", "training crawlers", "allowed: "+orDefault(strings.Join(open, ", "), "none")+"; blocked: "+orDefault(strings.Join(blocked, ", "), "none"))
		}
		add("ai", "readable without javascript", server.Words >= 100, strconv.Itoa(server.Words)+" words in the server html against "+strconv.Itoa(info.Words)+" rendered; most AI crawlers do not run javascript")
		add("ai", "head in the server html", server.Title != "" && sm["description"] != "", "title "+strconv.Quote(server.Title)+", description "+boolText(sm["description"] != "", "present", "missing"))
		if aiStatus, _, _ := fetchStatus(origin + "/ai.txt"); aiStatus == 200 {
			note("ai", "ai.txt", "present")
		}
		if tdm, _, _ := fetchStatus(origin + "/.well-known/tdmrep.json"); tdm == 200 {
			note("ai", "tdmrep.json", "present")
		}
		for _, key := range []string{"robots", "googlebot"} {
			if value := strings.ToLower(info.Meta[key]); strings.Contains(value, "noai") || strings.Contains(value, "noimageai") {
				note("ai", "noai", key+": "+value)
			}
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
	add("app", "apple touch icon", apple, "180x180, iMessage falls back to it without og:image")
	add("app", "theme color", info.Meta["theme-color"] != "", info.Meta["theme-color"])
	add("app", "viewport", info.Meta["viewport"] != "", info.Meta["viewport"])
	add("app", "charset", strings.EqualFold(info.Charset, "UTF-8"), info.Charset)

	var a11y a11yInfo
	_ = s.pageEval(a11yScript, &a11y)
	a11y.Findings = append(append(a11y.Findings, a11yContrast(a11y.Texts)...), a11yControls(a11y.Controls)...)
	byRule := map[string][]a11yFinding{}
	for _, finding := range a11y.Findings {
		byRule[finding.Rule] = append(byRule[finding.Rule], finding)
	}
	for _, rule := range []string{"unique ids", "buttons have a name", "fields have a label", "aria references resolve", "roles are valid", "no focus inside aria-hidden", "no positive tabindex", "images have alt", "frames have a title", "heading levels do not skip", "lists hold items", "text contrast", "control size", "no autoplay with sound"} {
		found := byRule[rule]
		detail := strconv.Itoa(len(found)) + " found"
		if rule == "text contrast" {
			detail += " in " + strconv.Itoa(len(a11y.Texts)) + " text elements on a solid background"
		}
		if rule == "control size" {
			detail += " in " + strconv.Itoa(len(a11y.Controls)) + " controls, inline links in text aside"
		}
		if len(found) > 0 {
			detail += ", first " + found[0].Selector + ": " + found[0].Detail
		}
		add("a11y", rule, len(found) == 0, detail)
	}
	add("a11y", "zoom allowed", !a11y.ZoomBlocked, boolText(a11y.ZoomBlocked, "the viewport blocks pinch zoom with user-scalable=no or maximum-scale=1", "zoom is not blocked"))
	add("a11y", "lang is valid", a11y.LangValid, orDefault(info.Lang, "no lang on the html element"))
	add("a11y", "main landmark", a11y.Landmarks["main"] == 1, strconv.Itoa(a11y.Landmarks["main"])+" main, "+strconv.Itoa(a11y.Landmarks["nav"])+" nav, "+strconv.Itoa(a11y.Landmarks["banner"])+" banner, "+strconv.Itoa(a11y.Landmarks["contentinfo"])+" contentinfo")
	if !a11y.SkipLink {
		warn("a11y", "skip link", "no skip to content link among the first links")
	}
	if deepA11y {
		report.A11y = a11y.Findings
	}

	add("content", "images with alt", info.ImagesWithoutAlt == 0, strconv.Itoa(info.ImagesWithoutAlt)+" of "+strconv.Itoa(info.ImageCount)+" without an alt attribute, "+strconv.Itoa(info.DecorativeImages)+" marked decorative with alt=\"\"")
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
		if item.State == "warn" || item.State == "note" {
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

func jsonLDItems(block map[string]any) []map[string]any {
	if graph, ok := block["@graph"].([]any); ok {
		var items []map[string]any
		for _, entry := range graph {
			if item, ok := entry.(map[string]any); ok {
				items = append(items, item)
			}
		}
		return items
	}
	return []map[string]any{block}
}

func jsonLDType(item map[string]any) string {
	switch value := item["@type"].(type) {
	case string:
		return value
	case []any:
		var names []string
		for _, entry := range value {
			if name, ok := entry.(string); ok {
				names = append(names, name)
			}
		}
		return strings.Join(names, "+")
	}
	return "untyped"
}

func jsonLDMissing(kind string, item map[string]any) []string {
	required := map[string][]string{
		"Article":        {"headline", "image", "datePublished"},
		"NewsArticle":    {"headline", "image", "datePublished"},
		"BlogPosting":    {"headline", "image", "datePublished"},
		"Organization":   {"name", "url", "logo"},
		"Product":        {"name", "image"},
		"FAQPage":        {"mainEntity"},
		"BreadcrumbList": {"itemListElement"},
		"WebSite":        {"name", "url"},
		"Person":         {"name"},
		"JobPosting":     {"title", "description", "datePosted", "hiringOrganization"},
	}
	var missing []string
	for _, name := range strings.Split(kind, "+") {
		for _, field := range required[name] {
			if _, ok := item[field]; !ok {
				missing = append(missing, field)
			}
		}
	}
	return missing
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

const previewTemplate = `<!doctype html><html><head><meta charset="utf-8"><style>
*{box-sizing:border-box}body{margin:0;padding:32px;background:#f0f2f5;font:14px/1.4 -apple-system,BlinkMacSystemFont,"Segoe UI",Helvetica,Arial,sans-serif;color:#1c1e21;width:1280px}
h1{font-size:18px;margin:0 0 4px}p.meta{margin:0 0 24px;color:#65676b;word-break:break-all}
.grid{display:grid;grid-template-columns:1fr 1fr;gap:28px}
.slot{display:grid;gap:8px;align-content:start}.slot>b{font-size:12px;letter-spacing:.06em;text-transform:uppercase;color:#65676b}
.img{width:100%;object-fit:cover;display:block;background:#d8dadf}
.clamp1{display:-webkit-box;-webkit-line-clamp:1;-webkit-box-orient:vertical;overflow:hidden}.clamp2{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}.clamp3{display:-webkit-box;-webkit-line-clamp:3;-webkit-box-orient:vertical;overflow:hidden}
.google{background:#fff;padding:18px;border-radius:12px;font-family:arial,sans-serif}.google .site{display:flex;gap:10px;align-items:center;font-size:14px;color:#202124}.google .site img{width:26px;height:26px;border-radius:50%;background:#eee}.google .site small{display:block;color:#4d5156;font-size:12px}.google .t{color:#1a0dab;font-size:20px;margin:6px 0 2px;max-width:600px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.google .d{color:#4d5156;font-size:14px}
.facebook{background:#fff;border:1px solid #dddfe2}.facebook .img{aspect-ratio:1.91}.facebook .body{padding:10px 12px;background:#f0f2f5}.facebook .domain{text-transform:uppercase;color:#65676b;font-size:12px}.facebook .t{font-weight:600;font-size:16px}.facebook .d{color:#65676b}
.x{position:relative;border-radius:16px;overflow:hidden;border:1px solid #cfd9de}.x .img{aspect-ratio:2}.x .domain{position:absolute;left:12px;bottom:12px;background:rgba(0,0,0,.77);color:#fff;font-size:13px;padding:2px 6px;border-radius:4px}
.x-small{display:flex;border:1px solid #cfd9de;border-radius:16px;overflow:hidden;background:#fff}.x-small .img{width:130px;height:130px;flex:none}.x-small .body{padding:12px;display:grid;align-content:center;gap:2px}.x-small .domain{color:#536471}
.linkedin{background:#fff;border:1px solid #e0dfdc;border-radius:8px;overflow:hidden}.linkedin .img{aspect-ratio:1.91}.linkedin .body{padding:10px 12px}.linkedin .t{font-weight:600}.linkedin .domain{color:#666;font-size:12px}
.slack{background:#fff;padding:12px 16px;border-radius:8px;font-family:Lato,"Slack-Lato",sans-serif;font-size:15px}.slack .unfurl{border-left:4px solid #dddddd;padding-left:12px;display:flex;gap:12px;align-items:start}.slack .text{flex:1;display:grid;gap:4px}.slack .site{display:flex;gap:6px;align-items:center;font-weight:700;color:#1d1c1d}.slack .site img{width:16px;height:16px}.slack .t{color:#1264a3;font-weight:700}.slack .thumb{flex:none;width:80px;height:80px;border-radius:4px;object-fit:cover}.slack .big{max-width:360px;border-radius:8px;margin-top:6px}
.discord{background:#313338;padding:16px;border-radius:8px;color:#dbdee1}.discord .embed{background:#2b2d31;border-left:4px solid var(--theme,#1e1f22);border-radius:4px;padding:12px 16px;max-width:432px;display:grid;gap:6px}.discord .site{font-size:12px;color:#b5bac1}.discord .t{color:#00a8fc;font-weight:600}.discord .img{border-radius:4px;aspect-ratio:1.91}
.imessage{max-width:300px;border-radius:18px;overflow:hidden;background:#e9e9eb}.imessage .img{aspect-ratio:1.91}.imessage .body{padding:8px 12px}.imessage .t{font-weight:600;font-size:14px}.imessage .domain{color:#8e8e93;font-size:13px}
.whatsapp{background:#e7ffdb;padding:6px;border-radius:8px;max-width:380px}.whatsapp .card{display:flex;background:#d1f4cc;border-radius:6px;overflow:hidden}.whatsapp .img{width:90px;height:90px;flex:none}.whatsapp .body{padding:8px;display:grid;gap:2px;font-size:13px}.whatsapp .t{font-weight:600}.whatsapp .domain{color:#667781;font-size:12px}
</style></head><body>
<h1>{{TITLE}}</h1><p class="meta">{{URL}} · image {{SIZE}} · card {{CARD}}</p>
<div class="grid">
<div class="slot"><b>Google</b><div class="google"><div class="site"><img src="{{ICON}}" alt=""><div>{{SITE}}<small>{{URL}}</small></div></div><div class="t">{{TITLE}}</div><div class="d clamp2">{{DESC}}</div></div></div>
<div class="slot"><b>Slack</b><div class="slack"><div class="unfurl"><div class="text"><div class="site"><img src="{{ICON}}" alt="">{{SITE}}</div><div class="t">{{TITLE}}</div><div class="clamp3">{{DESC}}</div>{{SLACKBIG}}</div>{{SLACKTHUMB}}</div></div></div>
<div class="slot"><b>Facebook</b><div class="facebook"><img class="img" src="{{IMAGE}}" alt=""><div class="body"><div class="domain">{{DOMAIN}}</div><div class="t clamp2">{{TITLE}}</div><div class="d clamp1">{{DESC}}</div></div></div></div>
<div class="slot"><b>X</b>{{XCARD}}</div>
<div class="slot"><b>LinkedIn</b><div class="linkedin"><img class="img" src="{{IMAGE}}" alt=""><div class="body"><div class="t clamp2">{{TITLE}}</div><div class="domain">{{DOMAIN}}</div></div></div></div>
<div class="slot"><b>Discord</b><div class="discord" style="--theme:{{THEME}}"><div class="embed"><div class="site">{{SITE}}</div><div class="t">{{TITLE}}</div><div class="clamp3">{{DESC}}</div><img class="img" src="{{IMAGE}}" alt=""></div></div></div>
<div class="slot"><b>iMessage</b><div class="imessage"><img class="img" src="{{IMAGE}}" alt=""><div class="body"><div class="t clamp2">{{TITLE}}</div><div class="domain">{{DOMAIN}}</div></div></div></div>
<div class="slot"><b>WhatsApp</b><div class="whatsapp"><div class="card"><img class="img" src="{{IMAGE}}" alt=""><div class="body"><div class="t clamp2">{{TITLE}}</div><div class="clamp2">{{DESC}}</div><div class="domain">{{DOMAIN}}</div></div></div></div></div>
</div></body></html>`

func previewHTML(card previewCard) string {
	e := html.EscapeString
	size := "unknown"
	if card.ImageWidth > 0 {
		size = strconv.Itoa(card.ImageWidth) + "x" + strconv.Itoa(card.ImageHeight)
	}
	slackThumb, slackBig := `<img class="thumb" src="`+e(card.Image)+`" alt="">`, ""
	xCard := `<div class="x-small"><img class="img" src="` + e(card.Image) + `" alt=""><div class="body"><div class="domain">` + e(card.Domain) + `</div><div class="clamp2">` + e(card.Title) + `</div></div></div>`
	if card.Card == "summary_large_image" {
		slackThumb, slackBig = "", `<img class="big" src="`+e(card.Image)+`" alt="">`
		xCard = `<div class="x"><img class="img" src="` + e(card.Image) + `" alt=""><span class="domain">` + e(card.Domain) + `</span></div>`
	}
	replacer := strings.NewReplacer(
		"{{TITLE}}", e(orDefault(card.Title, "(no title)")),
		"{{DESC}}", e(card.Description),
		"{{IMAGE}}", e(card.Image),
		"{{ICON}}", e(card.Icon),
		"{{SITE}}", e(card.Site),
		"{{DOMAIN}}", e(card.Domain),
		"{{URL}}", e(card.URL),
		"{{THEME}}", e(orDefault(card.Theme, "#1e1f22")),
		"{{CARD}}", e(orDefault(card.Card, "none")),
		"{{SIZE}}", size,
		"{{SLACKTHUMB}}", slackThumb,
		"{{SLACKBIG}}", slackBig,
		"{{XCARD}}", xCard,
	)
	return replacer.Replace(previewTemplate)
}

type renderRequest struct {
	HTML string `json:"html"`
	File string `json:"file"`
}

func (s *Session) render(request renderRequest) (map[string]string, error) {
	target := "data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte(request.HTML))
	if err := s.driver.navigate(target); err != nil {
		return nil, err
	}
	var settled bool
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		_ = s.pageEval(`Array.from(document.images).every((i) => i.complete)`, &settled)
		if settled {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	var size struct {
		W float64 `json:"w"`
		H float64 `json:"h"`
	}
	if err := s.pageEval(`({ w: document.documentElement.scrollWidth, h: document.documentElement.scrollHeight })`, &size); err != nil {
		return nil, err
	}
	raw, err := s.driver.capture(&box{X: 0, Y: 0, W: size.W, H: size.H}, true)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(request.File), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(request.File, raw, 0o644); err != nil {
		return nil, err
	}
	return map[string]string{"file": request.File}, nil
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
	if report.Shot != "" {
		out.WriteString("\n![Share previews](" + filepath.Join("previews", filepath.Base(report.Shot)) + ")\n")
	}
	titles := map[string]string{"search": "Search", "preview": "Share preview", "embed": "Embed", "ai": "AI", "app": "App", "a11y": "Accessibility", "content": "Content"}
	for _, area := range []string{"search", "preview", "embed", "ai", "app", "a11y", "content"} {
		number := 0
		for _, item := range report.Checks {
			if item.Area != area {
				continue
			}
			if number == 0 {
				out.WriteString("\n## " + titles[area] + "\n\n")
			}
			number++
			line := strconv.Itoa(number) + ". **" + item.Check + "** " + item.State
			if item.Detail != "" {
				line += ": " + item.Detail
			}
			out.WriteString(line + "\n")
		}
	}
	if len(report.A11y) > 0 {
		out.WriteString("\n## Accessibility findings\n\n")
		for i, finding := range report.A11y {
			at := ""
			if finding.Box != nil {
				at = " at " + ftoa(finding.Box.X) + "," + ftoa(finding.Box.Y) + " " + ftoa(finding.Box.W) + "x" + ftoa(finding.Box.H)
			}
			out.WriteString(strconv.Itoa(i+1) + ". **" + finding.Rule + "** `" + finding.Selector + "`" + at + ": " + finding.Detail + "\n")
		}
	}
	return out.String()
}

func siteMarkdown(reports []prepReport) string {
	var out strings.Builder
	seen := func(label string, value func(prepReport) string) {
		groups := map[string][]string{}
		for _, report := range reports {
			if v := value(report); v != "" {
				groups[v] = append(groups[v], report.Route)
			}
		}
		var keys []string
		for key, routes := range groups {
			if len(routes) > 1 {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			out.WriteString("1. **" + label + " shared by " + strconv.Itoa(len(groups[key])) + " pages** `" + strings.Join(groups[key], "`, `") + "`: " + key + "\n")
		}
	}
	seen("title", func(r prepReport) string { return r.Preview.Title })
	seen("description", func(r prepReport) string { return r.Preview.Description })
	seen("share image", func(r prepReport) string { return r.Preview.Image })
	if out.Len() == 0 {
		return ""
	}
	return "\n## Across the site\n\nEvery page should carry its own title, description and share image.\n\n" + out.String()
}

var (
	prepViewports string
	prepOut       string
	prepPreviews  bool
	prepA11y      bool
)

var prepCmd = &cobra.Command{
	Use:     "prep",
	Short:   "How ready a page is to be found, shared, read by AI and used by everyone: search metadata and keywords, share previews rendered per platform, open graph and oembed, llms.txt and AI crawler rules, accessibility and aria, icons, manifest and version",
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
	Short: "Scan the page and every page it links to, and flag titles, descriptions and share images shared between pages",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return prep(cmd, args, true)
	},
}

type prepRequest struct {
	A11y bool `json:"a11y"`
}

func prep(cmd *cobra.Command, args []string, site bool) error {
	done, err := arrive(args)
	defer done()
	if err != nil {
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
	dir := prepOut
	if dir == "" {
		stored, err := currentStore(exploreGlobal, "prep")
		if err != nil {
			return err
		}
		dir = stored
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
			if err := call("prep", prepRequest{A11y: prepA11y}, &report); err != nil {
				return err
			}
			report.Route = route
			name := routeSlug(page.Chart.Route) + suffix
			if prepPreviews && view == "" {
				shot := filepath.Join(dir, "previews", name+".png")
				if err := call("render", renderRequest{HTML: previewHTML(report.Preview), File: shot}, nil); err == nil {
					report.Shot = shot
				}
			}
			report.Markdown = prepMarkdown(report, page.Chart)
			file := filepath.Join(dir, name+".md")
			if err := os.WriteFile(file, []byte(report.Markdown), 0o644); err != nil {
				return err
			}
			if report.Version != "" && view == "" {
				model.recordVersion(page.Chart.Route, report.Version, page.Chart.Fingerprint)
			}
			reports = append(reports, report)
			index.WriteString(strconv.Itoa(len(reports)) + ". [" + page.Chart.Title + "](" + filepath.Base(file) + ") `" + route + "`, score " + strconv.Itoa(report.Score) + orDefault(prefixed(", version ", report.Version), "") + "\n")
			cmd.Println(file + ": score " + strconv.Itoa(report.Score) + prefixed(", previews ", report.Shot))
		}
		if prepViewports != "" {
			if _, err := runOwn("resize", "desktop"); err != nil {
				return err
			}
		}
	}
	if site {
		index.WriteString(siteMarkdown(reports))
	}
	if prepPreviews {
		if err := call("go", navigateRequest{Target: first.Chart.URL}, nil); err != nil {
			return err
		}
	}
	if err := model.save(modelPath); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(index.String()), 0o644); err != nil {
		return err
	}
	if machine(cmd.OutOrStdout()) {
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
		var request prepRequest
		_ = json.Unmarshal(payload, &request)
		c, err := s.chart()
		if err != nil {
			return nil, err
		}
		return prepPage(s, c, request.A11y)
	}
	ops["render"] = func(s *Session, payload json.RawMessage) (any, error) {
		var request renderRequest
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, err
		}
		return s.render(request)
	}
	prepSiteCmd.Flags().IntVar(&exploreDepth, "depth", 2, "how many links deep the walk goes")
	prepSiteCmd.Flags().IntVar(&exploreMax, "max", 30, "the most pages the walk visits")
	for _, sub := range []*cobra.Command{prepPageCmd, prepSiteCmd} {
		sub.Flags().BoolVar(&exploreGlobal, "global", false, "write under ~/"+projectDirName+"/<host> even inside a project")
		sub.Flags().StringVar(&prepOut, "out", "", "the folder for the prep files, default <store>/<host>/prep")
		sub.Flags().StringVar(&prepViewports, "viewport", "", "run each named viewport, comma separated: mobile, tablet, desktop, wide, or WxH")
		sub.Flags().BoolVar(&prepPreviews, "previews", true, "render how the link unfurls on Google, Slack, Facebook, X, LinkedIn, Discord, iMessage and WhatsApp into previews/<route>.png")
		sub.Flags().BoolVar(&prepA11y, "a11y", false, "list every accessibility and aria finding with the selector of the element, and for text contrast and control size its box and the number, not only the first per rule")
	}
	prepCmd.AddCommand(prepPageCmd, prepSiteCmd)
	rootCmd.AddCommand(prepCmd)
}
