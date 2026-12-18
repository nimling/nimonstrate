package nimonstrate

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

var (
	openProfile  string
	openHeadless bool
	openStore    bool
	openViewport string
	openScale    string
	openOwner    int
	openIdle     string
	openTabOf    string
	openNew      bool
	openIsolated bool
	openFocus    bool
	openNewTab   bool
)

type serveOptions struct {
	Session      string   `json:"session"`
	Profile      string   `json:"profile"`
	Headless     bool     `json:"headless"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	Scale        float64  `json:"scale"`
	ScaleDefault bool     `json:"scale_default,omitempty"`
	Attach       string   `json:"attach,omitempty"`
	Target       string   `json:"target,omitempty"`
	Wanted       string   `json:"wanted,omitempty"`
	Title        string   `json:"title,omitempty"`
	Index        int      `json:"index,omitempty"`
	Browser      string   `json:"browser,omitempty"`
	BrowserPID   int      `json:"browser_pid,omitempty"`
	Shared       string   `json:"shared,omitempty"`
	Owner        int      `json:"owner,omitempty"`
	Idle         string   `json:"idle,omitempty"`
	Isolated     bool     `json:"isolated,omitempty"`
	Focus        bool     `json:"focus,omitempty"`
	NewTab       bool     `json:"new_tab,omitempty"`
	Pace         string   `json:"pace,omitempty"`
	Resume       string   `json:"resume,omitempty"`
	Taken        []string `json:"taken,omitempty"`
	TakenURLs    []string `json:"taken_urls,omitempty"`
}

var serveCmd = &cobra.Command{
	Use:    "serve <options-json>",
	Hidden: true,
	Args:   cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var options serveOptions
		if err := json.Unmarshal([]byte(args[0]), &options); err != nil {
			return cli.Rejected("unreadable serve options", "")
		}
		return serveSession(cmd.Context(), options)
	},
}

type closeRequest struct {
	Browser bool `json:"browser,omitempty"`
}

type op func(s *Session, payload json.RawMessage) (any, error)

var ops = map[string]op{}

func decode[T any](payload json.RawMessage) (T, error) {
	var value T
	if len(payload) == 0 {
		return value, nil
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return value, cli.Rejected("unreadable payload: "+err.Error(), "")
	}
	return value, nil
}

func serveSession(ctx context.Context, options serveOptions) error {
	path, err := socketPath(options.Session)
	if err != nil {
		return err
	}
	session, err := newSession(ctx, options)
	if err != nil {
		return err
	}
	var closeBrowser atomic.Bool
	var sweeping sync.WaitGroup
	defer func() {
		session.close(closeBrowser.Load())
		sweeping.Wait()
		sweepFiles()
	}()

	closing := make(chan struct{}, 1)
	server, err := listenIPC(path, func(envelope Envelope) Reply {
		if envelope.Command == "close" {
			if request, err := decode[closeRequest](envelope.Payload); err == nil && request.Browser {
				closeBrowser.Store(true)
			}
			select {
			case closing <- struct{}{}:
			default:
			}
			return replyValue(map[string]string{"closed": options.Session})
		}
		handler, found := ops[envelope.Command]
		if !found {
			return replyError(cli.Rejected("no operation is called "+envelope.Command, ""))
		}
		value, err := handler(session, envelope.Payload)
		if err != nil {
			return replyError(err)
		}
		return replyValue(value)
	})
	if err != nil {
		return err
	}
	defer server.close()

	idle, err := parseDuration(options.Idle, 30*time.Minute)
	if err != nil {
		return err
	}
	entry := sessionEntry{
		Session:      options.Session,
		PID:          os.Getpid(),
		Owner:        options.Owner,
		Profile:      options.Profile,
		Browser:      session.browser,
		BrowserPID:   session.browserPID,
		WS:           options.Attach,
		Shared:       options.Shared,
		Attached:     options.Attach != "" && options.Shared == "",
		Headless:     options.Headless,
		Tab:          session.driver.tab(),
		Width:        options.Width,
		Height:       options.Height,
		Scale:        options.Scale,
		ScaleDefault: options.ScaleDefault,
		Idle:         idle.String(),
		Started:      time.Now(),
		LastUse:      time.Now(),
	}
	if session.launch != nil {
		entry.WS = session.launch.wsURL
	}
	if err := entry.write(); err != nil {
		return err
	}
	defer removeEntry(options.Session)
	sweeping.Add(1)
	go func() {
		defer sweeping.Done()
		sweepFiles()
	}()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-closing:
			return nil
		case <-ticker.C:
			if session.gone() || (options.Owner != 0 && !alive(options.Owner) && !session.shared()) {
				return nil
			}
			quiet := server.idle()
			if idle > 0 && quiet > idle && dependents(readRegistry(), options.Session) == 0 && !session.shared() {
				return nil
			}
			if used := time.Now().Add(-quiet); used.Sub(entry.LastUse) > time.Second {
				entry.LastUse = used
				_ = entry.write()
			}
		}
	}
}

func spawnDaemon(ctx context.Context, options serveOptions) error {
	executable, err := cli.Executable()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(options)
	if err != nil {
		return err
	}
	dir, err := runDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	markCache(dir)
	pruneRunLogs(dir)
	unlock := lockRun()
	_ = openClaim{Session: options.Session, Profile: options.Profile, BrowserPID: options.BrowserPID}.write()
	unlock()
	defer dropClaim(options.Session)
	logFile, err := os.OpenFile(filepath.Join(dir, options.Session+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.Command(executable, "serve", string(raw), "--no-banner", "--no-color")
	cmd.Env = append(os.Environ(), "NIMON_SESSION="+options.Session)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = detachAttr()
	if err := cmd.Start(); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not start the session", Cause: err}
	}
	go func() { _ = cmd.Wait() }()

	path, err := socketPath(options.Session)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, statErr := os.Stat(path); statErr == nil {
			var status statusReply
			if err := callOn(options.Session, "status", nil, &status); err == nil {
				if _, listed := registered(options.Session); listed {
					return nil
				}
			}
		}
		if cmd.ProcessState != nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	tail, _ := os.ReadFile(filepath.Join(dir, options.Session+".log"))
	lines := strings.Split(strings.TrimSpace(string(tail)), "\n")
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	return &cli.Error{Code: cli.ExitFailure, Message: "the session did not come up: " + strings.Join(lines, " | ")}
}

type statusReply struct {
	Session   string  `json:"session"`
	Tab       string  `json:"tab,omitempty"`
	Browser   string  `json:"browser,omitempty"`
	Attached  bool    `json:"attached,omitempty"`
	PID       int     `json:"pid"`
	URL       string  `json:"url"`
	Title     string  `json:"title"`
	Viewport  string  `json:"viewport"`
	Headless  bool    `json:"headless"`
	Recording string  `json:"recording,omitempty"`
	CursorX   float64 `json:"cursor_x"`
	CursorY   float64 `json:"cursor_y"`
	Dialog    string  `json:"dialog,omitempty"`
	Mode      string  `json:"mode"`
}

func opStatus(s *Session, payload json.RawMessage) (any, error) {
	url, title := s.pageInfo()
	s.mu.Lock()
	defer s.mu.Unlock()
	reply := statusReply{
		Session:  s.name,
		Tab:      s.driver.tab(),
		Browser:  s.browser,
		Attached: s.launch == nil,
		Mode:     s.mode,
		PID:      os.Getpid(),
		URL:      url,
		Title:    title,
		Viewport: strconv.Itoa(s.width) + "x" + strconv.Itoa(s.height),
		Headless: s.headless,
		CursorX:  s.cursorX,
		CursorY:  s.cursorY,
		Dialog:   s.dialog,
	}
	if s.recorder != nil {
		reply.Recording = s.recorder.name
	}
	return reply, nil
}

var openCmd = &cobra.Command{
	Use:     "open [route|url] [--profile <name>] [--store]",
	Short:   "Open a session as a tab in the one browser running on the profile, launching it only when none runs, and go to a route; the profile is a temp one, removed when its sessions are closed and no browser runs on it, unless it is stored: --store keeps it in the store of this working folder and a stored profile opens by name from any directory; --new-browser launches another",
	Example: "  nimon open /checkout --headless --owner $$ --idle 10m\n  nimon open --profile signed-in --store",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		session := sessionName()
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			width, height, err := parseViewport(openViewport)
			if err != nil {
				return err
			}
			scale, scaleDefault, err := sessionScale(openScale, openHeadless)
			if err != nil {
				return err
			}
			if _, err := parseDuration(openIdle, 0); err != nil {
				return err
			}
			options := serveOptions{Session: session, Profile: openProfile, Headless: openHeadless, Width: width, Height: height, Scale: scale, ScaleDefault: scaleDefault, Owner: openOwner, Idle: openIdle, Isolated: openIsolated, Focus: openFocus, NewTab: openNewTab, Pace: Setting("NIMON_PACE")}
			if previous, found := registered(session); found && previous.State == stateDead {
				options.Resume = previous.Tab
			}
			if openStore && openTabOf != "" {
				return cli.Rejected("--store keeps the profile a browser is launched on, and --tab-of opens a tab in a browser that already runs", "")
			}
			if openStore {
				if err := storeProfile(openProfile); err != nil {
					return err
				}
			}
			if openTabOf == "" && legacyOnly(openProfile) {
				return cli.Refused("the profile "+openProfile+" exists only as legacy data of an older build, which a session never opens", "nimon cache get shows it under legacy; nimon open --profile "+openProfile+" --store moves it into the store of this working folder with its sign ins and opens it, and nimon cache delete --legacy removes it instead.")
			}
			sweepStrays()
			entries := readRegistry()
			for _, entry := range entries {
				if entry.State == stateDead && entry.Profile == openProfile && openTabOf == "" {
					reap(entry, false)
				}
			}
			if openTabOf != "" {
				host, found := registered(openTabOf)
				if !found || host.State == stateDead || host.WS == "" || !alive(host.BrowserPID) {
					return cli.Refused("the session "+openTabOf+" holds no browser to open a tab in", "open it again, then rerun")
				}
				options.Profile = host.Profile
				options.Attach, options.Browser, options.BrowserPID, options.Shared = host.WS, host.Browser, host.BrowserPID, host.Session
				if host.Shared != "" {
					options.Shared = host.Shared
				}
			} else if openNew {
				if _, _, running := profileBrowser(openProfile); running {
					return cli.Refused("the profile "+openProfile+" already has a running browser, and two cannot share one profile", "Pass --profile <another> with --new-browser, or leave --new-browser off to open a tab in it.")
				}
				if _, err := browserExecutable(); err != nil {
					return err
				}
			} else if host, found := hostBrowser(entries, openProfile, alive); found {
				options.Attach, options.Browser, options.BrowserPID, options.Shared = host.WS, host.Browser, host.BrowserPID, host.Session
				if host.Shared != "" {
					options.Shared = host.Shared
				}
			} else if running, ws, found := claimBrowser(session, openProfile); found {
				options.Attach, options.Browser, options.BrowserPID, options.Shared = ws, running.Name, running.PID, "browser"
			} else if _, err := browserExecutable(); err != nil {
				return err
			}
			options.Taken, options.TakenURLs = heldTabs(readRegistry())
			if err := spawnDaemon(cmd.Context(), options); err != nil {
				return err
			}
		}
		if err := applyOpenOptions(cmd); err != nil {
			return err
		}
		if len(args) == 1 {
			url, err := resolveRoute(args[0])
			if err != nil {
				return err
			}
			var result navigateReply
			if err := call("go", navigateRequest{Target: url}, &result); err != nil {
				return err
			}
			return printValue(cmd.OutOrStdout(), result)
		}
		if err := call("status", nil, &status); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), status)
	},
}

var (
	closeEvery   bool
	closeStale   bool
	closeBrowser bool
)

var closeCmd = &cobra.Command{
	Use:     "close",
	Short:   "Stop the recording if one runs and close the session and its tab, leaving the browser running; the temp data of the session is removed, its shots, recordings and downloads, and its temp profile once no browser runs on it; --browser quits the browser, --all closes every session and browser, --stale the dead, orphaned and idle sessions",
	Example: "  nimon close\n  nimon close --stale\n  nimon close --browser",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if closeEvery || closeStale {
			err := closeAll(cmd, closeStale && !closeEvery)
			sweepFiles()
			return err
		}
		daemon, listed := registered(sessionName())
		var result map[string]string
		if err := call("close", closeRequest{Browser: closeBrowser}, &result); err != nil {
			if entry, found := registered(sessionName()); found {
				reap(entry, closeBrowser)
				sweepFiles()
				cmd.Println("closed " + sessionName())
				return nil
			}
			return err
		}
		for deadline := time.Now().Add(10 * time.Second); listed && alive(daemon.PID) && time.Now().Before(deadline); {
			time.Sleep(50 * time.Millisecond)
		}
		sweepFiles()
		cmd.Println("closed " + result["closed"])
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "The open session: url, title, viewport, cursor and recording",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), status)
	},
}

func init() {
	ops["status"] = opStatus
	openCmd.Flags().StringVar(&openProfile, "profile", "", "the browser profile, NIMON_PROFILE")
	openCmd.Flags().BoolVar(&openHeadless, "headless", false, "run without a window, NIMON_HEADLESS")
	openCmd.Flags().BoolVar(&openStore, "store", false, "keep the profile: it lives under <store>/profiles/<name> in this working folder and opens by name from any directory, and a legacy profile of that name is moved there with its sign ins; without it a profile that is not stored is a temp one, removed when its sessions are closed and no browser runs on it")
	openCmd.Flags().StringVar(&openViewport, "viewport", "", "the viewport as WxH, NIMON_VIEWPORT")
	openCmd.Flags().StringVar(&openScale, "scale", "", "the device scale factor, NIMON_BROWSER_SCALE, 2 by default and 1 when headless")
	openCmd.Flags().IntVar(&openOwner, "owner", 0, "close the session when the process with this pid exits")
	emulateFlags.bind(openCmd)
	openCmd.Flags().StringVar(&emulateFlags.request.ColorScheme, "color-scheme", "", "prefers-color-scheme: light or dark")
	openCmd.Flags().StringVar(&emulateFlags.request.Motion, "motion", "", "prefers-reduced-motion: reduce or no-preference")
	openCmd.Flags().StringVar(&emulateFlags.request.ForcedColors, "forced-colors", "", "forced-colors: active or none")
	openCmd.Flags().StringVar(&openStorageState, "storage-state", "", "a storage state saved by nimon storage save, a name or a .json path, loaded as the session opens, Playwright's storageState option")
	openCmd.Flags().StringVar(&openIdle, "idle", "", "close the session after this long with no command, 0 never, NIMON_IDLE")
	openCmd.Flags().StringVar(&openTabOf, "tab-of", "", "open a tab in the browser this session holds, sharing its profile and cookies, and never launch one")
	_ = openCmd.Flags().MarkHidden("tab-of")
	openCmd.Flags().BoolVar(&openNew, "new-browser", false, "launch a browser of its own instead of reusing the one running, on a --profile no running browser holds, NIMON_NEW_BROWSER")
	openCmd.Flags().BoolVar(&openNewTab, "new-tab", false, "open a tab of its own, closed with the session, instead of driving a tab no other session holds, NIMON_NEW_TAB")
	openCmd.Flags().BoolVar(&openFocus, "focus", false, "bring the tab and the browser window to the front; without it nimon never takes focus")
	openCmd.Flags().BoolVar(&openIsolated, "isolated", false, "open the tab in a private context of the browser: its own cookies and storage, gone when the session closes")
	closeCmd.Flags().BoolVar(&closeBrowser, "browser", false, "also quit the browser, closing every session that has a tab in it")
	closeCmd.Flags().BoolVar(&closeEvery, "all", false, "close every session on this machine and every browser nimon launched that no session holds")
	closeCmd.Flags().BoolVar(&closeStale, "stale", false, "close the sessions whose daemon, owner or browser is gone or that sat idle past their timeout, and the stray browsers that ran longer than NIMON_IDLE")
	openCmd.PreRun = func(cmd *cobra.Command, args []string) {
		if !cmd.Flags().Changed("profile") {
			openProfile = Setting("NIMON_PROFILE")
		}
		if !cmd.Flags().Changed("headless") {
			openHeadless = SettingBool("NIMON_HEADLESS")
		}
		if !cmd.Flags().Changed("viewport") {
			openViewport = Setting("NIMON_VIEWPORT")
		}
		if !cmd.Flags().Changed("idle") {
			openIdle = Setting("NIMON_IDLE")
		}
		if !cmd.Flags().Changed("new-browser") {
			openNew = SettingBool("NIMON_NEW_BROWSER")
		}
		if !cmd.Flags().Changed("new-tab") {
			openNewTab = SettingBool("NIMON_NEW_TAB")
		}
	}
}

var openStorageState string

func applyOpenOptions(cmd *cobra.Command) error {
	request, err := emulateFlags.read(cmd)
	if err != nil {
		return err
	}
	if _, err := request.resolved(); err != nil {
		return err
	}
	if request.asked() {
		if err := call("emulate", request, nil); err != nil {
			return err
		}
	}
	if openStorageState == "" {
		return nil
	}
	path, err := storageFile(openStorageState)
	if err != nil {
		return err
	}
	return call("storage.load", storageRequest{Name: openStorageState, Path: path}, nil)
}
