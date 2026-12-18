package nimonstrate

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nimling/nimbody/v2/cli"
)

const (
	cacheTagName       = "CACHEDIR.TAG"
	cacheTagBody       = "Signature: 8a477f597d28d172789f06886806bc55\n# This file is a cache directory tag created by nimon.\n# For information about cache directory tags, see:\n#\thttps://bford.info/cachedir/\n"
	backupExcludeAttr  = "com.apple.metadata:com_apple_backup_excludeItem"
	backupExcludeValue = "com.apple.backupd"
	storeIgnoreName    = ".gitignore"
	storeIgnoreBody    = "*\n"
	storePointersName  = "stores.json"
	tempDirName        = "nimon"
	profilesDirName    = "profiles"
	diskCacheDirName   = "disk-cache"
	sessionsDirName    = "sessions"
	resultsDirName     = "test-results"
	snapshotsDirName   = "snapshots"
)

var cacheKinds = map[string]bool{"chart": true, "data": true, "features": true, "bugs": true, "reviews": true, "network": true, "security": true, "prep": true}

var sessionKinds = map[string]bool{"shots": true, "recordings": true, "downloads": true}

var sourceKinds = map[string]bool{"stories": true}

var storeFolders = map[string]bool{profilesDirName: true, historyDir: true}

func hostSlug(pageURL string) string {
	parsed, err := url.Parse(pageURL)
	if err != nil || parsed.Host == "" {
		return "local"
	}
	return strings.ReplaceAll(parsed.Host, ":", "-")
}

func storeRoot() string {
	configured := Setting("NIMON_STORE")
	if filepath.IsAbs(configured) {
		return configured
	}
	return filepath.Join(workDir(), configured)
}

func sourceRoot() string {
	return filepath.Join(workDir(), projectDirName)
}

func tempRoot() string {
	return filepath.Join(os.TempDir(), tempDirName)
}

func sessionTemp(session string) string {
	return filepath.Join(tempRoot(), sessionsDirName, session)
}

func inside(root string, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

func keepStore() (string, error) {
	root := storeRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	ignore := filepath.Join(root, storeIgnoreName)
	if !fileExists(ignore) {
		if err := os.WriteFile(ignore, []byte(storeIgnoreBody), 0o644); err != nil {
			return "", err
		}
	}
	if project := ProjectRoot(); project != "" && inside(project, root) {
		rel, _ := filepath.Rel(project, root)
		ensureIgnored(project, filepath.ToSlash(rel)+"/")
	}
	pointStore(root)
	return root, nil
}

func storePath(pageURL string, kind string) (string, error) {
	root := sourceRoot()
	if !sourceKinds[kind] {
		kept, err := keepStore()
		if err != nil {
			return "", err
		}
		root = kept
	}
	path := filepath.Join(root, hostSlug(pageURL), kind)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", err
	}
	if cacheKinds[kind] {
		markCache(path)
	}
	return path, nil
}

func kindDirs(root string, kind string) []string {
	var dirs []string
	hosts, _ := os.ReadDir(root)
	for _, host := range hosts {
		if !host.IsDir() || storeFolders[host.Name()] {
			continue
		}
		dir := filepath.Join(root, host.Name(), kind)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func storeKinds(kind string) []string {
	if sourceKinds[kind] {
		return kindDirs(sourceRoot(), kind)
	}
	return kindDirs(storeRoot(), kind)
}

func tempKinds(kind string) []string {
	var dirs []string
	sessions, _ := os.ReadDir(filepath.Join(tempRoot(), sessionsDirName))
	for _, session := range sessions {
		dirs = append(dirs, kindDirs(filepath.Join(tempRoot(), sessionsDirName, session.Name()), kind)...)
	}
	return dirs
}

func (s *Session) store(kind string) (string, error) {
	pageURL, _ := s.pageInfo()
	if !sessionKinds[kind] {
		return storePath(pageURL, kind)
	}
	path := filepath.Join(sessionTemp(s.name), hostSlug(pageURL), kind)
	return path, os.MkdirAll(path, 0o755)
}

func currentStore(kind string) (string, error) {
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return "", err
	}
	return storePath(status.URL, kind)
}

type profilePointer struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type storePointers struct {
	Stores   []string         `json:"stores"`
	Profiles []profilePointer `json:"profiles"`
}

func pointersPath() (string, error) {
	home, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, storePointersName), nil
}

func readPointers() storePointers {
	var pointers storePointers
	path, err := pointersPath()
	if err != nil {
		return pointers
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return pointers
	}
	_ = json.Unmarshal(raw, &pointers)
	return pointers
}

func (p storePointers) write() error {
	path, err := pointersPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func pointStore(root string) {
	pointers := readPointers()
	for _, known := range pointers.Stores {
		if known == root {
			return
		}
	}
	pointers.Stores = append(pointers.Stores, root)
	_ = pointers.write()
}

func storedProfile(profile string) (string, bool) {
	for _, pointer := range readPointers().Profiles {
		if pointer.Name != profile {
			continue
		}
		info, err := os.Stat(pointer.Path)
		return pointer.Path, err == nil && info.IsDir()
	}
	return "", false
}

func storeProfile(profile string) error {
	if _, stored := storedProfile(profile); stored {
		return nil
	}
	for _, entry := range readRegistry() {
		if entry.Profile == profile && entry.State != stateDead {
			return cli.Refused("the session "+entry.Session+" runs on the profile "+profile+" as a temp profile, and a profile is stored before a session opens it", "nimon close --session "+entry.Session+" --browser, then open with --store again; or store another --profile.")
		}
	}
	root, err := keepStore()
	if err != nil {
		return err
	}
	path := filepath.Join(root, profilesDirName, profile)
	if legacy, err := legacyRoot(); err == nil && profile != defaultProfile && !fileExists(path) {
		old := filepath.Join(legacy, profile)
		if info, err := os.Stat(old); err == nil && info.IsDir() {
			if used, listed := cacheInUse(nil); !listed || used.legacy[profile] {
				return cli.Refused("a browser still runs on the legacy profile "+profile+", and a profile is moved to the store only when nothing has it open", "quit that browser, then open with --store again.")
			}
			if err := moveTree(old, path); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	pointers := readPointers()
	kept := pointers.Profiles[:0]
	for _, pointer := range pointers.Profiles {
		if pointer.Name != profile {
			kept = append(kept, pointer)
		}
	}
	pointers.Profiles = append(kept, profilePointer{Name: profile, Path: path})
	return pointers.write()
}

func profilePath(profile string) string {
	if path, stored := storedProfile(profile); stored {
		return path
	}
	return filepath.Join(tempRoot(), profilesDirName, profile)
}

func legacyRoot() (string, error) {
	home, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, profilesDirName), nil
}

func legacyOnly(profile string) bool {
	root, err := legacyRoot()
	if err != nil || profile == defaultProfile || fileExists(profilePath(profile)) {
		return false
	}
	info, err := os.Stat(filepath.Join(root, profile))
	return err == nil && info.IsDir()
}

func profileRoots() []string {
	roots := []string{filepath.Join(tempRoot(), profilesDirName)}
	for _, store := range readPointers().Stores {
		roots = append(roots, filepath.Join(store, profilesDirName))
	}
	return roots
}

func moveTree(from string, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Rename(from, to) == nil {
		return nil
	}
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		target := filepath.Join(to, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		source, err := os.Open(path)
		if err != nil {
			return err
		}
		defer source.Close()
		copied, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(copied, source); err != nil {
			_ = copied.Close()
			return err
		}
		return copied.Close()
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(from)
}

func markCache(dir string) {
	tag := filepath.Join(dir, cacheTagName)
	if _, err := os.Stat(tag); err == nil {
		return
	}
	if err := os.WriteFile(tag, []byte(cacheTagBody), 0o644); err != nil {
		return
	}
	if runtime.GOOS == "darwin" {
		_ = exec.Command("xattr", "-w", backupExcludeAttr, backupExcludeValue, dir).Run()
	}
}

func diskCachePath(profile string) string {
	return filepath.Join(tempRoot(), diskCacheDirName, filepath.Base(profile)+"-"+shortHash(profile))
}

func diskCacheDir(profile string) (string, error) {
	dir := diskCachePath(profile)
	return dir, os.MkdirAll(dir, 0o700)
}
