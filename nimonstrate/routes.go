package nimonstrate

import (
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"

	"github.com/spf13/cobra"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

const tabBarScript = `(() => {
	const tiny = /^(no|en|nb|nn|sv|da|de|fr|es)$/i;
	const unsafe = /(logg ?ut|log ?out|sign ?out|tema|theme|språk|language|dark|light|slett|delete|remove|fjern|lever|send|book|bestill(?!ing)|ny |new |create|opprett|lagre|save|submit|godkjenn|approve|før timer|registrer|betal|pay|kjøp|buy)/i;
	const groups = new Map();
	for (const b of document.querySelectorAll('button, [role="tab"], [role="menuitem"], [role="link"]')) {
		if (b.closest('[data-nimonstrate-overlay]') || b.disabled) continue;
		const r = b.getBoundingClientRect();
		if (!r.width || !r.height) continue;
		const name = (b.getAttribute('aria-label') || b.textContent || '').trim().replace(/\s+/g, ' ');
		if (!name || name.length > 30 || tiny.test(name) || unsafe.test(name)) continue;
		const parent = b.parentElement;
		if (!parent) continue;
		if (!groups.has(parent)) groups.set(parent, []);
		groups.get(parent).push({ role: b.getAttribute('role') || (b.tagName === 'BUTTON' ? 'button' : 'link'), name });
	}
	const out = [];
	const seen = new Set();
	for (const [parent, items] of groups) {
		if (items.length < 3 && parent.getAttribute('role') !== 'tablist') continue;
		for (const item of items) {
			if (!seen.has(item.name)) { seen.add(item.name); out.push(item); }
		}
	}
	return out;
})()`

type tabButton struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

type routeFound struct {
	Button string `json:"button"`
	URL    string `json:"url"`
}

func (s *Session) discoverRoutes() ([]routeFound, error) {
	start, _ := s.pageInfo()
	origin, err := url.Parse(start)
	if err != nil {
		return nil, err
	}
	var buttons []tabButton
	if err := chromedp.Run(s.ctx, chromedp.Evaluate(tabBarScript, &buttons)); err != nil {
		return nil, err
	}
	var found []routeFound
	seen := map[string]bool{start: true}
	for _, button := range buttons {
		target := "role=" + button.Role + "[name=" + quoteName(button.Name) + "]"
		hit, err := s.resolve(target)
		if err != nil {
			continue
		}
		if err := s.moveTo(hit.CX, hit.CY, input.None); err != nil {
			continue
		}
		_ = s.mouse(input.MousePressed, hit.CX, hit.CY, input.Left, 1)
		_ = s.mouse(input.MouseReleased, hit.CX, hit.CY, input.Left, 1)
		s.settleVisual(2 * time.Second)
		now, _ := s.pageInfo()
		parsed, err := url.Parse(now)
		if err == nil && parsed.Host == origin.Host && !seen[now] {
			seen[now] = true
			found = append(found, routeFound{Button: button.Name, URL: now})
		}
		if now != start {
			if err := chromedp.Run(s.ctx, chromedp.Navigate(start)); err != nil {
				return found, err
			}
			s.settle(300 * time.Millisecond)
			_ = s.ensureWorld()
			s.settleVisual(2 * time.Second)
		}
	}
	return found, nil
}

var loginPath = regexp.MustCompile(`(?i)(^|/)(login|log-in|signin|sign-in|logon|auth|oauth2?|authorize|sso)(/|$)`)

func signedOut(requested string, c chart) error {
	want, err := url.Parse(requested)
	if err != nil || want.Host == "" {
		return nil
	}
	got, err := url.Parse(c.URL)
	if err != nil || got.Host == "" {
		return nil
	}
	if got.Host != want.Host {
		return cli.Unauthenticated(requested+" redirected to "+got.Scheme+"://"+got.Host+got.Path+", off the site: the browser is not signed in; sign in again in the browser of the session, then rerun", "")
	}
	if strings.TrimSuffix(got.Path, "/") == strings.TrimSuffix(want.Path, "/") {
		return nil
	}
	login := loginPath.MatchString(got.Path)
	for _, region := range c.Regions {
		for _, form := range region.Forms {
			for _, field := range form.Fields {
				login = login || field.Type == "password"
			}
		}
	}
	if login {
		return cli.Unauthenticated(requested+" redirected to the login form at "+got.Path+": the browser is not signed in; sign in again in the browser of the session, then rerun", "")
	}
	return nil
}

func quoteName(name string) string {
	raw, _ := json.Marshal(name)
	return string(raw)
}

func init() {
	ops["routes"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.discoverRoutes()
	}
}

var routesCmd = &cobra.Command{
	Use:     "routes",
	Short:   "Click every button of the page's tab bars and list the same site urls they lead to, then return",
	GroupID: groupBrowser,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("routes", nil)(cmd, args)
	},
}

func init() {
	ops["tabs"] = func(s *Session, payload json.RawMessage) (any, error) {
		var buttons []tabButton
		err := chromedp.Run(s.ctx, chromedp.Evaluate(tabBarScript, &buttons))
		return buttons, err
	}
	rootCmd.AddCommand(routesCmd)
}

const routesFileName = "routes.json"

type routeEntry struct {
	Route      string      `json:"route"`
	URL        string      `json:"url,omitempty"`
	Sources    []string    `json:"sources"`
	Pattern    string      `json:"pattern,omitempty"`
	File       string      `json:"file,omitempty"`
	Unresolved bool        `json:"unresolved,omitempty"`
	Redirect   string      `json:"redirect,omitempty"`
	Change     *pageChange `json:"change,omitempty"`
}

type routeList struct {
	Host    string       `json:"host"`
	Origin  string       `json:"origin"`
	Updated time.Time    `json:"updated"`
	Routes  []routeEntry `json:"routes"`
}

type repoRoute struct {
	Pattern string `json:"pattern"`
	File    string `json:"file"`
}

var pageRoots = []string{"src/pages", "pages", "web/src/pages", "app/pages", "src/routes"}

func repoRoutes(dir string) ([]repoRoute, error) {
	root := ""
	for _, candidate := range append([]string{""}, pageRoots...) {
		path := filepath.Join(dir, candidate)
		base := filepath.Base(path)
		if info, err := os.Stat(path); err == nil && info.IsDir() && (candidate != "" || base == "pages" || base == "routes") {
			root = path
			break
		}
	}
	if root == "" {
		return nil, cli.Refused("no file router under "+dir+", looked for "+strings.Join(pageRoots, ", "), "")
	}
	kit := filepath.Base(root) == "routes"
	var out []repoRoute
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") || name == "components" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		var segments []string
		if kit {
			if !strings.HasPrefix(name, "+page.") {
				return nil
			}
			segments = strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
		} else {
			ext := filepath.Ext(name)
			if !slices.Contains([]string{".vue", ".tsx", ".jsx", ".svelte", ".md"}, ext) || strings.HasPrefix(name, "_") {
				return nil
			}
			segments = strings.Split(filepath.ToSlash(strings.TrimSuffix(rel, ext)), "/")
		}
		for _, pattern := range routePatterns(segments) {
			out = append(out, repoRoute{Pattern: pattern, File: filepath.Join(filepath.Base(root), rel)})
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Pattern < out[j].Pattern })
	return out, err
}

func routePatterns(segments []string) []string {
	patterns := []string{""}
	for _, segment := range segments {
		switch {
		case segment == "." || segment == "index" || segment == "":
			continue
		case strings.HasPrefix(segment, "(") && strings.HasSuffix(segment, ")"):
			continue
		case strings.HasPrefix(segment, "[...") || strings.HasPrefix(segment, "[[..."):
			return nil
		case strings.HasPrefix(segment, "[[") && strings.HasSuffix(segment, "]]"):
			var both []string
			for _, pattern := range patterns {
				both = append(both, pattern, pattern+"/:"+strings.Trim(segment, "[]"))
			}
			patterns = both
			continue
		}
		part := segment
		if strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]") {
			part = ":" + strings.Trim(segment, "[]")
		}
		for index := range patterns {
			patterns[index] += "/" + part
		}
	}
	for index := range patterns {
		if patterns[index] == "" {
			patterns[index] = "/"
		}
	}
	return patterns
}

func matchPattern(pattern string, route string) bool {
	route, _, _ = strings.Cut(route, "?")
	want := strings.Split(strings.Trim(pattern, "/"), "/")
	got := strings.Split(strings.Trim(route, "/"), "/")
	if len(want) != len(got) {
		return false
	}
	for index := range want {
		if strings.HasPrefix(want[index], ":") {
			if got[index] == "" {
				return false
			}
			continue
		}
		if want[index] != got[index] {
			return false
		}
	}
	return true
}

func unionRoutes(site []string, repo []repoRoute) []routeEntry {
	var out []routeEntry
	at := map[string]int{}
	for _, route := range site {
		key := strings.TrimSuffix(route, "/")
		if _, seen := at[key]; seen {
			continue
		}
		at[key] = len(out)
		out = append(out, routeEntry{Route: route, Sources: []string{"site"}})
	}
	for _, found := range repo {
		matched := false
		for index := range out {
			if !slices.Contains(out[index].Sources, "site") || !matchPattern(found.Pattern, out[index].Route) {
				continue
			}
			matched = true
			if out[index].Pattern == "" {
				out[index].Pattern, out[index].File = found.Pattern, found.File
				out[index].Sources = append(out[index].Sources, "repo")
			}
		}
		if matched {
			continue
		}
		if strings.Contains(found.Pattern, ":") {
			out = append(out, routeEntry{Route: found.Pattern, Sources: []string{"repo"}, Pattern: found.Pattern, File: found.File, Unresolved: true})
			continue
		}
		at[strings.TrimSuffix(found.Pattern, "/")] = len(out)
		out = append(out, routeEntry{Route: found.Pattern, Sources: []string{"repo"}, Pattern: found.Pattern, File: found.File})
	}
	return out
}

func routesPath(global bool, pageURL string) (string, error) {
	path, err := sitePathFor(global, pageURL)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), routesFileName), nil
}

func readRoutes(global bool, pageURL string) (routeList, error) {
	var list routeList
	path, err := routesPath(global, pageURL)
	if err != nil {
		return list, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return list, cli.Refused("no stored route list for "+hostSlug(pageURL)+" at "+path+"; run explore site, explore scan or review site without --stored first", "")
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return list, cli.Rejected("unreadable route list "+path+": "+err.Error(), "")
	}
	return list, nil
}

func (l routeList) write(global bool, pageURL string) (string, error) {
	path, err := routesPath(global, pageURL)
	if err != nil {
		return "", err
	}
	l.Updated = time.Now()
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, raw, 0o644)
}

func (l routeList) change(route string) pageChange {
	for _, entry := range l.Routes {
		if entry.Route == route && entry.Change != nil {
			return *entry.Change
		}
	}
	return pageChange{Route: route, State: "new"}
}

func discover(cmd *cobra.Command, first chartOutput, global bool, stored bool, repo string) ([]chartOutput, []routeEntry, error) {
	origin := ""
	if parsed, err := url.Parse(first.Chart.URL); err == nil {
		origin = parsed.Scheme + "://" + parsed.Host
	}
	main, _ := registered(sessionName())
	pages := []chartOutput{first}
	var routes []routeEntry
	if stored {
		list, err := readRoutes(global, first.Chart.URL)
		if err != nil {
			return nil, nil, err
		}
		routes = list.Routes
	} else {
		more, err := crawl(cmd, first)
		if err != nil {
			return nil, nil, err
		}
		pages = append(pages, more...)
		var site []string
		for _, page := range pages {
			site = append(site, page.Chart.Route)
		}
		routes = unionRoutes(site, nil)
	}
	if repo != "" {
		found, err := repoRoutes(repo)
		if err != nil {
			return nil, nil, err
		}
		var site []string
		for _, entry := range routes {
			if !entry.Unresolved && slices.Contains(entry.Sources, "site") {
				site = append(site, entry.Route)
			}
		}
		merged := unionRoutes(site, found)
		for _, entry := range routes {
			if !slices.Contains(entry.Sources, "site") && !slices.ContainsFunc(merged, func(m routeEntry) bool { return m.Route == entry.Route }) {
				merged = append(merged, entry)
			}
		}
		routes = merged
	}
	charted := map[string]bool{}
	for _, page := range pages {
		charted[strings.TrimSuffix(page.Chart.Route, "/")] = true
	}
	for index, entry := range routes {
		if entry.Unresolved {
			continue
		}
		if !charted[strings.TrimSuffix(entry.Route, "/")] {
			charted[strings.TrimSuffix(entry.Route, "/")] = true
			page, ok, err := visit(cmd, main, origin+entry.Route)
			if err != nil {
				return nil, nil, err
			}
			if !ok {
				continue
			}
			if landed := strings.TrimSuffix(page.Chart.Route, "/"); landed != strings.TrimSuffix(entry.Route, "/") {
				routes[index].Redirect = page.Chart.Route
				if charted[landed] {
					continue
				}
				charted[landed] = true
			}
			pages = append(pages, page)
		}
		routes[index].URL = origin + entry.Route
	}
	for _, entry := range routes {
		if entry.Unresolved {
			cmd.PrintErrln(style.Dim("unresolved " + entry.Pattern + " from " + entry.File + ": no link on the site fills its parameters"))
		}
	}
	return pages, routes, nil
}
