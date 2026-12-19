package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nimling/nimbody/v2/cli"
)

type toolCall struct {
	Name      string   `json:"name"`
	Arguments toolArgs `json:"arguments"`
}

type toolArgs struct {
	Args []string `json:"args"`
}

type toolRequest struct {
	Version string   `json:"jsonrpc"`
	ID      int      `json:"id"`
	Method  string   `json:"method"`
	Params  toolCall `json:"params"`
}

type toolContent struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Data     string `json:"data"`
	MimeType string `json:"mimeType"`
}

type toolResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError"`
}

type toolReply struct {
	ID     int        `json:"id"`
	Result toolResult `json:"result"`
}

func TestRunNamesThePicturesOfItsSteps(t *testing.T) {
	if key := runCmd.Annotations[cli.AnnotationMCPImage]; key != "output.path" {
		t.Fatalf("run names its pictures by %q", key)
	}
	for _, tool := range cli.Tools(rootCmd, "nimon") {
		if tool.Name == "run" && tool.Image != "output.path" {
			t.Fatalf("the run tool reads its pictures from %q", tool.Image)
		}
	}
}

func TestRunHandsBackThePicturesOfItsShotSteps(t *testing.T) {
	built := buildCLI(t)
	server := carriedServer(t)
	built.ok(t, "open", server.URL+"/clean.html")
	lines := []string{"shot", "shot", "expect text=Missing --timeout 300ms", "shot"}

	out, err := built.run(nil, append([]string{"run"}, lines...)...)
	if err == nil {
		t.Fatalf("a run with a failing step exited 0: %s", out)
	}
	var steps []runStep
	if err := json.Unmarshal([]byte(out), &steps); err != nil || len(steps) != 3 {
		t.Fatalf("the run printed %s: %v", out, err)
	}
	if !steps[0].OK || !steps[1].OK || steps[2].OK {
		t.Fatalf("the steps are %+v", steps)
	}
	var shots []string
	for _, step := range steps[:2] {
		var shot struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(step.Output), &shot); err != nil || filepath.Ext(shot.Path) != ".png" || !fileExists(shot.Path) {
			t.Fatalf("the output of step %d holds no png that exists once run returned: %s", step.Step, step.Output)
		}
		shots = append(shots, shot.Path)
	}
	if shots[0] == shots[1] {
		t.Fatalf("both shot steps name %s", shots[0])
	}

	call, err := json.Marshal(toolRequest{Version: "2.0", ID: 1, Method: "tools/call", Params: toolCall{Name: "run", Arguments: toolArgs{Args: lines}}})
	if err != nil {
		t.Fatal(err)
	}
	answered, err := built.run(append(call, '\n'), "mcp")
	if err != nil {
		t.Fatalf("nimon mcp: %v\n%s", err, answered)
	}
	var reply toolReply
	for _, line := range strings.Split(answered, "\n") {
		var read toolReply
		if json.Unmarshal([]byte(line), &read) == nil && read.ID == 1 {
			reply = read
		}
	}
	if !reply.Result.IsError || len(reply.Result.Content) != 3 {
		t.Fatalf("the run tool answered %d contents, failed %v: %s", len(reply.Result.Content), reply.Result.IsError, answered)
	}
	for _, picture := range reply.Result.Content[1:] {
		if picture.Type != "image" || picture.MimeType != "image/png" || picture.Data == "" {
			t.Fatalf("a content of the run tool is %s %s", picture.Type, picture.MimeType)
		}
	}

	built.ok(t, "close", "--browser")
	for _, shot := range shots {
		if fileExists(shot) {
			t.Fatalf("%s outlived its session", shot)
		}
	}
}

func TestRunKeepsItsPicturesPastACloseLine(t *testing.T) {
	pinHome(t)
	shot := filepath.Join(hold(t, filepath.Join(sessionTemp("main"), "example.com", cacheShots), "one.png"), "one.png")
	outside := filepath.Join(hold(t, filepath.Join(t.TempDir(), "kept"), "two.png"), "two.png")
	first, _ := json.Marshal(runPicture{Path: shot})
	second, _ := json.Marshal(runPicture{Path: outside})
	steps := []runStep{{Step: 1, Command: "shot", OK: true, Output: string(first)}, {Step: 2, Command: "shot --out", OK: true, Output: string(second)}, {Step: 3, Command: "look", OK: true, Output: "text"}}
	dir := runKeep()
	rescuePictures(steps, dir)

	var moved runPicture
	if err := json.Unmarshal([]byte(steps[0].Output), &moved); err != nil || filepath.Dir(moved.Path) != dir || !fileExists(moved.Path) || fileExists(shot) {
		t.Fatalf("the temp shot of step 1 is now %s: %v", steps[0].Output, err)
	}
	if steps[1].Output != string(second) || !fileExists(outside) || steps[2].Output != "text" {
		t.Fatalf("a picture outside the session temp folder or a text output moved: %+v", steps[1:])
	}

	sweepFiles()
	if !fileExists(moved.Path) {
		t.Fatal("the sweep took the pictures of a run that just ended")
	}
	old := time.Now().Add(-2 * runKeepAge)
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}
	sweepFiles()
	if fileExists(dir) {
		t.Fatal("the sweep left the pictures of a run older than the keep age")
	}
}

func TestARecordingFolderIsNeverReused(t *testing.T) {
	root := t.TempDir()
	started := time.Now()
	seen := map[string]bool{}
	for range 3 {
		dir := recordingDir(root, started, "same")
		if seen[dir] {
			t.Fatalf("two recordings of one second share %s", dir)
		}
		seen[dir] = true
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheMCPServerCarriesNimonsOwnInstructions(t *testing.T) {
	text := cli.GetInstructions(rootCmd, "nimon")
	if text != mcpInstructions || strings.Contains(text, "signed in identity") || !strings.Contains(text, "one run call") {
		t.Fatalf("the mcp instructions are %q", text)
	}
}

func TestABrowserThatIsSlowToOpenItsPortIsWaitedFor(t *testing.T) {
	if testing.Short() {
		t.Skip("a slow launch is skipped with -short")
	}
	pinHome(t)
	slow := filepath.Join(t.TempDir(), "slow-browser")
	script := "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in --user-data-dir=*) dir=\"${a#--user-data-dir=}\";; esac; done\nsleep 15\nprintf '9\\n/devtools/browser/slow\\n' > \"$dir/DevToolsActivePort\"\nexec sleep 60\n"
	if err := os.WriteFile(slow, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	launched, err := launchExecutable(t.Context(), slow, "slow", true, 800, 600)
	if err != nil {
		t.Fatalf("a browser that opens its port after 15s is refused after %s: %v", time.Since(started).Round(time.Second), err)
	}
	t.Cleanup(func() { _ = launched.cmd.Process.Kill() })
	if launched.wsURL != "ws://127.0.0.1:9/devtools/browser/slow" || time.Since(started) < 15*time.Second {
		t.Fatalf("the launch answered %s after %s", launched.wsURL, time.Since(started).Round(time.Second))
	}
}
