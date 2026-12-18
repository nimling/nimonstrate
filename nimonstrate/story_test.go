package nimonstrate

import (
	"encoding/json"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseStory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "coupon.md")
	body := "---\nstory: Apply a coupon\nhost: localhost-5173\nstart: /checkout\nservices: api, web\npace: cursor 0.5, typing 80ms\n---\n\n# Apply a coupon\n\n1. Enter the coupon SUMMER25 in the coupon field.\n   ```\n   type label=\"Coupon\" SUMMER25\n   ```\n2. Apply it and confirm\n   the discount shows.\n   ```\n   click role=button[name=\"Apply\"]\n   expect text=\"Discount applied\"\n   ```\n3. Zoom on the order total.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, err := parseStory(path)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Title != "Apply a coupon" || sc.Host != "localhost-5173" || sc.Pace != "cursor 0.5, typing 80ms" || sc.Start != "/checkout" || len(sc.Services) != 2 || sc.Services[1] != "web" {
		t.Fatalf("header parsed wrong: %+v", sc)
	}
	if len(sc.Steps) != 3 || len(sc.Steps[0].Commands) != 1 || len(sc.Steps[1].Commands) != 2 || len(sc.Steps[2].Commands) != 0 {
		t.Fatalf("steps parsed wrong: %+v", sc.Steps)
	}
	if sc.Steps[1].Prose != "Apply it and confirm the discount shows." {
		t.Fatalf("a continued prose line is not joined: %q", sc.Steps[1].Prose)
	}
	if open := unresolved(sc); len(open) != 1 || open[0].Number != 3 {
		t.Fatalf("unresolved is %+v", open)
	}
	sc.Path = filepath.Join(dir, "written.md")
	if err := writeStory(sc); err != nil {
		t.Fatal(err)
	}
	again, err := parseStory(sc.Path)
	if err != nil || len(again.Steps) != 3 || again.Pace != sc.Pace || again.Start != sc.Start || again.Steps[1].Commands[1] != `expect text="Discount applied"` {
		t.Fatalf("a written story does not read back: %v %+v", err, again)
	}
}

func TestSplitCommand(t *testing.T) {
	args, err := splitCommand(`click role=button[name="Apply now"] --button right`)
	if err != nil || len(args) != 4 || args[1] != `role=button[name=Apply now]` {
		t.Fatalf("quotes inside a word are not stripped as a shell does: %v %q", err, args)
	}
	args, err = splitCommand(`type 'label="Coupon"' "SUMMER 25"`)
	if err != nil || len(args) != 3 || args[1] != `label="Coupon"` || args[2] != "SUMMER 25" {
		t.Fatalf("single quotes do not keep double quotes: %v %q", err, args)
	}
	if _, err := splitCommand(`caption "open`); err == nil {
		t.Fatal("an unclosed quote is accepted")
	}
}

func TestParseKeys(t *testing.T) {
	key, modifiers, label, err := parseKeys("Meta+Shift+K")
	if err != nil || key != "k" || len(modifiers) != 2 || label != "⌘ ⇧ K" {
		t.Fatalf("chord parsed wrong: %q %v %q %v", key, modifiers, label, err)
	}
	key, modifiers, label, err = parseKeys("Enter")
	if err != nil || key != "\r" || len(modifiers) != 0 || label != "Enter" {
		t.Fatalf("named key parsed wrong: %q %v %q %v", key, modifiers, label, err)
	}
	if _, _, _, err := parseKeys("Meta+"); err == nil {
		t.Fatal("a chord without a key is accepted")
	}
}

func TestParseCount(t *testing.T) {
	for text, want := range map[string]struct {
		op string
		n  int
	}{">=3": {">=", 3}, "=2": {"==", 2}, "5": {"==", 5}, "!=0": {"!=", 0}} {
		op, n, err := parseCount(text)
		if err != nil || op != want.op || n != want.n {
			t.Fatalf("%s parsed as %s %d %v", text, op, n, err)
		}
	}
	if !compare(3, ">=", 3) || compare(2, ">", 2) || !compare(1, "!=", 0) {
		t.Fatal("compare is wrong")
	}
}

func TestResolveRoute(t *testing.T) {
	pinHome(t)
	if _, err := resolveRoute("/settings"); err == nil {
		t.Fatal("a route without a base url is accepted")
	}
	t.Setenv("NIMON_BASE_URL", "http://localhost:5173/")
	url, err := resolveRoute("settings")
	if err != nil || url != "http://localhost:5173/settings" {
		t.Fatalf("route resolved to %q %v", url, err)
	}
	url, err = resolveRoute("https://example.com/x")
	if err != nil || url != "https://example.com/x" {
		t.Fatalf("a full url is changed: %q %v", url, err)
	}
}

func TestRouteGlobs(t *testing.T) {
	pinHome(t)
	t.Setenv("NIMON_ROUTES", "web/src/pages/settings/**=/settings,web/src/pages/*.vue=/")
	globs := routeGlobs()
	if len(globs) != 2 {
		t.Fatalf("%d globs", len(globs))
	}
	if !globs[0].pattern.MatchString("web/src/pages/settings/deep/Form.vue") || globs[0].pattern.MatchString("web/src/pages/other/Form.vue") {
		t.Fatal("** does not match a nested path")
	}
	if !globs[1].pattern.MatchString("web/src/pages/Home.vue") || globs[1].pattern.MatchString("web/src/pages/x/Home.vue") {
		t.Fatal("* crosses a slash")
	}
}

func TestClassifyAndSlug(t *testing.T) {
	if classify(change{Title: "Add the coupon box"}) != "feature" || classify(change{Title: "Coupon box", Labels: []string{"bug"}}) != "fix" {
		t.Fatal("classify is wrong")
	}
	if slugify("PR #12: Apply/Coupon!") != "pr-12-apply-coupon" || slugify("///") != "recording" {
		t.Fatalf("slugify gives %q and %q", slugify("PR #12: Apply/Coupon!"), slugify("///"))
	}
}

func TestCamera(t *testing.T) {
	from := cameraState{cx: 720, cy: 450, scale: 1}
	to := cameraState{cx: 100, cy: 100, scale: 2}
	if got := cameraAt(from, to, 1, 1, 0.5); got != from {
		t.Fatalf("before the move the camera is %+v", got)
	}
	if got := cameraAt(from, to, 1, 1, 3); got != to {
		t.Fatalf("after the move the camera is %+v", got)
	}
	mid := cameraAt(from, to, 1, 1, 1.5)
	if mid.scale <= 1 || mid.scale >= 2 || mid.cx >= 720 || mid.cx <= 100 {
		t.Fatalf("mid move the camera is %+v", mid)
	}
	bounds := imageRect(2880, 1800)
	crop := cropRect(to, 1440, 900, 2, 2, bounds)
	if crop.Min.X != 0 || crop.Min.Y != 0 || crop.Dx() != 1440 || crop.Dy() != 900 {
		t.Fatalf("a zoom near the corner is not clamped: %v", crop)
	}
	crop = cropRect(cameraState{cx: 720, cy: 450, scale: 1}, 1440, 900, 2, 2, bounds)
	if crop != bounds {
		t.Fatalf("scale 1 is not the whole frame: %v", crop)
	}
}

func imageRect(w int, h int) image.Rectangle {
	return image.Rect(0, 0, w, h)
}

func TestQuoteArg(t *testing.T) {
	for _, arg := range []string{"click", `role=button[name="Apply now"]`, "it's here", "", "SUMMER25"} {
		parts, err := splitCommand(quoteArg(arg))
		if err != nil || len(parts) != 1 || parts[0] != arg {
			t.Fatalf("%q quoted as %q splits back to %q %v", arg, quoteArg(arg), parts, err)
		}
	}
}

func TestParseSpecCarriedLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "codes.nimon.md")
	body := "---\nstory: Codes\n---\n\n# Codes\n\n## Reads what it made\n\n1. Make a code and read it back.\n   ```\n   request post /api/code --data '{\"name\":\"Door\"}' --status 201 --as code\n   request get /api/code/${code.response_body.data.id} --status 200\n   network wait /api/code --json data.name=Door --as seen\n   expect page 'console:/\\[Vue warn\\]|\\[intlify\\]/' --not\n   ```\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, err := parseStory(path)
	if err != nil || len(sc.Tests) != 1 || len(sc.Tests[0].Steps) != 1 || len(sc.Tests[0].Steps[0].Commands) != 4 {
		t.Fatalf("the lines are not read: %v %+v", err, sc.Tests)
	}
	commands := sc.Tests[0].Steps[0].Commands
	if commands[1] != "request get /api/code/${code.response_body.data.id} --status 200" {
		t.Fatalf("a placeholder is changed while reading: %s", commands[1])
	}
	args, err := splitCommand(commands[0])
	if err != nil || len(args) != 9 || args[4] != `{"name":"Door"}` || args[8] != "code" {
		t.Fatalf("a request line does not split: %v %q", err, args)
	}
	args, err = splitCommand(commands[3])
	if err != nil || len(args) != 4 || args[2] != `console:/\[Vue warn\]|\[intlify\]/` {
		t.Fatalf("a console line does not split as a shell would: %v %q", err, args)
	}
	sc.Path = filepath.Join(filepath.Dir(path), "again.nimon.md")
	if err := writeStory(sc); err != nil {
		t.Fatal(err)
	}
	again, err := parseStory(sc.Path)
	if err != nil || len(again.Tests) != 1 || strings.Join(again.Tests[0].Steps[0].Commands, "\n") != strings.Join(commands, "\n") {
		t.Fatalf("the lines do not read back: %v %+v", err, again.Tests)
	}
}

func TestAStoryVideoOutlivesItsSession(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	built := buildCLI(t)
	server := carriedServer(t)

	built.ok(t, "open", server.URL+"/clean.html")
	built.ok(t, "story", "start", "kept", "--video")
	built.ok(t, "expect", "text=Static")
	built.ok(t, "story", "stop")
	stories, _ := filepath.Glob(filepath.Join(built.work, projectDirName, "*", "stories", "kept.md"))
	if len(stories) != 1 {
		t.Fatalf("story stop wrote %v", stories)
	}
	stopped, err := parseStory(stories[0])
	if err != nil {
		t.Fatal(err)
	}
	var outcomes []storyOutcome
	if err := json.Unmarshal([]byte(built.ok(t, "story", "run", "kept", "--mp4", "--json")), &outcomes); err != nil || len(outcomes) != 1 {
		t.Fatalf("story run printed %+v: %v", outcomes, err)
	}
	built.ok(t, "close", "--browser")

	for command, video := range map[string]string{"story stop": stopped.Video, "story run": outcomes[0].MP4} {
		if !inside(filepath.Join(built.work, storeDirName), video) || !fileExists(video) {
			t.Fatalf("the video of %s, %s, is not in the store once the session closed", command, video)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(built.home, "tmp", tempDirName, sessionsDirName, "*", "*", cacheRecordings, "*")); len(left) != 0 {
		t.Fatalf("recordings stayed in the session temp folder: %v", left)
	}
}
