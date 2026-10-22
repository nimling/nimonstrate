package nimonstrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const browserCacheName = "browsers.json"

type knownBrowser struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	DataDir  string    `json:"data_dir"`
	Port     int       `json:"port,omitempty"`
	PID      int       `json:"pid,omitempty"`
	LastSeen time.Time `json:"last_seen"`
}

func browserCachePath() (string, error) {
	dir, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, browserCacheName), nil
}

func readBrowserCache() []knownBrowser {
	path, err := browserCachePath()
	if err != nil {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var known []knownBrowser
	_ = json.Unmarshal(raw, &known)
	return known
}

func writeBrowserCache(processes []browserProcess) {
	path, err := browserCachePath()
	if err != nil {
		return
	}
	byKey := map[string]knownBrowser{}
	for _, entry := range readBrowserCache() {
		byKey[entry.Path+"|"+entry.DataDir] = entry
	}
	now := time.Now()
	for _, process := range processes {
		key := process.Path + "|" + process.DataDir
		entry := byKey[key]
		entry.Name, entry.Path, entry.DataDir, entry.LastSeen = process.Name, process.Path, process.DataDir, now
		entry.PID = process.PID
		if process.Port != 0 {
			entry.Port = process.Port
		}
		byKey[key] = entry
	}
	known := make([]knownBrowser, 0, len(byKey))
	for _, entry := range byKey {
		known = append(known, entry)
	}
	sort.Slice(known, func(i, j int) bool { return known[i].LastSeen.After(known[j].LastSeen) })
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(known, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o600)
}

func cachedProcesses() []browserProcess {
	var out []browserProcess
	for _, entry := range readBrowserCache() {
		if entry.PID == 0 || !alive(entry.PID) {
			continue
		}
		process := browserProcess{Name: entry.Name, PID: entry.PID, Path: entry.Path, DataDir: entry.DataDir}
		if entry.Port != 0 && portOpen(entry.Port) {
			process.Port = entry.Port
		} else if raw, err := os.ReadFile(filepath.Join(entry.DataDir, "DevToolsActivePort")); err == nil {
			var port int
			if _, scanErr := fmt.Sscan(string(raw), &port); scanErr == nil && portOpen(port) {
				process.Port = port
			}
		}
		out = append(out, process)
	}
	return out
}
