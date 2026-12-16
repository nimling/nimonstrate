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
	Target  string `json:"target"`
	Button  string `json:"button,omitempty"`
	Count   int64  `json:"count,omitempty"`
	Timeout string `json:"timeout,omitempty"`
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
	Target  string `json:"target"`
	Value   string `json:"value"`
	Timeout string `json:"timeout,omitempty"`
}

type uploadRequest struct {
	Target  string   `json:"target"`
	Files   []string `json:"files"`
	Timeout string   `json:"timeout,omitempty"`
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
		button, err := mouseButton(request.Button)
		if err != nil {
			return nil, err
		}
		if request.Count <= 0 {
			request.Count = 1
		}
		s.step("click", request.Target, request.Button)
		mark := s.markPost()
		found, err := s.click(request.Target, button, request.Count, request.Timeout)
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
		s.step("select", request.Target, request.Value)
		return map[string]string{"selected": request.Value}, s.selectOption(request.Target, request.Value, request.Timeout)
	}
	ops["upload"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[uploadRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("upload", request.Target, strings.Join(request.Files, ","))
		return map[string][]string{"uploaded": request.Files}, s.upload(request.Target, request.Files, request.Timeout)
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
	clickButton   string
	clickDuration string
	scrollBy      float64
	typeDelay     string
	waitText      string
	waitURL       string
	waitIdle      bool
	waitGone      string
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
	lookFind      string
	shotClean     bool
	shotFile      string
	shotPad       int
	dialogDismiss bool
	dialogText    string
	testsRoute    string
	testsCheck    bool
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
	clickDouble bool
	clickRight  bool
)

var clickCmd = &cobra.Command{
	Use:     "click <target>",
	Short:   "Move the cursor to a target and click it, --double or --right",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := clickRequest{Target: args[0], Button: clickButton, Count: 1, Timeout: Setting("NIMON_TIMEOUT")}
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
	Short:   "Click a target and type the text one key at a time, or type into whatever has focus",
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

var selectCmd = &cobra.Command{
	Use:     "select <target> <value>",
	Short:   "Choose an option of a native select by value or by text",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("select", selectRequest{Target: args[0], Value: args[1], Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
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
		return remote("upload", uploadRequest{Target: args[0], Files: files, Timeout: Setting("NIMON_TIMEOUT")})(cmd, args)
	},
}

var waitCmd = &cobra.Command{
	Use:         "wait [target]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Wait for a target, --text, --url, --gone or --idle",
	GroupID:     groupBrowser,
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := waitRequest{Text: waitText, URL: waitURL, Idle: waitIdle, Gone: waitGone, Timeout: Setting("NIMON_TIMEOUT")}
		if len(args) == 1 {
			request.Target = args[0]
		}
		return remote("wait", request)(cmd, args)
	},
}

var expectNot bool

var expectCmd = &cobra.Command{
	Use:         "expect <target|page> [assertion]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Assert on a target or the page, retried until it holds or --timeout passes, non zero when it does not",
	Long: `Assert on a target or on the page, retried until it holds or --timeout passes. With no assertion, visible.

  visible | hidden | enabled | disabled | editable | checked | unchecked | focused
  text:<str>      the text contains it          exact:<str>   the text is it, whitespace collapsed
  value:<str>     the value of a field          attr:<name>[=<value>]   class:<name>   css:<property>=<value>
  count<op><n>    how many elements match, count>=3, count=0
  url:<str>       the page url contains it      title:<str>   the page title contains it
  js:<expr>       a page expression is truthy, such as js:"document.documentElement.scrollWidth <= innerWidth"
  screenshot:<name>   the target or the page looks like <store>/snapshots/<name>.png, written on the first run
  console:<str>   a console line or page error the page printed since the console was last cleared matches it, page only

A string in /slashes/ is a regular expression, /i ignores case. --not inverts any assertion.
A test run clears the console at the start of every test, so console:<str> reads only the lines of that test; outside a test, inspect clear empties it.`,
	Example: "  nimon expect 'role=heading[level=1]' text:Pages\n  nimon expect page title:Checkout\n  nimon expect 'css=li.row' count>=3\n  nimon expect --not 'text=Error' visible\n  nimon expect page 'console:/\\[Vue warn\\]|\\[intlify\\]/' --not",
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
		request := expectRequest{Target: args[0], Kind: kind, Arg: arg, Not: expectNot, Timeout: Setting("NIMON_TIMEOUT"), Update: SettingBool("NIMON_UPDATE_SNAPSHOTS")}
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
	root, err := storeRoot(false)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "snapshots", slugify(strings.TrimSuffix(name, ".png"))+".png"), nil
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
	Use:         "marks",
	Short:       "The clickable elements and a screenshot with each one numbered, for ref=<n> targets",
	Annotations: map[string]string{cli.AnnotationMCPImage: "path"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return look(cmd, true)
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
	Use:         "shot [target] [--file --pad --clean]",
	Short:       "A png screenshot: the whole page, or clipped to a target element when one is given",
	Annotations: map[string]string{cli.AnnotationMCPImage: "path"},
	GroupID:     groupBrowser,
	Args:        cobra.MaximumNArgs(1),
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
	lookCmd.PersistentFlags().StringVar(&lookFind, "find", "", "only the elements whose role, name or link holds every word of this, so finding one control costs a line, not the page")
	lookCmd.AddCommand(lookMarksCmd)
	clickCmd.Flags().StringVar(&clickButton, "button", "left", "left, right or middle")
	clickCmd.Flags().BoolVar(&clickDouble, "double", false, "double click")
	clickCmd.Flags().BoolVar(&clickRight, "right", false, "right click")
	goCmd.Flags().BoolVar(&goBack, "back", false, "go back one entry in the tab's history")
	goCmd.Flags().BoolVar(&goForward, "forward", false, "go forward one entry in the tab's history")
	goCmd.Flags().BoolVar(&goReload, "reload", false, "reload the page")
	shotCmd.Flags().BoolVar(&shotClean, "clean", false, "hide the overlay in the screenshot")
	shotCmd.Flags().StringVar(&shotFile, "file", "", "write the png to this path instead of <store>/<host>/shots")
	shotCmd.Flags().IntVar(&shotPad, "pad", 0, "pixels of padding around the target element")
	expectCmd.Flags().BoolVar(&expectNot, "not", false, "pass when the assertion does not hold")
	dialogCmd.Flags().BoolVar(&dialogDismiss, "dismiss", false, "cancel the dialog instead of accepting it")
	dialogCmd.Flags().StringVar(&dialogText, "text", "", "the text to answer a prompt with")
	testsListCmd.Flags().BoolVar(&testsTags, "tags", false, "list the data-nim tests tagged on the open page")
	testsListCmd.Flags().StringVar(&testsRoute, "route", "", "with --tags, open this route first")
	testsListCmd.Flags().BoolVar(&testsCheck, "check", false, "with --tags, resolve every step and flag the stale ones")
	testsListCmd.Flags().StringVar(&runFlags.Grep, "grep", "", "only tests whose title, name or file matches this regular expression")
	testsRunCmd.Flags().StringVar(&runFlags.Grep, "grep", "", "only tests whose title, name or file matches this regular expression")
	testsRunCmd.Flags().IntVar(&runFlags.Workers, "workers", 0, "how many private contexts of the browser run tests at once, half the cpus by default")
	testsRunCmd.Flags().IntVar(&runFlags.Retries, "retries", -1, "retry a failed test this many times, the file's retries by default, else 0")
	testsRunCmd.Flags().StringSliceVar(&runFlags.Reporter, "reporter", []string{"list"}, "list prints the results, junit writes junit.xml and json results.json under --output")
	testsRunCmd.Flags().StringVar(&runFlags.Output, "output", "", "where results and traces go, <store>/test-results by default")
	testsRunCmd.Flags().StringVar(&runFlags.Trace, "trace", traceFail, "on: a screenshot after every step; failure: one at the failing step; off: no trace")
	testsRunCmd.Flags().BoolVar(&runFlags.Video, "video", false, "record each test to mp4 with the recorder")
	testsRunCmd.Flags().BoolVar(&runFlags.Headed, "headed", false, "when no browser runs yet, launch it with a window instead of headless")
	testsRunCmd.Flags().BoolVar(&runFlags.Update, "update-snapshots", false, "write the screenshot baselines instead of comparing")
	testsRunCmd.Flags().IntVar(&runFlags.Port, "port", 0, "run in the browser already listening on this remote port on loopback, as attach --port takes it: each worker in a private context of its own, closed when the run ends, and the browser never launched, quit or restarted")
	testsCmd.AddCommand(testsListCmd, testsRunCmd)

	for _, cmd := range []*cobra.Command{openCmd, closeCmd, statusCmd, goCmd, clickCmd, moveCmd, dragCmd, scrollCmd, typeCmd, fillCmd, checkCmd, uncheckCmd, pressCmd, selectCmd, uploadCmd, waitCmd, expectCmd,
		focusCmd, zoomCmd, captionCmd, overlayCmd, lookCmd, shotCmd, inspectCmd, dialogCmd, runCmd} {
		cmd.GroupID = groupBrowser
		rootCmd.AddCommand(cmd)
	}
	rootCmd.AddCommand(serveCmd, testsCmd)
}
