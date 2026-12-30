package nimonstrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const systemSource = "the default browser of this machine"

var (
	handlerPattern = regexp.MustCompile(`(?s)LSHandlerRoleAll = "([^"]+)";\s*LSHandlerURLScheme = https;`)
	systemBrowser  = machineBrowser
	fallbackOrder  = []string{"Zen", "Firefox", "LibreWolf", "Waterfox", "Floorp", "Brave", "Chromium", "Edge", "Thorium", "Vivaldi"}
)

func machineBrowser() string {
	switch runtime.GOOS {
	case "darwin":
		raw, err := exec.Command("defaults", "read", "com.apple.LaunchServices/com.apple.launchservices.secure", "LSHandlers").Output()
		if err != nil {
			return ""
		}
		match := handlerPattern.FindStringSubmatch(string(raw))
		if match == nil {
			return ""
		}
		path, err := exec.Command("osascript", "-e", `POSIX path of (path to application id "`+match[1]+`")`).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSuffix(strings.TrimSpace(string(path)), "/")
	case "linux":
		raw, err := exec.Command("xdg-settings", "get", "default-web-browser").Output()
		if err != nil {
			return ""
		}
		desktop := strings.TrimSuffix(strings.TrimSpace(string(raw)), ".desktop")
		for _, candidate := range []string{desktop, strings.ReplaceAll(desktop, "_", "-"), strings.Split(desktop, ".")[0]} {
			if found, err := exec.LookPath(candidate); err == nil {
				return found
			}
		}
	}
	return ""
}

func drivable(path string) *browserKind {
	executable := path
	if strings.HasSuffix(path, ".app") {
		executable = filepath.Join(path, "Contents", "MacOS", strings.TrimSuffix(filepath.Base(path), ".app"))
	}
	if kind := kindOf(executable); kind != nil && kind.Name != "Safari" {
		return kind
	}
	return nil
}

func firstInstalled() (string, string) {
	for _, name := range fallbackOrder {
		if kind := kindNamed(name); kind != nil {
			if path := installedPath(kind); path != "" {
				return path, kind.Name
			}
		}
	}
	return "", ""
}

func defaultBrowser() (string, string, string) {
	system := systemBrowser()
	if kind := drivable(system); kind != nil {
		return system, kind.Name, systemSource
	}
	path, name := firstInstalled()
	if system == "" {
		return path, orDefault(name, "a browser"), "the first installed browser nimon drives, because this machine names no default"
	}
	return path, orDefault(name, "a browser"), "the first installed browser nimon drives, because the default " + strings.TrimSuffix(filepath.Base(system), ".app") + " cannot be driven"
}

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
	return systemSource
}

func chosenBrowser() (string, string, string) {
	configured := Setting("NIMON_BROWSER")
	if configured == "" {
		return defaultBrowser()
	}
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
