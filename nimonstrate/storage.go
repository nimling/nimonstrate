package nimonstrate

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

//go:embed storage.js
var storageSource string

type storedCookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	URL      string  `json:"url,omitempty"`
	Domain   string  `json:"domain,omitempty"`
	Path     string  `json:"path,omitempty"`
	Expires  float64 `json:"expires"`
	HTTPOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
	SameSite string  `json:"sameSite,omitempty"`
}

type storedItem struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type storedOrigin struct {
	Origin       string          `json:"origin"`
	LocalStorage []storedItem    `json:"localStorage"`
	IndexedDB    json.RawMessage `json:"indexedDB,omitempty"`
}

type storageState struct {
	Cookies []storedCookie `json:"cookies"`
	Origins []storedOrigin `json:"origins"`
}

type storageRequest struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type storageReply struct {
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Cookies int    `json:"cookies"`
	Origins int    `json:"origins"`
}

type cookiesRequest struct {
	URLs    []string       `json:"urls,omitempty"`
	Cookies []storedCookie `json:"cookies,omitempty"`
	Name    string         `json:"name,omitempty"`
	Domain  string         `json:"domain,omitempty"`
	Path    string         `json:"path,omitempty"`
}

func storageFile(name string) (string, error) {
	if name == "" {
		return "", cli.Rejected("a storage state needs a name or a file", "")
	}
	if strings.ContainsRune(name, filepath.Separator) || strings.HasSuffix(name, ".json") {
		if filepath.IsAbs(name) {
			return name, nil
		}
		return filepath.Join(workDir(), name), nil
	}
	home, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "storage", slugify(name)+".json"), nil
}

func readState(path string) (storageState, error) {
	var state storageState
	raw, err := os.ReadFile(path)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return state, cli.Rejected("cannot read "+path+": "+err.Error(), "")
	}
	return state, nil
}

func originOf(pageURL string) string {
	parsed, err := url.Parse(pageURL)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

func (s *Session) seeOrigin(pageURL string) {
	origin := originOf(pageURL)
	if origin == "" {
		return
	}
	s.mu.Lock()
	if s.origins == nil {
		s.origins = map[string]bool{}
	}
	s.origins[origin] = true
	s.mu.Unlock()
}

func storageExpression(firefox bool, call string) string {
	return "(() => { const module = {}; " + storageSource + "\nconst script = new (module.exports.StorageScript())(" + strconv.FormatBool(firefox) + "); return " + call + "; })()"
}

func (s *Session) firefox() bool {
	return strings.Contains(strings.ToLower(s.browser), "firefox")
}

func playwrightCookie(cookie *network.Cookie) storedCookie {
	out := storedCookie{Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path, Expires: -1, HTTPOnly: cookie.HTTPOnly, Secure: cookie.Secure, SameSite: "Lax"}
	if !cookie.Session && cookie.Expires > 0 {
		out.Expires = cookie.Expires
	}
	switch cookie.SameSite {
	case network.CookieSameSiteStrict:
		out.SameSite = "Strict"
	case network.CookieSameSiteNone:
		out.SameSite = "None"
	}
	return out
}

func cookieParam(cookie storedCookie) (*network.CookieParam, error) {
	if cookie.URL == "" && (cookie.Domain == "" || cookie.Path == "") {
		return nil, cli.Rejected("Cookie should have a url or a domain/path pair", "")
	}
	if cookie.URL != "" && cookie.Domain != "" {
		return nil, cli.Rejected("Cookie should have either url or domain", "")
	}
	if cookie.URL != "" && cookie.Path != "" {
		return nil, cli.Rejected("Cookie should have either url or path", "")
	}
	if cookie.Expires < 0 && cookie.Expires != -1 {
		return nil, cli.Rejected("Cookie should have a valid expires, only -1 or a positive number for the unix timestamp in seconds is allowed", "")
	}
	param := &network.CookieParam{Name: cookie.Name, Value: cookie.Value, URL: cookie.URL, Domain: cookie.Domain, Path: cookie.Path, Secure: cookie.Secure, HTTPOnly: cookie.HTTPOnly}
	switch cookie.SameSite {
	case "Strict":
		param.SameSite = network.CookieSameSiteStrict
	case "None":
		param.SameSite = network.CookieSameSiteNone
	case "Lax", "":
		param.SameSite = network.CookieSameSiteLax
	default:
		return nil, cli.Rejected("Cookie sameSite is Strict, Lax or None, got "+cookie.SameSite, "")
	}
	if cookie.Expires > 0 {
		expires := cdp.TimeSinceEpoch(time.Unix(int64(cookie.Expires), 0))
		param.Expires = &expires
	}
	return param, nil
}

func filterCookies(cookies []storedCookie, urls []string) ([]storedCookie, error) {
	if len(urls) == 0 {
		return cookies, nil
	}
	var kept []storedCookie
	for _, cookie := range cookies {
		for _, address := range urls {
			parsed, err := url.Parse(address)
			if err != nil {
				return nil, cli.Rejected("unreadable url "+address, "")
			}
			domain := cookie.Domain
			if !strings.HasPrefix(domain, ".") {
				domain = "." + domain
			}
			if !strings.HasSuffix("."+parsed.Hostname(), domain) || !strings.HasPrefix(parsed.Path, cookie.Path) {
				continue
			}
			if parsed.Scheme != "https" && !localHost(parsed.Hostname()) && cookie.Secure {
				continue
			}
			kept = append(kept, cookie)
			break
		}
	}
	return kept, nil
}

func (s *Session) cookieList() ([]storedCookie, error) {
	held, err := s.driver.cookies()
	if err != nil {
		return nil, err
	}
	out := make([]storedCookie, 0, len(held))
	for _, cookie := range held {
		out = append(out, playwrightCookie(cookie))
	}
	return out, nil
}

func (s *Session) cookiesSet(cookies []storedCookie) error {
	params := make([]*network.CookieParam, 0, len(cookies))
	for _, cookie := range cookies {
		param, err := cookieParam(cookie)
		if err != nil {
			return err
		}
		params = append(params, param)
	}
	if len(params) == 0 {
		return nil
	}
	return s.driver.setCookies(params)
}

func cookieFilter(pattern string) (func(string) bool, error) {
	if pattern == "" {
		return func(string) bool { return true }, nil
	}
	if len(pattern) > 1 && strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") {
		match, err := regexp.Compile(pattern[1 : len(pattern)-1])
		if err != nil {
			return nil, cli.Rejected("unreadable pattern "+pattern+": "+err.Error(), "")
		}
		return match.MatchString, nil
	}
	return func(value string) bool { return value == pattern }, nil
}

func (s *Session) cookiesClear(request cookiesRequest) (map[string]int, error) {
	named, err := cookieFilter(request.Name)
	if err != nil {
		return nil, err
	}
	domained, err := cookieFilter(request.Domain)
	if err != nil {
		return nil, err
	}
	pathed, err := cookieFilter(request.Path)
	if err != nil {
		return nil, err
	}
	old, err := s.cookieList()
	if err != nil {
		return nil, err
	}
	if err := s.driver.clearCookies(); err != nil {
		return nil, err
	}
	var kept []storedCookie
	for _, cookie := range old {
		if !(named(cookie.Name) && domained(cookie.Domain) && pathed(cookie.Path)) {
			kept = append(kept, cookie)
		}
	}
	return map[string]int{"cleared": len(old) - len(kept), "kept": len(kept)}, s.cookiesSet(kept)
}

func (s *Session) collectOrigin(origin string, current string) (storedOrigin, error) {
	expression := storageExpression(s.firefox(), "script.collect(true)")
	var collected struct {
		LocalStorage []storedItem    `json:"localStorage"`
		IndexedDB    json.RawMessage `json:"indexedDB"`
	}
	if origin == current {
		if err := s.pageEval(expression, &collected); err != nil {
			return storedOrigin{}, err
		}
	} else {
		raw, err := s.driver.visit(origin, expression)
		if err != nil {
			return storedOrigin{}, err
		}
		if err := json.Unmarshal(raw, &collected); err != nil {
			return storedOrigin{}, err
		}
	}
	return storedOrigin{Origin: origin, LocalStorage: collected.LocalStorage, IndexedDB: collected.IndexedDB}, nil
}

func (s *Session) storageState() (storageState, error) {
	cookies, err := s.cookieList()
	if err != nil {
		return storageState{}, err
	}
	state := storageState{Cookies: cookies, Origins: []storedOrigin{}}
	location, _ := s.pageInfo()
	current := originOf(location)
	s.seeOrigin(location)
	s.mu.Lock()
	origins := make([]string, 0, len(s.origins))
	for origin := range s.origins {
		origins = append(origins, origin)
	}
	s.mu.Unlock()
	sort.Strings(origins)
	for _, origin := range origins {
		found, err := s.collectOrigin(origin, current)
		if err != nil {
			continue
		}
		if len(found.LocalStorage) > 0 || len(found.IndexedDB) > 2 {
			state.Origins = append(state.Origins, found)
		}
	}
	return state, nil
}

func (s *Session) storageSave(request storageRequest) (storageReply, error) {
	state, err := s.storageState()
	if err != nil {
		return storageReply{}, err
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return storageReply{}, err
	}
	if err := os.MkdirAll(filepath.Dir(request.Path), 0o700); err != nil {
		return storageReply{}, err
	}
	if err := os.WriteFile(request.Path, raw, 0o600); err != nil {
		return storageReply{}, err
	}
	return storageReply{Name: request.Name, Path: request.Path, Cookies: len(state.Cookies), Origins: len(state.Origins)}, nil
}

func (s *Session) storageApply(state storageState) error {
	if err := s.driver.clearCookies(); err != nil {
		return err
	}
	if err := s.cookiesSet(state.Cookies); err != nil {
		return err
	}
	fresh := map[string]storedOrigin{}
	for _, entry := range state.Origins {
		fresh[entry.Origin] = entry
	}
	s.mu.Lock()
	all := map[string]bool{}
	for origin := range s.origins {
		all[origin] = true
	}
	s.mu.Unlock()
	for origin := range fresh {
		all[origin] = true
	}
	for origin := range all {
		wanted := "null"
		if entry, found := fresh[origin]; found {
			raw, err := json.Marshal(entry)
			if err != nil {
				return err
			}
			wanted = string(raw)
		}
		if _, err := s.driver.visit(origin, storageExpression(s.firefox(), "script.restore("+wanted+")")); err != nil {
			return &cli.Error{Code: cli.ExitFailure, Message: "Error setting storage state: " + err.Error()}
		}
	}
	s.mu.Lock()
	s.origins = map[string]bool{}
	for origin := range fresh {
		s.origins[origin] = true
	}
	s.mu.Unlock()
	return nil
}

func (s *Session) storageLoad(request storageRequest) (storageReply, error) {
	state, err := readState(request.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return storageReply{}, cli.Refused("no storage state called "+request.Name, "Sign in, then nimon storage save "+request.Name+".")
		}
		return storageReply{}, err
	}
	if err := s.storageApply(state); err != nil {
		return storageReply{}, err
	}
	return storageReply{Name: request.Name, Cookies: len(state.Cookies), Origins: len(state.Origins)}, nil
}

func (s *Session) storageClear() (map[string]int, error) {
	if err := s.driver.clearCookies(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	origins := make([]string, 0, len(s.origins))
	for origin := range s.origins {
		origins = append(origins, origin)
	}
	s.origins = nil
	s.mu.Unlock()
	if err := s.driver.navigate("about:blank"); err != nil {
		return nil, err
	}
	for _, origin := range origins {
		if err := s.driver.clearOrigin(origin); err != nil {
			return nil, err
		}
	}
	return map[string]int{"origins": len(origins)}, nil
}

var storageCmd = &cobra.Command{
	Use:     "storage",
	Short:   "The cookies, local storage and IndexedDB of the session in Playwright's storageState shape: save a signed in state, load it into a fresh session, or clear it",
	GroupID: groupBrowser,
}

var storageSaveCmd = &cobra.Command{
	Use:     "save <name>",
	Short:   "Save the session's cookies and the local storage and IndexedDB of every origin it visited as a Playwright storageState to ~/.nimon/storage/<name>.json, or to a path ending .json",
	Example: "  nimon storage save admin",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := storageFile(args[0])
		if err != nil {
			return err
		}
		return remote("storage.save", storageRequest{Name: args[0], Path: path})(cmd, args)
	},
}

var storageLoadCmd = &cobra.Command{
	Use:     "load <name>",
	Short:   "Load a saved state in place of the session's own: its cookies, and the local storage and IndexedDB of each origin, written now",
	Example: "  nimon run 'storage load admin' 'go /pages'",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := storageFile(args[0])
		if err != nil {
			return err
		}
		return remote("storage.load", storageRequest{Name: args[0], Path: path})(cmd, args)
	},
}

var storageClearCmd = &cobra.Command{
	Use:     "clear",
	Short:   "Sign the session out of everything: clear cookies and the storage of every origin it visited, and open a blank page",
	Example: "  nimon storage clear",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("storage.clear", nil)(cmd, args)
	},
}

func init() {
	ops["storage.save"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[storageRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.storageSave(request)
	}
	ops["storage.load"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[storageRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.storageLoad(request)
	}
	ops["storage.clear"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.storageClear()
	}
	storageCmd.AddCommand(storageSaveCmd, storageLoadCmd, storageClearCmd)
	rootCmd.AddCommand(storageCmd)
}

var (
	cookiesName   string
	cookiesDomain string
	cookiesPath   string
)

var cookiesCmd = &cobra.Command{
	Use:     "cookies",
	Short:   "The cookies of the session in Playwright's shape: read them, add them, or clear them",
	GroupID: groupBrowser,
}

var cookiesGetCmd = &cobra.Command{
	Use:         "get [url]...",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The cookies the session holds, or those that go with these urls: name, value, domain, path, expires, httpOnly, secure, sameSite",
	Example:     "  nimon cookies get https://app.test/",
	RunE: func(cmd *cobra.Command, args []string) error {
		var cookies []storedCookie
		if err := call("cookies.get", cookiesRequest{URLs: args}, &cookies); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), cookies)
	},
}

var cookiesSetCmd = &cobra.Command{
	Use:     "set <json|file>",
	Short:   "Add cookies given as a json array or object, or a file holding one, each with a url or a domain and path, as Playwright's addCookies takes them",
	Example: "  nimon cookies set '[{\"name\":\"theme\",\"value\":\"dark\",\"url\":\"https://app.test\"}]'",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		raw := []byte(args[0])
		if text := strings.TrimSpace(args[0]); !strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "{") {
			path := args[0]
			if !filepath.IsAbs(path) {
				path = filepath.Join(workDir(), path)
			}
			read, err := os.ReadFile(path)
			if err != nil {
				return cli.Rejected("cannot read "+path+": "+err.Error(), "")
			}
			raw = read
		}
		var cookies []storedCookie
		if err := json.Unmarshal(raw, &cookies); err != nil {
			var one storedCookie
			if oneErr := json.Unmarshal(raw, &one); oneErr != nil {
				return cli.Rejected("cookies are a json array or object: "+err.Error(), "")
			}
			cookies = []storedCookie{one}
		}
		return remote("cookies.set", cookiesRequest{Cookies: cookies})(cmd, args)
	},
}

var cookiesClearCmd = &cobra.Command{
	Use:     "clear",
	Short:   "Clear every cookie, or those whose --name, --domain and --path match, each a string or a /regular expression/",
	Example: "  nimon cookies clear --domain example.com",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("cookies.clear", cookiesRequest{Name: cookiesName, Domain: cookiesDomain, Path: cookiesPath})(cmd, args)
	},
}

func init() {
	ops["cookies.get"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[cookiesRequest](payload)
		if err != nil {
			return nil, err
		}
		cookies, err := s.cookieList()
		if err != nil {
			return nil, err
		}
		return filterCookies(cookies, request.URLs)
	}
	ops["cookies.set"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[cookiesRequest](payload)
		if err != nil {
			return nil, err
		}
		return map[string]int{"added": len(request.Cookies)}, s.cookiesSet(request.Cookies)
	}
	ops["cookies.clear"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[cookiesRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.cookiesClear(request)
	}
	ops["storage.state"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.storageState()
	}
	ops["storage.apply"] = func(s *Session, payload json.RawMessage) (any, error) {
		state, err := decode[storageState](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"applied": true}, s.storageApply(state)
	}
	cookiesClearCmd.Flags().StringVar(&cookiesName, "name", "", "only cookies with this name, a string or a /regular expression/")
	cookiesClearCmd.Flags().StringVar(&cookiesDomain, "domain", "", "only cookies of this domain, a string or a /regular expression/")
	cookiesClearCmd.Flags().StringVar(&cookiesPath, "path", "", "only cookies of this path, a string or a /regular expression/")
	cookiesCmd.AddCommand(cookiesGetCmd, cookiesSetCmd, cookiesClearCmd)
	rootCmd.AddCommand(cookiesCmd)
}
