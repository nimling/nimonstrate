package nimonstrate

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nimling/nimbody/cli"
)

func pinHome(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	clearSettings(t)
	t.Setenv("NIMON_NO_BANNER", "true")
	t.Setenv("NIMON_NO_COLOR", "true")

	work := filepath.Join(home, "work")
	if err := os.MkdirAll(filepath.Join(work, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	return home
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	var out bytes.Buffer
	var errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func okCLI(t *testing.T, args ...string) string {
	t.Helper()

	code, out, errOut := runCLI(t, args...)
	if code != cli.ExitOK {
		t.Fatalf("nimon %v exited %d: %s%s", args, code, out, errOut)
	}
	return out
}

func jsonCLI(t *testing.T, v any, args ...string) {
	t.Helper()

	out := okCLI(t, append(append([]string{}, args...), "--json")...)
	if err := json.Unmarshal([]byte(out), v); err != nil {
		t.Fatalf("nimon %v printed something that is not json: %s: %v", args, out, err)
	}
}

func clearSettings(t *testing.T) {
	t.Helper()

	for _, key := range SettingKeys() {
		if key == "NIMON_NO_BANNER" || key == "NIMON_NO_COLOR" {
			continue
		}
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}
