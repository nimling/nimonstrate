package nimonstrate

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chromedp/cdproto/input"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

const (
	groupBrowser = "browser"
	groupRecord  = "record"
	groupProject = "project"
)

type clickRequest struct {
	Target string `json:"target"`
	Button string `json:"button,omitempty"`
	Count  int64  `json:"count,omitempty"`
}

type dragRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type scrollRequest struct {
	Target string  `json:"target,omitempty"`
	By     float64 `json:"by"`
}

type typeRequest struct {
	Target string `json:"target,omitempty"`
	Text   string `json:"text"`
	Delay  string `json:"delay,omitempty"`
}

type pressRequest struct {
	Keys string `json:"keys"`
}

type selectRequest struct {
	Target string `json:"target"`
	Value  string `json:"value"`
}

type uploadRequest struct {
	Target string   `json:"target"`
	Files  []string `json:"files"`
}

type dialogRequest struct {
	Accept bool   `json:"accept"`
	Text   string `json:"text,omitempty"`
}

type shotRequest struct {
	File   string `json:"file,omitempty"`
	Clean  bool   `json:"clean,omitempty"`
	Target string `json:"target,omitempty"`
	Pad    int    `json:"pad,omitempty"`
}

func mouseButton(name string) (input.MouseButton, error) {
	switch name {
	case "", "left":
		return input.Left, nil
	case "right":
		return input.Right, nil
	case "middle":
		return input.Middle, nil
	}
	return input.None, cli.Rejected("a button is left, right or middle", "")
}

func init() {
	ops["go"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[navigateRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.navigate(request.Target)
	}
	ops["click"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[clickRequest](payload)
		if err != nil {
			return nil, err
		}
		button, err := mouseButton(request.Button)
		if err != nil {
			return nil, err
		}
		if request.Count <= 0 {
			request.Count = 1
		}
		s.step("click", request.Target, request.Button)
		mark := s.markPost()
		found, err := s.click(request.Target, button, request.Count)
		if err != nil {
			s.mu.Lock()
			if n := len(s.postSteps); n > 0 {
				s.postSteps = s.postSteps[:n-1]
			}
			s.mu.Unlock()
			return found, err
		}
		found.Post = s.afterPost(mark, strings.TrimSpace(found.Name))
		return found, nil
	}
	ops["hover"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[clickRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("hover", request.Target, "")
		return s.hover(request.Target)
	}
	ops["drag"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[dragRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("drag", request.From, request.To)
		return map[string]string{"from": request.From, "to": request.To}, s.drag(request.From, request.To)
	}
	ops["scroll"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[scrollRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("scroll", request.Target, ftoa(request.By))
		return map[string]float64{"by": request.By}, s.scroll(request.Target, request.By)
	}
	ops["type"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[typeRequest](payload)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		fallback := s.typing
		s.mu.Unlock()
		delay, err := parseDuration(request.Delay, fallback)
		if err != nil {
			return nil, err
		}
		s.step("type", request.Target, request.Text)
		return map[string]string{"typed": request.Text}, s.typeText(request.Target, request.Text, delay)
	}
	ops["press"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[pressRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("press", request.Keys, "")
		mark := s.markPost()
		label, err := s.press(request.Keys)
		reply := map[string]string{"pressed": label}
		if err == nil {
			if post := s.afterPost(mark, label); post != "" {
				reply["post"] = post
			}
		}
		return reply, err
	}
	ops["select"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[selectRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("select", request.Target, request.Value)
		return map[string]string{"selected": request.Value}, s.selectOption(request.Target, request.Value)
	}
	ops["upload"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[uploadRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("upload", request.Target, strings.Join(request.Files, ","))
		return map[string][]string{"uploaded": request.Files}, s.upload(request.Target, request.Files)
	}
	ops["wait"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[waitRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.wait(request)
	}
	ops["focus"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[focusRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.focus(request)
	}
	ops["zoom"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[zoomRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.zoom(request)
	}
	ops["caption"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[captionRequest](payload)
		if err != nil {
			return nil, err
		}
		return map[string]string{"caption": request.Text}, s.caption(request)
	}
	ops["overlay"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[overlayRequest](payload)
		if err != nil {
			return nil, err
		}
		if request.What == "burst" {
			return map[string]any{"burst": request.Burst, "when": request.When}, s.overlayToggle(request)
		}
		return map[string]any{request.What: request.On}, s.overlayToggle(request)
	}
	ops["snapshot"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[snapshotRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.snapshot(request)
	}
	ops["shot"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[shotRequest](payload)
		if err != nil {
			return nil, err
		}
		if request.Target != "" {
			return s.shotTarget(request)
		}
		path, err := s.screenshot(request.File, request.Clean)
		return map[string]string{"path": path}, err
	}
	ops["inspect"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[inspectRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.inspect(request)
	}
	ops["expect"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[expectRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.expect(request)
	}
	ops["resolve"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[navigateRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.resolve(request.Target)
	}
	ops["dialog"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[dialogRequest](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"accepted": request.Accept}, s.handleDialog(request.Accept, request.Text)
	}
	ops["record.start"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[recordStartRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.recordStart(request.Name)
	}
	ops["record.stop"] = func(s *Session, payload json.RawMessage) (any, error) {
		s.mu.Lock()
		rec := s.recorder
		s.mu.Unlock()
		if rec == nil {
			return nil, cli.Refused("no recording is running", "")
		}
		reply := recordReply{Name: rec.name, Dir: rec.dir}
		if err := s.recordStop(); err != nil {
			return nil, err
		}
		return reply, nil
	}
	ops["record.status"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.recordStatus()
	}
	ops["tests.list"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[testsListRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.testsList(request)
	}
	ops["tests.run"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[testsRunRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.testsRun(request)
	}
}

func remote(command string, payload any) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		var result any
		if err := call(command, payload, &result); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), result)
	}
}

var (
	clickButton   string
	clickDuration string
	scrollBy      float64
	typeDelay     string
	waitText      string
	waitURL       string
	waitIdle      bool
	waitGone      string
	waitTimeout   string
	focusOff      bool
	focusDim      float64
	focusPad      int
	focusRadius   int
	focusFor      string
	zoomScale     float64
	zoomDuration  string
	zoomReset     bool
	captionFor    string
	burstWhen     string
	burstEmoji    string
	lookClean     bool
	shotClean     bool
	shotFile      string
	shotPad       int
	dialogDismiss bool
	dialogText    string
	testsRoute    string
	testsCheck    bool
)

var goCmd = &cobra.Command{
	Use:     "go <route|url>",
	Short:   "Open a route, resolved against NIMON_BASE_URL, or a full url",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("go", navigateRequest{Target: args[0]})(cmd, args)
	},
}

var (
	clickDouble bool
	clickRight  bool
)

var clickCmd = &cobra.Command{
	Use:     "click <target>",
	Short:   "Move the cursor to a target and click it, --double or --right",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := clickRequest{Target: args[0], Button: clickButton, Count: 1}
		if clickDouble {
			request.Count = 2
		}
		if clickRight {
			request.Button = "right"
		}
		return remote("click", request)(cmd, args)
	},
}

var moveCmd = &cobra.Command{
	Use:     "move <target|@x,y>",
	Short:   "Move the cursor onto a target or a point and leave it there, so hover states show",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("hover", clickRequest{Target: args[0]})(cmd, args)
	},
}

var dragCmd = &cobra.Command{
	Use:     "drag <from> <to>",
	Short:   "Press on one target and release on another",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("drag", dragRequest{From: args[0], To: args[1]})(cmd, args)
	},
}

var scrollCmd = &cobra.Command{
	Use:     "scroll [target] --by <dy>",
	Short:   "Scroll by a number of pixels at the cursor, or at a target",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := ""
		if len(args) == 1 {
			target = args[0]
		}
		if scrollBy == 0 {
			return cli.Rejected("scroll needs --by <dy>, positive scrolls down", "")
		}
		return remote("scroll", scrollRequest{Target: target, By: scrollBy})(cmd, args)
	},
}

var typeCmd = &cobra.Command{
	Use:     "type [target] <text>",
	Short:   "Click a target and type the text one key at a time, or type into whatever has focus",
	GroupID: groupBrowser,
	Args:    cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := typeRequest{Text: args[len(args)-1], Delay: typeDelay}
		if len(args) == 2 {
			request.Target = args[0]
		}
		return remote("type", request)(cmd, args)
	},
}

var pressCmd = &cobra.Command{
	Use:     "press <keys>",
	Short:   "Press a key or a chord such as Enter, Tab, Escape or Meta+K",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("press", pressRequest{Keys: args[0]})(cmd, args)
	},
}

var selectCmd = &cobra.Command{
	Use:     "select <target> <value>",
	Short:   "Choose an option of a native select by value or by text",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("select", selectRequest{Target: args[0], Value: args[1]})(cmd, args)
	},
}

var uploadCmd = &cobra.Command{
	Use:     "upload <target> <file>...",
	Short:   "Set the files of a file input",
	GroupID: groupBrowser,
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		files := make([]string, 0, len(args)-1)
		for _, file := range args[1:] {
			if !filepath.IsAbs(file) {
				file = filepath.Join(workDir(), file)
			}
			files = append(files, file)
		}
		return remote("upload", uploadRequest{Target: args[0], Files: files})(cmd, args)
	},
}

var waitCmd = &cobra.Command{
	Use:         "wait [target]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Wait for a target, --text, --url, --gone or --idle",
	GroupID:     groupBrowser,
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := waitRequest{Text: waitText, URL: waitURL, Idle: waitIdle, Gone: waitGone, Timeout: waitTimeout}
		if len(args) == 1 {
			request.Target = args[0]
		}
		return remote("wait", request)(cmd, args)
	},
}

var expectCmd = &cobra.Command{
	Use:         "expect <target> <visible|hidden|text:<str>|value:<str>|url:<str>|count<op><n>>",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Assert on a target, non zero when it does not hold",
	GroupID:     groupBrowser,
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		kind, arg, _ := strings.Cut(args[1], ":")
		if strings.HasPrefix(args[1], "count") {
			kind, arg = "count", strings.TrimPrefix(args[1], "count")
		}
		return remote("expect", expectRequest{Target: args[0], Kind: kind, Arg: strings.Trim(arg, "'\"")})(cmd, args)
	},
}

var focusCmd = &cobra.Command{
	Use:     "focus <target|off>",
	Short:   "Dim everything but a target, or focus off",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := focusRequest{Target: args[0], Off: focusOff || args[0] == "off", Dim: focusDim, Pad: focusPad, Radius: focusRadius, For: focusFor}
		return remote("focus", request)(cmd, args)
	},
}

var zoomCmd = &cobra.Command{
	Use:     "zoom <target|x,y,w,h|reset>",
	Short:   "Write a camera zoom on the recording timeline, applied when the video is composed",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := zoomRequest{Scale: zoomScale, Duration: zoomDuration, Reset: zoomReset || args[0] == "reset"}
		if strings.Count(args[0], ",") == 3 {
			request.Rect = args[0]
		} else if !request.Reset {
			request.Target = args[0]
		}
		return remote("zoom", request)(cmd, args)
	},
}

var captionCmd = &cobra.Command{
	Use:     "caption <text>",
	Short:   "Narrate a step, kept until the next caption or for --for",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("caption", captionRequest{Text: args[0], For: captionFor})(cmd, args)
	},
}

var overlayCmd = &cobra.Command{
	Use:     "overlay <keys|cursor|all> <on|off> | overlay burst <confetti|emoji|off>",
	Short:   "Show or hide the keycaps, the cursor or the whole overlay, or set the confetti or emoji burst on clicks and keystrokes",
	Example: "  nimon overlay keys off\n  nimon overlay burst emoji --when click,keys --emoji 🎉🚀",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] == "burst" {
			kind := map[string]string{"confetti": "confetti", "emoji": "emoji", "off": "none"}[args[1]]
			if kind == "" {
				return cli.Rejected("say confetti, emoji or off", "")
			}
			return remote("overlay", overlayRequest{What: "burst", Burst: kind, When: burstWhen, Emoji: burstEmoji})(cmd, args)
		}
		on, err := strconv.ParseBool(strings.NewReplacer("on", "true", "off", "false").Replace(args[1]))
		if err != nil {
			return cli.Rejected("say on or off", "")
		}
		return remote("overlay", overlayRequest{What: args[0], On: on})(cmd, args)
	},
}

var lookCmd = &cobra.Command{
	Use:     "look",
	Short:   "The clickable elements as text: role, name and ref; look marks adds a screenshot with the refs drawn",
	GroupID: groupBrowser,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return look(cmd, false)
	},
}

var lookMarksCmd = &cobra.Command{
	Use:   "marks",
	Short: "The clickable elements and a screenshot with each one numbered, for ref=<n> targets",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return look(cmd, true)
	},
}

func look(cmd *cobra.Command, marks bool) error {
	var reply snapshotReply
	if err := call("snapshot", snapshotRequest{Marks: marks, A11y: !marks, Clean: lookClean}, &reply); err != nil {
		return err
	}
	if machine(cmd.OutOrStdout()) {
		return printValue(cmd.OutOrStdout(), reply)
	}
	if reply.Path != "" {
		cmd.Println(reply.Path)
	}
	return printValue(cmd.OutOrStdout(), reply.Hits)
}

var shotCmd = &cobra.Command{
	Use:     "shot [target] [--file --pad --clean]",
	Short:   "A png screenshot: the whole page, or clipped to a target element when one is given",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := shotRequest{File: shotFile, Clean: shotClean, Pad: shotPad}
		if len(args) == 1 {
			request.Target = args[0]
		}
		var reply map[string]string
		if err := call("shot", request, &reply); err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), reply)
		}
		cmd.Println(reply["path"])
		return nil
	},
}

var inspectCmd = &cobra.Command{
	Use:     "inspect <console|network|a11y|clear>",
	Short:   "Console lines and exceptions, failed requests, every interactive element and its accessible name, or clear the logs",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("inspect", inspectRequest{What: args[0]})(cmd, args)
	},
}

var dialogCmd = &cobra.Command{
	Use:     "dialog [text]",
	Short:   "Accept the open alert, confirm or prompt, with --dismiss to cancel it",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		text := dialogText
		if len(args) == 1 {
			text = args[0]
		}
		return remote("dialog", dialogRequest{Accept: !dialogDismiss, Text: text})(cmd, args)
	},
}

var testsCmd = &cobra.Command{
	Use:     "tests",
	Short:   "The tests tagged in the page markup with " + defaultTagPrefix,
	GroupID: groupProject,
}

var testsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the tagged tests on the page, --route opens one first, --check flags stale steps",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("tests.list", testsListRequest{Route: testsRoute, Check: testsCheck})(cmd, args)
	},
}

var testsRunCmd = &cobra.Command{
	Use:   "run <id>...",
	Short: "Run tagged tests in order, narrating each step and asserting each expect",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var outcomes []testOutcome
		if err := call("tests.run", testsRunRequest{IDs: args}, &outcomes); err != nil {
			return err
		}
		if err := printValue(cmd.OutOrStdout(), outcomes); err != nil {
			return err
		}
		for _, outcome := range outcomes {
			if !outcome.Passed {
				return &cli.Error{Code: cli.ExitFailure, Message: outcome.ID + " failed: " + outcome.Detail}
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddGroup(
		&cobra.Group{ID: groupBrowser, Title: "Browser:"},
		&cobra.Group{ID: groupRecord, Title: "Recording:"},
		&cobra.Group{ID: groupProject, Title: "Project:"},
	)
	rootCmd.PersistentFlags().BoolVar(&natural, "natural", false, "scrapers and testers keep natural cursor motion and typing instead of instant")
	rootCmd.PersistentFlags().StringVar(&sessionFlag, "session", "", "the session name, defaults to one per repository, NIMON_SESSION")
	cobra.OnInitialize(func() {
		if sessionFlag == "" {
			sessionFlag = Setting("NIMON_SESSION")
		}
	})

	scrollCmd.Flags().Float64Var(&scrollBy, "by", 0, "pixels to scroll, positive is down")
	typeCmd.Flags().StringVar(&typeDelay, "delay", "", "delay between keys, NIMON_TYPING_DELAY")
	waitCmd.Flags().StringVar(&waitText, "text", "", "wait until this text is on the page")
	waitCmd.Flags().StringVar(&waitURL, "url", "", "wait until the url contains this")
	waitCmd.Flags().BoolVar(&waitIdle, "idle", false, "wait until the network is quiet")
	waitCmd.Flags().StringVar(&waitGone, "gone", "", "wait until this target is gone")
	waitCmd.Flags().StringVar(&waitTimeout, "timeout", "", "how long to wait, default 10s")
	focusCmd.Flags().BoolVar(&focusOff, "off", false, "clear the dimming")
	focusCmd.Flags().Float64Var(&focusDim, "dim", 0, "dim opacity, NIMON_FOCUS_DIM")
	focusCmd.Flags().IntVar(&focusPad, "pad", 0, "padding around the target in px, NIMON_FOCUS_PAD")
	focusCmd.Flags().IntVar(&focusRadius, "radius", 0, "corner radius in px, NIMON_FOCUS_RADIUS")
	focusCmd.Flags().StringVar(&focusFor, "for", "", "keep the dimming this long, then clear it")
	zoomCmd.Flags().Float64Var(&zoomScale, "scale", 0, "zoom scale, NIMON_ZOOM_SCALE")
	zoomCmd.Flags().StringVar(&zoomDuration, "duration", "", "camera move duration, NIMON_ZOOM_DURATION")
	zoomCmd.Flags().BoolVar(&zoomReset, "reset", false, "move the camera back to the whole page")
	captionCmd.Flags().StringVar(&captionFor, "for", "", "clear the caption after this long")
	overlayCmd.Flags().StringVar(&burstWhen, "when", "", "burst on click, keys or click,keys, NIMON_BURST_WHEN")
	overlayCmd.Flags().StringVar(&burstEmoji, "emoji", "", "the emoji an emoji burst picks from, NIMON_BURST_EMOJI")
	lookMarksCmd.Flags().BoolVar(&lookClean, "clean", false, "hide the overlay in the screenshot")
	lookCmd.AddCommand(lookMarksCmd)
	clickCmd.Flags().StringVar(&clickButton, "button", "left", "left, right or middle")
	clickCmd.Flags().BoolVar(&clickDouble, "double", false, "double click")
	clickCmd.Flags().BoolVar(&clickRight, "right", false, "right click")
	shotCmd.Flags().BoolVar(&shotClean, "clean", false, "hide the overlay in the screenshot")
	shotCmd.Flags().StringVar(&shotFile, "file", "", "write the png to this path instead of .nimon/<host>/shots")
	shotCmd.Flags().IntVar(&shotPad, "pad", 0, "pixels of padding around the target element")
	dialogCmd.Flags().BoolVar(&dialogDismiss, "dismiss", false, "cancel the dialog instead of accepting it")
	dialogCmd.Flags().StringVar(&dialogText, "text", "", "the text to answer a prompt with")
	testsListCmd.Flags().StringVar(&testsRoute, "route", "", "open this route first")
	testsListCmd.Flags().BoolVar(&testsCheck, "check", false, "resolve every step and flag the stale ones")
	testsCmd.AddCommand(testsListCmd, testsRunCmd)

	for _, cmd := range []*cobra.Command{openCmd, closeCmd, statusCmd, goCmd, clickCmd, moveCmd, dragCmd, scrollCmd, typeCmd, pressCmd, selectCmd, uploadCmd, waitCmd, expectCmd,
		focusCmd, zoomCmd, captionCmd, overlayCmd, lookCmd, shotCmd, inspectCmd, dialogCmd, runCmd} {
		cmd.GroupID = groupBrowser
		rootCmd.AddCommand(cmd)
	}
	rootCmd.AddCommand(serveCmd, testsCmd)
}
