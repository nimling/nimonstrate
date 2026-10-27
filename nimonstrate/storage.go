package nimonstrate

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type storedOrigin struct {
	Origin       string      `json:"origin"`
	LocalStorage [][2]string `json:"local_storage"`
}

type storageState struct {
	Cookies []*network.Cookie `json:"cookies"`
	Origins []storedOrigin    `json:"origins"`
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

const storageScript = `(() => {
	const wanted = %s;
	const items = wanted[location.origin];
	if (!items || sessionStorage.getItem('__nimon_storage')) return;
	for (const [key, value] of items) localStorage.setItem(key, value);
	sessionStorage.setItem('__nimon_storage', '1');
})()`

func storageFile(name string) (string, error) {
	if name == "" {
		return "", cli.Rejected("a storage state needs a name", "")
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
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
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

func (s *Session) storageSave(request storageRequest) (storageReply, error) {
	state, err := readState(request.Path)
	if err != nil {
		return storageReply{}, err
	}
	cookies, err := storage.GetCookies().WithBrowserContextID(s.context).Do(s.browserExecutor())
	if err != nil {
		return storageReply{}, err
	}
	state.Cookies = cookies
	location, _ := s.pageInfo()
	if origin := originOf(location); origin != "" {
		var items [][2]string
		if err := chromedp.Run(s.ctx, chromedp.Evaluate(`Object.entries(localStorage)`, &items)); err != nil {
			return storageReply{}, err
		}
		kept := []storedOrigin{{Origin: origin, LocalStorage: items}}
		for _, entry := range state.Origins {
			if entry.Origin != origin {
				kept = append(kept, entry)
			}
		}
		state.Origins = kept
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

func (s *Session) storageLoad(request storageRequest) (storageReply, error) {
	if _, err := os.Stat(request.Path); err != nil {
		return storageReply{}, cli.Refused("no storage state called "+request.Name, "Sign in, then nimon storage save "+request.Name+".")
	}
	state, err := readState(request.Path)
	if err != nil {
		return storageReply{}, err
	}
	params := make([]*network.CookieParam, 0, len(state.Cookies))
	for _, cookie := range state.Cookies {
		param := &network.CookieParam{Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path, Secure: cookie.Secure, HTTPOnly: cookie.HTTPOnly, SameSite: cookie.SameSite}
		if !cookie.Session && cookie.Expires > 0 {
			expires := cdp.TimeSinceEpoch(time.Unix(int64(cookie.Expires), 0))
			param.Expires = &expires
		}
		params = append(params, param)
	}
	if len(params) > 0 {
		if err := storage.SetCookies(params).WithBrowserContextID(s.context).Do(s.browserExecutor()); err != nil {
			return storageReply{}, err
		}
	}
	wanted := map[string][][2]string{}
	for _, entry := range state.Origins {
		wanted[entry.Origin] = entry.LocalStorage
	}
	if len(wanted) > 0 {
		raw, err := json.Marshal(wanted)
		if err != nil {
			return storageReply{}, err
		}
		id, err := page.AddScriptToEvaluateOnNewDocument(fmt.Sprintf(storageScript, string(raw))).Do(s.executor())
		if err != nil {
			return storageReply{}, err
		}
		s.mu.Lock()
		s.injected = append(s.injected, id)
		s.mu.Unlock()
	}
	return storageReply{Name: request.Name, Cookies: len(params), Origins: len(wanted)}, nil
}

func (s *Session) storageClear() (map[string]int, error) {
	if err := storage.ClearCookies().WithBrowserContextID(s.context).Do(s.browserExecutor()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	origins := make([]string, 0, len(s.origins))
	for origin := range s.origins {
		origins = append(origins, origin)
	}
	injected := s.injected
	s.injected, s.origins = nil, nil
	s.mu.Unlock()
	for _, id := range injected {
		_ = page.RemoveScriptToEvaluateOnNewDocument(id).Do(s.executor())
	}
	if err := chromedp.Run(s.ctx, chromedp.Navigate("about:blank")); err != nil {
		return nil, err
	}
	for _, origin := range origins {
		if err := storage.ClearDataForOrigin(origin, "all").Do(s.executor()); err != nil {
			return nil, err
		}
	}
	return map[string]int{"origins": len(origins)}, nil
}

var storageCmd = &cobra.Command{
	Use:     "storage",
	Short:   "The cookies and local storage of the session: save a signed in state, load it into a fresh session, or clear it",
	GroupID: groupBrowser,
}

var storageSaveCmd = &cobra.Command{
	Use:     "save <name>",
	Short:   "Save the session's cookies and the open origin's local storage to ~/.nimon/storage/<name>.json",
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
	Short:   "Load a saved state: its cookies now, its local storage on the next page of each origin",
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
