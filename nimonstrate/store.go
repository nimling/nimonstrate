package nimonstrate

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	cacheTagName       = "CACHEDIR.TAG"
	cacheTagBody       = "Signature: 8a477f597d28d172789f06886806bc55\n# This file is a cache directory tag created by nimon.\n# For information about cache directory tags, see:\n#\thttps://bford.info/cachedir/\n"
	backupExcludeAttr  = "com.apple.metadata:com_apple_backup_excludeItem"
	backupExcludeValue = "com.apple.backupd"
)

var cacheKinds = map[string]bool{"chart": true, "data": true, "features": true, "bugs": true, "reviews": true, "network": true, "security": true, "prep": true}

func hostSlug(pageURL string) string {
	parsed, err := url.Parse(pageURL)
	if err != nil || parsed.Host == "" {
		return "local"
	}
	return strings.ReplaceAll(parsed.Host, ":", "-")
}

func storeRoot(global bool) (string, error) {
	configured := Setting("NIMON_STORE")
	if configured != "" && filepath.IsAbs(configured) {
		return configured, nil
	}
	if root := ProjectRoot(); root != "" && !global {
		if configured == "" {
			configured = projectDirName
		}
		return filepath.Join(root, configured), nil
	}
	return settings.Home()
}

func storePath(global bool, pageURL string, kind string) (string, error) {
	root, err := storeRoot(global)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, hostSlug(pageURL), kind)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", err
	}
	if cacheKinds[kind] {
		markCache(path)
	}
	if project := ProjectRoot(); project != "" && strings.HasPrefix(root, project) {
		rel, _ := filepath.Rel(project, root)
		ensureIgnored(project, rel+"/*/recordings/", rel+"/*/shots/", rel+"/run/", rel+"/pr/")
	}
	return path, nil
}

func storeKinds(kind string) []string {
	var dirs []string
	roots := []string{}
	if root, err := storeRoot(false); err == nil {
		roots = append(roots, root)
	}
	if home, err := settings.Home(); err == nil && (len(roots) == 0 || roots[0] != home) {
		roots = append(roots, home)
	}
	for _, root := range roots {
		hosts, _ := os.ReadDir(root)
		for _, host := range hosts {
			if !host.IsDir() {
				continue
			}
			dir := filepath.Join(root, host.Name(), kind)
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs
}

func (s *Session) store(kind string) (string, error) {
	pageURL, _ := s.pageInfo()
	return storePath(false, pageURL, kind)
}

func currentStore(global bool, kind string) (string, error) {
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return "", err
	}
	return storePath(global, status.URL, kind)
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

func diskCacheDir(profile string) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "nimon", filepath.Base(profile))
	return dir, os.MkdirAll(dir, 0o700)
}
