package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nimling/nimbody/v2/cli"
)

type heldCache struct {
	home    string
	temp    string
	store   string
	caches  string
	running string
	gone    string
	kept    string
}

func hold(t *testing.T, path string, file string) string {
	t.Helper()

	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, file), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func fabricateCache(t *testing.T) heldCache {
	t.Helper()

	home := pinHome(t)
	caches, err := legacyCacheRoot()
	if err != nil {
		t.Fatal(err)
	}
	held := heldCache{home: home, temp: tempRoot(), store: filepath.Join(home, "work", storeDirName), caches: caches}
	held.running = hold(t, filepath.Join(held.temp, profilesDirName, "running"), "Cookies")
	held.gone = hold(t, filepath.Join(held.temp, profilesDirName, "gone"), "Cookies")
	named := hold(t, filepath.Join(held.temp, profilesDirName, "named"), "Cookies")
	for _, profile := range []string{held.running, held.gone, named} {
		hold(t, diskCachePath(profile), "data_0")
	}
	hold(t, filepath.Join(held.temp, diskCacheDirName, "orphan-00000000"), "data_0")
	hold(t, filepath.Join(sessionTemp("holder"), "example.com", cacheShots), "live.png")
	hold(t, filepath.Join(sessionTemp("left"), "example.com", cacheShots), "left.png")
	hold(t, filepath.Join(sessionTemp("left"), "example.com", cacheRecordings, "20261218-000000-demo"), "demo.mp4")
	hold(t, filepath.Join(held.temp, resultsDirName, "work-00000000"), "results.json")

	if err := storeProfile("kept"); err != nil {
		t.Fatal(err)
	}
	held.kept = hold(t, filepath.Join(held.store, profilesDirName, "kept"), "Cookies")
	hold(t, diskCachePath(held.kept), "data_0")
	for _, kind := range []string{cacheShots, cacheRecordings, "data"} {
		dir, err := storePath("https://example.com/", kind)
		if err != nil {
			t.Fatal(err)
		}
		hold(t, dir, "kept.bin")
	}

	hold(t, filepath.Join(home, ".nimon", profilesDirName, "old"), "Cookies")
	hold(t, filepath.Join(home, ".nimon", profilesDirName, "oldrun"), "Cookies")
	hold(t, filepath.Join(home, ".nimon", "example.com", cacheShots), "old.png")
	hold(t, filepath.Join(home, ".nimon", "plugin", ".claude-plugin"), "plugin.json")
	hold(t, filepath.Join(caches, "old"), "data_0")
	if err := os.WriteFile(filepath.Join(caches, browserCacheName), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	listProcesses(t,
		"  700   650 03-00:00:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir="+held.running+" --remote-debugging-port=0",
		"  701   650 03-00:00:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir="+filepath.Join(home, ".nimon", profilesDirName, "oldrun")+" --remote-debugging-port=0",
	)
	entry := sessionEntry{Session: "holder", PID: os.Getpid(), Profile: "named", Idle: "30m", LastUse: time.Now()}
	if err := entry.write(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeEntry("holder") })
	return held
}

func names(items []cacheItem, where string, kind string) string {
	var out []string
	for _, item := range items {
		if item.Kind == kind && item.Where == where {
			out = append(out, item.Name)
		}
	}
	return strings.Join(out, ",")
}

func rowOf(t *testing.T, rows []cacheRow, where string, kind string) cacheRow {
	t.Helper()

	for _, row := range rows {
		if row.Where == where && row.Kind == kind {
			return row
		}
	}
	t.Fatalf("cache get has no %s row for %s: %+v", where, kind, rows)
	return cacheRow{}
}

func TestCacheGetAndDelete(t *testing.T) {
	held := fabricateCache(t)

	var rows []cacheRow
	jsonCLI(t, &rows, "cache", "get")
	if row := rowOf(t, rows, whereTemp, cacheProfiles); row.Count != 3 || row.Bytes != 3*2048 || row.Path != held.temp || row.Size != "6.0 KB" {
		t.Fatalf("the temp profiles row is %+v", row)
	}
	if rowOf(t, rows, whereTemp, cacheDiskCache).Count != 5 || rowOf(t, rows, whereTemp, cacheShots).Count != 2 || rowOf(t, rows, whereTemp, cacheRecordings).Count != 1 || rowOf(t, rows, whereTemp, cacheResults).Count != 1 || rowOf(t, rows, whereTemp, cacheDownloads).Count != 0 {
		t.Fatalf("the temp rows are %+v", rows)
	}
	for _, kind := range []string{cacheProfiles, cacheShots, cacheRecordings, "data"} {
		if row := rowOf(t, rows, whereStore, kind); row.Count != 1 || row.Path != held.store {
			t.Fatalf("the store row for %s is %+v, want one held under %s", kind, row, held.store)
		}
	}
	if row := rowOf(t, rows, whereLegacy, cacheLegacy); row.Count != 4 || row.Bytes != 4*2048 || row.Path != filepath.Join(held.home, ".nimon") {
		t.Fatalf("the legacy row is %+v, want two profiles, one host folder and one disk cache", row)
	}

	code, out, errOut := runCLI(t, "cache", "delete", "--plan", "--json")
	var planned []cacheItem
	if err := json.Unmarshal([]byte(out), &planned); code != cli.ExitOK || err != nil {
		t.Fatalf("cache delete --plan exited %d with %s%s", code, out, errOut)
	}
	if names(planned, whereTemp, cacheProfiles) != "gone" || names(planned, whereTemp, cacheDiskCache) != filepath.Base(diskCachePath(held.kept))+",orphan-00000000" || names(planned, whereTemp, cacheShots) != "left/example.com" || names(planned, whereTemp, cacheRecordings) != "left/example.com" || names(planned, whereTemp, cacheResults) != "work-00000000" || len(planned) != 6 {
		t.Fatalf("the plan is %+v", planned)
	}
	if planned[2].Kind != cacheProfiles || planned[2].Bytes != 4096 || !strings.Contains(errOut, "would remove 6, 14.0 KB") || !strings.Contains(errOut, "plan: nimon cache delete") {
		t.Fatalf("the plan does not say what it would free: %+v %s", planned[2], errOut)
	}
	if !fileExists(held.gone) || !fileExists(filepath.Join(sessionTemp("left"), "example.com", cacheShots, "left.png")) {
		t.Fatal("--plan removed something")
	}

	var removed []cacheItem
	jsonCLI(t, &removed, "cache", "delete", "--shots")
	if names(removed, whereTemp, cacheShots) != "left/example.com" || names(removed, whereStore, cacheShots) != "example.com/shots" || len(removed) != 2 {
		t.Fatalf("--shots removed %+v", removed)
	}
	if fileExists(filepath.Join(held.store, "example.com", cacheShots)) || !fileExists(filepath.Join(held.store, "example.com", cacheRecordings, "kept.bin")) || !fileExists(filepath.Join(sessionTemp("holder"), "example.com", cacheShots, "live.png")) {
		t.Fatal("--shots left the stored shots, or took stored recordings or the shots of a live session")
	}

	jsonCLI(t, &removed, "cache", "delete")
	if names(removed, whereTemp, cacheProfiles) != "gone" || names(removed, whereTemp, cacheRecordings) != "left/example.com" || names(removed, whereStore, cacheRecordings) != "" || len(removed) != 5 {
		t.Fatalf("cache delete removed %+v", removed)
	}
	for _, gone := range []string{held.gone, diskCachePath(held.gone), filepath.Join(held.temp, diskCacheDirName, "orphan-00000000"), sessionTemp("left"), filepath.Join(held.temp, resultsDirName, "work-00000000")} {
		if fileExists(gone) {
			t.Fatalf("%s is still there", gone)
		}
	}
	for _, kept := range []string{held.running, diskCachePath(held.running), filepath.Join(held.temp, profilesDirName, "named"), held.kept, filepath.Join(held.store, "example.com", "data", "kept.bin"), filepath.Join(held.home, ".nimon", profilesDirName, "old"), filepath.Join(held.caches, "old")} {
		if !fileExists(kept) {
			t.Fatalf("%s is removed", kept)
		}
	}
	if fileExists(diskCachePath(held.kept)) {
		t.Fatal("the disk cache of a stored profile no browser runs on stays")
	}

	jsonCLI(t, &removed, "cache", "delete", "--legacy", "--plan")
	if names(removed, whereLegacy, cacheLegacy) != "profiles/old,example.com,disk-cache/old" || !fileExists(filepath.Join(held.caches, "old")) {
		t.Fatalf("--legacy --plan lists %+v", removed)
	}
	jsonCLI(t, &removed, "cache", "delete", "--legacy")
	if !fileExists(filepath.Join(held.home, ".nimon", "plugin", ".claude-plugin", "plugin.json")) {
		t.Fatal("--legacy took the installed plugin folder")
	}
	if len(removed) != 3 || fileExists(filepath.Join(held.home, ".nimon", profilesDirName, "old")) || fileExists(filepath.Join(held.home, ".nimon", "example.com")) || fileExists(filepath.Join(held.caches, "old")) {
		t.Fatalf("--legacy removed %+v", removed)
	}
	if !fileExists(filepath.Join(held.home, ".nimon", profilesDirName, "oldrun")) || !fileExists(filepath.Join(held.caches, browserCacheName)) || !fileExists(held.kept) {
		t.Fatal("--legacy took a profile a browser runs on, the browsers list or stored data")
	}

	jsonCLI(t, &removed, "cache", "delete", "--stored")
	if names(removed, whereStore, cacheProfiles) != "kept" || names(removed, whereStore, "data") != "example.com/data" || names(removed, whereStore, cachePointers) != "kept" {
		t.Fatalf("--stored removed %+v", removed)
	}
	if _, stored := storedProfile("kept"); stored || fileExists(held.kept) || len(readPointers().Profiles) != 0 {
		t.Fatal("--stored left the stored profile or its pointer")
	}
}

func TestCacheToolsAndSettings(t *testing.T) {
	pinHome(t)

	flags := map[string]map[string]any{}
	hints := map[string]map[string]any{}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		flags[tool.Name] = tool.InputSchema["properties"].(map[string]any)["flags"].(map[string]any)["properties"].(map[string]any)
		hints[tool.Name] = tool.Annotations
	}
	if hints["cache_get"]["readOnlyHint"] != true || hints["cache_delete"]["destructiveHint"] != true {
		t.Fatalf("cache get is %v and cache delete %v", hints["cache_get"], hints["cache_delete"])
	}
	for _, flag := range []string{"profiles", "disk-cache", "shots", "recordings", "strays", "stored", "legacy", "plan"} {
		if flags["cache_delete"][flag] == nil {
			t.Fatalf("the cache_delete tool has no %s flag", flag)
		}
	}
	if flags["cache_delete"]["older"] != nil || collectPageCmd.LocalNonPersistentFlags().Lookup("global") != nil {
		t.Fatal("a flag of the age rule or the global store is still a flag")
	}
	if flags["eval"]["full"] == nil || flags["open"]["store"] == nil || flags["shot"]["store"] == nil {
		t.Fatal("the eval tool has no full flag, or open or shot no store flag")
	}
	for _, key := range []string{"NIMON_PROFILE_DAYS", "NIMON_PROFILE_KEEP", "NIMON_STORE_DAYS"} {
		if _, known := settingFor(key); known {
			t.Fatalf("%s is still a setting", key)
		}
	}
	for key, want := range map[string]string{"NIMON_STORE": storeDirName, "NIMON_HISTORY_DAYS": "30", "NIMON_EVAL_MAX": "4000"} {
		if _, known := settingFor(key); !known || Setting(key) != want {
			t.Fatalf("%s is %q, want %s", key, Setting(key), want)
		}
	}
	t.Setenv("NIMON_IDLE", "0")
	if strayAge() != never {
		t.Fatal("an idle of 0 ages strays out")
	}
	if code, _, errOut := runCLI(t, "shot", "--store", "--file", "a.png"); code != cli.ExitRejected || !strings.Contains(errOut, "pass one") {
		t.Fatalf("shot --store --file exited %d: %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "open", "--store", "--tab-of", "main"); code != cli.ExitRejected || !strings.Contains(errOut, "--tab-of") {
		t.Fatalf("open --store --tab-of exited %d: %s", code, errOut)
	}
}

func TestTheSweepRidesOnOpenAndClose(t *testing.T) {
	held := fabricateCache(t)
	stale, starting, claimed := exitedPID(t), exitedPID(t), exitedPID(t)
	profiles := filepath.Join(held.temp, profilesDirName)
	listProcesses(t,
		"  700   650 03-00:00:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir="+held.running+" --remote-debugging-port=0",
		strconv.Itoa(stale)+"     1 02-19:02:11 /Applications/Zen.app/Contents/MacOS/Zen --profile "+profiles+"/default --no-remote --headless about:blank",
		strconv.Itoa(starting)+"     1    00:20 /Applications/Zen.app/Contents/MacOS/Zen --profile "+profiles+"/fresh --no-remote",
		strconv.Itoa(claimed)+"     1 02-00:00:00 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser --user-data-dir="+held.kept+" --remote-debugging-port=0",
	)
	if err := (openClaim{Session: "opening", Profile: "kept", BrowserPID: claimed}).write(); err != nil {
		t.Fatal(err)
	}
	hold(t, filepath.Join(sessionTemp("opening"), "example.com", cacheShots), "first.png")
	strays := sweepCache(sweepScope{Strays: true, StrayAge: strayAge(), Plan: true})
	if len(strays) != 1 || strays[0].Kind != cacheStrays || strays[0].PID != stale || strays[0].Name != "default" {
		t.Fatalf("the sweep on open would quit %+v, want only the browser older than NIMON_IDLE that no open has claimed", strays)
	}

	sweepFiles()
	for _, gone := range []string{held.gone, diskCachePath(held.gone), sessionTemp("left"), filepath.Join(held.temp, diskCacheDirName, "orphan-00000000")} {
		if fileExists(gone) {
			t.Fatalf("the sweep left %s", gone)
		}
	}
	for _, kept := range []string{held.running, diskCachePath(held.running), filepath.Join(profiles, "named"), sessionTemp("holder"), sessionTemp("opening"), held.kept, diskCachePath(held.kept), filepath.Join(held.temp, resultsDirName, "work-00000000"), filepath.Join(held.store, "example.com", cacheShots, "kept.bin"), filepath.Join(held.home, ".nimon", profilesDirName, "old")} {
		if !fileExists(kept) {
			t.Fatalf("the sweep removed %s", kept)
		}
	}

	dropClaim("opening")
	if err := os.RemoveAll(held.store); err != nil {
		t.Fatal(err)
	}
	sweepFiles()
	if pointers := readPointers(); len(pointers.Stores) != 0 || len(pointers.Profiles) != 0 {
		t.Fatalf("the sweep keeps the pointers to a store that is gone: %+v", pointers)
	}
	if fileExists(sessionTemp("opening")) {
		t.Fatal("the temp data of a session whose open ended stays")
	}
}

func TestOnlyWhatIsStoredIsKeptInTheWorkingFolder(t *testing.T) {
	home := pinHome(t)
	work := filepath.Join(home, "work")

	for _, kind := range []string{"data", "features", "bugs", "comments", "network", "security", "chart", "site", "reviews", "prep", "design"} {
		dir, err := storePath("https://example.com/", kind)
		if err != nil || dir != filepath.Join(work, storeDirName, "example.com", kind) {
			t.Fatalf("%s is stored at %s: %v", kind, dir, err)
		}
	}
	if dir, err := storePath("https://example.com/", "stories"); err != nil || dir != filepath.Join(work, ".nimon", "example.com", "stories") {
		t.Fatalf("stories are project source and are at %s: %v", dir, err)
	}
	if path, err := baselinePath("home-header"); err != nil || path != filepath.Join(work, ".nimon", snapshotsDirName, "home-header.png") {
		t.Fatalf("a baseline is project source and is at %s: %v", path, err)
	}
	if raw, err := os.ReadFile(filepath.Join(work, storeDirName, storeIgnoreName)); err != nil || string(raw) != "*\n" {
		t.Fatalf("the store carries no ignore file that ignores everything: %q %v", raw, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(work, ".gitignore")); string(raw) != storeDirName+"/\n" {
		t.Fatalf("the repo ignore file is %q", raw)
	}
	if historyRoot() != filepath.Join(work, storeDirName, historyDir) {
		t.Fatalf("history is at %s", historyRoot())
	}
	if dir, err := resultsDir(""); err != nil || !inside(filepath.Join(tempRoot(), resultsDirName), dir) {
		t.Fatalf("test results go to %s: %v", dir, err)
	}
	s := &Session{name: "main", driver: &channelDriver{}}
	for kind := range sessionKinds {
		if dir, err := s.store(kind); err != nil || dir != filepath.Join(home, "tmp", tempDirName, sessionsDirName, "main", "local", kind) {
			t.Fatalf("%s of a session go to %s: %v", kind, dir, err)
		}
	}
	if dir, err := s.shotDir(true); err != nil || dir != filepath.Join(work, storeDirName, "local", cacheShots) {
		t.Fatalf("a stored shot goes to %s: %v", dir, err)
	}

	if path := profilePath("signed-in"); path != filepath.Join(home, "tmp", tempDirName, profilesDirName, "signed-in") {
		t.Fatalf("a profile that is not stored is at %s", path)
	}
	if err := storeProfile("signed-in"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	if path := profilePath("signed-in"); path != filepath.Join(work, storeDirName, profilesDirName, "signed-in") {
		t.Fatalf("a stored profile opens from another directory at %s", path)
	}
	pointers := readPointers()
	if len(pointers.Stores) != 1 || pointers.Stores[0] != filepath.Join(work, storeDirName) || len(pointers.Profiles) != 1 || pointers.Profiles[0].Name != "signed-in" {
		t.Fatalf("the pointers are %+v", pointers)
	}
	for _, leaked := range []string{"profiles", "example.com", "history"} {
		if fileExists(filepath.Join(home, ".nimon", leaked)) {
			t.Fatalf("the home folder holds %s", leaked)
		}
	}

	live := sessionEntry{Session: "here", PID: os.Getpid(), Profile: "busy", Idle: "30m", LastUse: time.Now()}
	if err := live.write(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeEntry("here") })
	if err := storeProfile("busy"); cli.ExitCode(err) != cli.ExitRefused {
		t.Fatalf("storing a profile a session runs on as temp is %v", err)
	}

	hold(t, filepath.Join(home, ".nimon", profilesDirName, "old"), "Cookies")
	hold(t, filepath.Join(home, ".nimon", profilesDirName, defaultProfile), "Cookies")
	code, _, errOut := runCLI(t, "open", "--profile", "old", "--session", "legacy")
	if code != cli.ExitRefused || !strings.Contains(errOut, "nimon cache get") || !strings.Contains(errOut, "nimon open --profile old --store") {
		t.Fatalf("opening a legacy profile exited %d: %s", code, errOut)
	}
	if err := storeProfile("old"); err != nil {
		t.Fatal(err)
	}
	if adopted, stored := storedProfile("old"); !stored || !fileExists(filepath.Join(adopted, "Cookies")) || fileExists(filepath.Join(home, ".nimon", profilesDirName, "old")) || legacyOnly("old") {
		t.Fatalf("storing a legacy profile left it at %s, stored %v", adopted, stored)
	}
	if legacyOnly(defaultProfile) || legacyOnly("signed-in") || legacyOnly("new") {
		t.Fatal("the default profile, a stored one or a new one counts as legacy only")
	}
}

func TestARecordingIsKeptByExport(t *testing.T) {
	home := pinHome(t)
	recording := hold(t, filepath.Join(sessionTemp("main"), "example.com", cacheRecordings, "20261218-000000-demo"), "timeline.json")
	if err := os.WriteFile(filepath.Join(recording, "timeline.json"), []byte(`{"name":"demo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(recording, "frames.json"), []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}

	var rows []recordingRow
	jsonCLI(t, &rows, "record", "list")
	if len(rows) != 1 || rows[0].ID != recording {
		t.Fatalf("record list is %+v, want the temp recording", rows)
	}
	kept, err := keepRecording(recording)
	if err != nil || kept != filepath.Join(home, "work", storeDirName, "example.com", cacheRecordings, "20261218-000000-demo") {
		t.Fatalf("the recording is kept at %s: %v", kept, err)
	}
	if fileExists(recording) || !fileExists(filepath.Join(kept, "timeline.json")) {
		t.Fatal("the recording did not move to the store")
	}
	if again, err := keepRecording(kept); err != nil || again != kept {
		t.Fatalf("a kept recording moves again to %s: %v", again, err)
	}
}

func composedRecording(t *testing.T, session string, name string) composeResult {
	t.Helper()

	dir := hold(t, filepath.Join(sessionTemp(session), "example.com", cacheRecordings, "20261218-000000-"+name), name+".mp4")
	for file, body := range map[string]string{"timeline.json": `{"name":"` + name + `"}`, "frames.json": `[]`, name + ".gif": "gif", "report.md": "report"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return composeResult{Dir: dir, MP4: filepath.Join(dir, name+".mp4"), GIF: filepath.Join(dir, name+".gif"), Report: filepath.Join(dir, "report.md")}
}

func TestACommandThatHandsBackARecordingKeepsIt(t *testing.T) {
	home := pinHome(t)
	store := filepath.Join(home, "work", storeDirName, "example.com", cacheRecordings)

	composed := composedRecording(t, "main", "auto-demo")
	raw, err := json.Marshal(composed)
	if err != nil {
		t.Fatal(err)
	}
	text, err := keptRecord(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	var kept composeResult
	if err := json.Unmarshal([]byte(text), &kept); err != nil {
		t.Fatalf("auto --record prints something that is not json: %s", text)
	}
	if kept.Dir != filepath.Join(store, "20261218-000000-auto-demo") {
		t.Fatalf("auto --record keeps its recording at %s", kept.Dir)
	}

	filmed := composedRecording(t, "tab-2", "broken-save")
	pageDir := filepath.Join(home, "work", storeDirName, "example.com", "bugs", "checkout")
	bugFile := filepath.Join(hold(t, pageDir, "shot.md"), "broken-save.md")
	plain := filepath.Join(pageDir, "shot.md")
	shot := bug{Bug: "A shot", Severity: "low", Kind: "visual", Evidence: filepath.Join(pageDir, "shot.png")}
	for file, b := range map[string]bug{bugFile: {Bug: "Save breaks", Severity: "high", Kind: "functional", Evidence: filmed.GIF}, plain: shot} {
		if err := os.WriteFile(file, []byte(b.markdown()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := keepEvidence(pageDir); err != nil {
		t.Fatal(err)
	}
	bugs, err := readBugs(pageDir, chart{})
	if err != nil || len(bugs) != 2 {
		t.Fatalf("the bugs read back as %+v: %v", bugs, err)
	}
	if bugs[0].Evidence != filepath.Join(store, "20261218-000000-broken-save", "broken-save.gif") || bugs[1].Evidence != shot.Evidence {
		t.Fatalf("review --gif leaves the evidence at %s and %s", bugs[0].Evidence, bugs[1].Evidence)
	}

	if err := os.RemoveAll(filepath.Join(tempRoot(), sessionsDirName)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{kept.MP4, kept.GIF, kept.Report, bugs[0].Evidence} {
		if !inside(filepath.Join(home, "work", storeDirName), path) || !fileExists(path) {
			t.Fatalf("%s is gone once the session temp folder is", path)
		}
	}

	plainStop := composedRecording(t, "main", "plain")
	if !fileExists(plainStop.MP4) || fileExists(filepath.Join(store, "20261218-000000-plain")) {
		t.Fatal("a recording nothing kept left the session temp folder")
	}
}
