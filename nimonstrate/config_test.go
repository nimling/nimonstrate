package nimonstrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimling/nimbody/cli"
)

func loadedValues(t *testing.T, args ...string) (cli.Loaded, map[string]cli.Source) {
	t.Helper()

	clearSettings(t)
	var loaded cli.Loaded
	jsonCLI(t, &loaded, append([]string{"config", "get"}, args...)...)
	values := map[string]cli.Source{}
	for _, source := range loaded.Values {
		values[source.Key] = source
	}
	return loaded, values
}

func TestConfigLayers(t *testing.T) {
	home := pinHome(t)

	okCLI(t, "config", "set", "--to", "dev", "viewport=1280x720", "CURSOR_SIZE=32")
	okCLI(t, "config", "init", "dev")
	okCLI(t, "config", "set", "--local", "viewport=1920x1080", "base_url=http://localhost:5173")

	if _, err := os.Stat(filepath.Join(home, ".nimon", cli.ConfigFile)); err != nil {
		t.Fatal("the home config was not written: " + err.Error())
	}

	loaded, values := loadedValues(t)
	if loaded.Config != "dev" || !strings.HasSuffix(loaded.Local, filepath.Join("work", ".nimon", cli.ConfigFile)) {
		t.Fatalf("the local .nimon does not take over: %+v", loaded)
	}
	if got := values["viewport"]; got.Value != "1920x1080" || got.Layer != cli.LayerLocal {
		t.Fatalf("the local file does not win over the named config: %+v", got)
	}
	if got := values["cursor_size"]; got.Value != "32" || got.Layer != cli.LayerConfig {
		t.Fatalf("the named config is not read: %+v", got)
	}
	if got := values["zoom_scale"]; got.Layer != "" || Setting("NIMON_ZOOM_SCALE") != defaultZoomScale {
		t.Fatalf("an unset key is not at its default: %+v", got)
	}
	if got := values["output"]; got.Layer != cli.LayerFlag || Setting("NIMON_OUTPUT") != outputTable {
		t.Fatalf("the json flag is not the output layer: %+v", got)
	}

	_, values = loadedValues(t, "--global")
	if got := values["viewport"]; got.Value != "1280x720" || got.Layer != cli.LayerConfig {
		t.Fatalf("--global does not skip the local .nimon: %+v", got)
	}

	okCLI(t, "config", "local", "off")
	loaded, _ = loadedValues(t)
	if loaded.Local != "" {
		t.Fatalf("config local off leaves the local .nimon on: %+v", loaded)
	}
	okCLI(t, "config", "local", "on")

	envFile := filepath.Join(home, "work", ".env.test")
	if err := os.WriteFile(envFile, []byte("NIMON_VIEWPORT=1024x768\nNIMON_TEST_OTHER=loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Unsetenv("NIMON_TEST_OTHER") })
	_, values = loadedValues(t, "--env", envFile)
	if got := values["viewport"]; got.Value != "1024x768" || got.Layer != cli.LayerEnvFile || os.Getenv("NIMON_TEST_OTHER") != "loaded" {
		t.Fatalf("the env file is not a layer over the configs: %+v", got)
	}

	clearSettings(t)
	t.Setenv("NIMON_VIEWPORT", "800x600")
	var env cli.Loaded
	jsonCLI(t, &env, "config", "get")
	for _, source := range env.Values {
		if source.Key == "viewport" && (source.Value != "800x600" || source.Layer != cli.LayerEnv) {
			t.Fatalf("the environment does not win over the files: %+v", source)
		}
	}
}

func TestConfigRefusals(t *testing.T) {
	pinHome(t)

	if code, _, errOut := runCLI(t, "config", "set", "nope=1"); code != cli.ExitRejected || !strings.Contains(errOut, "unknown key") {
		t.Fatalf("an unknown key is not rejected: %d %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "--config", "missing", "config", "get"); code != cli.ExitRejected || !strings.Contains(errOut, "no config named") {
		t.Fatalf("an unknown config is not rejected: %d %s", code, errOut)
	}

	okCLI(t, "config", "set", "--to", "prd", "base_url=https://example.com", "protected=true")
	clearSettings(t)
	if code, _, errOut := runCLI(t, "--config", "prd", "close"); code != cli.ExitRefused || !strings.Contains(errOut, "on config prd") {
		t.Fatalf("a write on a protected config is not refused: %d %s", code, errOut)
	}
	clearSettings(t)
	if code, _, errOut := runCLI(t, "--config", "prd", "close", "--plan"); code != cli.ExitOK || !strings.Contains(errOut, "plan:") {
		t.Fatalf("--plan does not print the plan and stop: %d %s", code, errOut)
	}
}

func TestManualAndVersion(t *testing.T) {
	pinHome(t)

	if got := strings.TrimSpace(okCLI(t, "version")); got != Version() {
		t.Fatalf("version printed %q", got)
	}
	if out := okCLI(t, "help"); !strings.Contains(out, "nimon run") || strings.Contains(out, "```") {
		t.Fatalf("the manual is not the skill body: %s", out)
	}
	if out := okCLI(t, "skill", "get"); !strings.HasPrefix(out, "---\nname: nimon\n") {
		t.Fatalf("skill get does not print the cli skill: %s", out[:40])
	}
	if out := okCLI(t, "skill", "get", "nimon-pr/SKILL.md"); !strings.HasPrefix(out, "---\nname: nimon-pr") {
		t.Fatalf("the pr skill is not embedded: %s", out[:40])
	}
}

func TestMCPTools(t *testing.T) {
	pinHome(t)

	names := map[string]bool{}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		names[tool.Name] = true
	}
	for _, want := range []string{"doctor", "run", "look", "look_marks", "chart_page", "explore_site"} {
		if !names[want] {
			t.Fatalf("no tool %s in %v", want, names)
		}
	}
	for _, outside := range []string{"mcp", "plugin_install", "skill_install", "skill_get", "completion", "config_get", "config_set", "config_list", "config_use", "config_path", "login", "version"} {
		if names[outside] {
			t.Fatalf("%s is served as a tool", outside)
		}
	}
}

func TestOverlayBurst(t *testing.T) {
	pinHome(t)

	if code, _, errOut := runCLI(t, "overlay", "burst", "fireworks"); code != cli.ExitRejected || !strings.Contains(errOut, "confetti, emoji or off") {
		t.Fatalf("an unknown burst is not rejected: %d %s", code, errOut)
	}
	okCLI(t, "config", "set", "burst=confetti", "burst_when=click,keys")
	loadedValues(t)
	if got := overlayOptions(); got["burst"] != "confetti" || got["burstWhen"] != "click,keys" || got["burstEmoji"] != defaults["NIMON_BURST_EMOJI"] {
		t.Fatalf("the burst settings do not reach the overlay: %v", got)
	}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		if tool.Name != "overlay" {
			continue
		}
		flags := tool.InputSchema["properties"].(map[string]any)["flags"].(map[string]any)["properties"].(map[string]any)
		if flags["when"] == nil || flags["emoji"] == nil {
			t.Fatalf("the overlay tool has no when or emoji flag: %v", flags)
		}
		return
	}
	t.Fatal("no overlay tool")
}

func TestBrowserDefaultsToBrave(t *testing.T) {
	pinHome(t)

	okCLI(t, "config", "get")
	if _, name, source := chosenBrowser(); name != defaultBrowserName || source != "the default browser" {
		t.Fatalf("with nothing configured the browser is %s from %s, not Brave", name, source)
	}
	okCLI(t, "config", "set", "browser=Chrome")
	okCLI(t, "config", "get")
	if _, name, source := chosenBrowser(); name != "Chrome" || !strings.Contains(source, cli.LayerConfig) {
		t.Fatalf("a configured browser name is not used: %s from %s", name, source)
	}
}
