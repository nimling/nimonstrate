package nimonstrate

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMechanicalBugsGroupUnnamed(t *testing.T) {
	c := chart{Title: "Time", URL: "https://app.test/time", Route: "/time", Lang: "en"}
	var a11y []a11yRow
	for index := 0; index < 1854; index++ {
		a11y = append(a11y, a11yRow{Role: "button", Box: box{X: float64(index), Y: 10, W: 20, H: 20}})
	}
	a11y = append(a11y, a11yRow{Role: "link", Box: box{X: 5, Y: 5, W: 10, H: 10}}, a11yRow{Role: "button", Name: "Save", Named: true})
	bugs := mechanicalBugs(c, nil, nil, a11y)
	if len(bugs) != 2 {
		t.Fatalf("%d bugs for two roles of unnamed controls, want 2: %+v", len(bugs), bugs)
	}
	if bugs[0].Bug != "1854 button controls without an accessible name" || len(bugs[0].Where) != unnamedShown {
		t.Fatalf("the buttons are not one bug with %d targets: %q, %d targets", unnamedShown, bugs[0].Bug, len(bugs[0].Where))
	}
	if bugs[1].Bug != "A link without an accessible name" {
		t.Fatalf("a single unnamed link reads %q", bugs[1].Bug)
	}
}

func TestLimitBugs(t *testing.T) {
	var bugs []bug
	for index := 0; index < 30; index++ {
		bugs = append(bugs, bug{Bug: "Console error: boom", Kind: "console", Severity: "medium"})
	}
	bugs = append(bugs, bug{Bug: "Console error: boom", Kind: "console", Severity: "medium", Where: []string{"css=main"}})
	for index := 0; index < 60; index++ {
		bugs = append(bugs, bug{Bug: "Request failed: 404 /api/" + strconv.Itoa(index), Kind: "network", Severity: "low"})
	}
	bugs = append(bugs, bug{Bug: "Save does nothing", Kind: "functional", Severity: "high"})
	kept, dropped, more := limitBugs(bugs)
	if len(kept) != bugsPerPage || kept[0].Bug != "Save does nothing" {
		t.Fatalf("%d kept, first %q; want %d, the high one first", len(kept), kept[0].Bug, bugsPerPage)
	}
	console := 0
	for _, b := range kept {
		if b.Kind == "console" {
			console++
		}
	}
	if console != 2 {
		t.Fatalf("%d console bugs kept, want the two that differ by where", console)
	}
	if more["network"] != 23 || len(more) != 1 || len(dropped) != 29+23 {
		t.Fatalf("suppressed %v and %d dropped, want 23 network and 52 dropped", more, len(dropped))
	}
	summary := moreBugs(chart{Route: "/time"}, more)
	if summary.Bug != "23 more bugs on this page were not filed" || summary.Kind != "network" || summary.Actual != "Not filed: 23 network." {
		t.Fatalf("the summary bug reads %+v", summary)
	}
}

func TestWriteAndPruneBugs(t *testing.T) {
	dir := t.TempDir()
	c := chart{Title: "Time", URL: "https://app.test/time", Route: "/time"}
	stale := filepath.Join(dir, "time", "older-run.md")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte(bug{Bug: "Older run", Kind: "visual", Severity: "low"}.markdown()), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	started := time.Now().Add(-time.Second)
	var bugs []bug
	for index := 0; index < 50; index++ {
		bugs = append(bugs, bug{Bug: "Request failed: 500 /api/" + strconv.Itoa(index), Kind: "network", Severity: "medium", Steps: []string{"Open /time."}})
	}
	written, err := writeBugs(dir, c, append(bugs, bugs[0]), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != bugsPerPage+1 || filepath.Base(written[bugsPerPage].File) != moreBugsSlug+".md" {
		t.Fatalf("%d written, last %s; want %d and %s.md", len(written), written[len(written)-1].File, bugsPerPage+1, moreBugsSlug)
	}
	pageDir := filepath.Join(dir, "time")
	for index := 0; index < 5; index++ {
		file := filepath.Join(pageDir, "tester-"+strconv.Itoa(index)+".md")
		if err := os.WriteFile(file, []byte(bug{Bug: "Tester found " + strconv.Itoa(index), Kind: "functional", Severity: "high", Where: []string{`role=button[name="Save"]`}}.markdown()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dupe := filepath.Join(pageDir, "tester-dupe.md")
	if err := os.WriteFile(dupe, []byte(bug{Bug: "Tester found 0", Kind: "functional", Severity: "high", Where: []string{`role=button[name="Save"]`}}.markdown()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := pruneBugs(pageDir, c, started); err != nil {
		t.Fatal(err)
	}
	after, err := readBugs(pageDir, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != bugsPerPage+2 {
		t.Fatalf("%d bug files after the prune, want %d, the summary and the older run's file", len(after), bugsPerPage+2)
	}
	if _, err := os.Stat(stale); err != nil {
		t.Fatal("the prune removed a file an older run wrote")
	}
	raw, err := os.ReadFile(filepath.Join(pageDir, moreBugsSlug+".md"))
	if err != nil || !strings.Contains(string(raw), "15 more bugs on this page were not filed") || !strings.Contains(string(raw), "Not filed: 15 network.") {
		t.Fatalf("the summary does not carry the 10 suppressed by the write and the 5 the testers pushed out: %s", raw)
	}
	high := 0
	for _, b := range after {
		if b.Severity == "high" {
			high++
		}
	}
	if high != 5 {
		t.Fatalf("%d high bugs kept, want the 5 distinct tester bugs and not the duplicate", high)
	}
}
