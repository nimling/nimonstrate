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
)

func browserExecutable() (string, error) {
	path := Setting("NIMONSTRATE_BROWSER")
	if path == "" {
		return "", refused("NIMONSTRATE_BROWSER is empty, set it to a .app or an executable")
	}
	if strings.HasSuffix(path, ".app") {
		name := strings.TrimSuffix(filepath.Base(path), ".app")
		path = filepath.Join(path, "Contents", "MacOS", name)
	}
	if !strings.Contains(path, string(os.PathSeparator)) {
		found, err := exec.LookPath(path)
		if err != nil {
			return "", refused("no browser called " + path + " on the path, set NIMONSTRATE_BROWSER to a .app or an executable")
		}
		path = found
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", refused("no browser at " + path + ", set NIMONSTRATE_BROWSER to a .app or an executable")
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", refused(path + " is not an executable")
	}
	return path, nil
}

func profileDir(profile string) (string, error) {
	dir, err := homeDir()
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
		return 0, 0, rejected("a viewport looks like 1440x900, got " + text)
	}
	width, err := strconv.Atoi(strings.TrimSpace(w))
	if err != nil || width <= 0 {
		return 0, 0, rejected("a viewport looks like 1440x900, got " + text)
	}
	height, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || height <= 0 {
		return 0, 0, rejected("a viewport looks like 1440x900, got " + text)
	}
	return width, height, nil
}

type launch struct {
	cmd     *exec.Cmd
	profile string
	wsURL   string
}

func launchBrowser(ctx context.Context, profile string, headless bool, width int, height int) (*launch, error) {
	executable, err := browserExecutable()
	if err != nil {
		return nil, err
	}
	dir, err := profileDir(profile)
	if err != nil {
		return nil, err
	}
	_ = os.Remove(filepath.Join(dir, "DevToolsActivePort"))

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
	for _, extra := range strings.Fields(Setting("NIMONSTRATE_BROWSER_ARGS")) {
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
		return nil, &codedError{code: exitFailure, message: "could not start " + executable, cause: err}
	}

	wsURL, err := waitDevTools(ctx, dir, cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	return &launch{cmd: cmd, profile: dir, wsURL: wsURL}, nil
}

func waitDevTools(ctx context.Context, dir string, cmd *exec.Cmd) (string, error) {
	path := filepath.Join(dir, "DevToolsActivePort")
	deadline := time.Now().Add(30 * time.Second)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			if err == nil {
				err = errors.New("exited")
			}
			return "", refused("the browser " + err.Error() + " before it opened its DevTools port; a browser already running on the same profile is the usual cause, close it or pick another --profile")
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
	return "", refused("the browser did not open its DevTools port within 30s")
}
