package nimonstrate

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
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

func serveEval(t *testing.T, result *any) {
	t.Helper()

	path, err := socketPath("e")
	if err != nil {
		t.Fatal(err)
	}
	server, err := listenIPC(path, func(envelope Envelope) Reply {
		if envelope.Command != "eval" {
			return replyError(cli.Rejected("only eval is served", ""))
		}
		return replyValue(*result)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.close)
}

func TestEvalBound(t *testing.T) {
	pinHome(t)
	var served any = strings.Repeat("å", 28000)
	serveEval(t, &served)

	var clipped evalClipped
	jsonCLI(t, &clipped, "eval", "document.body.innerText", "--session", "e")
	if len([]rune(clipped.Result)) != 4000 || clipped.Dropped != 24000 || !strings.Contains(clipped.Hint, "24000 characters dropped; pass --full or evaluate a narrower expression") {
		t.Fatalf("a 28000 character result is not clipped at 4000: %d kept, %d dropped, %q", len([]rune(clipped.Result)), clipped.Dropped, clipped.Hint)
	}
	var whole string
	jsonCLI(t, &whole, "eval", "document.body.innerText", "--full", "--session", "e")
	if len([]rune(whole)) != 28000 {
		t.Fatalf("--full prints %d characters", len([]rune(whole)))
	}
	t.Setenv("NIMON_EVAL_MAX", "0")
	jsonCLI(t, &whole, "eval", "document.body.innerText", "--session", "e")
	if len([]rune(whole)) != 28000 {
		t.Fatalf("NIMON_EVAL_MAX=0 prints %d characters", len([]rune(whole)))
	}
	t.Setenv("NIMON_EVAL_MAX", "many")
	if code, _, errOut := runCLI(t, "eval", "1", "--session", "e"); code != cli.ExitRejected || !strings.Contains(errOut, "NIMON_EVAL_MAX is many") {
		t.Fatalf("an unreadable NIMON_EVAL_MAX exited %d: %s", code, errOut)
	}

	rows := make([]map[string]int, 1200)
	for index := range rows {
		rows[index] = map[string]int{"row": index}
	}
	served = rows
	t.Setenv("NIMON_EVAL_MAX", "4000")

	clipped = evalClipped{}
	jsonCLI(t, &clipped, "eval", "rows()", "--session", "e")
	if len(clipped.Result) != 4000 || !strings.HasPrefix(clipped.Result, `[{"row":0},{"row":1},`) || clipped.Dropped == 0 {
		t.Fatalf("a list over the bound is not clipped into one valid json object: %+v", clipped)
	}
	var listed []map[string]int
	jsonCLI(t, &listed, "eval", "rows()", "--full", "--session", "e")
	if len(listed) != 1200 {
		t.Fatalf("--full prints %d rows", len(listed))
	}

	if kept, over := clipEval("short", 4000); over || kept.Result != "" {
		t.Fatal("a result under the bound is clipped")
	}
	if _, over := clipEval(strings.Repeat("x", 9000), 0); over {
		t.Fatal("a bound of 0 clips")
	}
}
