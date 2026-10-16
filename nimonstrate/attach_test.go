package nimonstrate

import "testing"

func TestURLMatches(t *testing.T) {
	if urlMatches("https://me.nim.io/settings", "https://me.nim.io/settings") != 3 {
		t.Fatal("an exact url is not the best match")
	}
	if urlMatches("https://me.nim.io/settings", "https://me.nim.io/settings/?tab=1") != 2 {
		t.Fatal("the same path with a query or slash is not a path match")
	}
	if urlMatches("https://me.nim.io/settings", "https://me.nim.io/settings/profile") != 1 {
		t.Fatal("a deeper path is not a prefix match")
	}
	if urlMatches("https://me.nim.io/settings", "https://other.io/settings") != 0 {
		t.Fatal("another host matches")
	}
	if urlMatches("https://me.nim.io/", "https://me.nim.io/anything") != 1 {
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
