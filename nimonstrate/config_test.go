package nimonstrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigLayers(t *testing.T) {
	home := pinHome(t)

	okCLI(t, "config", "put", "NIMONSTRATE_VIEWPORT=1280x720", "CURSOR_SIZE=32")
	okCLI(t, "config", "put", "--project", "NIMONSTRATE_VIEWPORT=1920x1080", "BASE_URL=http://localhost:4200")

	if _, err := os.Stat(filepath.Join(home, "work", ".nimonstrate", "config.env")); err != nil {
		t.Fatal("the project file was not written at the git root: " + err.Error())
	}

	var rows []configRow
	jsonCLI(t, &rows, "config", "get")
	source := map[string]configRow{}
	for _, row := range rows {
		source[row.Setting] = row
	}
	if got := source["NIMONSTRATE_VIEWPORT"]; got.Value != "1920x1080" || !strings.HasSuffix(got.Source, filepath.Join("work", ".nimonstrate", "config.env")) {
		t.Fatalf("the project file does not win over the global one: %+v", got)
	}
	if got := source["NIMONSTRATE_CURSOR_SIZE"]; got.Value != "32" || !strings.HasPrefix(got.Source, home) {
		t.Fatalf("the global file is not read: %+v", got)
	}
	if got := source["NIMONSTRATE_ZOOM_SCALE"]; got.Value != defaultZoomScale || got.Source != "default" {
		t.Fatalf("an unset key is not at its default: %+v", got)
	}

	t.Setenv("NIMONSTRATE_VIEWPORT", "800x600")
	if got := strings.TrimSpace(okCLI(t, "config", "get", "VIEWPORT")); got != "800x600" {
		t.Fatalf("the environment does not win over the files: %q", got)
	}
	if got := strings.TrimSpace(okCLI(t, "config", "get", "NIMONSTRATE_OUTPUT", "--json")); got != outputJSON {
		t.Fatalf("the json flag does not set NIMONSTRATE_OUTPUT: %q", got)
	}

	jsonCLI(t, &rows, "config", "get", "cursor")
	for _, row := range rows {
		if !strings.HasPrefix(row.Setting, "NIMONSTRATE_CURSOR_") {
			t.Fatalf("the cursor part carries %s", row.Setting)
		}
	}
}

func TestConfigRefusals(t *testing.T) {
	home := pinHome(t)

	if code, _, errOut := runCLI(t, "config", "put", "NIMONSTRATE_NOPE=1"); code != exitRejected || !strings.Contains(errOut, "unknown key") {
		t.Fatalf("an unknown key is not rejected: %d %s", code, errOut)
	}

	project := filepath.Join(home, "work", ".nimonstrate")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "config.env"), []byte("NIMONSTRATE_API_KEY=abc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "config", "get"); code != exitRefused || !strings.Contains(errOut, "NIMONSTRATE_API_KEY") {
		t.Fatalf("a secret in the project file is not refused: %d %s", code, errOut)
	}
}

func TestManualAndVersion(t *testing.T) {
	pinHome(t)

	if got := strings.TrimSpace(okCLI(t, "version")); got != Version() {
		t.Fatalf("version printed %q", got)
	}
	if out := okCLI(t, "help"); !strings.Contains(out, "config put") || strings.Contains(out, "```") {
		t.Fatalf("the manual is not the skill body: %s", out)
	}
	if out := okCLI(t, "skill", "get", "nimonstrate-pr"); !strings.HasPrefix(out, "---\nname: nimonstrate-pr") {
		t.Fatalf("the pr skill is not embedded: %s", out[:40])
	}
}

func TestMCPTools(t *testing.T) {
	pinHome(t)

	names := map[string]bool{}
	for _, tool := range mcpTools(rootCmd) {
		names[tool.Name] = true
	}
	for _, want := range []string{"config_get", "config_put", "doctor", "version"} {
		if !names[want] {
			t.Fatalf("no tool %s in %v", want, names)
		}
	}
	for _, outside := range []string{"mcp", "plugin_install", "skill_install", "completion"} {
		if names[outside] {
			t.Fatalf("%s is served as a tool", outside)
		}
	}
}
