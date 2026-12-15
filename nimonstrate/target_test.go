package nimonstrate

import (
	"strings"
	"testing"
)

func TestAMissListsTheClosestControlsOnThePageFirst(t *testing.T) {
	rows := []a11yRow{
		{Role: "link", Name: "Hjem", Named: true},
		{Role: "button", Name: "", Named: false},
		{Role: "tab", Name: "Ukentlig visning", Named: true},
		{Role: "button", Name: "Ukentlig  visning", Named: true},
		{Role: "button", Name: "Månedlig", Named: true},
		{Role: "button", Name: "Delete row", Named: true},
		{Role: "button", Name: "Delete row", Named: true},
		{Role: "link", Name: "Innstillinger", Named: true},
		{Role: "link", Name: "Profil", Named: true},
		{Role: "link", Name: "Logg ut", Named: true},
	}
	cases := map[string]string{
		`role=button[name="Ukentlig"]`:             `role=button[name="Ukentlig visning"]`,
		`text=Delete`:                              `role=button[name="Delete row"]`,
		`css=main >> role=button[name="Manedlig"]`: `role=button[name="Månedlig"]`,
		`text="Hjem"`:                              `role=link[name="Hjem"]`,
	}
	for target, first := range cases {
		out := closestTargets(rows, target)
		lines := strings.Split(out, "\n")
		if len(lines) < 3 || lines[0] != "" || lines[1] != "closest on the page:" {
			t.Fatalf("closestTargets(%q) = %q; want a heading line and candidates", target, out)
		}
		if got := strings.TrimSpace(lines[2]); got != first {
			t.Errorf("closestTargets(%q) ranks %s first; want %s", target, got, first)
		}
		if len(lines)-2 > 5 {
			t.Errorf("closestTargets(%q) lists %d candidates; want at most 5", target, len(lines)-2)
		}
		if strings.Count(out, `"Delete row"`) > 1 {
			t.Errorf("closestTargets(%q) repeats a candidate: %q", target, out)
		}
	}
	if out := closestTargets(nil, "text=Delete"); out != "" {
		t.Errorf("closestTargets on an empty page = %q; want nothing", out)
	}
}
