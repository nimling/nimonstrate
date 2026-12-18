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
	Session      string    `json:"session"`
	State        string    `json:"state"`
	PID          int       `json:"pid"`
	Owner        int       `json:"owner,omitempty"`
	Profile      string    `json:"profile,omitempty"`
	Browser      string    `json:"browser,omitempty"`
	BrowserPID   int       `json:"browser_pid,omitempty"`
	WS           string    `json:"ws,omitempty"`
	Shared       string    `json:"shared,omitempty"`
	Attached     bool      `json:"attached,omitempty"`
	Tab          string    `json:"tab,omitempty"`
	Headless     bool      `json:"headless"`
	Width        int       `json:"width,omitempty"`
	Height       int       `json:"height,omitempty"`
	Scale        float64   `json:"scale,omitempty"`
	ScaleDefault bool      `json:"scale_default,omitempty"`
	Idle         string    `json:"idle,omitempty"`
	Started      time.Time `json:"started"`
	LastUse      time.Time `json:"last_use"`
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

const (
	runLockName = "nimon.lock"
	claimSuffix = ".claim"
	lockStale   = 30 * time.Second
	claimFresh  = 2 * time.Minute
)

type openClaim struct {
	Session    string `json:"session"`
	Profile    string `json:"profile,omitempty"`
	BrowserPID int    `json:"browser_pid,omitempty"`
}

func lockRun() func() {
	dir, err := runDir()
	if err != nil || !fileExists(dir) {
		return func() {}
	}
	path := filepath.Join(dir, runLockName)
	deadline := time.Now().Add(lockStale + 5*time.Second)
	for time.Now().Before(deadline) {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = file.Close()
			return func() { _ = os.Remove(path) }
		}
		if info, statErr := os.Stat(path); statErr == nil && time.Since(info.ModTime()) > lockStale {
			_ = os.Remove(path)
			continue
		}
		time.Sleep(20 * time.Millisecond)
	}
	return func() {}
}

func (c openClaim) write() error {
	dir, err := runDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, c.Session+claimSuffix), raw, 0o600)
}

func dropClaim(session string) {
	if dir, err := runDir(); err == nil {
		_ = os.Remove(filepath.Join(dir, session+claimSuffix))
	}
}

func readClaims() []openClaim {
	dir, err := runDir()
	if err != nil {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"+claimSuffix))
	var out []openClaim
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			continue
		}
		if time.Since(info.ModTime()) > claimFresh {
			_ = os.Remove(file)
			continue
		}
		raw, err := os.ReadFile(file)
		var claim openClaim
		if err == nil && json.Unmarshal(raw, &claim) == nil && claim.Session != "" {
			out = append(out, claim)
		}
	}
	return out
}

func claimBrowser(session string, profile string) (browserProcess, string, bool) {
	defer lockRun()()
	running, ws, found := profileBrowser(profile)
	if found {
		_ = openClaim{Session: session, Profile: profile, BrowserPID: running.PID}.write()
	}
	return running, ws, found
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

var processListing = func() (string, error) {
	raw, err := exec.Command("ps", "-axo", "pid=,ppid=,etime=,command=").Output()
	return string(raw), err
}

type profileProcess struct {
	PID     int
	Parent  int
	Root    string
	Profile string
	Age     time.Duration
	Helper  bool
}

func elapsed(text string) time.Duration {
	days := 0
	if head, rest, found := strings.Cut(text, "-"); found {
		days, _ = strconv.Atoi(head)
		text = rest
	}
	seconds := 0
	for _, part := range strings.Split(text, ":") {
		number, _ := strconv.Atoi(part)
		seconds = seconds*60 + number
	}
	return time.Duration(days)*24*time.Hour + time.Duration(seconds)*time.Second
}

func launchedProfile(line string, roots []string) (string, string, bool) {
	for _, root := range roots {
		for _, form := range []string{"--user-data-dir=" + root + string(os.PathSeparator), "--profile " + root + string(os.PathSeparator)} {
			at := strings.Index(line, form)
			if at < 0 {
				continue
			}
			profile := line[at+len(form):]
			if end := strings.IndexAny(profile, " \""); end >= 0 {
				profile = profile[:end]
			}
			return root, profile, profile != ""
		}
	}
	return "", "", false
}

func profileProcesses(listing string, roots []string) []profileProcess {
	var out []profileProcess
	for _, line := range strings.Split(listing, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		root, profile, found := launchedProfile(line, roots)
		pid, _ := strconv.Atoi(fields[0])
		if !found || pid == 0 {
			continue
		}
		parent, _ := strconv.Atoi(fields[1])
		helper := strings.Contains(line, "--type=") || strings.Contains(line, "-contentproc")
		out = append(out, profileProcess{PID: pid, Parent: parent, Root: root, Profile: profile, Age: elapsed(fields[2]), Helper: helper})
	}
	return out
}

func strayBrowsers(entries []sessionEntry) []sessionEntry {
	listing, err := processListing()
	if err != nil {
		return nil
	}
	known := map[int]bool{}
	for _, entry := range entries {
		known[entry.BrowserPID] = true
	}
	for _, claim := range readClaims() {
		known[claim.BrowserPID] = true
	}
	return strayIn(listing, profileRoots(), known)
}

func strayIn(listing string, roots []string, known map[int]bool) []sessionEntry {
	var out []sessionEntry
	now := time.Now()
	for _, process := range profileProcesses(listing, roots) {
		if process.Helper || process.Parent != 1 || known[process.PID] {
			continue
		}
		out = append(out, sessionEntry{State: stateStray, Profile: process.Profile, BrowserPID: process.PID, Started: now.Add(-process.Age)})
	}
	return out
}

func agedStrays(strays []sessionEntry, age time.Duration) []sessionEntry {
	var out []sessionEntry
	for _, stray := range strays {
		if age >= 0 && time.Since(stray.Started) > age {
			out = append(out, stray)
		}
	}
	return out
}

func strayAge() time.Duration {
	idle := settingDuration("NIMON_IDLE", 0)
	if idle <= 0 {
		return never
	}
	return idle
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
	strays := strayBrowsers(readRegistry())
	if stale {
		strays = agedStrays(strays, strayAge())
	}
	for _, stray := range strays {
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
	dir := profilePath(profile)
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
