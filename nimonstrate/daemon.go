package nimonstrate

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

var (
	openProfile  string
	openHeadless bool
	openViewport string
	openScale    string
)

type serveOptions struct {
	Session  string  `json:"session"`
	Profile  string  `json:"profile"`
	Headless bool    `json:"headless"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Scale    float64 `json:"scale"`
	Attach   string  `json:"attach,omitempty"`
	Target   string  `json:"target,omitempty"`
	Browser  string  `json:"browser,omitempty"`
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
	defer session.close()

	closing := make(chan struct{}, 1)
	server, err := listenIPC(path, func(envelope Envelope) Reply {
		if envelope.Command == "close" {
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

	if err := writePid(options.Session); err != nil {
		return err
	}
	defer removePid(options.Session)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-closing:
			return nil
		case <-ticker.C:
			if session.gone() || server.idle() > idleTimeout {
				return nil
			}
		}
	}
}

func pidPath(session string) (string, error) {
	dir, err := runDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, session+".pid"), nil
}

func writePid(session string) error {
	path, err := pidPath(session)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o600)
}

func removePid(session string) {
	if path, err := pidPath(session); err == nil {
		_ = os.Remove(path)
	}
}

func daemonPid(session string) int {
	path, err := pidPath(session)
	if err != nil {
		return 0
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	if !alive(pid) {
		return 0
	}
	return pid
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
			if err := call("status", nil, &status); err == nil {
				return nil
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
	Use:   "open [route|url]",
	Short: "Launch the browser and the session, or attach to the open one, and go to a route",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		session := sessionName()
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			width, height, err := parseViewport(openViewport)
			if err != nil {
				return err
			}
			scale, err := strconv.ParseFloat(openScale, 64)
			if err != nil || scale <= 0 {
				return cli.Rejected("NIMON_BROWSER_SCALE is "+openScale+", which is not a number above zero", "")
			}
			if _, err := browserExecutable(); err != nil {
				return err
			}
			if err := spawnDaemon(cmd.Context(), serveOptions{Session: session, Profile: openProfile, Headless: openHeadless, Width: width, Height: height, Scale: scale}); err != nil {
				return err
			}
		}
		if len(args) == 1 {
			var result navigateReply
			if err := call("go", navigateRequest{Target: args[0]}, &result); err != nil {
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

var closeCmd = &cobra.Command{
	Use:   "close",
	Short: "Stop the recording if one runs, close the browser and end the session",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var result map[string]string
		if err := call("close", nil, &result); err != nil {
			if pid := daemonPid(sessionName()); pid != 0 {
				if process, findErr := os.FindProcess(pid); findErr == nil {
					_ = process.Kill()
				}
				removePid(sessionName())
				cmd.Println("closed " + sessionName())
				return nil
			}
			return err
		}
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
	openCmd.Flags().StringVar(&openViewport, "viewport", "", "the viewport as WxH, NIMON_VIEWPORT")
	openCmd.Flags().StringVar(&openScale, "scale", "", "the device scale factor, NIMON_BROWSER_SCALE")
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
		if !cmd.Flags().Changed("scale") {
			openScale = Setting("NIMON_BROWSER_SCALE")
		}
	}
}
