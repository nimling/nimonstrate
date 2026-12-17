package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestACookieIsReadInPlaywrightsShape(t *testing.T) {
	got := playwrightCookie(&network.Cookie{Name: "a", Value: "1", Domain: ".app.test", Path: "/", Expires: 1900000000, HTTPOnly: true, Secure: true, SameSite: network.CookieSameSiteStrict})
	if got.Expires != 1900000000 || got.SameSite != "Strict" || !got.HTTPOnly || !got.Secure || got.Domain != ".app.test" {
		t.Fatalf("got %+v", got)
	}
	session := playwrightCookie(&network.Cookie{Name: "s", Session: true, Expires: -1})
	if session.Expires != -1 || session.SameSite != "Lax" {
		t.Fatalf("a session cookie expires at -1 and an unset sameSite is Lax, got %+v", session)
	}
}

func TestACookieToAddNeedsAUrlOrADomainAndPath(t *testing.T) {
	for name, cookie := range map[string]storedCookie{
		"nothing":    {Name: "a"},
		"both":       {Name: "a", URL: "http://x/", Domain: "x"},
		"url a path": {Name: "a", URL: "http://x/", Path: "/"},
		"expires":    {Name: "a", URL: "http://x/", Expires: -5},
		"same site":  {Name: "a", URL: "http://x/", SameSite: "Sideways"},
	} {
		if _, err := cookieParam(cookie); err == nil {
			t.Fatalf("%s was taken", name)
		}
	}
	param, err := cookieParam(storedCookie{Name: "a", Value: "1", Domain: "x.test", Path: "/", Expires: 1900000000, SameSite: "None", Secure: true})
	if err != nil || param.Expires == nil || param.SameSite != network.CookieSameSiteNone || !param.Secure {
		t.Fatalf("got %+v, %v", param, err)
	}
}

func TestCookiesAreFilteredByTheUrlsTheyGoWith(t *testing.T) {
	all := []storedCookie{{Name: "host", Domain: "app.test", Path: "/"}, {Name: "wide", Domain: ".app.test", Path: "/"}, {Name: "deep", Domain: "app.test", Path: "/admin"}, {Name: "secure", Domain: "app.test", Path: "/", Secure: true}, {Name: "other", Domain: "other.test", Path: "/"}}
	got, err := filterCookies(all, []string{"http://sub.app.test/admin/x"})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, cookie := range got {
		names = append(names, cookie.Name)
	}
	if strings.Join(names, ",") != "host,wide,deep" {
		t.Fatalf("got %v", names)
	}
	got, _ = filterCookies(all, []string{"https://app.test/admin"})
	names = names[:0]
	for _, cookie := range got {
		names = append(names, cookie.Name)
	}
	if strings.Join(names, ",") != "host,wide,deep,secure" {
		t.Fatalf("got %v", names)
	}
	if got, _ := filterCookies(all, nil); len(got) != len(all) {
		t.Fatal("no url keeps every cookie")
	}
}

func TestClearingCookiesKeepsTheOnesThatDoNotMatch(t *testing.T) {
	tape := &tapeDriver{jar: []*network.Cookie{{Name: "a", Domain: "x.test", Path: "/"}, {Name: "b", Domain: "x.test", Path: "/"}, {Name: "a", Domain: "y.test", Path: "/"}}}
	s := &Session{driver: tape}
	reply, err := s.cookiesClear(cookiesRequest{Name: "a", Domain: "/^x\\./"})
	if err != nil || reply["cleared"] != 1 || reply["kept"] != 2 {
		t.Fatalf("got %v, %v", reply, err)
	}
	if tape.cleared != 1 || len(tape.setJar) != 2 {
		t.Fatalf("the others are put back, got %d cleared and %d set", tape.cleared, len(tape.setJar))
	}
}

func TestTheStorageStateHoldsEveryVisitedOriginsLocalStorage(t *testing.T) {
	tape := &tapeDriver{
		location:  "http://app.test/pages",
		jar:       []*network.Cookie{{Name: "sid", Value: "1", Domain: "app.test", Path: "/", Expires: -1, Session: true}},
		evalReply: `{"localStorage":[{"name":"theme","value":"dark"}],"indexedDB":[{"name":"db","version":1,"stores":[]}]}`,
		visits:    map[string]string{"http://auth.test": `{"localStorage":[{"name":"token","value":"x"}]}`, "http://empty.test": `{"localStorage":[]}`},
	}
	s := &Session{driver: tape, browser: "chromium", origins: map[string]bool{"http://auth.test": true, "http://empty.test": true}}
	state, err := s.storageState()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Cookies) != 1 || state.Cookies[0].Expires != -1 {
		t.Fatalf("got %+v", state.Cookies)
	}
	if len(state.Origins) != 2 || state.Origins[0].Origin != "http://app.test" || state.Origins[0].LocalStorage[0].Value != "dark" || len(state.Origins[0].IndexedDB) == 0 || state.Origins[1].Origin != "http://auth.test" {
		t.Fatalf("an origin without storage is left out and the open one is read in place, got %+v", state.Origins)
	}
	raw, _ := json.Marshal(state)
	if !strings.Contains(string(raw), `"localStorage":[{"name":"theme","value":"dark"}]`) {
		t.Fatalf("got %s", raw)
	}
	if len(tape.visited) != 2 || !strings.Contains(tape.visited[0], "script.collect(true)") {
		t.Fatalf("the other origins are visited, got %v", tape.visited)
	}
}

func TestLoadingAStateReplacesTheCookiesAndRestoresEveryOrigin(t *testing.T) {
	tape := &tapeDriver{}
	s := &Session{driver: tape, browser: "firefox", origins: map[string]bool{"http://stale.test": true}}
	state := storageState{Cookies: []storedCookie{{Name: "sid", Value: "1", Domain: "app.test", Path: "/", Expires: -1}}, Origins: []storedOrigin{{Origin: "http://app.test", LocalStorage: []storedItem{{Name: "a", Value: "b"}}}}}
	if err := s.storageApply(state); err != nil {
		t.Fatal(err)
	}
	if tape.cleared != 1 || len(tape.setJar) != 1 || tape.setJar[0].Name != "sid" {
		t.Fatalf("got %d cleared, %+v", tape.cleared, tape.setJar)
	}
	joined := strings.Join(tape.visited, "\n")
	if !strings.Contains(joined, `http://stale.test `) || !strings.Contains(joined, "script.restore(null)") || !strings.Contains(joined, `script.restore({"origin":"http://app.test","localStorage":[{"name":"a","value":"b"}]})`) || !strings.Contains(joined, "StorageScript())(true)") {
		t.Fatalf("an origin the state lacks is wiped and a firefox is told so, got %s", joined)
	}
	if len(s.origins) != 1 || !s.origins["http://app.test"] {
		t.Fatalf("got %v", s.origins)
	}
}

func TestAStorageStateFileIsNamedOrAPath(t *testing.T) {
	pinHome(t)
	named, err := storageFile("Admin User")
	if err != nil || filepath.Base(named) != "admin-user.json" || filepath.Base(filepath.Dir(named)) != "storage" {
		t.Fatalf("got %s, %v", named, err)
	}
	if path, _ := storageFile("/tmp/x/state.json"); path != "/tmp/x/state.json" {
		t.Fatalf("got %s", path)
	}
	if _, err := storageFile(""); err == nil {
		t.Fatal("an empty name was taken")
	}
	missing := filepath.Join(t.TempDir(), "none.json")
	s := &Session{driver: &tapeDriver{}}
	if _, err := s.storageLoad(storageRequest{Name: "none", Path: missing}); err == nil || !strings.Contains(said(err), "no storage state called none") {
		t.Fatalf("got %v", err)
	}
	if err := os.WriteFile(missing, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readState(missing); err == nil {
		t.Fatal("a broken state was taken")
	}
}
