package nimonstrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func TestRebuildableStoreFoldersCarryTheCacheTag(t *testing.T) {
	pinHome(t)

	for kind := range cacheKinds {
		dir, err := storePath(false, "https://example.com/", kind)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, cacheTagName))
		if err != nil || !strings.HasPrefix(string(raw), "Signature: 8a477f597d28d172789f06886806bc55\n") {
			t.Fatalf("%s holds no cache tag: %v", kind, err)
		}
	}
	for _, kind := range []string{"recordings", "shots", "downloads", "stories", "storage", "snapshots"} {
		dir, err := storePath(false, "https://example.com/", kind)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, cacheTagName)); err == nil {
			t.Fatalf("%s holds kept data and is tagged as cache", kind)
		}
	}
}

func TestTheDiskCacheLeavesTheProfile(t *testing.T) {
	home := pinHome(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))

	profile := filepath.Join(home, ".nimon", "profiles", "default")
	dir, err := diskCacheDir(profile)
	if err != nil {
		t.Fatal(err)
	}
	base, _ := os.UserCacheDir()
	if dir != filepath.Join(base, "nimon", "default") || strings.HasPrefix(dir, profile) {
		t.Fatalf("the disk cache is %s", dir)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("the disk cache folder is not made: %v", err)
	}
	list, err := browserCachePath()
	if err != nil || filepath.Dir(list) != filepath.Join(base, "nimon") {
		t.Fatalf("the browsers list is %s, %v", list, err)
	}
}

func TestRunLogsAreRemovedByAge(t *testing.T) {
	pinHome(t)
	t.Setenv("NIMON_HISTORY_DAYS", "30")

	dir := t.TempDir()
	old := filepath.Join(dir, "old.log")
	fresh := filepath.Join(dir, "fresh.log")
	sock := filepath.Join(dir, "old.sock")
	for _, path := range []string{old, fresh, sock} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().AddDate(0, 0, -31)
	for _, path := range []string{old, sock} {
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	pruneRunLogs(dir)
	if _, err := os.Stat(old); err == nil {
		t.Fatal("a log older than the history days stays")
	}
	for _, path := range []string{fresh, sock} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s is removed: %v", path, err)
		}
	}
}

func TestScrapingCommandsTakeAnOutFolderAndKeptFramesAreTagged(t *testing.T) {
	for name, command := range map[string]*cobra.Command{"collect page": collectPageCmd, "collect site": collectSiteCmd, "security page": securityPageCmd, "security site": securitySiteCmd, "network page": networkPageCmd, "prep page": prepPageCmd, "prep site": prepSiteCmd} {
		flag := command.Flags().Lookup("out")
		if flag == nil || flag.DefValue != "" || !strings.Contains(flag.Usage, "default <store>/<host>/") {
			t.Fatalf("%s --out is %+v", name, flag)
		}
	}

	pinHome(t)
	recording := filepath.Join(t.TempDir(), "recordings", "20260101-000000-demo")
	if err := os.MkdirAll(filepath.Join(recording, "frames"), 0o755); err != nil {
		t.Fatal(err)
	}
	markCache(filepath.Join(recording, "frames"))
	if _, err := os.Stat(filepath.Join(recording, "frames", cacheTagName)); err != nil {
		t.Fatal("the frames folder is not tagged")
	}
	if _, err := os.Stat(filepath.Join(recording, cacheTagName)); err == nil {
		t.Fatal("the finished recording is tagged as cache")
	}
}
