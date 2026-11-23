package nimonstrate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const (
	stateLive     = "live"
	stateIdle     = "idle"
	stateOrphaned = "orphaned"
	stateDead     = "dead"
	stateStray    = "stray browser"
)

type sessionEntry struct {
	Session    string    `json:"session"`
	State      string    `json:"state"`
	PID        int       `json:"pid"`
	Owner      int       `json:"owner,omitempty"`
	Profile    string    `json:"profile,omitempty"`
	Browser    string    `json:"browser,omitempty"`
	BrowserPID int       `json:"browser_pid,omitempty"`
	WS         string    `json:"ws,omitempty"`
	Shared     string    `json:"shared,omitempty"`
	Attached   bool      `json:"attached,omitempty"`
	Tab        string    `json:"tab,omitempty"`
	Headless   bool      `json:"headless"`
	Width      int       `json:"width,omitempty"`
	Height     int       `json:"height,omitempty"`
	Scale      float64   `json:"scale,omitempty"`
	Idle       string    `json:"idle,omitempty"`
	Started    time.Time `json:"started"`
	LastUse    time.Time `json:"last_use"`
}

func registryPath(session string) (string, error) {
	dir, err := runDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, session+".json"), nil
}

func (e sessionEntry) write() error {
	path, err := registryPath(e.Session)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	e.State = ""
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func removeEntry(session string) {
	if path, err := registryPath(session); err == nil {
		_ = os.Remove(path)
	}
}

func (e sessionEntry) idleFor() time.Duration {
	idle, err := parseDuration(e.Idle, 0)
	if err != nil {
		return 0
	}
	return idle
}

func (e sessionEntry) state(now time.Time, isAlive func(int) bool) string {
	switch {
	case !isAlive(e.PID):
		return stateDead
	case e.Owner != 0 && !isAlive(e.Owner):
		return stateOrphaned
	case e.idleFor() > 0 && now.Sub(e.LastUse) > e.idleFor():
		return stateIdle
	}
	return stateLive
}

func readRegistry() []sessionEntry {
	dir, err := runDir()
	if err != nil {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	now := time.Now()
	var out []sessionEntry
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var entry sessionEntry
		if json.Unmarshal(raw, &entry) != nil || entry.Session == "" {
			continue
		}
		entry.State = entry.state(now, alive)
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Session < out[j].Session })
	return out
}

func registered(session string) (sessionEntry, bool) {
	for _, entry := range readRegistry() {
		if entry.Session == session {
			return entry, true
		}
	}
	return sessionEntry{}, false
}

func hostBrowser(entries []sessionEntry, profile string, isAlive func(int) bool) (sessionEntry, bool) {
	for _, entry := range entries {
		if entry.State != stateLive || entry.Attached || entry.WS == "" || entry.Profile != profile || !isAlive(entry.BrowserPID) {
			continue
		}
		if entry.Shared == "" {
			return entry, true
		}
	}
	for _, entry := range entries {
		if entry.State == stateLive && !entry.Attached && entry.WS != "" && entry.Profile == profile && isAlive(entry.BrowserPID) {
			return entry, true
		}
	}
	return sessionEntry{}, false
}

func dependents(entries []sessionEntry, session string) int {
	count := 0
	for _, entry := range entries {
		if entry.Shared == session && entry.State != stateDead {
			count++
		}
	}
	return count
}

func strayBrowsers(entries []sessionEntry) []sessionEntry {
	home, err := settings.Home()
	if err != nil {
		return nil
	}
	raw, err := exec.Command("ps", "-axo", "pid=,ppid=,command=").Output()
	if err != nil {
		return nil
	}
	known := map[int]bool{}
	for _, entry := range entries {
		known[entry.BrowserPID] = true
	}
	return strayIn(string(raw), filepath.Join(home, "profiles")+string(os.PathSeparator), known)
}

func strayIn(listing string, profiles string, known map[int]bool) []sessionEntry {
	var out []sessionEntry
	for _, line := range strings.Split(listing, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || strings.Contains(line, "--type=") {
			continue
		}
		at := strings.Index(line, "--user-data-dir="+profiles)
		if at < 0 {
			continue
		}
		pid, _ := strconv.Atoi(fields[0])
		parent, _ := strconv.Atoi(fields[1])
		if pid == 0 || parent != 1 || known[pid] {
			continue
		}
		profile := strings.TrimPrefix(line[at:], "--user-data-dir="+profiles)
		if end := strings.IndexAny(profile, " \""); end >= 0 {
			profile = profile[:end]
		}
		out = append(out, sessionEntry{State: stateStray, Profile: profile, BrowserPID: pid})
	}
	return out
}

func reap(entry sessionEntry, withBrowser bool) {
	if entry.State != stateDead && entry.State != stateStray && alive(entry.PID) {
		if process, err := os.FindProcess(entry.PID); err == nil {
			_ = process.Signal(os.Interrupt)
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) && alive(entry.PID) {
			time.Sleep(100 * time.Millisecond)
		}
		if alive(entry.PID) {
			killTree(entry.PID)
		}
	}
	if withBrowser && entry.Shared == "" && !entry.Attached && alive(entry.BrowserPID) {
		killTree(entry.BrowserPID)
	}
	if entry.Session != "" {
		removeEntry(entry.Session)
		if path, err := socketPath(entry.Session); err == nil {
			_ = os.Remove(path)
		}
	}
}

func closeRegistry(stale bool) []sessionEntry {
	entries := readRegistry()
	var closed []sessionEntry
	ordered := append([]sessionEntry{}, entries...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Shared != "" && ordered[j].Shared == "" })
	for _, entry := range ordered {
		if stale && entry.State == stateLive {
			continue
		}
		reap(entry, !stale)
		closed = append(closed, entry)
	}
	if stale {
		return closed
	}
	for _, stray := range strayBrowsers(readRegistry()) {
		reap(stray, true)
		closed = append(closed, stray)
	}
	return closed
}

var sessionsCmd = &cobra.Command{
	Use:         "sessions",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Every nimon session on this machine: state, daemon and owner pid, profile, browser pid, last use, and browsers no session holds",
	Example:     "  nimon sessions --json",
	GroupID:     groupBrowser,
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		entries := readRegistry()
		entries = append(entries, strayBrowsers(entries)...)
		if entries == nil {
			entries = []sessionEntry{}
		}
		return printValue(cmd.OutOrStdout(), entries)
	},
}

func closeAll(cmd *cobra.Command, stale bool) error {
	closed := closeRegistry(stale)
	for _, entry := range closed {
		name := entry.Session
		if name == "" {
			name = "browser " + strconv.Itoa(entry.BrowserPID) + " on " + entry.Profile
		}
		cmd.Println("closed " + name + " (" + entry.State + ")")
	}
	if len(closed) == 0 {
		cmd.Println("nothing to close")
	}
	return nil
}

func init() {
	rootCmd.AddCommand(sessionsCmd)
}

func listeningPort(pid int) int {
	raw, err := exec.Command("lsof", "-a", "-p", strconv.Itoa(pid), "-iTCP", "-sTCP:LISTEN", "-Fn").Output()
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if _, port, found := strings.Cut(strings.TrimPrefix(line, "n"), ":"); found && strings.HasPrefix(line, "n") {
			if number, err := strconv.Atoi(port); err == nil && portOpen(number) {
				return number
			}
		}
	}
	return 0
}

func profileBrowser(profile string) (browserProcess, string, bool) {
	dir, err := profileDir(profile)
	if err != nil {
		return browserProcess{}, "", false
	}
	processes, _ := browserProcesses()
	for _, process := range processes {
		if process.DataDir != dir {
			continue
		}
		if process.Port == 0 {
			process.Port = listeningPort(process.PID)
		}
		if process.Port == 0 {
			return browserProcess{}, "", false
		}
		if kind := kindNamed(process.Name); kind != nil && kind.BiDi {
			return process, bidiURL(process.Port), true
		}
		_, ws, err := debuggerTabs(process.Port)
		if err != nil || ws == "" {
			return browserProcess{}, "", false
		}
		return process, ws, true
	}
	return browserProcess{}, "", false
}

func heldTabs(entries []sessionEntry) ([]string, []string) {
	var ids, urls []string
	held := sessionFlag
	defer func() { sessionFlag = held }()
	for _, entry := range entries {
		if entry.State == stateDead {
			continue
		}
		if entry.Tab != "" {
			ids = append(ids, entry.Tab)
			continue
		}
		sessionFlag = entry.Session
		var status statusReply
		if call("status", nil, &status) == nil && status.URL != "" {
			urls = append(urls, status.URL)
		}
	}
	return ids, urls
}
