package nimonstrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const defaultBrowserName = "Brave"

func kindNamed(name string) *browserKind {
	for index := range browserKinds {
		if strings.EqualFold(browserKinds[index].Name, name) {
			return &browserKinds[index]
		}
	}
	return nil
}

func installedPath(kind *browserKind) string {
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
			path := filepath.Join(dir, kind.App+".app")
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
		return ""
	}
	for _, bin := range kind.Bins {
		if found, err := exec.LookPath(bin); err == nil {
			return found
		}
	}
	return ""
}

func browserSource() string {
	for _, source := range settings.Loaded.Values {
		if source.Env == "NIMON_BROWSER" && source.Layer != "" {
			return "NIMON_BROWSER from the " + source.Layer
		}
	}
	return "the default browser"
}

func chosenBrowser() (string, string, string) {
	configured := Setting("NIMON_BROWSER")
	if kind := kindNamed(configured); kind != nil {
		return installedPath(kind), kind.Name, browserSource()
	}
	name := filepath.Base(configured)
	if kind := kindOf(configured); kind != nil {
		name = kind.Name
	}
	return configured, name, browserSource()
}

func browserNames() string {
	var names []string
	for _, kind := range browserKinds {
		if kind.Name != "Safari" {
			names = append(names, kind.Name)
		}
	}
	return strings.Join(names, "|")
}
