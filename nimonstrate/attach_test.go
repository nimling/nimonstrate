package nimonstrate

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gobwas/ws"
)

func TestURLMatches(t *testing.T) {
	if urlMatches("https://app.example.com/settings", "https://app.example.com/settings") != 3 {
		t.Fatal("an exact url is not the best match")
	}
	if urlMatches("https://app.example.com/settings", "https://app.example.com/settings/?tab=1") != 2 {
		t.Fatal("the same path with a query or slash is not a path match")
	}
	if urlMatches("https://app.example.com/settings", "https://app.example.com/settings/profile") != 1 {
		t.Fatal("a deeper path is not a prefix match")
	}
	if urlMatches("https://app.example.com/settings", "https://other.io/settings") != 0 {
		t.Fatal("another host matches")
	}
	if urlMatches("https://app.example.com/", "https://app.example.com/anything") != 1 {
		t.Fatal("a bare origin does not match its pages")
	}
}

func TestKindOf(t *testing.T) {
	if kind := kindOf("/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"); kind == nil || kind.Name != "Brave" {
		t.Fatal("Brave is not recognised")
	}
	if kind := kindOf("/usr/bin/google-chrome-stable"); kind == nil || kind.Name != "Chrome" {
		t.Fatal("Chrome on Linux is not recognised")
	}
	if kindOf("/usr/local/bin/node") != nil {
		t.Fatal("node is taken for a browser")
	}
}

func TestReadModeGuard(t *testing.T) {
	s := &Session{mode: modeRead}
	if err := s.guardClick(hit{Role: "button", Name: "Save", Tag: "button"}); err == nil {
		t.Fatal("a Save button is allowed in read mode")
	}
	if err := s.guardClick(hit{Role: "button", Name: "Open menu", Tag: "button"}); err != nil {
		t.Fatal("a menu button is refused in read mode: " + err.Error())
	}
	if err := s.guardClick(hit{Role: "link", Name: "Settings", Href: "https://x/settings"}); err != nil {
		t.Fatal("a plain link is refused in read mode")
	}
	if err := s.guardClick(hit{Role: "link", Name: "Log out", Href: "https://x/logout"}); err == nil {
		t.Fatal("a logout link is allowed in read mode")
	}
	if err := s.guardClick(hit{}); err == nil {
		t.Fatal("a coordinate click is allowed in read mode")
	}
	if err := s.guardKey("\t", nil, "Tab"); err != nil {
		t.Fatal("Tab is refused in read mode")
	}
	if err := s.guardKey(" ", nil, "Space"); err == nil {
		t.Fatal("Space is allowed in read mode")
	}
	s.mode = modeWrite
	if err := s.guardClick(hit{Role: "button", Name: "Delete", Tag: "button"}); err != nil {
		t.Fatal("write mode refuses a click")
	}
}

func TestDiffLines(t *testing.T) {
	diff := diffLines([]string{"a", "b", "c"}, []string{"a", "x", "c", "d"})
	want := []string{"- b", "+ x", "+ d"}
	if len(diff) != len(want) {
		t.Fatalf("diff is %v", diff)
	}
	for i := range want {
		if diff[i] != want[i] {
			t.Fatalf("diff is %v", diff)
		}
	}
	if len(diffLines([]string{"a"}, []string{"a"})) != 0 {
		t.Fatal("equal input differs")
	}
}

func TestDetectVersion(t *testing.T) {
	if v := detectVersion(headInfo{Meta: map[string]string{"version": "1.4.2"}}); v != "1.4.2" {
		t.Fatalf("meta version gives %q", v)
	}
	if v := detectVersion(headInfo{Meta: map[string]string{"generator": "Hugo 0.128.0"}}); v != "0.128.0" {
		t.Fatalf("generator gives %q", v)
	}
	if v := detectVersion(headInfo{Footer: "© 2026 Example · versjon 2.3.1-beta"}); v != "2.3.1-beta" {
		t.Fatalf("footer gives %q", v)
	}
	if v := detectVersion(headInfo{Footer: "© 2026 Example"}); v != "" {
		t.Fatalf("no version gives %q", v)
	}
}

func TestPostModeGuard(t *testing.T) {
	s := &Session{mode: modePost}
	for _, name := range []string{"Save", "Submit", "Send message", "Apply"} {
		if err := s.guardClick(hit{Role: "button", Name: name, Tag: "button"}); err != nil {
			t.Fatalf("post mode refuses %s: %v", name, err)
		}
	}
	for _, name := range []string{"Delete account", "Pay now", "Log out", "Place order"} {
		if err := s.guardClick(hit{Role: "button", Name: name, Tag: "button"}); err == nil {
			t.Fatalf("post mode allows %s", name)
		}
	}
	if err := s.guardClick(hit{Role: "link", Name: "Account", Href: "https://x/logout"}); err == nil {
		t.Fatal("post mode allows a logout link")
	}
	if err := s.guardInput("type"); err != nil {
		t.Fatal("post mode refuses typing")
	}
	if err := s.guardKey("\r", nil, "Enter"); err != nil {
		t.Fatal("post mode refuses Enter")
	}
}

func TestBidiOpenKnowsAProxyByItsSessionUpgrade(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/session" || r.Header.Get("Upgrade") == "" {
			return
		}
		if conn, _, _, err := ws.UpgradeHTTP(r, w); err == nil {
			_ = conn.Close()
		}
	}))
	t.Cleanup(proxy.Close)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(plain.Close)
	if !bidiOpen(proxy.Listener.Addr().(*net.TCPAddr).Port) {
		t.Fatal("a proxy that upgrades /session is not taken for BiDi")
	}
	if bidiOpen(plain.Listener.Addr().(*net.TCPAddr).Port) {
		t.Fatal("a server that upgrades nothing is taken for BiDi")
	}
}
