package nimonstrate

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

type channelDriver struct {
	driver
	location string
}

func (d *channelDriver) pageInfo() (string, string) { return d.location, "Shop" }

func openChannel(t *testing.T) (*channel, net.Conn) {
	t.Helper()
	pinHome(t)
	s := &Session{driver: &channelDriver{location: "http://shop.test/pages"}}
	c, err := s.channelOpen()
	if err != nil {
		t.Fatal(err)
	}
	conn, _, _, err := ws.Dial(context.Background(), "ws://"+c.listener.Addr().String()+channelPath+"?token="+c.token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return c, conn
}

func speak(t *testing.T, conn net.Conn, message channelMessage) channelMessage {
	t.Helper()
	raw, _ := json.Marshal(message)
	if err := wsutil.WriteClientText(conn, raw); err != nil {
		t.Fatal(err)
	}
	reply, err := wsutil.ReadServerText(conn)
	if err != nil {
		t.Fatal(err)
	}
	var answer channelMessage
	if err := json.Unmarshal(reply, &answer); err != nil {
		t.Fatal(err)
	}
	return answer
}

func TestChannelDispatchesAMethodOntoTheOneOpTable(t *testing.T) {
	ops["probe.channel"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[map[string]string](payload)
		return map[string]string{"echo": request["word"]}, err
	}
	t.Cleanup(func() { delete(ops, "probe.channel") })
	c, conn := openChannel(t)
	run := c.begin()

	answer := speak(t, conn, channelMessage{ID: 1, GUID: pageGUID, Method: "probe.channel", Params: json.RawMessage(`{"word":"tea"}`)})
	if answer.ID != 1 || answer.Error != "" || string(answer.Result) != `{"echo":"tea"}` || answer.URL != "http://shop.test/pages" {
		t.Fatalf("a method does not reach its op: %+v", answer)
	}
	if len(run.steps) != 1 || !strings.HasPrefix(run.steps[0].Command, "probe.channel ") || !run.steps[0].OK {
		t.Fatalf("the call is not a step of the run: %+v", run.steps)
	}

	answer = speak(t, conn, channelMessage{ID: 2, GUID: pageGUID, Method: "page.screenshotAll"})
	if answer.ID != 2 || !strings.Contains(answer.Error, "page.screenshotAll is not supported by nimon") {
		t.Fatalf("an unknown method does not fail with its name: %+v", answer)
	}
}

func TestChannelRunnerMessagesCloseTheRun(t *testing.T) {
	c, conn := openChannel(t)
	run := c.begin()

	speak(t, conn, channelMessage{ID: 1, GUID: runnerGUID, Method: "step", Params: json.RawMessage(`{"title":"open the cart","ms":12,"error":"boom"}`)})
	if len(run.steps) != 1 || run.steps[0].Command != "step open the cart" || run.steps[0].OK || run.steps[0].Output != "boom" {
		t.Fatalf("a step is not kept: %+v", run.steps)
	}
	answer := speak(t, conn, channelMessage{ID: 2, GUID: runnerGUID, Method: "done", Params: json.RawMessage(`{"status":"passed"}`)})
	select {
	case <-run.done:
	default:
		t.Fatalf("done does not close the run: %+v", answer)
	}
	if string(run.report) != `{"status":"passed"}` {
		t.Fatalf("the report is lost: %s", run.report)
	}
	if answer := speak(t, conn, channelMessage{ID: 3, GUID: runnerGUID, Method: "pause"}); !strings.Contains(answer.Error, "pause is not a runner method") {
		t.Fatalf("an unknown runner method is accepted: %+v", answer)
	}
}

func TestChannelKeepsOneRunnerPerFileAndPushesItsEvents(t *testing.T) {
	c, conn := openChannel(t)
	if answer := speak(t, conn, channelMessage{ID: 1, GUID: runnerGUID, Method: "closed"}); !strings.Contains(answer.Error, "never said it was ready") {
		t.Fatalf("closed before ready is accepted: %+v", answer)
	}
	if answer := speak(t, conn, channelMessage{ID: 2, GUID: runnerGUID, Method: "ready", Params: json.RawMessage(`{"file":"e2e/b.spec.ts"}`)}); !strings.Contains(answer.Error, "no runner is open for e2e/b.spec.ts") {
		t.Fatalf("a runner nobody opened is accepted: %+v", answer)
	}
	runner := &specRunner{ready: make(chan json.RawMessage, 1), closed: make(chan json.RawMessage, 1)}
	c.runners["e2e/a.spec.ts"] = runner
	speak(t, conn, channelMessage{ID: 3, GUID: runnerGUID, Method: "ready", Params: json.RawMessage(`{"file":"e2e/a.spec.ts","tests":[]}`)})
	if got := <-runner.ready; !strings.Contains(string(got), `"tests":[]`) {
		t.Fatalf("the list of the runner is lost: %s", got)
	}
	if err := runner.send(channelMessage{GUID: runnerGUID, Method: "run", Params: json.RawMessage(`{"test":4}`)}); err != nil {
		t.Fatal(err)
	}
	raw, err := wsutil.ReadServerText(conn)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"guid":"runner","method":"run","params":{"test":4}}` {
		t.Fatalf("an event is not in Playwright's shape: %s", raw)
	}
	speak(t, conn, channelMessage{ID: 4, GUID: runnerGUID, Method: "closed", Params: json.RawMessage(`{"error":"after all broke"}`)})
	if got := <-runner.closed; !strings.Contains(string(got), "after all broke") {
		t.Fatalf("the close report is lost: %s", got)
	}
}

func TestChannelRefusesASocketWithoutItsToken(t *testing.T) {
	c, _ := openChannel(t)
	_, _, _, err := ws.Dial(context.Background(), "ws://"+c.listener.Addr().String()+channelPath+"?token=guess")
	if err == nil {
		t.Fatal("a socket with the wrong token is let in")
	}
}

func TestSpecServedWithItsImportsBundled(t *testing.T) {
	pinHome(t)
	root := workDir()
	if err := os.MkdirAll(filepath.Join(root, "e2e"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"e2e/helper.ts":    "export const route: string = '/api/items'\n",
		"e2e/shop.spec.ts": "import { test, expect } from '@playwright/test'\nimport { fileURLToPath } from 'node:url'\nimport { route } from './helper'\ntest('x', async ({ page }) => { await page.goto(route); void expect; void fileURLToPath })\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &Session{driver: &channelDriver{}}
	c, err := s.channelOpen()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(c.spec))
	t.Cleanup(server.Close)

	get := func(path string, accept string) (int, string) {
		request, _ := http.NewRequest(http.MethodGet, server.URL+path, nil)
		request.Header.Set("Accept", accept)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var body strings.Builder
		buffer := make([]byte, 4096)
		for {
			n, err := response.Body.Read(buffer)
			body.Write(buffer[:n])
			if err != nil {
				break
			}
		}
		return response.StatusCode, body.String()
	}

	status, page := get(specPath+"e2e/shop.spec.ts?channel=1", "text/html")
	if status != http.StatusOK || !strings.Contains(page, "boot(location.pathname + location.search)") || !strings.Contains(page, clientPath) {
		t.Fatalf("a navigation to a spec is not the runner page: %d %s", status, page)
	}
	status, script := get(specPath+"e2e/shop.spec.ts?channel=1", "*/*")
	if status != http.StatusOK || !strings.Contains(script, `from "`+clientPath+`"`) || !strings.Contains(script, "/api/items") || strings.Contains(script, "@playwright/test") {
		t.Fatalf("the spec is not bundled onto the one client module: %d %s", status, script)
	}
	if status, _ := get(specPath+"../../etc/passwd.ts", "*/*"); status != http.StatusForbidden {
		t.Fatalf("a path outside the project is served: %d", status)
	}
	if status, _ := get(specPath+"e2e/notes.md", "*/*"); status != http.StatusForbidden {
		t.Fatalf("a file that is no spec source is served: %d", status)
	}
	if status, client := get(clientPath, "*/*"); status == http.StatusOK && !strings.Contains(client, "boot") {
		t.Fatalf("the client module is not served: %d", status)
	}
}

func TestScriptsAreFoundBesideMarkdownTests(t *testing.T) {
	pinHome(t)
	root := workDir()
	files := map[string]string{
		"tests/home.nimon.md":      specBody,
		"tests/shop.spec.ts":       "import { test } from '@playwright/test'\n",
		"tests/title.nimon.ts":     "test('x', async () => {})\n",
		"tests/unit.test.ts":       "import { describe, it } from 'vitest'\n",
		"tests/own.test.ts":        "import { test } from '@playwright/test'\n",
		"node_modules/p/x.spec.ts": "import { test } from '@playwright/test'\n",
	}
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := specFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range found {
		names = append(names, filepath.Base(file))
	}
	if strings.Join(names, " ") != "home.nimon.md own.test.ts shop.spec.ts title.nimon.ts" {
		t.Fatalf("the files found are %v", names)
	}
}

func TestClientCallsOnlyOpsTheDaemonHas(t *testing.T) {
	source, err := filepath.Glob(filepath.Join("..", "packages", "nimonstrate-vite", "src", "client", "*.ts"))
	if err != nil || len(source) == 0 {
		t.Fatalf("the client source is not found: %v", err)
	}
	direct := regexp.MustCompile(`call(?:<[^>]*>)?\('([a-z.]+)'`)
	desktop := regexp.MustCompile(`act\('([a-z]+)'`)
	used := map[string]bool{}
	for _, file := range source {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range direct.FindAllStringSubmatch(string(raw), -1) {
			used[found[1]] = true
		}
		for _, found := range desktop.FindAllStringSubmatch(string(raw), -1) {
			used["desktop."+found[1]] = true
		}
	}
	if len(used) < 15 {
		t.Fatalf("the client calls too few ops to be the client: %v", used)
	}
	for name := range used {
		if _, found := ops[name]; !found {
			t.Errorf("the client calls %s and the daemon has no such op", name)
		}
	}
}

func fixtureRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "packages", "nimonstrate-vite", "test", "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func buildBinary(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "nimon")
	build := exec.Command("go", "build", "-o", binary, "github.com/nimling/nimonstrate")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the binary does not build: %v\n%s", err, out)
	}
	return binary
}

func browserFor(t *testing.T, binary string) {
	t.Helper()
	if testing.Short() {
		t.Skip("a browser run is skipped with -short")
	}
	if _, err := os.Stat("/Applications/Brave Browser.app"); err != nil {
		t.Skip("Brave is not installed")
	}
	shortHome(t)
	t.Cleanup(func() { stopBrowser(t) })
}

func inheritedEnv() []string {
	set := map[string]bool{}
	for _, key := range SettingKeys() {
		set[key] = true
	}
	var kept []string
	for _, pair := range os.Environ() {
		if name, _, _ := strings.Cut(pair, "="); !set[name] {
			kept = append(kept, pair)
		}
	}
	return kept
}

func nimonEnv(t *testing.T, extra []string) []string {
	return append(append(inheritedEnv(), "NIMON_BROWSER=Brave", "NIMON_PROFILE="+testProfile(t), "NIMON_HEADLESS=true", "NIMON_BROWSER_ARGS="+mockKeychain), extra...)
}

func TestABrowserOfATestNeverAsksTheKeychain(t *testing.T) {
	t.Setenv("NIMON_BROWSER_ARGS", "")
	env := nimonEnv(t, nil)
	if !slices.Contains(env, "NIMON_BROWSER_ARGS="+mockKeychain) || slices.Contains(env, "NIMON_BROWSER_ARGS=") {
		t.Fatalf("a test run of the binary launches its browser without %s: %v", mockKeychain, env)
	}
}

func nimon(t *testing.T, binary string, dir string, env []string, args ...string) (int, string) {
	t.Helper()
	command := exec.Command(binary, append(args, "--no-banner", "--no-color")...)
	command.Dir = dir
	command.Env = nimonEnv(t, env)
	out, err := command.CombinedOutput()
	if err == nil {
		return 0, string(out)
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode(), string(out)
	}
	t.Fatal(err)
	return -1, ""
}

func testProfile(t *testing.T) string {
	return "nimon-test-" + shortHash(t.Name())
}

func stopBrowser(t *testing.T) {
	t.Helper()
	profile, err := profileDir(testProfile(t))
	if err != nil {
		t.Fatal(err)
	}
	quitBrowsers(t, profile)
	_ = os.RemoveAll(profile)
}

func shopApp(t *testing.T) *httptest.Server {
	t.Helper()
	page, err := os.ReadFile(filepath.Join(fixtureRoot(t), "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("/api/items", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			body["id"] = 3
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(body)
			return
		}
		_, _ = w.Write([]byte(`[{"name":"Tea"},{"name":"Coffee"}]`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func summaryOf(t *testing.T, dir string, out string) runSummary {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil {
		t.Fatalf("no results: %v\n%s", err, out)
	}
	var summary runSummary
	if err := json.Unmarshal(raw, &summary); err != nil {
		t.Fatal(err)
	}
	return summary
}

func TestScriptSpecsRunWhereNoFrontendEngineServesThem(t *testing.T) {
	binary := buildBinary(t)
	browserFor(t, binary)
	app := shopApp(t)
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"e2e", "fail"} {
		if err := os.CopyFS(filepath.Join(project, folder), os.DirFS(filepath.Join(fixtureRoot(t), folder))); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"NIMON_BASE_URL=" + app.URL}

	output := t.TempDir()
	code, out := nimon(t, binary, project, env, "tests", "run", "e2e", "--reporter", "list,json", "--output", output, "--workers", "2")
	summary := summaryOf(t, output, out)
	if code != 0 || summary.Passed != 4 || summary.Skipped != 1 || summary.Failed != 0 {
		t.Fatalf("the specs do not pass: exit %d, %+v\n%s", code, summary, out)
	}

	output = t.TempDir()
	code, out = nimon(t, binary, project, env, "tests", "run", "fail", "--reporter", "json", "--output", output)
	summary = summaryOf(t, output, out)
	if code != 1 || summary.Failed != 1 || !strings.Contains(summary.Results[0].Error, "Wrong") || !strings.Contains(out, "1 of 1 tests failed") {
		t.Fatalf("the broken spec does not fail with its message: exit %d, %+v\n%s", code, summary, out)
	}

	code, out = nimon(t, binary, project, env, "tests", "list", "e2e")
	if code != 0 || !strings.Contains(out, "shop › loads the items") || !strings.Contains(out, "title › names the page") {
		t.Fatalf("the specs are not listed: exit %d\n%s", code, out)
	}
}

func TestScriptSpecsRunOnTheViteDevServerWhichTestsRunBringsUp(t *testing.T) {
	binary := buildBinary(t)
	browserFor(t, binary)
	fixture := fixtureRoot(t)
	if _, err := os.Stat(filepath.Join(fixture, "..", "..", "dist", "client.js")); err != nil {
		t.Skip("the vite package is not built")
	}
	t.Cleanup(func() {
		nimon(t, binary, fixture, nil, "service", "down", "web")
	})
	output := t.TempDir()
	code, out := nimon(t, binary, fixture, nil, "tests", "run", "e2e", "--reporter", "list,json", "--output", output, "--workers", "2")
	summary := summaryOf(t, output, out)
	if code != 0 || summary.Passed != 4 || summary.Skipped != 1 || summary.Failed != 0 {
		t.Fatalf("the specs do not pass on vite: exit %d, %+v\n%s", code, summary, out)
	}
}

const homeStory = "---\nstory: Home\n---\n\n# Home\n\n## The heading names the shop\n\n```\ngo /\nexpect 'role=heading[name=\"Shop\"]' visible\n```\n"

type browserInventory struct {
	Contexts int
	Tabs     int
}

func inventoryOf(t *testing.T, port int) browserInventory {
	t.Helper()
	b, err := dialBidi(context.Background(), bidiURL(port))
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	var contexts struct {
		UserContexts []json.RawMessage `json:"userContexts"`
	}
	if err := b.send("browser.getUserContexts", nil, &contexts); err != nil {
		t.Fatal(err)
	}
	var tree struct {
		Contexts []json.RawMessage `json:"contexts"`
	}
	if err := b.send("browsingContext.getTree", nil, &tree); err != nil {
		t.Fatal(err)
	}
	return browserInventory{Contexts: len(contexts.UserContexts), Tabs: len(tree.Contexts)}
}

func TestRunAttachesToARunningBrowserAndLeavesItAsItWas(t *testing.T) {
	if testing.Short() {
		t.Skip("a browser run is skipped with -short")
	}
	firefox := "/Applications/Firefox.app/Contents/MacOS/firefox"
	if _, err := os.Stat(firefox); err != nil {
		t.Skip("Firefox is not installed")
	}
	binary := buildBinary(t)
	profile := t.TempDir()
	browser := exec.Command(firefox, "--headless", "--no-remote", "--profile", profile, "--remote-debugging-port", "0", "about:blank")
	if err := browser.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = browser.Wait(); close(exited) }()
	t.Cleanup(func() {
		_ = browser.Process.Kill()
		<-exited
		quitBrowsers(t, profile)
	})
	shortHome(t)
	port := 0
	for deadline := time.Now().Add(90 * time.Second); port == 0 && time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if server, found := bidiServerIn(profile); found {
			port = server.Port
		}
	}
	if port == 0 {
		t.Fatal("Firefox did not open its remote port")
	}
	before := inventoryOf(t, port)

	app := shopApp(t)
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"e2e", "fail"} {
		if err := os.CopyFS(filepath.Join(project, folder), os.DirFS(filepath.Join(fixtureRoot(t), folder))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, "e2e", "home.nimon.md"), []byte(homeStory), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"NIMON_BASE_URL=" + app.URL}
	left := func(run string) {
		t.Helper()
		select {
		case <-exited:
			t.Fatalf("the browser quit after %s", run)
		default:
		}
		if !bidiOpen(port) {
			t.Fatalf("the browser no longer answers on its port after %s", run)
		}
		if after := inventoryOf(t, port); after != before {
			t.Fatalf("%s left contexts or tabs behind: before %+v, after %+v", run, before, after)
		}
	}

	output := t.TempDir()
	code, out := nimon(t, binary, project, env, "tests", "run", "e2e", "--port", strconv.Itoa(port), "--workers", "2", "--reporter", "json", "--output", output)
	summary := summaryOf(t, output, out)
	if code != 0 || summary.Workers != 2 || summary.Passed != 5 || summary.Skipped != 1 || summary.Failed != 0 {
		t.Fatalf("the run in the attached browser does not pass: exit %d, %+v\n%s", code, summary, out)
	}
	left("a passing run")

	output = t.TempDir()
	code, out = nimon(t, binary, project, env, "tests", "run", "fail", "--port", strconv.Itoa(port), "--reporter", "json", "--output", output)
	if summary = summaryOf(t, output, out); code != 1 || summary.Failed != 1 {
		t.Fatalf("the broken spec does not fail in the attached browser: exit %d, %+v\n%s", code, summary, out)
	}
	left("a failing run")
}
