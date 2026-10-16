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
