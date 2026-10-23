package nimonstrate

import (
	"context"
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
	path, _, _ := chosenBrowser()
	if path == "" {
		return "", cli.Refused("no Chromium browser found; set NIMON_BROWSER to a .app or an executable", "")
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
	candidates := []string{executable}
	if Setting("NIMON_BROWSER") == "" {
		for _, candidate := range installedChromiums() {
			if candidate != executable {
				candidates = append(candidates, candidate)
			}
		}
	}
	var failures []string
	for _, candidate := range candidates {
		resolved, err := resolveExecutable(candidate)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		started, err := launchExecutable(ctx, resolved, profile, headless, width, height)
		if err == nil {
			return started, nil
		}
		failures = append(failures, filepath.Base(candidate)+": "+err.Error())
		if ctx.Err() != nil {
			break
		}
	}
	return nil, cli.Refused("no browser came up: "+strings.Join(failures, "; "), "")
}

func launchExecutable(ctx context.Context, executable string, profile string, headless bool, width int, height int) (*launch, error) {
	dir, err := profileDir(profile)
	if err != nil {
		return nil, err
	}
	_ = os.Remove(filepath.Join(dir, "DevToolsActivePort"))
	for _, restored := range []string{"Sessions", "Current Session", "Current Tabs", "Last Session", "Last Tabs"} {
		_ = os.RemoveAll(filepath.Join(dir, "Default", restored))
	}

	args := []string{
		"--user-data-dir=" + dir,
		"--remote-debugging-port=0",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-session-crashed-bubble",
		"--hide-crash-restore-bubble",
		"--disable-infobars",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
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
	path := filepath.Join(dir, "DevToolsActivePort")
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
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) < 2 {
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
