package nimonstrate

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimling/nimbody/cli"
)

const specBody = "---\nstory: Hvergel home\nbase_url: http://localhost:8090\nviewport: 1440x900\nstorage: admin\ntimeout: 10s\nretries: 2\n---\n\n# Hvergel home\n\n## Before all\n\n1. Sign in.\n   ```\n   storage load admin\n   ```\n\n## Before each\n\n```\ngo /\n```\n\n## The header names the page\n\n1. The title reads Home.\n   ```\n   expect 'role=heading[level=2]' exact:Home\n   ```\n\n## The breadcrumb opens the pages\n\n1. Click Pages.\n   ```\n   click 'css=nav >> role=link[name=\"Pages\"]'\n   network wait /api/pages --status 200\n   ```\n2. A row for Home.\n   ```\n   expect 'role=row >> has-text=Home' visible\n   ```\n\n## After each\n\n```\nstorage clear\n```\n"

func writeSpecFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "home"+specSuffix)
	if err := os.WriteFile(path, []byte(specBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseSpecSectionsAndFixtures(t *testing.T) {
	path := writeSpecFile(t)
	sc, err := parseStory(path)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Name != "home" || sc.BaseURL != "http://localhost:8090" || sc.Viewport != "1440x900" || sc.Storage != "admin" || sc.Timeout != "10s" || sc.Retries != "2" {
		t.Fatalf("the fixtures are not read: %+v", sc)
	}
	if len(sc.Tests) != 2 || sc.Tests[1].Name != "The breadcrumb opens the pages" || len(sc.Tests[1].Steps) != 2 || len(sc.Tests[1].Steps[0].Commands) != 2 {
		t.Fatalf("the tests are not read: %+v", sc.Tests)
	}
	if len(sc.Hooks["before all"]) != 1 || len(sc.Hooks["before each"]) != 1 || sc.Hooks["before each"][0].Commands[0] != "go /" || len(sc.Hooks["after each"]) != 1 {
		t.Fatalf("the hooks are not read, a bare fence is not a step: %+v", sc.Hooks)
	}
	sc.Path = filepath.Join(filepath.Dir(path), "again"+specSuffix)
	if err := writeStory(sc); err != nil {
		t.Fatal(err)
	}
	again, err := parseStory(sc.Path)
	if err != nil || len(again.Tests) != 2 || len(again.Hooks) != 3 || again.Storage != "admin" || again.Tests[1].Steps[1].Commands[0] != "expect 'role=row >> has-text=Home' visible" {
		t.Fatalf("a written spec does not read back: %v %+v", err, again)
	}
}

func TestExpandAndFilterSpecs(t *testing.T) {
	path := writeSpecFile(t)
	cases, err := expandSpecs([]string{path}, "")
	if err != nil || len(cases) != 2 || cases[0].ID != "Hvergel home › The header names the page" {
		t.Fatalf("the cases are wrong: %v %+v", err, cases)
	}
	cases, err = expandSpecs([]string{path}, "breadcrumb")
	if err != nil || len(cases) != 1 || cases[0].Test != "The breadcrumb opens the pages" {
		t.Fatalf("--grep does not filter: %v %+v", err, cases)
	}
	if _, err := expandSpecs([]string{path}, "("); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("an unreadable --grep is not rejected: %v", err)
	}
}

func TestGatherFindsSpecFilesAndTagIDs(t *testing.T) {
	pinHome(t)
	dir := filepath.Join(workDir(), "tests", "web")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"home" + specSuffix, "notes.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(specBody), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, tags, err := gatherSpecs(nil)
	if err != nil || len(files) != 1 || !strings.HasSuffix(files[0], "home"+specSuffix) || len(tags) != 0 {
		t.Fatalf("discovery is wrong: %v %v %v", err, files, tags)
	}
	files, tags, err = gatherSpecs([]string{"tests", "checkout/coupon"})
	if err != nil || len(files) != 1 || len(tags) != 1 || tags[0] != "checkout/coupon" {
		t.Fatalf("a directory and a tag id are not told apart: %v %v %v", err, files, tags)
	}
}

func TestTestsListAndRunFlags(t *testing.T) {
	pinHome(t)
	dir := filepath.Join(workDir(), "tests")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "home"+specSuffix), []byte(specBody), 0o644); err != nil {
		t.Fatal(err)
	}
	var rows []specRow
	jsonCLI(t, &rows, "tests", "list", "--grep", "header")
	if len(rows) != 1 || rows[0].Steps != 1 || rows[0].File != filepath.Join("tests", "home"+specSuffix) {
		t.Fatalf("tests list printed %+v", rows)
	}
	if code, _, _ := runCLI(t, "tests", "run", "--grep", "nothing matches this"); code != cli.ExitRejected {
		t.Fatalf("a run with no test exits %d, not 2", code)
	}
	if code, _, _ := runCLI(t, "tests", "run", "--trace", "sometimes"); code != cli.ExitRejected {
		t.Fatalf("an unknown --trace exits %d, not 2", code)
	}
	for _, flag := range []string{"workers", "retries", "grep", "reporter", "output", "trace", "video", "headed", "update-snapshots"} {
		if testsRunCmd.Flags().Lookup(flag) == nil {
			t.Fatalf("tests run has no --%s", flag)
		}
	}
	for _, name := range []string{"fill", "check", "uncheck", "eval", "storage", "expect"} {
		if found, _, err := rootCmd.Find([]string{name}); err != nil || found.Name() != name {
			t.Fatalf("there is no %s command", name)
		}
	}
}

func TestExpectGrammar(t *testing.T) {
	for text, want := range map[string][2]string{
		`text:Home`:                    {"text", "Home"},
		`exact:"Pages"`:                {"exact", "Pages"},
		`js:"a.value === 'Hom'"`:       {"js", "a.value === 'Hom'"},
		`attr:data-state=open`:         {"attr", "data-state=open"},
		`count>=2`:                     {"count", ">=2"},
		`screenshot:pages-heading`:     {"screenshot", "pages-heading"},
		`css:color=rgb(255, 255, 255)`: {"css", "color=rgb(255, 255, 255)"},
	} {
		if kind, arg := parseExpect(text); kind != want[0] || arg != want[1] {
			t.Fatalf("%s parsed as %s %q", text, kind, arg)
		}
	}
	for _, check := range []struct {
		actual, wanted string
		exact, ok      bool
	}{
		{"Pages  list", "Pages list", true, true},
		{"Pages", "Page", true, false},
		{"Pages", "Page", false, true},
		{"Pages", "/^pag/i", false, true},
		{"Pages", "/^pag/", false, false},
	} {
		if ok, err := matchText(check.actual, check.wanted, check.exact); err != nil || ok != check.ok {
			t.Fatalf("%q against %q exact %v is %v", check.actual, check.wanted, check.exact, ok)
		}
	}
}

func TestURLPatterns(t *testing.T) {
	for _, check := range []struct {
		pattern, url string
		ok           bool
	}{
		{"/api/pages", "http://localhost:8090/api/pages?limit=50", true},
		{"**/api/pages*", "http://localhost:8090/api/pages?limit=50", true},
		{"**/api/pages*", "http://localhost:8090/api/pages/1", false},
		{"**/api/**", "http://localhost:8090/api/pages/1", true},
		{"/pages\\/\\d+$/", "http://x/pages/12", true},
	} {
		match, err := urlMatcher(check.pattern)
		if err != nil || match.MatchString(check.url) != check.ok {
			t.Fatalf("%s against %s should be %v: %v", check.pattern, check.url, check.ok, err)
		}
	}
}

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestPixelDiff(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 100, 10))
	b := image.NewRGBA(image.Rect(0, 0, 100, 10))
	for x := range 100 {
		for y := range 10 {
			a.Set(x, y, color.RGBA{R: 10, G: 10, B: 10, A: 255})
			b.Set(x, y, color.RGBA{R: 20, G: 10, B: 10, A: 255})
		}
	}
	if share, _, err := pixelDiff(encode(t, a), encode(t, b)); err != nil || share != 0 {
		t.Fatalf("a shade below the threshold counts: %v %v", share, err)
	}
	b.Set(0, 0, color.RGBA{R: 255, A: 255})
	b.Set(1, 0, color.RGBA{R: 255, A: 255})
	if share, diff, err := pixelDiff(encode(t, a), encode(t, b)); err != nil || share != 0.002 || len(diff) == 0 {
		t.Fatalf("two of a thousand pixels are %v: %v", share, err)
	}
	if _, _, err := pixelDiff(encode(t, a), encode(t, image.NewRGBA(image.Rect(0, 0, 10, 10)))); err == nil {
		t.Fatal("a size change is not a failure")
	}
}

func TestJUnitReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "junit.xml")
	results := []caseResult{{Test: "a › one", Status: statusPass, Ms: 1200, File: "x.nimon.md"}, {Test: "a › two", Status: statusFail, Ms: 300, File: "x.nimon.md", Error: "expected the page title:x"}}
	if err := writeJUnit(path, results, 1500); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	text := string(raw)
	if !strings.Contains(text, `<testsuites tests="2" failures="1" time="1.500">`) || !strings.Contains(text, `<failure message="expected the page title:x">`) || !strings.Contains(text, `time="1.500"`) {
		t.Fatalf("the junit report is wrong: %s", text)
	}
	summary, _ := json.Marshal(runSummary{Results: results})
	if !strings.Contains(string(summary), `"status":"failed"`) {
		t.Fatalf("the json report has no status: %s", summary)
	}
}
