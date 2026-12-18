package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chromedp/cdproto/input"
	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const (
	groupBrowser = "browser"
	groupRecord  = "record"
	groupProject = "project"
)

type clickRequest struct {
	Target    string   `json:"target"`
	Button    string   `json:"button,omitempty"`
	Count     int64    `json:"count,omitempty"`
	Modifiers []string `json:"modifiers,omitempty"`
	Position  *point   `json:"position,omitempty"`
	Delay     string   `json:"delay,omitempty"`
	Force     bool     `json:"force,omitempty"`
	Trial     bool     `json:"trial,omitempty"`
	Timeout   string   `json:"timeout,omitempty"`
}

type focusRequest struct {
	Target  string `json:"target"`
	Timeout string `json:"timeout,omitempty"`
}

type dispatchRequest struct {
	Target  string `json:"target"`
	Type    string `json:"type"`
	Init    string `json:"init,omitempty"`
	Timeout string `json:"timeout,omitempty"`
}

type keyboardRequest struct {
	Action string `json:"action"`
	Key    string `json:"key"`
}

type ariaRequest struct {
	Target string `json:"target,omitempty"`
}

type dragRequest struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Timeout string `json:"timeout,omitempty"`
}

type scrollRequest struct {
	Target  string  `json:"target,omitempty"`
	By      float64 `json:"by"`
	Timeout string  `json:"timeout,omitempty"`
}

type typeRequest struct {
	Target  string `json:"target,omitempty"`
	Text    string `json:"text"`
	Delay   string `json:"delay,omitempty"`
	Timeout string `json:"timeout,omitempty"`
}

type pressRequest struct {
	Keys string `json:"keys"`
}

type selectRequest struct {
	Target  string         `json:"target"`
	Options []selectOption `json:"options"`
	Timeout string         `json:"timeout,omitempty"`
}

type uploadRequest struct {
	Target   string        `json:"target"`
	Chooser  string        `json:"chooser,omitempty"`
	Files    []string      `json:"files,omitempty"`
	Payloads []filePayload `json:"payloads,omitempty"`
	Timeout  string        `json:"timeout,omitempty"`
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
	Store  bool   `json:"store,omitempty"`
}

func mouseButton(name string) (input.MouseButton, error) {
	switch name {
	case "", "left":
		return input.MouseButtonLeft, nil
	case "right":
		return input.MouseButtonRight, nil
	case "middle":
		return input.MouseButtonMiddle, nil
	}
	return input.MouseButtonNone, cli.Rejected("a button is left, right or middle", "")
}

func init() {
	ops["go"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[navigateRequest](payload)
		if err != nil {
			return nil, err
		}
		if request.History != "" {
			return s.history(request.History)
		}
		return s.navigate(request.Target)
	}
	ops["click"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[clickRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("click", request.Target, request.Button)
		mark := s.markPost()
		found, err := s.click(request)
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
	ops["tap"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[clickRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("tap", request.Target, "")
		return s.tap(request)
	}
	ops["focus"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[focusRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("focus", request.Target, "")
		return map[string]string{"focused": request.Target}, s.focus(request.Target, request.Timeout)
	}
	ops["blur"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[focusRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("blur", request.Target, "")
		return map[string]string{"blurred": request.Target}, s.blur(request.Target, request.Timeout)
	}
	ops["dispatch"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[dispatchRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("dispatch", request.Target, request.Type)
		return map[string]string{"dispatched": request.Type}, s.dispatch(request.Target, request.Type, request.Init, request.Timeout)
	}
	ops["keyboard"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[keyboardRequest](payload)
		if err != nil {
			return nil, err
		}
		if request.Action != "down" && request.Action != "up" {
			return nil, cli.Rejected("keyboard is down or up", "")
		}
		key, modifiers, label, err := parseKeys(request.Key)
		if err != nil {
			return nil, err
		}
		if len(modifiers) > 0 {
			return nil, cli.Rejected("keyboard "+request.Action+" takes one key, such as Shift or a, got "+request.Key, "")
		}
		s.step("keyboard", request.Key, request.Action)
		if request.Action == "down" {
			_, _ = s.overlay("key", label)
		}
		return map[string]string{request.Action: label}, s.keyboard(request.Action, key)
	}
	ops["mouse"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[mouseRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("mouse", request.Action, request.Button)
		return request, s.mouseAction(request)
	}
	ops["aria"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[ariaRequest](payload)
		if err != nil {
			return nil, err
		}
		var tree *string
		if err := s.targetInto(&tree, "aria", orDefault(request.Target, "page")); err != nil {
			return nil, err
		}
		if tree == nil {
			return nil, &cli.Error{Code: cli.ExitRefused, Message: "nothing on the page matches " + request.Target + s.closest(request.Target)}
		}
		return *tree, nil
	}
	ops["hover"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[clickRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("hover", request.Target, "")
		return s.hover(request.Target, request.Timeout)
	}
	ops["drag"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[dragRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("drag", request.From, request.To)
		return map[string]string{"from": request.From, "to": request.To}, s.drag(request.From, request.To, request.Timeout)
	}
	ops["scroll"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[scrollRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("scroll", request.Target, ftoa(request.By))
		return map[string]float64{"by": request.By}, s.scroll(request.Target, request.By, request.Timeout)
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
		if err := s.typeText(request.Target, request.Text, delay, request.Timeout); err != nil {
			return nil, err
		}
		if s.secretField(request.Target) {
			return map[string]any{"typed": redacted, "secret": true}, nil
		}
		return map[string]any{"typed": request.Text}, nil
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
	ops["fill"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[fillRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("fill", request.Target, request.Value)
		mark := s.markPost()
		if err := s.fill(request.Target, request.Value, request.Timeout); err != nil {
			return nil, err
		}
		reply := map[string]any{"filled": request.Value}
		if s.secretField(request.Target) {
			reply["filled"], reply["secret"] = redacted, true
		}
		if post := s.afterPost(mark, request.Target); post != "" {
			reply["post"] = post
		}
		return reply, nil
	}
	ops["check"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[checkRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("check", request.Target, strconv.FormatBool(request.On))
		return s.check(request.Target, request.On, request.Timeout)
	}
	ops["select"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[selectRequest](payload)
		if err != nil {
			return nil, err
		}
		wanted, _ := json.Marshal(request.Options)
		s.step("select", request.Target, string(wanted))
		values, err := s.selectOption(request.Target, request.Options, request.Timeout)
		return map[string][]string{"selected": values}, err
	}
	ops["upload"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[uploadRequest](payload)
		if err != nil {
			return nil, err
		}
		names := append([]string{}, request.Files...)
		for _, payload := range request.Payloads {
			names = append(names, payload.Name)
		}
		s.step("upload", request.Target, strings.Join(names, ","))
		if request.Target == "" && request.Chooser != "" {
			return map[string][]string{"uploaded": names}, s.answerChooser(request.Chooser, request.Files, request.Payloads)
		}
		return map[string][]string{"uploaded": names}, s.upload(request.Target, request.Files, request.Payloads, request.Timeout)
	}
	ops["wait"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[waitRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.wait(request)
	}
	ops["spotlight"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[spotlightRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.spotlight(request)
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
		path, err := s.screenshot(request.File, request.Clean, request.Store)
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
		s.mu.Lock()
		open := s.dialog != ""
		if !open {
			s.dialogPlan = &request
		}
		s.mu.Unlock()
		if !open {
			return map[string]bool{"accepted": request.Accept, "armed": true}, nil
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

var typedSecret bool

func secretRemote(cmd *cobra.Command, command string, payload any) error {
	var reply map[string]any
	if err := call(command, payload, &reply); err != nil {
		return err
	}
	typedSecret = reply["secret"] == true
	return printValue(cmd.OutOrStdout(), reply)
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
	clickButton     string
	clickDuration   string
	scrollBy        float64
	typeDelay       string
	waitText        string
	waitURL         string
	waitIdle        bool
	waitEvent       string
	waitGone        string
	spotlightOff    bool
	spotlightDim    float64
	spotlightPad    int
	spotlightRadius int
	spotlightFor    string
	zoomScale       float64
	zoomDuration    string
	zoomReset       bool
	captionFor      string
	burstWhen       string
	burstEmoji      string
	lookClean       bool
	lookFind        string
	shotClean       bool
	shotFile        string
	shotPad         int
	shotStore       bool
	dialogDismiss   bool
	dialogAccept    bool
	dialogText      string
	testsRoute      string
	testsCheck      bool
)

var (
	goBack    bool
	goForward bool
	goReload  bool
)

var goCmd = &cobra.Command{
	Use:     "go <route|url> | --back | --forward | --reload",
	Short:   "Open a route, resolved against NIMON_BASE_URL, or a full url; or go back, forward or reload in the tab's history",
	Example: "  nimon go /settings\n  nimon go --back",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		moves := map[string]bool{"back": goBack, "forward": goForward, "reload": goReload}
		chosen := ""
		for name, on := range moves {
			if on {
				if chosen != "" {
					return cli.Refused("pick one of --back, --forward and --reload", "")
				}
				chosen = name
			}
		}
		if chosen != "" {
			if len(args) > 0 {
				return cli.Refused("a route and --"+chosen+" do not go together", "")
			}
			return remote("go", navigateRequest{History: chosen})(cmd, args)
		}
		if len(args) == 0 {
			return cli.Refused("name a route or a url, or pass --back, --forward or --reload", "")
		}
		url, err := resolveRoute(args[0])
		if err != nil {
			return err
		}
		return remote("go", navigateRequest{Target: url})(cmd, args)
	},
}

var (
	clickDouble    bool
	clickRight     bool
	clickModifiers []string
	clickPosition  string
	clickCount     int64
	clickDelay     string
	clickForce     bool
	clickTrial     bool
)

func clickFlags(target string) (clickRequest, error) {
	position, err := parsePosition(clickPosition)
	if err != nil {
		return clickRequest{}, err
	}
	return clickRequest{Target: target, Button: clickButton, Count: max(clickCount, 1), Modifiers: clickModifiers, Position: position, Delay: clickDelay, Force: clickForce, Trial: clickTrial, Timeout: Setting("NIMON_TIMEOUT")}, nil
}

var clickCmd = &cobra.Command{
	Use:     "click <target>",
	Short:   "Move the cursor to a target and click it, --double or --right, with Playwright's --modifiers, --position, --count, --delay, --force and --trial",
	Example: "  nimon click 'role=button[name=\"Save\"]'\n  nimon click 'css=canvas' --position 10,20 --modifiers Shift,ControlOrMeta\n  nimon click 'role=link[name=\"Docs\"]' --trial",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request, err := clickFlags(args[0])
		if err != nil {
			return err
		}
		if clickDouble {
			request.Count = 2
		}
		if clickRight {
			request.Button = "right"
		}
		return remote("click", request)(cmd, args)
	},
}

var tapCmd = &cobra.Command{
	Use:     "tap <target>",
	Short:   "Tap a target with a touch, waiting for it as click does; --position, --modifiers, --force and --trial",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request, err := clickFlags(args[0])
		if err != nil {
			return err
		}
		return remote("tap", request)(cmd, args)
	},
}

var focusCmd = &cobra.Command{
	Use:     "focus <target>",
	Short:   "Move keyboard focus to a target",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("focus", focusRequest{Target: args[0], Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var blurCmd = &cobra.Command{
	Use:     "blur <target>",
	Short:   "Drop keyboard focus from a target",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("blur", focusRequest{Target: args[0], Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var dispatchInit string

var dispatchCmd = &cobra.Command{
	Use:     "dispatch <target> <event> [--init json]",
	Short:   "Dispatch a DOM event such as click, dragstart or keydown on a target, of the event class Playwright picks for its type",
	Example: "  nimon dispatch 'role=button[name=\"Save\"]' click\n  nimon dispatch 'css=#area' keydown --init '{\"key\": \"Enter\"}'",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("dispatch", dispatchRequest{Target: args[0], Type: args[1], Init: dispatchInit, Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var keyboardCmd = &cobra.Command{
	Use:     "keyboard <down|up> <key>",
	Short:   "Hold a key down or let it up, such as Shift, so the clicks and keys between carry it",
	Example: "  nimon keyboard down Shift\n  nimon click 'text=Last row'\n  nimon keyboard up Shift",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("keyboard", keyboardRequest{Action: args[0], Key: args[1]})(cmd, args)
	},
}

var (
	mouseButtonFlag string
	mouseClickCount int64
	mouseSteps      int
)

var mouseCmd = &cobra.Command{
	Use:     "mouse <down|up|move|wheel> [x y | dx dy]",
	Short:   "Press or release a mouse button where the cursor is, move it to x,y in --steps, or wheel by dx,dy",
	Example: "  nimon mouse move 100 200\n  nimon mouse down\n  nimon mouse move 300 200 --steps 10\n  nimon mouse up\n  nimon mouse wheel 0 400",
	GroupID: groupBrowser,
	Args:    cobra.RangeArgs(1, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := mouseRequest{Action: args[0], Button: mouseButtonFlag, Count: mouseClickCount, Steps: mouseSteps}
		switch args[0] {
		case "move", "wheel":
			if len(args) != 3 {
				return cli.Rejected("mouse "+args[0]+" takes two numbers", "")
			}
			first, errFirst := strconv.ParseFloat(args[1], 64)
			second, errSecond := strconv.ParseFloat(args[2], 64)
			if errFirst != nil || errSecond != nil {
				return cli.Rejected("mouse "+args[0]+" takes two numbers, got "+args[1]+" "+args[2], "")
			}
			if args[0] == "move" {
				request.X, request.Y = first, second
			} else {
				request.DX, request.DY = first, second
			}
		case "down", "up":
			if len(args) != 1 {
				return cli.Rejected("mouse "+args[0]+" presses where the cursor is; move it first", "")
			}
		default:
			return cli.Rejected("mouse is down, up, move or wheel", "")
		}
		return remote("mouse", request)(cmd, args)
	},
}

var moveCmd = &cobra.Command{
	Use:     "move <target|@x,y>",
	Short:   "Move the cursor onto a target or a point and leave it there, so hover states show",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("hover", clickRequest{Target: args[0], Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var dragCmd = &cobra.Command{
	Use:     "drag <from> <to>",
	Short:   "Press on one target and release on another",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("drag", dragRequest{From: args[0], To: args[1], Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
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
		return remote("scroll", scrollRequest{Target: target, By: scrollBy, Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var typeCmd = &cobra.Command{
	Use:     "type [target] <text>",
	Short:   "Click a target and type the text as real key events, one key per character as Playwright's pressSequentially, or type into whatever has focus",
	GroupID: groupBrowser,
	Args:    cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := typeRequest{Text: args[len(args)-1], Delay: typeDelay, Timeout: Setting("NIMON_TIMEOUT")}
		if len(args) == 2 {
			request.Target = args[0]
		}
		return secretRemote(cmd, "type", request)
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

var (
	selectLabels  []string
	selectIndexes []int
)

var selectCmd = &cobra.Command{
	Use:     "select <target> [value]... [--label <label>]... [--index <n>]...",
	Short:   "Choose options of a native select, each value matched by value or label, --label by label and --index by position; several for a multiple select",
	Example: "  nimon select 'label=Size' M\n  nimon select 'label=Toppings' cheese ham\n  nimon select 'label=Country' --label Norway",
	GroupID: groupBrowser,
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var options []selectOption
		for _, value := range args[1:] {
			options = append(options, selectOption{ValueOrLabel: &value})
		}
		for _, label := range selectLabels {
			options = append(options, selectOption{Label: &label})
		}
		for _, index := range selectIndexes {
			options = append(options, selectOption{Index: &index})
		}
		if len(options) == 0 {
			return cli.Rejected("name a value, a --label or an --index", "")
		}
		return remote("select", selectRequest{Target: args[0], Options: options, Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var uploadChooser bool

var uploadCmd = &cobra.Command{
	Use:     "upload <target> <file>... | --chooser <file>...",
	Short:   "Set the files of a file input, or with --chooser answer the next file chooser the page opens, or the one open now",
	GroupID: groupBrowser,
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := ""
		if !uploadChooser {
			if len(args) < 2 {
				return cli.Rejected("upload needs a target and a file, or --chooser and a file", "")
			}
			target, args = args[0], args[1:]
		} else {
			args = append([]string{""}, args...)
		}
		files := make([]string, 0, len(args)-1)
		for _, file := range args[1:] {
			if !filepath.IsAbs(file) {
				file = filepath.Join(workDir(), file)
			}
			files = append(files, file)
		}
		return remote("upload", uploadRequest{Target: target, Files: files, Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var waitCmd = &cobra.Command{
	Use:         "wait [target]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Wait for a target, --text, --url, --gone, --idle or an --event the page raises",
	GroupID:     groupBrowser,
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := waitRequest{Text: waitText, URL: waitURL, Idle: waitIdle, Gone: waitGone, Event: waitEvent, Timeout: Setting("NIMON_TIMEOUT")}
		if len(args) == 1 {
			request.Target = args[0]
		}
		return remote("wait", request)(cmd, args)
	},
}

var (
	expectNot           bool
	expectIgnoreCase    bool
	expectUseInnerText  bool
	expectMessage       string
	expectMask          []string
	expectThreshold     float64
	expectMaxDiffPixels int
	expectMaxDiffRatio  float64
	expectAnimations    string
)

var expectCmd = &cobra.Command{
	Use:         "expect <target|page> [assertion]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Assert on a target or the page, retried until it holds or --timeout passes, non zero when it does not",
	Long: `Assert on a target or on the page, retried until it holds or --timeout passes. With no assertion, visible.

  visible | hidden | enabled | disabled | editable | checked | checked:indeterminate | unchecked | focused | empty
  in-viewport[:ratio]   some of the target, or at least the ratio of it, is in the viewport
  text:<str>      the text is it, whitespace collapsed       contain-text:<str>   the text contains it
                  either takes a json array, ["a","b"], matched in order against every element the target matches
  value:<str>     the value of a field          values:<json array>   the selected values of a multiple select
  id:<str>   role:<role>   accessible-name:<str>   accessible-description:<str>
  js-property:<name>=<json>   a property of the element, deep equal to the json
  attr:<name>[=<value>]   class:<name>   contain-class:<names>   css:<property>=<value>
  count<op><n>    how many elements match, count>=3, count=0
  url:<str>       the page url is it, a route resolved against the base url, * and ** as globs
  title:<str>     the page title is it, whitespace collapsed
  aria:<yaml>     the aria snapshot of the target or the page holds the template, aria:@file.yml reads it from a file
  js:<expr>       a page expression is truthy, such as js:"document.documentElement.scrollWidth <= innerWidth"
  screenshot:<name>   the target or the page looks like .nimon/snapshots/<name>.png, written on the first run
  console:<str>   a console line or page error the page printed since the console was last cleared contains it, page only

A string in /slashes/ is a regular expression, /i ignores case. --not inverts any assertion, --ignore-case
ignores case in a text, --use-inner-text reads innerText, --message heads the failure. A screenshot takes
--mask <target> (repeatable), --threshold, --max-diff-pixels, --max-diff-ratio and --animations disabled.
A test run clears the console at the start of every test, so console:<str> reads only the lines of that test; outside a test, inspect clear empties it.`,
	Example: "  nimon expect 'role=heading[level=1]' text:Pages\n  nimon expect page title:Checkout\n  nimon expect 'css=nav' aria:'- link \"Docs\"'\n  nimon expect 'css=li.row' count>=3\n  nimon expect --not 'text=Error' visible\n  nimon expect page 'console:/\\[Vue warn\\]|\\[intlify\\]/' --not",
	GroupID: groupBrowser,
	Args:    cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		assertion := "visible"
		if len(args) == 2 {
			assertion = args[1]
		}
		kind, arg := parseExpect(assertion)
		if kind == "screenshot" {
			path, err := baselinePath(arg)
			if err != nil {
				return err
			}
			arg = path
		}
		if kind == "aria" && strings.HasPrefix(arg, "@") {
			path := strings.TrimPrefix(arg, "@")
			if !filepath.IsAbs(path) {
				path = filepath.Join(workDir(), path)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return cli.Refused("could not read the aria snapshot "+path, "")
			}
			arg = string(raw)
		}
		request := expectRequest{Target: args[0], Kind: kind, Arg: arg, Not: expectNot, Timeout: Setting("NIMON_TIMEOUT"), Update: SettingBool("NIMON_UPDATE_SNAPSHOTS"),
			IgnoreCase: expectIgnoreCase, UseInnerText: expectUseInnerText, Message: expectMessage, Mask: expectMask, Animations: expectAnimations}
		if cmd.Flags().Changed("threshold") {
			request.Threshold = &expectThreshold
		}
		if cmd.Flags().Changed("max-diff-pixels") {
			request.MaxDiffPixels = &expectMaxDiffPixels
		}
		if cmd.Flags().Changed("max-diff-ratio") {
			request.MaxDiffRatio = &expectMaxDiffRatio
		}
		return remote("expect", request)(cmd, args)
	},
}

func baselinePath(name string) (string, error) {
	if name == "" {
		return "", cli.Rejected("screenshot needs a name, screenshot:home-header", "")
	}
	if filepath.IsAbs(name) {
		return name, nil
	}
	if strings.ContainsRune(name, filepath.Separator) {
		return filepath.Join(workDir(), name), nil
	}
	return filepath.Join(sourceRoot(), snapshotsDirName, slugify(strings.TrimSuffix(name, ".png"))+".png"), nil
}

type fillRequest struct {
	Target  string `json:"target"`
	Value   string `json:"value"`
	Timeout string `json:"timeout,omitempty"`
}

type checkRequest struct {
	Target  string `json:"target"`
	On      bool   `json:"on"`
	Timeout string `json:"timeout,omitempty"`
}

var fillCmd = &cobra.Command{
	Use:     "fill <target> <value>",
	Short:   "Wait for a field to be editable, clear it and enter the value; at once, or typed key by key at the human pace",
	Example: "  nimon fill 'label=Email' ada@example.com\n  nimon fill 'placeholder=Search pages' ''",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return secretRemote(cmd, "fill", fillRequest{Target: args[0], Value: args[1], Timeout: Setting("NIMON_TIMEOUT")})
	},
}

var checkCmd = &cobra.Command{
	Use:     "check <target>",
	Short:   "Wait for a checkbox, radio or switch and make it checked, clicking only when it is not",
	Example: "  nimon check 'label=Remember me'",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("check", checkRequest{Target: args[0], On: true, Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var uncheckCmd = &cobra.Command{
	Use:     "uncheck <target>",
	Short:   "Wait for a checkbox or switch and make it unchecked, clicking only when it is checked",
	Example: "  nimon uncheck 'role=switch[name=\"Live\"]'",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("check", checkRequest{Target: args[0], On: false, Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var spotlightCmd = &cobra.Command{
	Use:     "spotlight <target|off>",
	Short:   "Dim everything but a target, or spotlight off",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := spotlightRequest{Target: args[0], Off: spotlightOff || args[0] == "off", Dim: spotlightDim, Pad: spotlightPad, Radius: spotlightRadius, For: spotlightFor}
		return remote("spotlight", request)(cmd, args)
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
	Use:         "marks",
	Short:       "The clickable elements and a screenshot with each one numbered, for ref=<n> targets",
	Annotations: map[string]string{cli.AnnotationMCPImage: "path"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return look(cmd, true)
	},
}

var lookAriaCmd = &cobra.Command{
	Use:         "aria [target]",
	Short:       "The aria snapshot of the page or of a target, as the YAML Playwright prints and expect aria: matches",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := ariaRequest{}
		if len(args) == 1 {
			request.Target = args[0]
		}
		var tree string
		if err := call("aria", request, &tree); err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), tree)
		}
		cmd.Println(tree)
		return nil
	},
}

func look(cmd *cobra.Command, marks bool) error {
	var reply snapshotReply
	if err := call("snapshot", snapshotRequest{Marks: marks, A11y: !marks, Clean: lookClean}, &reply); err != nil {
		return err
	}
	reply.Hits = findHits(reply.Hits, lookFind)
	if machine(cmd.OutOrStdout()) {
		return printValue(cmd.OutOrStdout(), reply)
	}
	if reply.Path != "" {
		cmd.Println(reply.Path)
	}
	return printValue(cmd.OutOrStdout(), reply.Hits)
}

var shotCmd = &cobra.Command{
	Use:         "shot [target] [--file <path> | --store] [--pad --clean]",
	Short:       "A png screenshot: the whole page, or clipped to a target element when one is given; it lands in the temp folder of the session and is gone when the session closes, --store keeps it in the store and --file writes it where named",
	Example:     "  nimon shot\n  nimon shot --store --clean\n  nimon shot 'role=dialog' --file dialog.png",
	Annotations: map[string]string{cli.AnnotationMCPImage: "path"},
	GroupID:     groupBrowser,
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if shotStore && shotFile != "" {
			return cli.Rejected("--file names where the png goes and --store keeps it in the store, pass one", "")
		}
		request := shotRequest{File: shotFile, Clean: shotClean, Pad: shotPad, Store: shotStore}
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
	Short:   "Accept the open alert, confirm or prompt, with --dismiss to cancel it; with none open, --accept or --dismiss answers the next one the page opens",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		text := dialogText
		if len(args) == 1 {
			text = args[0]
		}
		if dialogAccept && dialogDismiss {
			return cli.Rejected("--accept and --dismiss are one or the other", "")
		}
		return remote("dialog", dialogRequest{Accept: !dialogDismiss, Text: text})(cmd, args)
	},
}

var (
	testsTags bool
)

var testsCmd = &cobra.Command{
	Use:     "tests",
	Short:   "Tests in *" + specSuffix + " files and stories, run headless in parallel with retries, traces and reporters, and the tests tagged in the page markup with " + defaultTagPrefix,
	GroupID: groupProject,
}

type specRow struct {
	Test  string `json:"test"`
	Steps int    `json:"steps"`
	File  string `json:"file"`
}

var testsListCmd = &cobra.Command{
	Use:         "list [file|dir|story]...",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "List the tests of the test files and stories, every one in the project when none is named, --grep filters; --tags lists the data-nim tests on the page instead",
	Example:     "  nimon tests list --grep pages\n  nimon tests list --tags --route /checkout --check",
	RunE: func(cmd *cobra.Command, args []string) error {
		if testsTags || testsRoute != "" || testsCheck {
			return remote("tests.list", testsListRequest{Route: testsRoute, Check: testsCheck})(cmd, args)
		}
		files, _, err := gatherSpecs(args)
		if err != nil {
			return err
		}
		cases, config, err := expandSpecs(files, runFlags)
		if config != nil {
			defer config.stop()
		}
		if err != nil {
			return err
		}
		rows := make([]specRow, 0, len(cases))
		for _, test := range cases {
			count := 0
			for _, step := range test.Steps {
				count += len(step.Commands)
			}
			rows = append(rows, specRow{Test: test.ID, Steps: count, File: relative(test.File)})
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var testsRunCmd = &cobra.Command{
	Use:   "run [file|dir|story|tag-id]...",
	Short: "Run tests on parallel workers, private contexts of the one browser, each test cleared first, with retries, a trace per test and list, junit and json reports; a tag id runs that data-nim test on the open page",
	Long: `Run the tests of *` + specSuffix + ` files and stories, every one in the project when none is named.
Each worker is a private context of the one running browser, launched headless when none runs; before every test its
cookies and storage are cleared, the viewport set and the file's storage state loaded, then the before each hooks, the test and the after each hooks run, with actions instant and
auto-waiting. A failed test is retried --retries times and passes as flaky when a retry passes. Each test writes
trace.json, and screenshots per --trace, under --output; --video records each test. An argument that is no file and no
story is a data-nim tag id, run in the open session as before.`,
	Example: "  nimon tests run\n  nimon tests run tests/ --workers 4 --retries 1 --reporter list,junit,json --trace on\n  nimon tests run tests/home.nimon.md --grep breadcrumb --headed\n  nimon tests run checkout/coupon",
	RunE: func(cmd *cobra.Command, args []string) error {
		files, tags, err := gatherSpecs(args)
		if err != nil {
			return err
		}
		if len(tags) > 0 {
			var outcomes []testOutcome
			if err := call("tests.run", testsRunRequest{IDs: tags}, &outcomes); err != nil {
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
			if len(files) == 0 {
				return nil
			}
		}
		return runTests(cmd, files, runFlags)
	},
}

func init() {
	rootCmd.AddGroup(
		&cobra.Group{ID: groupBrowser, Title: "Browser:"},
		&cobra.Group{ID: groupRecord, Title: "Recording:"},
		&cobra.Group{ID: groupProject, Title: "Project:"},
	)
	rootCmd.PersistentFlags().String("pace", "", "fast: no drawn cursor motion, typing delay or settling, the default; human: the paced motion a recording uses, NIMON_PACE")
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
	waitCmd.Flags().StringVar(&waitEvent, "event", "", "wait for the page to raise this event since the last action: popup, dialog, filechooser, websocket, websocket.frame, websocket.close, worker, worker.close")
	spotlightCmd.Flags().BoolVar(&spotlightOff, "off", false, "clear the dimming")
	spotlightCmd.Flags().Float64Var(&spotlightDim, "dim", 0, "dim opacity, NIMON_SPOTLIGHT_DIM")
	spotlightCmd.Flags().IntVar(&spotlightPad, "pad", 0, "padding around the target in px, NIMON_SPOTLIGHT_PAD")
	spotlightCmd.Flags().IntVar(&spotlightRadius, "radius", 0, "corner radius in px, NIMON_SPOTLIGHT_RADIUS")
	spotlightCmd.Flags().StringVar(&spotlightFor, "for", "", "keep the dimming this long, then clear it")
	for _, cmd := range []*cobra.Command{clickCmd, tapCmd} {
		cmd.Flags().StringSliceVar(&clickModifiers, "modifiers", nil, "keys held during the action: Alt, Control, ControlOrMeta, Meta, Shift")
		cmd.Flags().StringVar(&clickPosition, "position", "", "the point x,y from the top left corner of the element instead of its center")
		cmd.Flags().BoolVar(&clickForce, "force", false, "skip the actionability checks")
		cmd.Flags().BoolVar(&clickTrial, "trial", false, "run the actionability checks and stop before the action")
	}
	clickCmd.Flags().Int64Var(&clickCount, "count", 1, "how many clicks, clickCount")
	clickCmd.Flags().StringVar(&clickDelay, "delay", "", "time between mousedown and mouseup, 40ms by default")
	dispatchCmd.Flags().StringVar(&dispatchInit, "init", "", "the event init as a json object")
	mouseCmd.Flags().StringVar(&mouseButtonFlag, "button", "left", "left, right or middle, for down and up")
	mouseCmd.Flags().Int64Var(&mouseClickCount, "click-count", 1, "the click count of down and up")
	mouseCmd.Flags().IntVar(&mouseSteps, "steps", 1, "how many mousemove events a move sends")
	selectCmd.Flags().StringArrayVar(&selectLabels, "label", nil, "an option chosen by its label, repeatable")
	selectCmd.Flags().IntSliceVar(&selectIndexes, "index", nil, "an option chosen by its position from 0, repeatable")
	zoomCmd.Flags().Float64Var(&zoomScale, "scale", 0, "zoom scale, NIMON_ZOOM_SCALE")
	zoomCmd.Flags().StringVar(&zoomDuration, "duration", "", "camera move duration, NIMON_ZOOM_DURATION")
	zoomCmd.Flags().BoolVar(&zoomReset, "reset", false, "move the camera back to the whole page")
	captionCmd.Flags().StringVar(&captionFor, "for", "", "clear the caption after this long")
	overlayCmd.Flags().StringVar(&burstWhen, "when", "", "burst on click, keys or click,keys, NIMON_BURST_WHEN")
	overlayCmd.Flags().StringVar(&burstEmoji, "emoji", "", "the emoji an emoji burst picks from, NIMON_BURST_EMOJI")
	lookMarksCmd.Flags().BoolVar(&lookClean, "clean", false, "hide the overlay in the screenshot")
	lookCmd.PersistentFlags().StringVar(&lookFind, "find", "", "only the elements whose role, name or link holds every word of this, so finding one control costs a line, not the page")
	lookCmd.AddCommand(lookMarksCmd, lookAriaCmd)
	clickCmd.Flags().StringVar(&clickButton, "button", "left", "left, right or middle")
	clickCmd.Flags().BoolVar(&clickDouble, "double", false, "double click")
	clickCmd.Flags().BoolVar(&clickRight, "right", false, "right click")
	goCmd.Flags().BoolVar(&goBack, "back", false, "go back one entry in the tab's history")
	goCmd.Flags().BoolVar(&goForward, "forward", false, "go forward one entry in the tab's history")
	goCmd.Flags().BoolVar(&goReload, "reload", false, "reload the page")
	shotCmd.Flags().BoolVar(&shotClean, "clean", false, "hide the overlay in the screenshot")
	shotCmd.Flags().StringVar(&shotFile, "file", "", "write the png to this path instead of the temp folder of the session")
	shotCmd.Flags().BoolVar(&shotStore, "store", false, "keep the png: write it to <store>/<host>/shots in this working folder instead of the temp folder of the session")
	shotCmd.Flags().IntVar(&shotPad, "pad", 0, "pixels of padding around the target element")
	expectCmd.Flags().BoolVar(&expectNot, "not", false, "pass when the assertion does not hold")
	expectCmd.Flags().BoolVar(&expectIgnoreCase, "ignore-case", false, "ignore case in the text a text, contain-text, value, attr, accessible-name, url or title assertion compares")
	expectCmd.Flags().BoolVar(&expectUseInnerText, "use-inner-text", false, "text and contain-text read innerText instead of textContent")
	expectCmd.Flags().StringVar(&expectMessage, "message", "", "a line that heads the failure")
	expectCmd.Flags().StringArrayVar(&expectMask, "mask", nil, "a target painted over in #FF00FF before a screenshot is compared, repeatable")
	expectCmd.Flags().Float64Var(&expectThreshold, "threshold", 0.2, "how far a pixel's colour may differ before it counts, 0 to 1")
	expectCmd.Flags().IntVar(&expectMaxDiffPixels, "max-diff-pixels", 0, "how many pixels may differ")
	expectCmd.Flags().Float64Var(&expectMaxDiffRatio, "max-diff-ratio", 0, "the share of pixels that may differ, 0 to 1")
	expectCmd.Flags().StringVar(&expectAnimations, "animations", "", "disabled finishes finite css animations and transitions and cancels infinite ones before a screenshot")
	dialogCmd.Flags().BoolVar(&dialogDismiss, "dismiss", false, "cancel the dialog instead of accepting it")
	dialogCmd.Flags().BoolVar(&dialogAccept, "accept", false, "accept the dialog, the default; with no dialog open, answer the next one the page opens")
	uploadCmd.Flags().BoolVar(&uploadChooser, "chooser", false, "answer the next file chooser the page opens, or the one open now, instead of setting a file input")
	dialogCmd.Flags().StringVar(&dialogText, "text", "", "the text to answer a prompt with")
	testsListCmd.Flags().BoolVar(&testsTags, "tags", false, "list the data-nim tests tagged on the open page")
	testsListCmd.Flags().StringVar(&testsRoute, "route", "", "with --tags, open this route first")
	testsListCmd.Flags().BoolVar(&testsCheck, "check", false, "with --tags, resolve every step and flag the stale ones")
	testsListCmd.Flags().StringVar(&runFlags.Grep, "grep", "", "only tests whose title, name or file matches this regular expression")
	testsRunCmd.Flags().StringVar(&runFlags.Grep, "grep", "", "only tests whose title, name or file matches this regular expression")
	testsRunCmd.Flags().IntVar(&runFlags.Workers, "workers", 0, "how many private contexts of the browser run tests at once, half the cpus by default")
	testsRunCmd.Flags().IntVar(&runFlags.Retries, "retries", -1, "retry a failed test this many times, the file's retries by default, else 0")
	testsRunCmd.Flags().StringSliceVar(&runFlags.Reporter, "reporter", []string{"list"}, "list prints the results, junit writes junit.xml and json results.json under --output")
	testsRunCmd.Flags().StringVar(&runFlags.Output, "output", "", "where results, traces and videos go; by default a temp folder that the next run in this working folder writes over")
	testsRunCmd.Flags().StringVar(&runFlags.Trace, "trace", traceFail, "on: a screenshot after every step; failure: one at the failing step; off: no trace")
	testsRunCmd.Flags().BoolVar(&runFlags.Video, "video", false, "record each test to mp4 with the recorder")
	testsRunCmd.Flags().BoolVar(&runFlags.Headed, "headed", false, "when no browser runs yet, launch it with a window instead of headless")
	testsRunCmd.Flags().BoolVar(&runFlags.Update, "update-snapshots", false, "write the screenshot baselines instead of comparing")
	testsRunCmd.Flags().IntVar(&runFlags.Port, "port", 0, "run in the browser already listening on this remote port on loopback, as attach --port takes it: each worker in a private context of its own, closed when the run ends, and the browser never launched, quit or restarted")
	testsCmd.AddCommand(testsListCmd, testsRunCmd)

	for _, cmd := range []*cobra.Command{openCmd, closeCmd, statusCmd, goCmd, clickCmd, tapCmd, moveCmd, dragCmd, scrollCmd, typeCmd, fillCmd, checkCmd, uncheckCmd, pressCmd, keyboardCmd, mouseCmd, selectCmd, uploadCmd, focusCmd, blurCmd, dispatchCmd, waitCmd, expectCmd,
		spotlightCmd, zoomCmd, captionCmd, overlayCmd, lookCmd, shotCmd, inspectCmd, dialogCmd, runCmd} {
		cmd.GroupID = groupBrowser
		rootCmd.AddCommand(cmd)
	}
	rootCmd.AddCommand(serveCmd, testsCmd)
}
