package nimonstrate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type browserProcess struct {
	Name    string `json:"name"`
	PID     int    `json:"pid"`
	Path    string `json:"path"`
	Port    int    `json:"port"`
	DataDir string `json:"data_dir"`
}

type browserTab struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

type attachment struct {
	Browser string     `json:"browser"`
	PID     int        `json:"pid"`
	Port    int        `json:"port"`
	WSURL   string     `json:"ws"`
	Tab     browserTab `json:"tab"`
}

type browserKind struct {
	Name    string
	Markers []string
	App     string
	Bins    []string
	DataDir map[string]string
	BiDi    bool
}

var browserKinds = []browserKind{
	{Name: "Brave Beta", Markers: []string{"Brave Browser Beta", "brave-browser-beta"}, App: "Brave Browser Beta", Bins: []string{"brave-browser-beta"}, DataDir: map[string]string{"darwin": "Library/Application Support/BraveSoftware/Brave-Browser-Beta", "linux": ".config/BraveSoftware/Brave-Browser-Beta"}},
	{Name: "Brave Nightly", Markers: []string{"Brave Browser Nightly", "brave-browser-nightly"}, App: "Brave Browser Nightly", Bins: []string{"brave-browser-nightly"}, DataDir: map[string]string{"darwin": "Library/Application Support/BraveSoftware/Brave-Browser-Nightly", "linux": ".config/BraveSoftware/Brave-Browser-Nightly"}},
	{Name: "Brave", Markers: []string{"Brave Browser", "brave-browser", "/brave"}, App: "Brave Browser", Bins: []string{"brave-browser", "brave"}, DataDir: map[string]string{"darwin": "Library/Application Support/BraveSoftware/Brave-Browser", "linux": ".config/BraveSoftware/Brave-Browser"}},
	{Name: "Chrome Beta", Markers: []string{"Google Chrome Beta", "google-chrome-beta"}, App: "Google Chrome Beta", Bins: []string{"google-chrome-beta"}, DataDir: map[string]string{"darwin": "Library/Application Support/Google/Chrome Beta", "linux": ".config/google-chrome-beta"}},
	{Name: "Chrome Dev", Markers: []string{"Google Chrome Dev", "google-chrome-unstable"}, App: "Google Chrome Dev", Bins: []string{"google-chrome-unstable"}, DataDir: map[string]string{"darwin": "Library/Application Support/Google/Chrome Dev", "linux": ".config/google-chrome-unstable"}},
	{Name: "Chrome Canary", Markers: []string{"Google Chrome Canary"}, App: "Google Chrome Canary", DataDir: map[string]string{"darwin": "Library/Application Support/Google/Chrome Canary"}},
	{Name: "Chrome", Markers: []string{"Google Chrome", "google-chrome", "/chrome"}, App: "Google Chrome", Bins: []string{"google-chrome", "google-chrome-stable"}, DataDir: map[string]string{"darwin": "Library/Application Support/Google/Chrome", "linux": ".config/google-chrome"}},
	{Name: "Thorium", Markers: []string{"Thorium.app/Contents/MacOS/", "thorium-browser", "/thorium"}, App: "Thorium", Bins: []string{"thorium-browser"}, DataDir: map[string]string{"darwin": "Library/Application Support/Thorium", "linux": ".config/thorium"}},
	{Name: "Chromium", Markers: []string{"Chromium", "chromium"}, App: "Chromium", Bins: []string{"chromium", "chromium-browser"}, DataDir: map[string]string{"darwin": "Library/Application Support/Chromium", "linux": ".config/chromium"}},
	{Name: "Edge Beta", Markers: []string{"Microsoft Edge Beta", "microsoft-edge-beta", "msedge-beta"}, App: "Microsoft Edge Beta", Bins: []string{"microsoft-edge-beta"}, DataDir: map[string]string{"darwin": "Library/Application Support/Microsoft Edge Beta", "linux": ".config/microsoft-edge-beta"}},
	{Name: "Edge Dev", Markers: []string{"Microsoft Edge Dev", "microsoft-edge-dev", "msedge-dev"}, App: "Microsoft Edge Dev", Bins: []string{"microsoft-edge-dev"}, DataDir: map[string]string{"darwin": "Library/Application Support/Microsoft Edge Dev", "linux": ".config/microsoft-edge-dev"}},
	{Name: "Edge Canary", Markers: []string{"Microsoft Edge Canary"}, App: "Microsoft Edge Canary", DataDir: map[string]string{"darwin": "Library/Application Support/Microsoft Edge Canary"}},
	{Name: "Edge", Markers: []string{"Microsoft Edge", "msedge"}, App: "Microsoft Edge", Bins: []string{"microsoft-edge"}, DataDir: map[string]string{"darwin": "Library/Application Support/Microsoft Edge", "linux": ".config/microsoft-edge"}},
	{Name: "Arc", Markers: []string{"Arc.app/Contents/MacOS/Arc", "/Arc.app"}, App: "Arc", DataDir: map[string]string{"darwin": "Library/Application Support/Arc/User Data"}},
	{Name: "Dia", Markers: []string{"Dia.app/Contents/MacOS/Dia"}, App: "Dia", DataDir: map[string]string{"darwin": "Library/Application Support/Dia/User Data"}},
	{Name: "Vivaldi", Markers: []string{"Vivaldi"}, App: "Vivaldi", Bins: []string{"vivaldi"}, DataDir: map[string]string{"darwin": "Library/Application Support/Vivaldi", "linux": ".config/vivaldi"}},
	{Name: "Opera GX", Markers: []string{"Opera GX.app/Contents/MacOS/"}, App: "Opera GX", DataDir: map[string]string{"darwin": "Library/Application Support/com.operasoftware.OperaGX"}},
	{Name: "Opera", Markers: []string{"Opera.app/Contents/MacOS/", "/opera"}, App: "Opera", Bins: []string{"opera"}, DataDir: map[string]string{"darwin": "Library/Application Support/com.operasoftware.Opera", "linux": ".config/opera"}},
	{Name: "Comet", Markers: []string{"Comet.app/Contents/MacOS/"}, App: "Comet", DataDir: map[string]string{"darwin": "Library/Application Support/Comet"}},
	{Name: "Helium", Markers: []string{"Helium.app/Contents/MacOS/"}, App: "Helium", DataDir: map[string]string{"darwin": "Library/Application Support/net.imput.helium"}},
	{Name: "Yandex", Markers: []string{"Yandex.app/Contents/MacOS/", "yandex-browser", "yandex_browser"}, App: "Yandex", Bins: []string{"yandex-browser"}, DataDir: map[string]string{"darwin": "Library/Application Support/Yandex/YandexBrowser", "linux": ".config/yandex-browser"}},
	{Name: "Safari", Markers: []string{"Safari.app/Contents/MacOS/Safari"}, App: "Safari"},
	{Name: "Zen", Markers: []string{"Zen.app/Contents/MacOS/", "zen-browser"}, App: "Zen", Bins: []string{"zen-browser", "zen"}, DataDir: map[string]string{"darwin": "Library/Application Support/zen", "linux": ".zen"}, BiDi: true},
	{Name: "LibreWolf", Markers: []string{"LibreWolf.app/Contents/MacOS/", "/librewolf"}, App: "LibreWolf", Bins: []string{"librewolf"}, DataDir: map[string]string{"darwin": "Library/Application Support/librewolf", "linux": ".librewolf"}, BiDi: true},
	{Name: "Waterfox", Markers: []string{"Waterfox.app/Contents/MacOS/", "/waterfox"}, App: "Waterfox", Bins: []string{"waterfox"}, DataDir: map[string]string{"darwin": "Library/Application Support/Waterfox", "linux": ".waterfox"}, BiDi: true},
	{Name: "Floorp", Markers: []string{"Floorp.app/Contents/MacOS/", "/floorp"}, App: "Floorp", Bins: []string{"floorp"}, DataDir: map[string]string{"darwin": "Library/Application Support/Floorp", "linux": ".floorp"}, BiDi: true},
	{Name: "Firefox Developer Edition", Markers: []string{"Firefox Developer Edition.app/Contents/MacOS/", "firefox-developer-edition", "firefox-devedition"}, App: "Firefox Developer Edition", Bins: []string{"firefox-developer-edition", "firefox-devedition"}, DataDir: map[string]string{"darwin": "Library/Application Support/Firefox", "linux": ".mozilla/firefox"}, BiDi: true},
	{Name: "Firefox Nightly", Markers: []string{"Firefox Nightly.app/Contents/MacOS/", "firefox-nightly"}, App: "Firefox Nightly", Bins: []string{"firefox-nightly"}, DataDir: map[string]string{"darwin": "Library/Application Support/Firefox", "linux": ".mozilla/firefox"}, BiDi: true},
	{Name: "Firefox", Markers: []string{"Firefox.app/Contents/MacOS/", "/firefox"}, App: "Firefox", Bins: []string{"firefox"}, DataDir: map[string]string{"darwin": "Library/Application Support/Firefox", "linux": ".mozilla/firefox"}, BiDi: true},
}

var (
	portPattern    = regexp.MustCompile(`--remote-debugging-port[= ](\d+)`)
	dataDirPattern = regexp.MustCompile(`--(?:user-data-dir|profile)[= ]("[^"]+"|\S+)`)
)

func kindOf(command string) *browserKind {
	for index := range browserKinds {
		for _, marker := range browserKinds[index].Markers {
			if strings.Contains(command, marker) {
				return &browserKinds[index]
			}
		}
	}
	return nil
}

func browserProcesses() ([]browserProcess, error) {
	raw, err := exec.Command("ps", "-axo", "pid=,command=").Output()
	if err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not list processes", Cause: err}
	}
	home, _ := os.UserHomeDir()
	var out []browserProcess
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "--type=") || strings.Contains(line, "crashpad") || strings.Contains(line, "Helper") || strings.Contains(line, "-contentproc") || strings.Contains(line, "plugin-container") {
			continue
		}
		pidText, command, found := strings.Cut(line, " ")
		if !found {
			continue
		}
		executable := command
		if at := strings.Index(command, " -"); at > 0 {
			executable = command[:at]
		}
		kind := kindOf(executable)
		if kind == nil {
			continue
		}
		pid, _ := strconv.Atoi(pidText)
		process := browserProcess{Name: kind.Name, PID: pid, Path: executable}
		if match := portPattern.FindStringSubmatch(command); match != nil {
			process.Port, _ = strconv.Atoi(match[1])
		}
		if match := dataDirPattern.FindStringSubmatch(command); match != nil {
			process.DataDir = strings.Trim(match[1], "\"")
		} else if dir, ok := kind.DataDir[runtime.GOOS]; ok {
			process.DataDir = filepath.Join(home, dir)
		}
		if kind.BiDi {
			process.Port = bidiPort(process, strings.Contains(command, "--profile"))
		} else if process.Port == 0 && process.DataDir != "" {
			if lines, found := devToolsPortIn(process.DataDir); found {
				if port, err := strconv.Atoi(strings.TrimSpace(lines[0])); err == nil && portOpen(port) {
					process.Port = port
				}
			}
		}
		out = append(out, process)
	}
	return out, nil
}

func portOpen(port int) bool {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	response, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/json/version")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusOK
}

func debuggerTabs(port int) ([]browserTab, string, error) {
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/json/list")
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	var tabs []browserTab
	if err := json.NewDecoder(response.Body).Decode(&tabs); err != nil {
		return nil, "", err
	}
	version, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/json/version")
	if err != nil {
		return nil, "", err
	}
	defer version.Body.Close()
	var info struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(version.Body).Decode(&info); err != nil {
		return nil, "", err
	}
	return tabs, info.WebSocketDebuggerURL, nil
}

func urlMatches(wanted string, candidate string) int {
	if candidate == wanted {
		return 3
	}
	w, errW := url.Parse(wanted)
	c, errC := url.Parse(candidate)
	if errW != nil || errC != nil {
		return 0
	}
	if w.Host != "" && c.Host != w.Host {
		return 0
	}
	if strings.TrimRight(c.Path, "/") == strings.TrimRight(w.Path, "/") {
		return 2
	}
	if strings.HasPrefix(c.Path, w.Path) || (w.Path == "" || w.Path == "/") {
		return 1
	}
	return 0
}

func findTab(wanted string) (*attachment, []browserProcess, error) {
	if found, _ := tabIn(cachedProcesses(), wanted); found != nil {
		return found, nil, nil
	}
	processes, err := browserProcesses()
	if err != nil {
		return nil, nil, err
	}
	writeBrowserCache(processes)
	found, held := tabIn(processes, wanted)
	if found == nil && held != nil {
		return nil, processes, held
	}
	return found, processes, nil
}

func tabIn(processes []browserProcess, wanted string) (*attachment, error) {
	var best *attachment
	var held error
	bestScore := 0
	for _, process := range processes {
		if process.Port == 0 {
			continue
		}
		tabs, ws, err := processTabs(process)
		if err != nil {
			if kind := kindNamed(process.Name); kind != nil && kind.BiDi && held == nil {
				held = err
			}
			continue
		}
		for _, tab := range tabs {
			if tab.Type != "page" {
				continue
			}
			score := urlMatches(wanted, tab.URL)
			if score > bestScore {
				bestScore = score
				best = &attachment{Browser: process.Name, PID: process.PID, Port: process.Port, WSURL: ws, Tab: tab}
			}
		}
	}
	return best, held
}

func tabsByScript(kind browserKind) []string {
	if kind.Name == "Zen" {
		var urls []string
		for _, one := range slybTabs() {
			urls = append(urls, one.URL)
		}
		return urls
	}
	if runtime.GOOS != "darwin" || kind.App == "" || kind.BiDi {
		return nil
	}
	script := `tell application "System Events" to set isOpen to (name of processes) contains "` + kind.App + `"
if not isOpen then return ""
tell application "` + kind.App + `"
  set out to ""
  repeat with w in windows
    repeat with t in tabs of w
      set out to out & (URL of t) & linefeed
    end repeat
  end repeat
  return out
end tell`
	raw, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return nil
	}
	var urls []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			urls = append(urls, line)
		}
	}
	return urls
}

type holder struct {
	Browser string `json:"browser"`
	URL     string `json:"url"`
	Drive   string `json:"drive"`
}

func holdersByScript(wanted string) []holder {
	var out []holder
	for _, kind := range browserKinds {
		for _, tabURL := range tabsByScript(kind) {
			if urlMatches(wanted, tabURL) == 0 {
				continue
			}
			drive := "relaunch with a remote port: nimon attach " + strconv.Quote(wanted) + " --relaunch"
			if kind.Name == "Safari" {
				drive = kind.Name + " speaks no remote protocol; open the url in another browser"
			}
			out = append(out, holder{Browser: kind.Name, URL: tabURL, Drive: drive})
		}
	}
	return out
}

func relaunch(ctx context.Context, name string, processes []browserProcess, wanted string) (*attachment, error) {
	var target *browserProcess
	for index := range processes {
		if processes[index].Name == name && processes[index].Port == 0 {
			target = &processes[index]
		}
	}
	if target == nil {
		return nil, cli.Refused("no running "+name+" without a DevTools port to relaunch", "")
	}
	var kind browserKind
	for _, candidate := range browserKinds {
		if candidate.Name == name {
			kind = candidate
		}
	}
	if kind.Name == "Zen" {
		return relaunchZen(ctx, wanted)
	}
	if runtime.GOOS == "darwin" {
		_ = exec.Command("osascript", "-e", `tell application "`+kind.App+`" to quit`).Run()
	} else if process, err := os.FindProcess(target.PID); err == nil {
		_ = process.Signal(os.Interrupt)
	}
	if err := waitQuit(ctx, name, target.PID); err != nil {
		return nil, err
	}
	if kind.BiDi {
		return relaunchBiDi(ctx, name, *target, wanted)
	}
	for _, stale := range devToolsPortFiles(target.DataDir) {
		_ = os.Remove(stale)
	}
	cmd := exec.Command(target.Path, "--remote-debugging-port=0", "--user-data-dir="+target.DataDir, "--restore-last-session", wanted)
	cmd.SysProcAttr = detachAttr()
	if err := cmd.Start(); err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not relaunch " + name, Cause: err}
	}
	go func() { _ = cmd.Wait() }()
	if _, err := waitDevTools(ctx, target.DataDir, cmd, 30*time.Second); err != nil {
		return nil, cli.Refused(name+" came back without a DevTools port, which Chrome refuses on its default profile since version 136; open the url in a profile started with --remote-debugging-port, or let nimon open launch its own", "")
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		found, _, err := findTab(wanted)
		if err == nil && found != nil {
			return found, nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil, cli.Refused(name+" is back with a DevTools port but no tab shows "+wanted+" yet; run nimon attach again", "")
}

var attachRelaunch bool

var attachCmd = &cobra.Command{
	Use:   "attach <url>",
	Short: "Find the running browser that has this url open and drive that tab, whatever browser it is",
	Long: `Find the running browser that has this url open and drive that tab in place, without launching anything.

Every running browser process is read. A browser that exposes a remote port, because it was started
with --remote-debugging-port or by nimon open, is asked for its tabs and the one showing the url, most
recently active first, becomes the session: a Chromium based browser over the DevTools protocol, Zen,
Firefox and the browsers built on it over WebDriver BiDi. A browser without a port is found through its tabs on macOS, Zen through
slyb, and named; --relaunch quits it and starts it again with a port on the same profile, which keeps
its tabs through session restore, waiting up to 90 seconds for a large session; Zen is never quit or
started by nimon, slyb remote get gives its port. Safari speaks no remote protocol and is named as holding the url,
nothing more.`,
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := args[0]
		var status statusReply
		if err := call("status", nil, &status); err == nil {
			return cli.Refused("a session named "+status.Session+" is already open here; close it, or pick another with --session", "")
		}
		found, processes, err := findTab(wanted)
		if err != nil {
			return err
		}
		if found == nil {
			holders := holdersByScript(wanted)
			if attachRelaunch && len(holders) > 0 && holders[0].Browser != "Safari" {
				found, err = relaunch(cmd.Context(), holders[0].Browser, processes, wanted)
				if err != nil {
					return err
				}
			} else if len(holders) > 0 {
				if err := printValue(cmd.OutOrStdout(), holders); err != nil {
					return err
				}
				return cli.Refused("the url is open in a browser started without a remote port, see the drive column", "")
			} else {
				var names []string
				for _, process := range processes {
					names = appendUnique(names, process.Name)
				}
				if len(names) == 0 {
					return cli.Refused("no browser is running; nimon open launches one", "")
				}
				return cli.Refused("no tab in "+strings.Join(names, ", ")+" shows "+wanted+"; open it there, or nimon open "+wanted, "")
			}
		}
		options := serveOptions{Session: sessionName(), Attach: found.WSURL, Target: found.Tab.ID, Browser: found.Browser, BrowserPID: found.PID}
		if err := spawnDaemon(cmd.Context(), options); err != nil {
			return err
		}
		if err := call("status", nil, &status); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), status)
	},
}

var browsersCmd = &cobra.Command{
	Use:         "browsers",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Every running browser, its pid, remote port and profile folder; remembered in ~/" + projectDirName + "/" + browserCacheName + " so attach finds it faster",
	GroupID:     groupBrowser,
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		processes, err := browserProcesses()
		if err != nil {
			return err
		}
		writeBrowserCache(processes)
		return printValue(cmd.OutOrStdout(), processes)
	},
}

func init() {
	attachCmd.Flags().BoolVar(&attachRelaunch, "relaunch", false, "quit a browser that has the url but no remote port and start it again with one")
	rootCmd.AddCommand(attachCmd, browsersCmd)
}

func bidiOpen(port int) bool {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	response, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return strings.Contains(response.Header.Get("Server"), "httpd.js")
}

func bidiPort(process browserProcess, ownProfile bool) int {
	if process.Port != 0 && bidiOpen(process.Port) {
		return process.Port
	}
	dirs := []string{process.DataDir}
	if !ownProfile {
		dirs, _ = filepath.Glob(filepath.Join(process.DataDir, "Profiles", "*"))
	}
	for _, dir := range dirs {
		if server, found := bidiServerIn(dir); found && bidiOpen(server.Port) {
			return server.Port
		}
	}
	return 0
}

func bidiTabs(port int) ([]browserTab, string, error) {
	connection, err := dialBidi(context.Background(), bidiURL(port))
	if err != nil {
		return nil, "", err
	}
	defer connection.close()
	var tree geckoTree
	depth := 0
	if err := connection.send("browsingContext.getTree", geckoTreeParams{MaxDepth: &depth}, &tree); err != nil {
		return nil, "", err
	}
	tabs := make([]browserTab, 0, len(tree.Contexts))
	for _, page := range tree.Contexts {
		tabs = append(tabs, browserTab{ID: page.Context, Type: "page", URL: page.URL})
	}
	return tabs, bidiURL(port), nil
}

func processTabs(process browserProcess) ([]browserTab, string, error) {
	if kind := kindNamed(process.Name); kind != nil && kind.BiDi {
		return bidiTabs(process.Port)
	}
	return debuggerTabs(process.Port)
}

type slybTab struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Loaded bool   `json:"loaded"`
}

func slybTabs() []slybTab {
	raw, err := exec.Command("slyb", "tab", "get", "--json").Output()
	if err != nil {
		return nil
	}
	var tabs []slybTab
	if json.Unmarshal(raw, &tabs) != nil {
		return nil
	}
	return tabs
}

func relaunchBiDi(ctx context.Context, name string, target browserProcess, wanted string) (*attachment, error) {
	cmd := exec.Command(target.Path, "--remote-debugging-port", "0", wanted)
	cmd.SysProcAttr = detachAttr()
	if err := cmd.Start(); err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not relaunch " + name, Cause: err}
	}
	go func() { _ = cmd.Wait() }()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		found, _, err := findTab(wanted)
		if err == nil && found != nil {
			return found, nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil, cli.Refused(name+" is back but no tab shows "+wanted+" over its remote port yet; run nimon attach again", "")
}

const relaunchQuitPatience = 90 * time.Second

func waitQuit(ctx context.Context, name string, pid int) error {
	started := time.Now()
	noted := started
	for alive(pid) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Since(started) > relaunchQuitPatience {
			return cli.Refused(name+" did not quit within "+relaunchQuitPatience.String()+"; close it yourself, then run nimon attach again", "")
		}
		if time.Since(noted) >= 5*time.Second {
			noted = time.Now()
			fmt.Fprintf(os.Stderr, "waiting for %s to quit, %s\n", name, time.Since(started).Round(time.Second))
		}
		time.Sleep(300 * time.Millisecond)
	}
	return nil
}

type slybRemote struct {
	Port int `json:"port"`
}

func slybRemotePort(ctx context.Context) (int, error) {
	if _, err := exec.LookPath("slyb"); err != nil {
		return 0, cli.Refused("Zen has no remote port and slyb is not on the PATH; start Zen with --remote-debugging-port, or install slyb", "")
	}
	cmd := exec.CommandContext(ctx, "slyb", "remote", "get", "--json")
	cmd.Stderr = os.Stderr
	raw, err := cmd.Output()
	var remote slybRemote
	if err != nil || json.Unmarshal(raw, &remote) != nil || remote.Port == 0 {
		return 0, cli.Refused("Zen has no remote port and the installed slyb has no `slyb remote get` that gives it one; update slyb and run it, or start Zen with --remote-debugging-port", "")
	}
	return remote.Port, nil
}

func slybTabReady(wanted string, selected map[string]bool) bool {
	var best *slybTab
	bestScore := 0
	tabs := slybTabs()
	for index := range tabs {
		if score := urlMatches(wanted, tabs[index].URL); score > bestScore {
			bestScore = score
			best = &tabs[index]
		}
	}
	if best == nil {
		return false
	}
	if !best.Loaded && !selected[best.ID] {
		selected[best.ID] = true
		_ = exec.Command("slyb", "tab", "update", best.ID, "--select").Run()
	}
	return best.Loaded
}

func relaunchZen(ctx context.Context, wanted string) (*attachment, error) {
	port, err := slybRemotePort(ctx)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	noted := started
	selected := map[string]bool{}
	for time.Since(started) < relaunchQuitPatience {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if bidiOpen(port) && slybTabReady(wanted, selected) {
			found, _, err := findTab(wanted)
			if err == nil && found != nil {
				return found, nil
			}
		}
		if time.Since(noted) >= 5*time.Second {
			noted = time.Now()
			fmt.Fprintf(os.Stderr, "waiting for the tab showing %s in Zen, %s\n", wanted, time.Since(started).Round(time.Second))
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil, cli.Refused("Zen has its remote port but the restored tab showing "+wanted+" is not loaded yet; run nimon attach again", "")
}
