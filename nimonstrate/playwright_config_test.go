package nimonstrate

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const portalConfig = `{
  "testDir": "./e2e",
  "globalTeardown": "./e2e/coverage-report.ts",
  "timeout": 90000,
  "retries": 1,
  "expect": { "timeout": 15000 },
  "use": { "baseURL": "http://localhost:4201", "trace": "retain-on-failure" },
  "projects": [
    { "name": "setup", "testMatch": "global.setup.ts" },
    { "name": "chromium", "use": { "viewport": { "width": 1280, "height": 720 } }, "dependencies": ["setup"], "testIgnore": "coverage.spec.ts" },
    { "name": "coverage", "dependencies": ["chromium"], "testMatch": { "regexp": "coverage\\.spec\\.ts$", "flags": "" } }
  ],
  "webServer": { "command": "pnpm dev:e2e", "url": "http://localhost:4201", "reuseExistingServer": true, "env": { "VITE_BOOKABLE_API": "http://localhost:4202/api" } }
}`

func TestPlaywrightConfigProjectsPickTheirFiles(t *testing.T) {
	root := t.TempDir()
	config := &pwConfig{file: filepath.Join(root, "playwright.config.ts")}
	if err := json.Unmarshal([]byte(portalConfig), config); err != nil {
		t.Fatal(err)
	}
	runs, err := config.projects()
	if err != nil || len(runs) != 3 {
		t.Fatalf("the projects are wrong: %v %+v", err, runs)
	}
	files := map[string][]string{
		"e2e/global.setup.ts":         {"setup"},
		"e2e/flows/me.spec.ts":        {"chromium"},
		"e2e/routes.spec.ts":          {"chromium"},
		"e2e/coverage.spec.ts":        {"coverage"},
		"e2e/helpers.ts":              nil,
		"src/app.spec.ts":             nil,
		"e2e/flows/Login.TEST.tsx":    {"chromium"},
		"e2e/flows/shared.ts":         nil,
		"e2e/notes.spec.md":           nil,
		"e2e/deep/x/global.setup.ts":  {"setup"},
		"e2e/flows/coverage.spec.ts":  {"coverage"},
		"e2e/flows/me.spec.mts":       {"chromium"},
		"e2e/flows/me.spec.cjs":       {"chromium"},
		"e2e/flows/me.specs.ts":       nil,
		"e2e/flows/me.spec.ts.backup": nil,
	}
	for rel, want := range files {
		var got []string
		for _, run := range runs {
			if run.holds(filepath.Join(root, rel)) {
				got = append(got, run.name)
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s is held by %v, not %v", rel, got, want)
		}
	}
	chromium := runs[1]
	if chromium.retries != 1 || strings.Join(chromium.needs, ",") != "setup" || chromium.settings.Timeout != 90000 || chromium.settings.Expect != 15000 || chromium.settings.Project != "chromium" {
		t.Fatalf("the chromium settings are wrong: %+v", chromium)
	}
	var use map[string]any
	if err := json.Unmarshal(chromium.settings.Use, &use); err != nil || use["baseURL"] != "http://localhost:4201" || use["viewport"] == nil || use["trace"] != "retain-on-failure" {
		t.Fatalf("the project use does not merge over the config use: %v %v", err, use)
	}
	if config.baseURL() != "http://localhost:4201" {
		t.Fatalf("the base url is %q", config.baseURL())
	}
	teardowns, err := config.globals(config.GlobalTeardown)
	if err != nil || len(teardowns) != 1 || teardowns[0] != filepath.Join(root, "e2e", "coverage-report.ts") {
		t.Fatalf("the teardown is %v %v", err, teardowns)
	}
	if _, err := patterns(json.RawMessage(`{"regexp": "(?<=x)", "flags": ""}`)); err == nil {
		t.Fatal("a RegExp Go cannot read is accepted")
	}
}

func TestPlaywrightConfigDefaultsWithoutProjects(t *testing.T) {
	config := &pwConfig{file: filepath.Join(t.TempDir(), "playwright.config.ts")}
	runs, err := config.projects()
	if err != nil || len(runs) != 1 || runs[0].settings.Timeout != 30000 || runs[0].settings.Expect != 5000 || runs[0].retries != 0 {
		t.Fatalf("the defaults are wrong: %v %+v", err, runs)
	}
}

func TestNodeCallsStayInsideTheProject(t *testing.T) {
	pinHome(t)
	root := workDir()
	file := filepath.Join(root, "e2e", ".seed.json")
	if reply := nodeCall(nodeRequest{Op: "mkdir", Path: filepath.Dir(file), Recursive: true}); reply.Error != "" {
		t.Fatal(reply.Error)
	}
	if reply := nodeCall(nodeRequest{Op: "write", Path: file, Data: "{}\n"}); reply.Error != "" {
		t.Fatal(reply.Error)
	}
	if reply := nodeCall(nodeRequest{Op: "append", Path: file, Data: "more\n"}); reply.Error != "" {
		t.Fatal(reply.Error)
	}
	if reply := nodeCall(nodeRequest{Op: "read", Path: file}); reply.Value != "{}\nmore\n" {
		t.Fatalf("read gives %+v", reply)
	}
	if reply := nodeCall(nodeRequest{Op: "exists", Path: file}); reply.Value != true {
		t.Fatalf("exists gives %+v", reply)
	}
	if reply := nodeCall(nodeRequest{Op: "read", Path: filepath.Join(root, "missing.json")}); reply.Code != "ENOENT" {
		t.Fatalf("a missing file is %+v", reply)
	}
	for _, outside := range []string{"/etc/hosts", filepath.Join(root, "..", "escape"), "relative/path"} {
		if reply := nodeCall(nodeRequest{Op: "read", Path: outside}); reply.Code != "EACCES" {
			t.Errorf("%s outside the project is %+v", outside, reply)
		}
	}
	if reply := nodeCall(nodeRequest{Op: "chmod", Path: file}); reply.Code != "ENOSYS" || !strings.Contains(reply.Error, "fs chmod is not supported by nimon") {
		t.Fatalf("an unknown op is %+v", reply)
	}
	reply := nodeCall(nodeRequest{Op: "temp", Path: "../e2e.png", Data: "iVBORw0K"})
	path, _ := reply.Value.(string)
	if reply.Error != "" || filepath.Base(path) != "e2e.png" || strings.HasPrefix(path, root) {
		t.Fatalf("a payload is not written outside the project: %+v", reply)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "\x89PNG\r\n" {
		t.Fatalf("the payload is %q %v", raw, err)
	}
	t.Setenv("NIMON_PROBE_ENV", "yes")
	if env, _ := nodeCall(nodeRequest{Op: "env"}).Value.(map[string]string); env["NIMON_PROBE_ENV"] != "yes" {
		t.Fatal("env does not carry the runner's environment")
	}
}

func TestFetchGoesStraightToTheServerWithoutTheSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Seen-Cookie", r.Header.Get("Cookie"))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"method":"` + r.Method + `","body":` + string(body) + `,"tenant":"` + r.Header.Get("X-Tenant") + `"}`))
	}))
	t.Cleanup(server.Close)
	reply, err := (&Session{}).fetch(fetchRequest{Method: "POST", URL: server.URL + "/api/item", Headers: map[string]string{"x-tenant": "acme"}, Body: `{"name":"Milk"}`, Timeout: "5s"})
	if err != nil || reply.Status != 201 || reply.StatusText != "Created" || reply.Body != `{"method":"POST","body":{"name":"Milk"},"tenant":"acme"}` || reply.Headers["content-type"] != "application/json" || reply.Headers["x-seen-cookie"] != "" {
		t.Fatalf("the fetch reply is %v %+v", err, reply)
	}
	if _, err := (&Session{}).fetch(fetchRequest{URL: "http://127.0.0.1:1/", Timeout: "1s"}); err == nil {
		t.Fatal("a server that does not answer is not an error")
	}
}
