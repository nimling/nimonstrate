package nimonstrate

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
)

const specBody = "---\nstory: Site home\nbase_url: http://localhost:5173\nviewport: 1440x900\nstorage: admin\ntimeout: 10s\nretries: 2\n---\n\n# Site home\n\n## Before all\n\n1. Sign in.\n   ```\n   storage load admin\n   ```\n\n## Before each\n\n```\ngo /\n```\n\n## The header names the page\n\n1. The title reads Home.\n   ```\n   expect 'role=heading[level=2]' text:Home\n   ```\n\n## The breadcrumb opens the pages\n\n1. Click Pages.\n   ```\n   click 'css=nav >> role=link[name=\"Pages\"]'\n   network wait /api/pages --status 200\n   ```\n2. A row for Home.\n   ```\n   expect 'role=row >> has-text=Home' visible\n   ```\n\n## After each\n\n```\nstorage clear\n```\n"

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
	if sc.Name != "home" || sc.BaseURL != "http://localhost:5173" || sc.Viewport != "1440x900" || sc.Storage != "admin" || sc.Timeout != "10s" || sc.Retries != "2" {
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
	cases, _, err := expandSpecs([]string{path}, runOptions{})
	if err != nil || len(cases) != 2 || cases[0].ID != "Site home › The header names the page" {
		t.Fatalf("the cases are wrong: %v %+v", err, cases)
	}
	cases, _, err = expandSpecs([]string{path}, runOptions{Grep: "breadcrumb"})
	if err != nil || len(cases) != 1 || cases[0].Test != "The breadcrumb opens the pages" {
		t.Fatalf("--grep does not filter: %v %+v", err, cases)
	}
	if _, _, err := expandSpecs([]string{path}, runOptions{Grep: "("}); cli.ExitCode(err) != cli.ExitRejected {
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
		`contain-text:"Pages"`:         {"contain-text", "Pages"},
		`checked:indeterminate`:        {"checked", "indeterminate"},
		`in-viewport:0.5`:              {"in-viewport", "0.5"},
		`js-property:value="x"`:        {"js-property", `value="x"`},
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
		how            textMatch
		ok             bool
	}{
		{"Pages  list", "Pages list", textMatch{normalize: true}, true},
		{"Pages  list", "Pages list", textMatch{}, false},
		{"Pages", "Page", textMatch{normalize: true}, false},
		{"Pages", "Page", textMatch{substring: true}, true},
		{"Pages", "pages", textMatch{ignoreCase: true}, true},
		{"Pages", "/^pag/i", textMatch{}, true},
		{"Pages", "/^pag/", textMatch{}, false},
		{"Pages", "/^pag/", textMatch{ignoreCase: true}, true},
		{"x\u200b y", "x y", textMatch{normalize: true}, true},
		{"/a/b", "/a/b", textMatch{}, true},
	} {
		if ok, err := matchText(check.actual, check.wanted, check.how); err != nil || ok != check.ok {
			t.Fatalf("%q against %q with %+v is %v", check.actual, check.wanted, check.how, ok)
		}
	}
	for _, check := range []struct {
		actual, wanted []string
		how            textMatch
		same, ok       bool
	}{
		{[]string{"Tea", "Milk"}, []string{"Tea", "Milk"}, textMatch{normalize: true}, true, true},
		{[]string{"Tea", "Milk", "Jam"}, []string{"Tea", "Jam"}, textMatch{normalize: true}, true, false},
		{[]string{"Green tea", "Milk", "Jam"}, []string{"tea", "Jam"}, textMatch{normalize: true, substring: true}, false, true},
		{[]string{"Jam", "Tea"}, []string{"Tea", "Jam"}, textMatch{normalize: true, substring: true}, false, false},
	} {
		if ok, err := matchSequence(check.actual, check.wanted, check.how, check.same); err != nil || ok != check.ok {
			t.Fatalf("%q against %q is %v", check.actual, check.wanted, ok)
		}
	}
}

func TestURLPatterns(t *testing.T) {
	for _, check := range []struct {
		pattern, url string
		ok           bool
	}{
		{"/api/pages", "http://localhost:5173/api/pages?limit=50", true},
		{"**/api/pages*", "http://localhost:5173/api/pages?limit=50", true},
		{"**/api/pages*", "http://localhost:5173/api/pages/1", false},
		{"**/api/**", "http://localhost:5173/api/pages/1", true},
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

func TestCompareImages(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 100, 10))
	b := image.NewRGBA(image.Rect(0, 0, 100, 10))
	for x := range 100 {
		for y := range 10 {
			a.Set(x, y, color.RGBA{R: 10, G: 10, B: 10, A: 255})
			b.Set(x, y, color.RGBA{R: 20, G: 10, B: 10, A: 255})
		}
	}
	options := compareOptions{threshold: 0.2}
	if problem, _, err := compareImages(encode(t, a), encode(t, b), options); err != nil || problem != "" {
		t.Fatalf("a shade below the threshold counts: %q %v", problem, err)
	}
	if problem, _, _ := compareImages(encode(t, a), encode(t, b), compareOptions{threshold: 0.01}); problem != "1000 pixels (ratio 1.00 of all image pixels) are different." {
		t.Fatalf("a lower threshold counts the shade: %q", problem)
	}
	for x := 40; x < 60; x++ {
		b.Set(x, 5, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	}
	problem, diff, err := compareImages(encode(t, a), encode(t, b), options)
	if err != nil || problem != "20 pixels (ratio 0.02 of all image pixels) are different." || len(diff) == 0 {
		t.Fatalf("a white line of 20 pixels is %q: %v", problem, err)
	}
	twenty, ratio := 20, 0.01
	if problem, _, _ := compareImages(encode(t, a), encode(t, b), compareOptions{threshold: 0.2, maxDiffPixels: &twenty}); problem != "" {
		t.Fatalf("max diff pixels 20 lets 20 through: %q", problem)
	}
	if problem, _, _ := compareImages(encode(t, a), encode(t, b), compareOptions{threshold: 0.2, maxDiffPixels: &twenty, maxDiffRatio: &ratio}); problem == "" {
		t.Fatal("the lower of max diff pixels and the ratio holds")
	}
	if problem, _, _ := compareImages(encode(t, a), encode(t, image.NewRGBA(image.Rect(0, 0, 10, 10))), options); !strings.HasPrefix(problem, "Expected an image 100px by 10px, received 10px by 10px. ") {
		t.Fatalf("a size change is %q", problem)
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

func TestExpectConsole(t *testing.T) {
	s := &Session{console: []logLine{
		{Kind: "log", Text: "ready"},
		{Kind: "warning", Text: "[Vue warn]: Extraneous non-props attributes"},
		{Kind: "exception", Text: "TypeError: x is not a function\n    at app.js:1"},
	}}
	for _, check := range []struct {
		arg    string
		not    bool
		passes bool
	}{
		{`/\[Vue warn\]|\[intlify\]/`, false, true},
		{`/\[Vue warn\]|\[intlify\]/`, true, false},
		{`/\[intlify\]/`, false, false},
		{`/\[intlify\]/`, true, true},
		{`ready`, false, true},
		{`TypeError`, false, true},
		{`typeerror`, true, true},
		{`/typeerror/i`, true, false},
	} {
		_, err := s.expect(expectRequest{Target: "page", Kind: "console", Arg: check.arg, Not: check.not, Timeout: "150ms"})
		if (err == nil) != check.passes {
			t.Fatalf("console:%s not=%v passes=%v: %v", check.arg, check.not, !check.passes, err)
		}
		if err != nil && (cli.ExitCode(err) != cli.ExitFailure || !strings.Contains(err.Error(), "console:"+check.arg)) {
			t.Fatalf("the failure does not name the assertion: %d %v", cli.ExitCode(err), err)
		}
	}
	if _, err := s.expect(expectRequest{Target: "page", Kind: "console", Arg: `/\[intlify\]/`, Timeout: "150ms"}); err == nil || !strings.Contains(err.Error(), "3 console lines, none match") {
		t.Fatalf("a failing console assertion does not say what it read: %v", err)
	}
	if _, err := s.expect(expectRequest{Target: "page", Kind: "console", Arg: `/\[Vue warn\]/`, Not: true, Timeout: "150ms"}); err == nil || !strings.Contains(err.Error(), "[Vue warn]: Extraneous") {
		t.Fatalf("a failing not console assertion does not show the line: %v", err)
	}
	if _, err := s.expect(expectRequest{Target: "css=div", Kind: "console", Arg: "x"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("console on a target is not rejected: %v", err)
	}
	if _, err := s.expect(expectRequest{Target: "page", Kind: "console", Arg: "/(/"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("an unreadable pattern is not rejected: %v", err)
	}
	s.console = nil
	if _, err := s.expect(expectRequest{Target: "page", Kind: "console", Arg: `/\[Vue warn\]/`, Not: true, Timeout: "150ms"}); err != nil {
		t.Fatalf("a cleared console still holds a line: %v", err)
	}
	if kind, arg := parseExpect(`console:/\[Vue warn\]|\[intlify\]/`); kind != "console" || arg != `/\[Vue warn\]|\[intlify\]/` {
		t.Fatalf("console parsed as %s %q", kind, arg)
	}
}

func TestCarriedValues(t *testing.T) {
	values := carried{}
	if err := values.keep("code", "request post /api/code --as code", `{"status":201,"response_body":{"data":{"id":9007199254740993,"name":"Door","tags":["a","b"],"owner":null}}}`); err != nil {
		t.Fatal(err)
	}
	filled, err := values.fill(`request get /api/code/${code.response_body.data.id} --data '{"name":"${code.response_body.data.name}","tag":"${code.response_body.data.tags.1}"}' --status ${code.status}`, false)
	if err != nil || filled != `request get /api/code/9007199254740993 --data '{"name":"Door","tag":"b"}' --status 201` {
		t.Fatalf("a value is not substituted: %v %s", err, filled)
	}
	whole, err := values.fill(`eval ${code.response_body.data.tags}`, false)
	if err != nil || whole != `eval ["a","b"]` {
		t.Fatalf("an array is not substituted as json: %v %s", err, whole)
	}
	if left, err := values.fill("expect page text:${ not a name }", false); err != nil || left != "expect page text:${ not a name }" {
		t.Fatalf("text that is no name is touched: %v %s", err, left)
	}
	if _, err := values.fill("go /${room.id}", false); err == nil || !strings.Contains(err.Error(), "room") || !strings.Contains(err.Error(), "--as room") {
		t.Fatalf("an unknown name does not fail naming it: %v", err)
	}
	if _, err := values.fill("go /${code.response_body.data.missing}", false); err == nil || !strings.Contains(err.Error(), "code") || !strings.Contains(err.Error(), "response_body.data.missing") {
		t.Fatalf("a path that is not there does not fail naming it: %v", err)
	}
	if err := values.keep("page", "go /x --as page", "<html>"); err == nil || !strings.Contains(err.Error(), "--as page") {
		t.Fatalf("output that is not json is kept: %v", err)
	}
	if _, kept := values["page"]; kept {
		t.Fatal("a failed keep left a value")
	}
	clear(values)
	if _, err := values.fill("go /${code.status}", false); err == nil {
		t.Fatal("a cleared value is still read")
	}
}

func TestTakeAs(t *testing.T) {
	args, name, err := takeAs([]string{"request", "get", "/x", "--as", "first", "--status", "200"})
	if err != nil || name != "first" || strings.Join(args, " ") != "request get /x --status 200" {
		t.Fatalf("--as is not taken out: %v %q %v", err, name, args)
	}
	args, name, err = takeAs([]string{"network", "wait", "/x", "--as=second"})
	if err != nil || name != "second" || strings.Join(args, " ") != "network wait /x" {
		t.Fatalf("--as= is not taken out: %v %q %v", err, name, args)
	}
	if _, name, err := takeAs([]string{"go", "/x"}); err != nil || name != "" {
		t.Fatalf("a line without --as is changed: %v %q", err, name)
	}
	if _, _, err := takeAs([]string{"go", "/x", "--as"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("--as without a name is not rejected: %v", err)
	}
	if _, _, err := takeAs([]string{"go", "/x", "--as", "two words"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("a name that is not a word is not rejected: %v", err)
	}
}

func TestWorkerLineCarriesValues(t *testing.T) {
	pinHome(t)

	w := &worker{session: "s", values: carried{"code": map[string]any{"id": "abc"}}}
	args, name, err := w.line("request get /api/code/${code.id} --as again", &story{Timeout: "3s"})
	if err != nil || name != "again" || strings.Join(args, " ") != "request get /api/code/abc --session s --timeout 3s" {
		t.Fatalf("a line is not filled and stripped: %v %q %v", err, name, args)
	}
	if _, _, err := w.line("go /${gone.id}", &story{}); err == nil {
		t.Fatal("a line with an unknown name is built")
	}
}

const carriedPage = "<!doctype html><title>Static</title><h1>Static</h1>"

func carriedServer(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/noisy.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, carriedPage+"<script>console.warn('[Vue warn]: made on load')</script>")
	})
	mux.HandleFunc("/clean.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, carriedPage)
	})
	mux.HandleFunc("/api/code", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"data":{"id":"c1","name":"Door"}}`)
	})
	mux.HandleFunc("/api/code/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/code/c1" && r.URL.Path != "/api/name/Door" {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = io.WriteString(w, `{"data":{"id":"c1","name":"Door"}}`)
	})
	mux.HandleFunc("/api/name/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/name/Door" {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = io.WriteString(w, `{"data":{"name":"Door"}}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestRunnerGatesConsoleAndCarriesValues(t *testing.T) {
	if installedPath(kindNamed(testBrowser)) == "" {
		t.Skip("no browser to run the tests in: " + testBrowser + " is not installed")
	}
	pkg, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.MkdirTemp("/tmp", "nimon")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Cleanup(func() { quitBrowsers(t, home) })
	binary := filepath.Join(home, "nimon")
	build := exec.Command("go", "build", "-o", binary, "github.com/nimling/nimonstrate")
	build.Dir = pkg
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the binary does not build: %v\n%s", err, out)
	}
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", filepath.Join(home, "tmp"))
	if err := os.MkdirAll(filepath.Join(home, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	clearSettings(t)
	t.Setenv("NIMON_NO_BANNER", "true")
	t.Setenv("NIMON_NO_COLOR", "true")
	t.Setenv("NIMON_BROWSER", testBrowser)
	t.Setenv("NIMON_HEADLESS", "true")
	t.Setenv("NIMON_BROWSER_ARGS", mockKeychain)
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(filepath.Join(work, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	server := carriedServer(t)
	head := "---\nstory: Gate\nbase_url: " + server.URL + "\ntimeout: 1500ms\n---\n\n# Gate\n"
	good := head + "\n## Before all\n\n```\nrequest post /api/code --data '{\"name\":\"Door\"}' --status 201 --as suite\n```\n" +
		"\n## This test reads its own warning\n\n```\ngo /noisy.html\nexpect page 'console:/\\[Vue warn\\]/'\n```\n" +
		"\n## This test reads nothing of the one before\n\n```\ngo /clean.html\nexpect page 'console:/\\[Vue warn\\]|\\[intlify\\]/' --not\nrequest get /api/code/${suite.response_body.data.id} --status 200\n```\n" +
		"\n## A kept value reads back\n\n```\nrequest post /api/code --data '{\"name\":\"Door\"}' --status 201 --as code\nrequest get /api/code/${code.response_body.data.id} --status 200 --as again\nrequest get /api/name/${again.response_body.data.name} --status 200\nrequest get /api/code/${suite.response_body.data.id} --status 200\neval '() => { const n = 2; return `${n}` }'\nexpect page 'js:() => { const n = 2; return `${n}` === \"2\" }'\n```\n"
	bad := head + "\n## A kept value is read\n\n```\nrequest post /api/code --data '{\"name\":\"Door\"}' --as kept\n```\n" +
		"\n## A value of the test before is gone\n\n```\nrequest get /api/code/${kept.response_body.data.id}\n```\n" +
		"\n## A name nothing kept fails the step\n\n```\nrequest get /api/code/${nothing.id}\n```\n" +
		"\n## A warning fails the gate\n\n```\ngo /noisy.html\nexpect page 'console:/\\[Vue warn\\]/' --not\n```\n"
	for name, body := range map[string]string{"good.nimon.md": good, "bad.nimon.md": bad} {
		if err := os.WriteFile(filepath.Join(work, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := exec.Command(binary, "tests", "run", "good.nimon.md", "bad.nimon.md", "--workers", "1", "--retries", "0", "--trace", "off", "--reporter", "json", "--output", filepath.Join(work, "out"))
	run.Dir = work
	out, _ := run.CombinedOutput()
	raw, err := os.ReadFile(filepath.Join(work, "out", "results.json"))
	if err != nil {
		t.Fatalf("the run wrote no results: %v\n%s", err, out)
	}
	var summary runSummary
	if err := json.Unmarshal(raw, &summary); err != nil {
		t.Fatal(err)
	}
	got := map[string]caseResult{}
	for _, result := range summary.Results {
		got[result.Test] = result
	}
	for _, name := range []string{"This test reads its own warning", "This test reads nothing of the one before", "A kept value reads back"} {
		if result := got["Gate › "+name]; result.Status != statusPass {
			t.Fatalf("%s did not pass: %s\n%s", name, result.Error, out)
		}
	}
	if result := got["Gate › A kept value is read"]; result.Status != statusPass {
		t.Fatalf("a --as line failed: %s\n%s", result.Error, out)
	}
	for name, wanted := range map[string]string{
		"A value of the test before is gone": "kept",
		"A name nothing kept fails the step": "nothing",
		"A warning fails the gate":           "console:/\\[Vue warn\\]/",
	} {
		result := got["Gate › "+name]
		if result.Status != statusFail || !strings.Contains(result.Error, wanted) {
			t.Fatalf("%s should fail naming %s: %s %s", name, wanted, result.Status, result.Error)
		}
	}
}

func TestScriptLinesKeepUnboundNames(t *testing.T) {
	pinHome(t)

	for line, want := range map[string]bool{
		"eval '() => `${n}`'":                true,
		"eval":                               true,
		"expect page js:\"`${n}` === '2'\"":  true,
		"expect page 'js:`${n}`' --not":      true,
		"expect page js:`${n}` --timeout 1s": true,
		"expect page text:${n}":              false,
		"expect page title:${n}":             false,
		"request get /api/${n}":              false,
		"evaluate ${n}":                      false,
		"go /${n}":                           false,
	} {
		if scriptLine(line) != want {
			t.Fatalf("%s: script line is %v", line, !want)
		}
	}
	values := carried{"code": map[string]any{"id": "abc"}}
	filled, err := values.fill("eval '() => { const n = 2; return `${n} of ${code.id}` }'", true)
	if err != nil || filled != "eval '() => { const n = 2; return `${n} of abc` }'" {
		t.Fatalf("an unbound name is not left for the page while a bound one is filled: %v %s", err, filled)
	}
	if _, err := values.fill("eval ${code.missing}", true); err == nil || !strings.Contains(err.Error(), "code") {
		t.Fatalf("a bound name with no such path does not fail in a script: %v", err)
	}
	if _, err := values.fill("expect page text:${n}", false); err == nil || !strings.Contains(err.Error(), "no value is called n") {
		t.Fatalf("an unbound name outside a script does not fail naming it: %v", err)
	}
	w := &worker{session: "s", values: carried{}}
	args, _, err := w.line("expect page 'js:`${n}` === `2`'", &story{})
	if err != nil || args[2] != "js:`${n}` === `2`" {
		t.Fatalf("a js assertion is not left alone: %v %q", err, args)
	}
	if _, _, err := w.line("expect page text:${n}", &story{}); err == nil {
		t.Fatal("an unbound name in a plain assertion is built")
	}
}

func TestBeforeAllValuesReachEveryTest(t *testing.T) {
	pinHome(t)

	w := &worker{session: "s", values: carried{"own": map[string]any{"id": "t1"}}, shared: map[string]carried{
		"a.nimon.md": {"suite": map[string]any{"id": "s1"}, "own": map[string]any{"id": "old"}},
	}}
	args, _, err := w.line("go /${suite.id}/${own.id}", &story{Path: "a.nimon.md"})
	if err != nil || args[1] != "/s1/t1" {
		t.Fatalf("a before all value is not read beside the test's own, which wins: %v %q", err, args)
	}
	if _, _, err := w.line("go /${suite.id}", &story{Path: "b.nimon.md"}); err == nil {
		t.Fatal("a before all value of one file is read in another")
	}
	clear(w.values)
	if args, _, err := w.line("go /${suite.id}", &story{Path: "a.nimon.md"}); err != nil || args[1] != "/s1" {
		t.Fatalf("a before all value does not outlive the test: %v %q", err, args)
	}
	if _, _, err := w.line("go /${own.id}", &story{Path: "b.nimon.md"}); err == nil {
		t.Fatal("a value of the test outlives it")
	}
}

func TestPlaywrightMatchers(t *testing.T) {
	probes := map[string]string{
		`"empty",""`:                  `{"found":true,"value":true}`,
		`"in-viewport",""`:            `{"found":true,"value":0.4}`,
		`"indeterminate",""`:          `{"found":true,"value":true}`,
		`"checked",""`:                `{"found":true,"value":"error"}`,
		`"role",""`:                   `{"found":true,"value":"button"}`,
		`"accessible-name",""`:        `{"found":true,"value":"Save  draft"}`,
		`"accessible-description",""`: `{"found":true,"value":"Keeps it"}`,
		`"id",""`:                     `{"found":true,"value":"save"}`,
		`"js-property","dataset"`:     `{"found":true,"value":{"state":"open"}}`,
		`"values",""`:                 `{"found":true,"value":["s","l"]}`,
		`"class",""`:                  `{"found":true,"value":"btn primary big"}`,
		`"text",""`:                   `{"found":true,"value":"  Save\n draft "}`,
		`"text","inner"`:              `{"found":true,"value":"SAVE DRAFT"}`,
	}
	driven := &pageDriver{overlay: func(frame string, expression string) string {
		for key, reply := range probes {
			if strings.HasSuffix(expression, ","+key+")") {
				return reply
			}
		}
		if strings.Contains(expression, "__nimonstrate.texts(") {
			return `["Tea","Green tea","Jam"]`
		}
		if strings.Contains(expression, "__nimonstrate.matchAria(") {
			return `{"found":true,"matches":` + strconv.FormatBool(strings.Contains(expression, "Shop")) + `,"received":"- heading \"Shop\""}`
		}
		return ""
	}}
	s := &Session{driver: driven}
	holds := func(kind string, arg string, change func(*expectRequest)) bool {
		t.Helper()
		request := expectRequest{Target: "css=#x", Kind: kind, Arg: arg}
		if change != nil {
			change(&request)
		}
		check, err := s.assertion(request)
		if err != nil {
			t.Fatalf("%s:%s is refused: %v", kind, arg, err)
		}
		ok, _, err := check()
		if err != nil {
			t.Fatalf("%s:%s fails: %v", kind, arg, err)
		}
		return ok
	}
	ignoreCase := func(request *expectRequest) { request.IgnoreCase = true }
	inner := func(request *expectRequest) { request.UseInnerText = true }
	for _, check := range []struct {
		kind, arg string
		change    func(*expectRequest)
		want      bool
	}{
		{"empty", "", nil, true},
		{"in-viewport", "", nil, true},
		{"in-viewport", "0.5", nil, false},
		{"checked", "indeterminate", nil, true},
		{"role", "button", nil, true},
		{"role", "link", nil, false},
		{"accessible-name", "Save draft", nil, true},
		{"accessible-name", "save draft", ignoreCase, true},
		{"accessible-name", "/^Save/", nil, true},
		{"accessible-description", "Keeps it", nil, true},
		{"id", "save", nil, true},
		{"js-property", `dataset={"state":"open"}`, nil, true},
		{"js-property", `dataset={"state":"shut"}`, nil, false},
		{"values", `["s","/^l/"]`, nil, true},
		{"values", `["s"]`, nil, false},
		{"contain-class", "primary btn", nil, true},
		{"contain-class", "primary wide", nil, false},
		{"text", "Save draft", nil, true},
		{"text", "Save", nil, false},
		{"contain-text", "ave dr", nil, true},
		{"text", "save draft", inner, false},
		{"text", "save draft", func(request *expectRequest) { request.UseInnerText, request.IgnoreCase = true, true }, true},
		{"text", `["Tea","Green tea","Jam"]`, nil, true},
		{"text", `["Tea","Jam"]`, nil, false},
		{"contain-text", `["tea","Jam"]`, nil, true},
		{"contain-text", `["Jam","Tea"]`, nil, false},
		{"aria", `- heading "Shop"`, nil, true},
		{"aria", `- heading "Cart"`, nil, false},
	} {
		if got := holds(check.kind, check.arg, check.change); got != check.want {
			t.Errorf("%s:%s holds %v, want %v", check.kind, check.arg, got, check.want)
		}
	}
	if check, err := s.assertion(expectRequest{Target: "css=#x", Kind: "checked"}); err != nil {
		t.Fatal(err)
	} else if _, _, err := check(); err == nil || !strings.Contains(err.Error(), "not a checkbox or radio button") {
		t.Fatalf("checked on a button is %v", err)
	}
	for _, bad := range []expectRequest{{Kind: "contain-class", Arg: "/x/"}, {Kind: "js-property", Arg: "a=nope"}, {Kind: "values", Arg: "a,b"}, {Kind: "in-viewport", Arg: "2"}, {Kind: "checked", Arg: "maybe"}, {Kind: "aria"}} {
		bad.Target = "css=#x"
		if _, err := s.assertion(bad); err == nil {
			t.Errorf("%s:%s is accepted", bad.Kind, bad.Arg)
		}
	}
}

func TestURLAndTitleMatchInFull(t *testing.T) {
	t.Setenv("NIMON_BASE_URL", "http://localhost:5173")
	s := &Session{driver: &channelDriver{location: "http://localhost:5173/pages/12"}}
	for _, check := range []struct {
		kind, arg string
		want      bool
	}{
		{"url", "/pages/12", true},
		{"url", "/pages", false},
		{"url", "http://localhost:5173/pages/12", true},
		{"url", "**/pages/*", true},
		{"url", `/pages\/\d+$/`, true},
		{"title", "Shop", true},
		{"title", "Sho", false},
		{"title", "/^sho/i", true},
	} {
		check := check
		assert, err := s.assertion(expectRequest{Target: "page", Kind: check.kind, Arg: check.arg})
		if err != nil {
			t.Fatal(err)
		}
		if ok, _, err := assert(); err != nil || ok != check.want {
			t.Errorf("%s:%s holds %v: %v", check.kind, check.arg, ok, err)
		}
	}
	reply, err := s.expect(expectRequest{Target: "page", Kind: "title", Arg: "Cart", Timeout: "0", Message: "the shop title"})
	if err == nil || !strings.HasPrefix(err.Error(), "the shop title\nexpected the page title:Cart") {
		t.Fatalf("a custom message does not head the failure: %v %v", reply, err)
	}
}
