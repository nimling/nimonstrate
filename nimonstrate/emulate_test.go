package nimonstrate

import "testing"

func TestOnlyTheMediaValuesBrowsersKnowAreEmulated(t *testing.T) {
	features, err := mediaFeatures(emulateRequest{ColorScheme: "dark", Motion: "reduce"})
	if err != nil || len(features) != 2 {
		t.Fatalf("got %v, %v", features, err)
	}
	seen := map[string]string{}
	for _, one := range features {
		seen[one.Name] = one.Value
	}
	if seen["prefers-color-scheme"] != "dark" || seen["prefers-reduced-motion"] != "reduce" {
		t.Fatalf("features are %v", seen)
	}
	if _, err := mediaFeatures(emulateRequest{ColorScheme: "sepia"}); err == nil {
		t.Fatal("an unknown colour scheme was taken")
	}
	if features, _ := mediaFeatures(emulateRequest{}); len(features) != 0 {
		t.Fatal("nothing asked emulates nothing")
	}
}

func TestFindKeepsTheElementsHoldingEveryWord(t *testing.T) {
	hits := []hit{{Ref: 1, Role: "button", Name: "Sign in"}, {Ref: 2, Role: "link", Name: "Make an account", Href: "/signup"}, {Ref: 3, Role: "button", Name: "Sign out"}}
	if got := findHits(hits, "button sign in"); len(got) != 1 || got[0].Ref != 1 {
		t.Fatalf("got %+v", got)
	}
	if got := findHits(hits, "SIGNUP"); len(got) != 1 || got[0].Ref != 2 {
		t.Fatalf("a link is found by its href, got %+v", got)
	}
	if got := findHits(hits, ""); len(got) != 3 {
		t.Fatal("an empty query keeps every element")
	}
}
