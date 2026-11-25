package nimonstrate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
)

func browserExecutable() (string, error) {
	path, name, _ := chosenBrowser()
	if path == "" {
		return "", cli.Refused(name+" is not installed", "Install it, or pick another with nimon config set browser=<"+browserNames()+"> or a path to a .app or an executable.")
	}
	return resolveExecutable(path)
}

func resolveExecutable(path string) (string, error) {
	if strings.HasSuffix(path, ".app") {
		name := strings.TrimSuffix(filepath.Base(path), ".app")
		path = filepath.Join(path, "Contents", "MacOS", name)
	}
	if !strings.Contains(path, string(os.PathSeparator)) {
		found, err := exec.LookPath(path)
		if err != nil {
			return "", cli.Refused("no browser called "+path+" on the path, set NIMON_BROWSER to a .app or an executable", "")
		}
		path = found
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", cli.Refused("no browser at "+path+", set NIMON_BROWSER to a .app or an executable", "")
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", cli.Refused(path+" is not an executable", "")
	}
	return path, nil
}

func profileDir(profile string) (string, error) {
	dir, err := settings.Home()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "profiles", profile)
	if err := os.MkdirAll(path, 0o700); err != nil {
		return "", err
	}
	return path, nil
}

func parseViewport(text string) (int, int, error) {
	w, h, found := strings.Cut(strings.ToLower(text), "x")
	if !found {
		return 0, 0, cli.Rejected("a viewport looks like 1440x900, got "+text, "")
	}
	width, err := strconv.Atoi(strings.TrimSpace(w))
	if err != nil || width <= 0 {
		return 0, 0, cli.Rejected("a viewport looks like 1440x900, got "+text, "")
	}
	height, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || height <= 0 {
		return 0, 0, cli.Rejected("a viewport looks like 1440x900, got "+text, "")
	}
	return width, height, nil
}

type launch struct {
	cmd     *exec.Cmd
	profile string
	wsURL   string
	name    string
}

func launchBrowser(ctx context.Context, profile string, headless bool, width int, height int) (*launch, error) {
	executable, err := browserExecutable()
	if err != nil {
		return nil, err
	}
	return launchExecutable(ctx, executable, profile, headless, width, height)
}

func launchExecutable(ctx context.Context, executable string, profile string, headless bool, width int, height int) (*launch, error) {
	dir, err := profileDir(profile)
	if err != nil {
		return nil, err
	}
	if _, _, running := profileBrowser(profile); running {
		return nil, cli.Refused("a browser already runs on the profile "+profile, "nimon open opens a tab in it; --new-browser needs a --profile no browser holds.")
	}
	if kind := kindOf(executable); kind != nil && kind.BiDi {
		return launchBiDi(ctx, executable, kind.Name, dir, headless, width, height)
	}
	for _, stale := range devToolsPortFiles(dir) {
		_ = os.Remove(stale)
	}
	for _, restored := range []string{"Sessions", "Current Session", "Current Tabs", "Last Session", "Last Tabs"} {
		_ = os.RemoveAll(filepath.Join(dir, "Default", restored))
		_ = os.RemoveAll(filepath.Join(dir, "User Data", "Default", restored))
	}

	cacheDir, err := diskCacheDir(dir)
	if err != nil {
		return nil, err
	}
	args := []string{
		"--user-data-dir=" + dir,
		"--disk-cache-dir=" + cacheDir,
		"--remote-debugging-port=0",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-session-crashed-bubble",
		"--hide-crash-restore-bubble",
		"--disable-infobars",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
		"--disable-backgrounding-occluded-windows",
		"--window-size=" + strconv.Itoa(width) + "," + strconv.Itoa(height+88),
	}
	if headless {
		args = append(args, "--headless=new")
	}
	for _, extra := range strings.Fields(Setting("NIMON_BROWSER_ARGS")) {
		args = append(args, extra)
	}
	args = append(args, "about:blank")

	cmd := exec.Command(executable, args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = detachAttr()
	}
	if err := cmd.Start(); err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not start " + executable, Cause: err}
	}

	wsURL, err := waitDevTools(ctx, dir, cmd, 12*time.Second)
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	name := filepath.Base(executable)
	if kind := kindOf(executable); kind != nil {
		name = kind.Name
	}
	return &launch{cmd: cmd, profile: dir, wsURL: wsURL, name: name}, nil
}

func waitDevTools(ctx context.Context, dir string, cmd *exec.Cmd, patience time.Duration) (string, error) {
	deadline := time.Now().Add(patience)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			if err == nil {
				err = errors.New("exited")
			}
			return "", cli.Refused("the browser "+err.Error()+" before it opened its DevTools port; it hands a second launch to its running instance, or another browser holds the profile", "")
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
		lines, found := devToolsPortIn(dir)
		if !found || len(lines) < 2 {
			continue
		}
		port := strings.TrimSpace(lines[0])
		return fmt.Sprintf("ws://127.0.0.1:%s%s", port, strings.TrimSpace(lines[1])), nil
	}
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	return "", cli.Refused("the browser did not open its DevTools port within "+patience.String(), "")
}

const bidiPortFile = "WebDriverBiDiServer.json"

type bidiServer struct {
	Host string `json:"ws_host"`
	Port int    `json:"ws_port"`
}

func bidiServerIn(dir string) (bidiServer, bool) {
	var server bidiServer
	raw, err := os.ReadFile(filepath.Join(dir, bidiPortFile))
	if err != nil || json.Unmarshal(raw, &server) != nil || server.Port == 0 {
		return bidiServer{}, false
	}
	if server.Host == "" {
		server.Host = "127.0.0.1"
	}
	return server, true
}

func bidiURL(port int) string {
	return "ws://127.0.0.1:" + strconv.Itoa(port)
}

func launchBiDi(ctx context.Context, executable string, name string, dir string, headless bool, width int, height int) (*launch, error) {
	_ = os.Remove(filepath.Join(dir, bidiPortFile))
	cacheDir, err := diskCacheDir(dir)
	if err != nil {
		return nil, err
	}
	prefsPath := filepath.Join(dir, "user.js")
	prefs, _ := os.ReadFile(prefsPath)
	var kept []string
	for _, line := range strings.Split(string(prefs), "\n") {
		if line != "" && !strings.Contains(line, "browser.cache.disk.parent_directory") {
			kept = append(kept, line)
		}
	}
	kept = append(kept, `user_pref("browser.cache.disk.parent_directory", `+strconv.Quote(cacheDir)+`);`)
	if err := os.WriteFile(prefsPath, []byte(strings.Join(kept, "\n")+"\n"), 0o644); err != nil {
		return nil, err
	}
	args := []string{
		"--profile", dir,
		"--no-remote",
		"--remote-debugging-port", "0",
		"--width", strconv.Itoa(width),
		"--height", strconv.Itoa(height + 88),
	}
	if headless {
		args = append(args, "--headless")
	}
	for _, extra := range strings.Fields(Setting("NIMON_BROWSER_ARGS")) {
		args = append(args, extra)
	}
	args = append(args, "about:blank")
	cmd := exec.Command(executable, args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = detachAttr()
	}
	if err := cmd.Start(); err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not start " + executable, Cause: err}
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			if err == nil {
				err = errors.New("exited")
			}
			return nil, cli.Refused("the browser "+err.Error()+" before it opened its remote port; another browser may hold the profile", "")
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
		if server, found := bidiServerIn(dir); found {
			return &launch{cmd: cmd, profile: dir, wsURL: bidiURL(server.Port), name: name}, nil
		}
	}
	_ = cmd.Process.Kill()
	return nil, cli.Refused("the browser did not open its remote port within 30s", "")
}

const devToolsPortFile = "DevToolsActivePort"

func devToolsPortFiles(dir string) []string {
	return []string{filepath.Join(dir, devToolsPortFile), filepath.Join(dir, "User Data", devToolsPortFile)}
}

func devToolsPortIn(dir string) ([]string, bool) {
	for _, path := range devToolsPortFiles(dir) {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		return strings.Split(strings.TrimSpace(string(raw)), "\n"), true
	}
	return nil, false
}
