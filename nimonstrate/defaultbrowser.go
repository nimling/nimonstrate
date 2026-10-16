package nimonstrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var handlerPattern = regexp.MustCompile(`(?s)LSHandlerRoleAll = "([^"]+)";\s*LSHandlerURLScheme = https;`)

func defaultBrowser() (string, string) {
	switch runtime.GOOS {
	case "darwin":
		raw, err := exec.Command("defaults", "read", "com.apple.LaunchServices/com.apple.launchservices.secure", "LSHandlers").Output()
		if err == nil {
			if match := handlerPattern.FindStringSubmatch(string(raw)); match != nil {
				path, err := exec.Command("osascript", "-e", `POSIX path of (path to application id "`+match[1]+`")`).Output()
				if err == nil {
					app := strings.TrimSuffix(strings.TrimSpace(string(path)), "/")
					kind := kindOf(app)
					if kind != nil {
						return app, kind.Name
					}
					return app, filepath.Base(app)
				}
			}
		}
	case "linux":
		raw, err := exec.Command("xdg-settings", "get", "default-web-browser").Output()
		if err == nil {
			desktop := strings.TrimSuffix(strings.TrimSpace(string(raw)), ".desktop")
			for _, candidate := range []string{desktop, strings.ReplaceAll(desktop, "_", "-"), strings.Split(desktop, ".")[0]} {
				if found, err := exec.LookPath(candidate); err == nil {
					kind := kindOf(found)
					if kind != nil {
						return found, kind.Name
					}
					return found, candidate
				}
			}
		}
	}
	return "", ""
}

var chromiumNames = map[string]bool{"Brave": true, "Chrome": true, "Chromium": true, "Edge": true, "Arc": true, "Vivaldi": true}

func installedChromium() (string, string) {
	home, _ := os.UserHomeDir()
	candidates := []struct{ path, name string }{}
	switch runtime.GOOS {
	case "darwin":
		for _, app := range []struct{ path, name string }{
			{"/Applications/Brave Browser.app", "Brave"}, {"/Applications/Google Chrome.app", "Chrome"}, {"/Applications/Arc.app", "Arc"},
			{"/Applications/Microsoft Edge.app", "Edge"}, {"/Applications/Chromium.app", "Chromium"}, {"/Applications/Vivaldi.app", "Vivaldi"},
		} {
			candidates = append(candidates, app, struct{ path, name string }{filepath.Join(home, app.path), app.name})
		}
	default:
		for _, bin := range []struct{ path, name string }{
			{"brave-browser", "Brave"}, {"google-chrome", "Chrome"}, {"google-chrome-stable", "Chrome"}, {"chromium", "Chromium"}, {"chromium-browser", "Chromium"}, {"microsoft-edge", "Edge"}, {"vivaldi", "Vivaldi"},
		} {
			if found, err := exec.LookPath(bin.path); err == nil {
				candidates = append(candidates, struct{ path, name string }{found, bin.name})
			}
		}
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate.path); err == nil {
			return candidate.path, candidate.name
		}
	}
	return "", ""
}

func chosenBrowser() (string, string, string) {
	if configured := Setting("NIMON_BROWSER"); configured != "" {
		name := filepath.Base(configured)
		if kind := kindOf(configured); kind != nil {
			name = kind.Name
		}
		return configured, name, "NIMON_BROWSER"
	}
	if path, name := defaultBrowser(); path != "" {
		if chromiumNames[name] {
			return path, name, "the machine's default browser"
		}
		if fallback, fallbackName := installedChromium(); fallback != "" {
			return fallback, fallbackName, "the first Chromium browser installed, because the default " + name + " speaks no DevTools protocol"
		}
	}
	if path, name := installedChromium(); path != "" {
		return path, name, "the first Chromium browser installed"
	}
	return "", "", ""
}

func installedChromiums() []string {
	home, _ := os.UserHomeDir()
	var out []string
	switch runtime.GOOS {
	case "darwin":
		for _, app := range []string{"/Applications/Brave Browser.app", "/Applications/Google Chrome.app", "/Applications/Microsoft Edge.app", "/Applications/Chromium.app", "/Applications/Vivaldi.app", "/Applications/Arc.app"} {
			for _, path := range []string{app, filepath.Join(home, app)} {
				if _, err := os.Stat(path); err == nil {
					out = append(out, path)
				}
			}
		}
	default:
		for _, bin := range []string{"brave-browser", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "vivaldi"} {
			if found, err := exec.LookPath(bin); err == nil {
				out = append(out, found)
			}
		}
	}
	return out
}
