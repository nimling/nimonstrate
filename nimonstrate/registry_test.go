package nimonstrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nimling/nimbody/v2/cli"
)

func TestRegistryState(t *testing.T) {
	now := time.Now()
	living := map[int]bool{10: true, 11: true}
	isAlive := func(pid int) bool { return living[pid] }
	cases := []struct {
		entry sessionEntry
		want  string
	}{
		{sessionEntry{PID: 99}, stateDead},
		{sessionEntry{PID: 10, Owner: 98}, stateOrphaned},
		{sessionEntry{PID: 10, Owner: 11, Idle: "30m", LastUse: now.Add(-time.Hour)}, stateIdle},
		{sessionEntry{PID: 10, Idle: "0s", LastUse: now.Add(-time.Hour)}, stateLive},
		{sessionEntry{PID: 10, Owner: 11, Idle: "30m", LastUse: now}, stateLive},
	}
	for _, c := range cases {
		if got := c.entry.state(now, isAlive); got != c.want {
			t.Fatalf("%+v is %s, want %s", c.entry, got, c.want)
		}
	}
}

func TestRegistryReuse(t *testing.T) {
	living := map[int]bool{20: true, 21: true}
	isAlive := func(pid int) bool { return living[pid] }
	entries := []sessionEntry{
		{Session: "dead", State: stateDead, Profile: "p", WS: "ws://dead", BrowserPID: 20},
		{Session: "mine", State: stateLive, Profile: "p", Attached: true, WS: "ws://person", BrowserPID: 20},
		{Session: "other", State: stateLive, Profile: "q", WS: "ws://q", BrowserPID: 21},
		{Session: "tab", State: stateLive, Profile: "p", WS: "ws://p", BrowserPID: 20, Shared: "owner"},
		{Session: "owner", State: stateLive, Profile: "p", WS: "ws://p", BrowserPID: 20},
	}
	host, found := hostBrowser(entries, "p", isAlive)
	if !found || host.Session != "owner" {
		t.Fatalf("the browser owner on the profile is not reused: %+v", host)
	}
	host, found = hostBrowser(entries[:4], "p", isAlive)
	if !found || host.Session != "tab" || host.Shared != "owner" {
		t.Fatalf("a tab does not lead to its browser: %+v", host)
	}
	if _, found := hostBrowser(entries, "r", isAlive); found {
		t.Fatal("a browser on another profile is reused")
	}
	living[20] = false
	if _, found := hostBrowser(entries, "p", isAlive); found {
		t.Fatal("a dead browser is reused")
	}
	if dependents(entries, "owner") != 1 || dependents(entries, "tab") != 0 {
		t.Fatal("dependents")
	}
}

func TestStrayBrowsers(t *testing.T) {
	listing := strings.Join([]string{
		"  301     1 02-19:00:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir=/h/.nimon/profiles/cn-base-w0 --remote-debugging-port=0",
		"  302   300    10:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir=/h/.nimon/profiles/held --remote-debugging-port=0",
		"  303     1    10:00 /Applications/Brave Browser.app/Contents/Frameworks/Helper --type=renderer --user-data-dir=/h/.nimon/profiles/cn-base-w0",
		"  304     1    10:00 /Applications/Google Chrome.app/Contents/MacOS/Google Chrome --user-data-dir=/h/Library/Chrome",
		"  305     1    10:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir=/h/.nimon/profiles/known",
		"  306     1 02-19:02:11 /Applications/Zen.app/Contents/MacOS/Zen --profile /h/.nimon/profiles/default --no-remote --remote-debugging-port 0 --width 1440 --height 988 --headless about:blank",
		"  307   306 01-00:08:13 /Applications/Zen.app/Contents/MacOS/plugin-container.app/Contents/MacOS/plugin-container -contentproc --profile /h/.nimon/profiles/default",
		"  308     1    00:42 /Applications/Firefox.app/Contents/MacOS/firefox --profile /h/.nimon/profiles/young --no-remote",
		"  309     1    10:00 /Applications/Firefox.app/Contents/MacOS/firefox --profile /h/Library/Firefox/Profiles/own",
	}, "\n")
	strays := strayIn(listing, []string{"/h/.nimon/profiles"}, map[int]bool{305: true})
	if len(strays) != 3 || strays[0].BrowserPID != 301 || strays[0].Profile != "cn-base-w0" || strays[0].State != stateStray {
		t.Fatalf("strays %+v, want the Chromium browser 301 whose session is gone first", strays)
	}
	if strays[1].BrowserPID != 306 || strays[1].Profile != "default" || strays[2].BrowserPID != 308 || strays[2].Profile != "young" {
		t.Fatalf("strays %+v, want the Gecko browsers 306 and 308 launched with --profile", strays)
	}
	if age := time.Since(strays[1].Started).Round(time.Minute); age != 67*time.Hour+2*time.Minute {
		t.Fatalf("the stray 306 has run %s, want 67h2m", age)
	}
	aged := agedStrays(strays, 30*time.Minute)
	if len(aged) != 2 || aged[0].BrowserPID != 301 || aged[1].BrowserPID != 306 {
		t.Fatalf("aged strays %+v, want 301 and 306 and never the 42 second old 308", aged)
	}
	if len(agedStrays(strays, never)) != 0 {
		t.Fatal("a stray is aged out with no age set")
	}
	running := map[string]bool{}
	for _, process := range profileProcesses(listing, []string{"/h/.nimon/profiles"}) {
		running[process.Profile] = true
	}
	if len(running) != 5 || !running["held"] || !running["default"] || running["own"] {
		t.Fatalf("profiles with a browser %+v", running)
	}
}

func exitedPID(t *testing.T) int {
	t.Helper()

	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func listProcesses(t *testing.T, lines ...string) {
	t.Helper()

	held := processListing
	processListing = func() (string, error) { return strings.Join(lines, "\n"), nil }
	t.Cleanup(func() { processListing = held })
}

func TestCloseStaleClosesAgedStrayBrowsers(t *testing.T) {
	home := pinHome(t)
	profiles := filepath.Join(home, "tmp", tempDirName, profilesDirName)
	chromium, gecko, young, named := exitedPID(t), exitedPID(t), exitedPID(t), exitedPID(t)
	listProcesses(t,
		strconv.Itoa(chromium)+"     1 01:10:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir="+profiles+"/left --remote-debugging-port=0",
		strconv.Itoa(gecko)+"     1 02-19:02:11 /Applications/Zen.app/Contents/MacOS/Zen --profile "+profiles+"/default --no-remote --remote-debugging-port 0 --headless about:blank",
		strconv.Itoa(young)+"     1    00:42 /Applications/Zen.app/Contents/MacOS/Zen --profile "+profiles+"/starting --no-remote",
		strconv.Itoa(named)+"     1 05:00:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir="+profiles+"/named",
	)
	live := sessionEntry{Session: "here", PID: os.Getpid(), Profile: "named", BrowserPID: named, Idle: "30m", LastUse: time.Now()}
	if err := live.write(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeEntry("here") })

	var listed []sessionEntry
	jsonCLI(t, &listed, "sessions")
	if len(listed) != 4 || listed[0].Session != "here" || listed[1].State != stateStray || listed[3].BrowserPID != young {
		t.Fatalf("sessions %+v, want the live session and three stray browsers", listed)
	}
	out := okCLI(t, "close", "--stale")
	for _, pid := range []int{chromium, gecko} {
		if !strings.Contains(out, "closed browser "+strconv.Itoa(pid)+" on ") {
			t.Fatalf("close --stale leaves the stray browser %d: %s", pid, out)
		}
	}
	if strings.Contains(out, "on starting") || strings.Contains(out, "on named") || strings.Contains(out, "closed here") {
		t.Fatalf("close --stale closes a starting browser or one a session names: %s", out)
	}
	removeEntry("here")
	if out := okCLI(t, "close", "--all"); !strings.Contains(out, "closed browser "+strconv.Itoa(young)+" on starting (stray browser)") {
		t.Fatalf("close --all leaves the young stray browser: %s", out)
	}
	if flag := closeCmd.Flags().Lookup("stale"); !strings.Contains(flag.Usage, "stray browsers that ran longer than NIMON_IDLE") {
		t.Fatalf("the --stale help is %q", flag.Usage)
	}
}

func TestRegistryCommands(t *testing.T) {
	pinHome(t)
	live := sessionEntry{Session: "here", PID: os.Getpid(), Profile: "p", Idle: "30m", LastUse: time.Now()}
	if err := live.write(); err != nil {
		t.Fatal(err)
	}
	gone := sessionEntry{Session: "gone", PID: 0, Profile: "p"}
	if err := gone.write(); err != nil {
		t.Fatal(err)
	}
	var listed []sessionEntry
	jsonCLI(t, &listed, "sessions")
	if len(listed) != 2 || listed[0].Session != "gone" || listed[0].State != stateDead || listed[1].State != stateLive {
		t.Fatalf("sessions %+v", listed)
	}
	out := okCLI(t, "close", "--stale")
	if !strings.Contains(out, "closed gone (dead)") || strings.Contains(out, "closed here") {
		t.Fatalf("close --stale: %s", out)
	}
	if _, found := registered("gone"); found {
		t.Fatal("the dead session is still registered")
	}
	if _, found := registered("here"); !found {
		t.Fatal("close --stale closed a live session")
	}
	removeEntry("here")

	if code, _, errOut := runCLI(t, "open", "--session", "here-tab1", "--tab-of", "gone"); code != cli.ExitRefused || !strings.Contains(errOut, "the session gone holds no browser") {
		t.Fatalf("a tab of a session with no browser exited %d: %s", code, errOut)
	}
	if _, found := registered("here-tab1"); found {
		t.Fatal("a tab with no browser to open in was registered")
	}

	tools := map[string]map[string]any{}
	readOnly := map[string]bool{}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		tools[tool.Name] = tool.InputSchema["properties"].(map[string]any)["flags"].(map[string]any)["properties"].(map[string]any)
		readOnly[tool.Name] = tool.Annotations["readOnlyHint"] == true
	}
	for name, flags := range map[string][]string{"review_site": {"parallel", "repo", "stored"}, "explore_site": {"parallel", "repo", "stored"}, "explore_scan": {"repo", "stored"}, "open": {"owner", "idle", "new-browser", "new-tab", "isolated", "focus"}, "close": {"all", "stale", "browser"}, "sessions": {}} {
		got, ok := tools[name]
		if !ok {
			t.Fatalf("no tool %s", name)
		}
		for _, flag := range flags {
			if got[flag] == nil {
				t.Fatalf("the %s tool has no %s flag", name, flag)
			}
		}
	}
	for _, name := range []string{"review_page", "explore_page"} {
		if tools[name]["worker"] != nil {
			t.Fatalf("the %s tool shows the hidden worker flag", name)
		}
	}
	if tools["open"]["tab-of"] != nil {
		t.Fatal("the open tool shows the hidden tab-of flag")
	}
	if !readOnly["sessions"] {
		t.Fatal("sessions is not read only")
	}
}
