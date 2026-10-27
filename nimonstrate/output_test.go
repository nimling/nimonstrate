package nimonstrate

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nimling/nimbody/cli"
)

func TestOutputShapesAndPagesALocalList(t *testing.T) {
	pinHome(t)

	code, out, errOut := runCLI(t, "doctor", "--limit", "2", "--fields", "check,state")
	if code != cli.ExitOK {
		t.Fatalf("doctor exited %d: %s", code, errOut)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("a pipe does not get json: %s", out)
	}
	if len(rows) != 2 || len(rows[0]) != 2 || rows[0]["check"] != "browser" {
		t.Fatalf("--limit and --fields do not shape the list: %v", rows)
	}
	if !strings.Contains(errOut, "2 of 6 rows, next page with --cursor 2") {
		t.Fatalf("a truncated list does not say how to page on: %q", errOut)
	}

	if out := okCLI(t, "doctor", "--cursor", "4", "--limit", "5", "--jq", "map(.check) | join(\",\")"); strings.TrimSpace(out) != "global,project" {
		t.Fatalf("--cursor does not start at the offset or --jq does not filter: %q", out)
	}

	if code, _, _ := runCLI(t, "doctor", "--cursor", "abc"); code != cli.ExitRejected {
		t.Fatalf("an unreadable cursor exits %d, not 2", code)
	}
}

func TestToolsStatusAndInstall(t *testing.T) {
	pinHome(t)
	t.Setenv("PATH", t.TempDir())

	var rows []checkRow
	code, out, _ := runCLI(t, "tools")
	if code != cli.ExitOK {
		t.Fatalf("tools in a pipe exits %d, not 0", code)
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 4 || rows[1].Check != "ffmpeg" || rows[1].Fix != "nimon tools install ffmpeg" || rows[3].State != stateWarn {
		t.Fatalf("tools does not list the browser, ffmpeg, claude and gh with their install command: %s", out)
	}

	if code, _, errOut := runCLI(t, "tools", "install", "node"); code != cli.ExitRejected || !strings.Contains(errOut, "one of ffmpeg, claude or gh") {
		t.Fatalf("an unknown tool is not rejected: %d %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "tools", "install", "gh"); code != cli.ExitFailure || !strings.Contains(errOut, "https://brew.sh") {
		t.Fatalf("a missing brew does not point at Homebrew: %d %s", code, errOut)
	}
}
