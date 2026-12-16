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

func TestATargetCrossesIntoACrossOriginFrameThroughTheDriver(t *testing.T) {
	driven := &pageDriver{children: map[string]string{" css=#far": "F1", "F1 css=#inner": "F2"}}
	driven.overlay = func(frame string, expression string) string {
		switch {
		case frame == "" && strings.Contains(expression, "crossing("):
			return `{"owner":"css=#far","rest":"css=#inner >> enter-frame >> role=button","x":10,"y":20}`
		case frame == "F1" && strings.Contains(expression, "crossing("):
			return `{"owner":"css=#inner","rest":"role=button","x":15,"y":30}`
		case frame == "F2" && strings.Contains(expression, "resolve("):
			return `{"box":{"x":20,"y":40,"w":10,"h":10},"cx":25,"cy":45,"role":"button","name":"Pay"}`
		}
		return ""
	}
	s := &Session{driver: driven}
	found, err := s.resolve("css=#far >> enter-frame >> css=#inner >> enter-frame >> role=button")
	if err != nil || found.Name != "Pay" || found.CX != 25 {
		t.Fatalf("the frame target is %+v %v\n%s", found, err, strings.Join(driven.calls, "\n"))
	}
	last := driven.calls[len(driven.calls)-1]
	if last != `eval F2 (__nimonstrate.offset(15.00, 30.00), __nimonstrate.resolve("role=button"))` {
		t.Fatalf("the frame is not offset to where it sits on the page: %s", last)
	}
	if _, err := s.elementObject("css=#far >> enter-frame >> css=#inner >> enter-frame >> role=button", "0"); err != nil || driven.calls[len(driven.calls)-1] != "element F2 role=button" {
		t.Fatalf("the element is not looked up in its frame: %v %v", err, driven.calls[len(driven.calls)-1])
	}
	plain := &pageDriver{overlay: func(frame string, expression string) string { return `{"box":{"x":1,"y":1,"w":1,"h":1},"name":"Save"}` }}
	s = &Session{driver: plain}
	if _, err := s.resolve("role=button"); err != nil || len(plain.kept("eval  __nimonstrate.crossing")) != 0 {
		t.Fatalf("a target with no frame asks for a crossing: %v %v", err, plain.calls)
	}
}
