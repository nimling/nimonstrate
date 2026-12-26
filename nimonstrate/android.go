package nimonstrate

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const (
	androidStateReady     = "device"
	androidSerialEnv      = "ANDROID_SERIAL"
	androidKind           = "android"
	androidRecordRemote   = "/data/local/tmp/nimon-record"
	androidRecordState    = "running.json"
	androidRecordLimit    = 180
	androidTypeCeiling    = 1000
	androidRepeatCeiling  = 100
	androidSwipeDefault   = 300 * time.Millisecond
	androidHoldCeiling    = 30 * time.Second
	androidFollowCeiling  = 30 * time.Minute
	androidLogcatDefault  = 200
	androidAdbInstallHint = "brew install android-platform-tools"
)

type androidDevice struct {
	Serial  string `json:"serial"`
	State   string `json:"state"`
	Model   string `json:"model,omitempty"`
	Product string `json:"product,omitempty"`
}

type androidElement struct {
	Class     string           `json:"class"`
	ID        string           `json:"id,omitempty"`
	Text      string           `json:"text,omitempty"`
	Desc      string           `json:"desc,omitempty"`
	Package   string           `json:"package,omitempty"`
	Frame     box              `json:"frame"`
	Enabled   bool             `json:"enabled"`
	Focused   bool             `json:"focused"`
	Clickable bool             `json:"clickable"`
	Selected  bool             `json:"selected,omitempty"`
	Checked   bool             `json:"checked,omitempty"`
	Children  []androidElement `json:"children,omitempty"`
}

type androidNode struct {
	Class     string        `xml:"class,attr"`
	ID        string        `xml:"resource-id,attr"`
	Text      string        `xml:"text,attr"`
	Desc      string        `xml:"content-desc,attr"`
	Package   string        `xml:"package,attr"`
	Bounds    string        `xml:"bounds,attr"`
	Enabled   bool          `xml:"enabled,attr"`
	Focused   bool          `xml:"focused,attr"`
	Clickable bool          `xml:"clickable,attr"`
	Selected  bool          `xml:"selected,attr"`
	Checked   bool          `xml:"checked,attr"`
	Children  []androidNode `xml:"node"`
}

type androidTapped struct {
	Element string  `json:"element"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	HeldMS  int64   `json:"held_ms,omitempty"`
}

type androidShot struct {
	Box   string  `json:"box"`
	Path  string  `json:"path"`
	Scale float64 `json:"scale"`
}

type androidActivity struct {
	Package  string `json:"package"`
	Activity string `json:"activity"`
}

type androidRecording struct {
	Serial  string    `json:"serial"`
	Name    string    `json:"name"`
	Dir     string    `json:"dir"`
	Started time.Time `json:"started"`
}

type androidRecordStatus struct {
	Recording bool    `json:"recording"`
	Serial    string  `json:"serial"`
	Name      string  `json:"name,omitempty"`
	Dir       string  `json:"dir,omitempty"`
	Parts     int     `json:"parts,omitempty"`
	Duration  float64 `json:"duration,omitempty"`
}

type androidVideo struct {
	Dir      string  `json:"dir"`
	MP4      string  `json:"mp4,omitempty"`
	GIF      string  `json:"gif,omitempty"`
	Parts    int     `json:"parts"`
	Duration float64 `json:"duration"`
}

var (
	androidSerial    string
	androidOut       string
	androidRegion    string
	androidMaxSide   int
	androidDepth     int
	androidHold      time.Duration
	androidDuration  time.Duration
	androidLong      bool
	androidRepeat    int
	androidGrep      string
	androidLines     int
	androidFollow    time.Duration
	androidDowngrade bool
	androidGrant     bool
	androidSize      string
	androidBitRate   int
)

var (
	androidPackagePattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)+$`)
	androidActivityPattern  = regexp.MustCompile(`^\.?[A-Za-z0-9_$]+(\.[A-Za-z0-9_$]+)*$`)
	androidBoundsPattern    = regexp.MustCompile(`^\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]$`)
	androidResumedPattern   = regexp.MustCompile(`(?:topResumedActivity=|mResumedActivity: )ActivityRecord\{\S+ u\d+ ([^\s/]+)/([^\s}]+)`)
	androidSizePattern      = regexp.MustCompile(`^\d+x\d+$`)
	androidKeycodePattern   = regexp.MustCompile(`^(KEYCODE_[A-Z0-9_]+|\d+)$`)
	androidComponentPattern = regexp.MustCompile(`^[A-Za-z0-9_.]+/[A-Za-z0-9_.$]+$`)
	androidSpecPattern      = regexp.MustCompile(`^(\*|[^\s*:-][^\s:]*)(:[VDIWEFSvdiwefs*])?$`)
	pngMagic                = []byte("\x89PNG\r\n\x1a\n")
)

var androidKeys = map[string]string{
	"up": "DPAD_UP", "down": "DPAD_DOWN", "left": "DPAD_LEFT", "right": "DPAD_RIGHT", "center": "DPAD_CENTER", "ok": "DPAD_CENTER",
	"back": "BACK", "home": "HOME", "menu": "MENU", "recents": "APP_SWITCH", "power": "POWER", "wakeup": "WAKEUP", "sleep": "SLEEP",
	"settings": "SETTINGS", "search": "SEARCH", "guide": "GUIDE", "info": "INFO", "channel_up": "CHANNEL_UP", "channel_down": "CHANNEL_DOWN",
	"play_pause": "MEDIA_PLAY_PAUSE", "play": "MEDIA_PLAY", "pause": "MEDIA_PAUSE", "stop": "MEDIA_STOP",
	"next": "MEDIA_NEXT", "previous": "MEDIA_PREVIOUS", "rewind": "MEDIA_REWIND", "fast_forward": "MEDIA_FAST_FORWARD",
	"volume_up": "VOLUME_UP", "volume_down": "VOLUME_DOWN", "mute": "VOLUME_MUTE",
	"enter": "ENTER", "tab": "TAB", "space": "SPACE", "escape": "ESCAPE", "backspace": "DEL", "delete": "FORWARD_DEL",
	"page_up": "PAGE_UP", "page_down": "PAGE_DOWN",
	"button_a": "BUTTON_A", "button_b": "BUTTON_B", "button_x": "BUTTON_X", "button_y": "BUTTON_Y",
	"button_l1": "BUTTON_L1", "button_r1": "BUTTON_R1", "button_l2": "BUTTON_L2", "button_r2": "BUTTON_R2",
	"button_thumbl": "BUTTON_THUMBL", "button_thumbr": "BUTTON_THUMBR",
	"button_start": "BUTTON_START", "button_select": "BUTTON_SELECT", "button_mode": "BUTTON_MODE",
}

func adbPath() (string, error) {
	path, err := exec.LookPath("adb")
	if err != nil {
		return "", cli.Refused("adb is not on PATH", androidAdbInstallHint)
	}
	return path, nil
}

func adbRun(stdin io.Reader, args ...string) ([]byte, error) {
	adb, err := adbPath()
	if err != nil {
		return nil, err
	}
	trace("adb %s", strings.Join(args, " "))
	var stdout, stderr bytes.Buffer
	command := exec.Command(adb, args...)
	command.Stdin, command.Stdout, command.Stderr = stdin, &stdout, &stderr
	if err := command.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		return stdout.Bytes(), &cli.Error{Code: cli.ExitFailure, Message: "adb " + strings.Join(args, " ") + " failed: " + detail, Cause: err}
	}
	return stdout.Bytes(), nil
}

func androidDevices() ([]androidDevice, error) {
	out, err := adbRun(nil, "devices", "-l")
	if err != nil {
		return nil, err
	}
	listed := []androidDevice{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		device := androidDevice{Serial: fields[0], State: fields[1]}
		for _, field := range fields[2:] {
			key, value, _ := strings.Cut(field, ":")
			switch key {
			case "model":
				device.Model = value
			case "product":
				device.Product = value
			}
		}
		listed = append(listed, device)
	}
	return listed, nil
}

func androidPick() (string, error) {
	wanted := orDefault(androidSerial, os.Getenv(androidSerialEnv))
	listed, err := androidDevices()
	if err != nil {
		return "", err
	}
	ready := []string{}
	for _, device := range listed {
		if wanted != "" && device.Serial == wanted {
			if device.State != androidStateReady {
				return "", cli.Refused(wanted+" is "+device.State+", not ready", "accept the debugging prompt on the device, or reconnect it")
			}
			return wanted, nil
		}
		if device.State == androidStateReady {
			ready = append(ready, device.Serial)
		}
	}
	switch {
	case wanted != "":
		return "", cli.Refused("no device "+wanted, "nimon android devices lists them, nimon android connect <host:port> adds one over TCP")
	case len(ready) == 0:
		return "", cli.Refused("no Android device is ready", "nimon android connect <host:port>, or plug one in with USB debugging on")
	case len(ready) > 1:
		return "", cli.Rejected("several devices are ready: "+strings.Join(ready, ", "), "pick one with --serial or "+androidSerialEnv)
	}
	return ready[0], nil
}

func adbDevice(serial string, args ...string) ([]byte, error) {
	return adbRun(nil, append([]string{"-s", serial}, args...)...)
}

func androidShell(serial string, script string) (string, error) {
	out, err := adbDevice(serial, "shell", script)
	return string(out), err
}

func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

func androidCapture(serial string) ([]byte, error) {
	out, err := adbDevice(serial, "exec-out", "screencap", "-p")
	if err != nil {
		return nil, err
	}
	at := bytes.Index(out, pngMagic)
	if at < 0 {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "screencap on " + serial + " returned no png: " + clip(string(out))}
	}
	return out[at:], nil
}

func androidElementOf(node androidNode) androidElement {
	element := androidElement{Class: node.Class, ID: node.ID, Text: node.Text, Desc: node.Desc, Package: node.Package, Enabled: node.Enabled, Focused: node.Focused, Clickable: node.Clickable, Selected: node.Selected, Checked: node.Checked}
	if found := androidBoundsPattern.FindStringSubmatch(node.Bounds); found != nil {
		var sides [4]float64
		for index := range sides {
			sides[index], _ = strconv.ParseFloat(found[index+1], 64)
		}
		element.Frame = box{X: sides[0], Y: sides[1], W: sides[2] - sides[0], H: sides[3] - sides[1]}
	}
	for _, child := range node.Children {
		element.Children = append(element.Children, androidElementOf(child))
	}
	return element
}

func androidParseTree(raw []byte) (androidElement, error) {
	var hierarchy struct {
		Nodes []androidNode `xml:"node"`
	}
	at := bytes.IndexByte(raw, '<')
	if at < 0 || xml.Unmarshal(raw[at:], &hierarchy) != nil || len(hierarchy.Nodes) == 0 {
		return androidElement{}, &cli.Error{Code: cli.ExitFailure, Message: "uiautomator returned no tree: " + clip(string(raw))}
	}
	if len(hierarchy.Nodes) == 1 {
		return androidElementOf(hierarchy.Nodes[0]), nil
	}
	root := androidElement{Class: "hierarchy", Enabled: true}
	for _, node := range hierarchy.Nodes {
		root.Children = append(root.Children, androidElementOf(node))
	}
	return root, nil
}

func androidTree(serial string) (androidElement, error) {
	out, err := androidShell(serial, "f=/data/local/tmp/nimon-ui-$$.xml; uiautomator dump $f >&2 && cat $f; code=$?; rm -f $f; exit $code")
	if err != nil {
		return androidElement{}, err
	}
	if strings.TrimSpace(out) == "" {
		return androidElement{}, cli.Refused("uiautomator could not dump the screen of "+serial+", a screen that never goes idle such as a playing video or a game has no tree", "nimon android shot shows it, nimon android tap @x,y taps a point")
	}
	return androidParseTree([]byte(out))
}

func (e androidElement) class() string {
	return e.Class[strings.LastIndex(e.Class, ".")+1:]
}

func (e androidElement) shortID() string {
	if _, short, found := strings.Cut(e.ID, ":id/"); found {
		return short
	}
	return e.ID
}

func (e androidElement) label() string {
	for _, name := range []string{e.Text, e.Desc} {
		if name != "" {
			return e.class() + " " + strconv.Quote(clip(name))
		}
	}
	if e.ID != "" {
		return e.class() + " #" + e.shortID()
	}
	return e.class()
}

func (e androidElement) walk(visit func(element androidElement)) {
	visit(e)
	for _, child := range e.Children {
		child.walk(visit)
	}
}

func androidFind(root androidElement, target string) (androidElement, bool) {
	wanted := strings.ToLower(target)
	matchers := []func(element androidElement) bool{
		func(element androidElement) bool {
			return element.ID != "" && (element.ID == target || element.shortID() == target)
		},
		func(element androidElement) bool {
			return strings.EqualFold(element.Text, target) || strings.EqualFold(element.Desc, target)
		},
	}
	if class, name, typed := strings.Cut(target, ":"); typed {
		named := func(element androidElement) bool {
			return strings.EqualFold(element.class(), class)
		}
		matchers = append(matchers,
			func(element androidElement) bool {
				return named(element) && (strings.EqualFold(element.Text, name) || strings.EqualFold(element.Desc, name) || element.shortID() == name)
			},
			func(element androidElement) bool {
				part := strings.ToLower(name)
				return named(element) && (strings.Contains(strings.ToLower(element.Text), part) || strings.Contains(strings.ToLower(element.Desc), part))
			})
	}
	matchers = append(matchers, func(element androidElement) bool {
		return strings.Contains(strings.ToLower(element.Text), wanted) || strings.Contains(strings.ToLower(element.Desc), wanted)
	})
	for _, matches := range matchers {
		var found *androidElement
		root.walk(func(element androidElement) {
			if found == nil && element.Frame.W > 0 && element.Frame.H > 0 && matches(element) {
				found = &element
			}
		})
		if found != nil {
			return *found, true
		}
	}
	return androidElement{}, false
}

func androidResolve(serial string, target string) (androidElement, error) {
	limit, err := patience(Setting("NIMON_TIMEOUT"))
	if err != nil {
		return androidElement{}, err
	}
	deadline := time.Now().Add(limit)
	for {
		root, err := androidTree(serial)
		if err != nil {
			return androidElement{}, err
		}
		if element, found := androidFind(root, target); found {
			return element, nil
		}
		if time.Now().After(deadline) {
			return androidElement{}, cli.Refused("nothing on the screen of "+serial+" matches "+target, "nimon android tree prints the ids and texts")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func androidOutline(out *strings.Builder, element androidElement, depth int, limit int) {
	line := strings.Repeat("  ", depth) + element.class()
	if element.ID != "" {
		line += " #" + element.shortID()
	}
	if element.Text != "" {
		line += " " + strconv.Quote(clip(element.Text))
	}
	if element.Desc != "" {
		line += " = " + strconv.Quote(clip(element.Desc))
	}
	line += " " + ftoa(element.Frame.X) + "," + ftoa(element.Frame.Y) + " " + ftoa(element.Frame.W) + "x" + ftoa(element.Frame.H)
	line += boolText(element.Clickable, " clickable", "") + boolText(element.Enabled, "", " disabled") + boolText(element.Focused, " focused", "") + boolText(element.Selected, " selected", "") + boolText(element.Checked, " checked", "")
	out.WriteString(line + "\n")
	if limit > 0 && depth+1 >= limit {
		return
	}
	for _, child := range element.Children {
		androidOutline(out, child, depth+1, limit)
	}
}

func androidPruned(element androidElement, depth int) androidElement {
	if depth <= 1 {
		element.Children = nil
		return element
	}
	children := make([]androidElement, 0, len(element.Children))
	for _, child := range element.Children {
		children = append(children, androidPruned(child, depth-1))
	}
	element.Children = children
	return element
}

func androidPoint(text string) (float64, float64, error) {
	x, y, ok := parsePoint("@" + strings.TrimPrefix(text, "@"))
	if !ok || x < 0 || y < 0 {
		return 0, 0, cli.Rejected("a point is x,y in pixels of the screen, got "+text, "")
	}
	return x, y, nil
}

func androidPixel(value float64) string {
	return strconv.Itoa(int(math.Round(value)))
}

func androidSwipe(serial string, fromX, fromY, toX, toY float64, over time.Duration) error {
	_, err := androidShell(serial, strings.Join([]string{"input", "swipe", androidPixel(fromX), androidPixel(fromY), androidPixel(toX), androidPixel(toY), strconv.FormatInt(over.Milliseconds(), 10)}, " "))
	return err
}

func androidKey(name string) (string, string, error) {
	lower := strings.ToLower(strings.TrimSpace(name))
	code, found := androidKeys[lower]
	switch {
	case found:
		code = "KEYCODE_" + code
	case len(lower) == 1 && (lower >= "a" && lower <= "z" || lower >= "0" && lower <= "9"):
		code = "KEYCODE_" + strings.ToUpper(lower)
	case androidKeycodePattern.MatchString(name):
		code = name
	default:
		return "", "", cli.Rejected("no key named "+name, "up, down, left, right, center, back, home, menu, play_pause, button_a, or any KEYCODE_ name or number")
	}
	switch {
	case strings.HasPrefix(code, "KEYCODE_BUTTON_"):
		return "gamepad", code, nil
	case strings.HasPrefix(code, "KEYCODE_DPAD_"):
		return "dpad", code, nil
	}
	return "keyboard", code, nil
}

func androidTypeScript(text string) (string, error) {
	if text == "" || len(text) > androidTypeCeiling {
		return "", cli.Rejected("a text is 1 to "+strconv.Itoa(androidTypeCeiling)+" characters", "")
	}
	for _, character := range text {
		if character < ' ' || character > '~' {
			return "", cli.Rejected("adb input types printable ASCII only, got "+strconv.QuoteRune(character), "nimon android press enter presses Enter")
		}
	}
	parts := strings.Split(text, "%s")
	commands := make([]string, 0, len(parts))
	for index, part := range parts {
		if index > 0 {
			part = "s" + part
		}
		if index < len(parts)-1 {
			part += "%"
		}
		commands = append(commands, "input text "+shellQuote(strings.ReplaceAll(part, " ", "%s")))
	}
	return strings.Join(commands, " && "), nil
}

func androidCheckPackage(name string) error {
	if !androidPackagePattern.MatchString(name) {
		return cli.Rejected("a package looks like com.example.app, got "+name, "")
	}
	return nil
}

func androidComponent(serial string, name string) (string, error) {
	if app, activity, found := strings.Cut(name, "/"); found {
		if err := androidCheckPackage(app); err != nil {
			return "", err
		}
		if !androidActivityPattern.MatchString(activity) {
			return "", cli.Rejected("an activity looks like .MainActivity, got "+activity, "")
		}
		return name, nil
	}
	if err := androidCheckPackage(name); err != nil {
		return "", err
	}
	for _, category := range []string{"android.intent.category.LEANBACK_LAUNCHER", "android.intent.category.LAUNCHER"} {
		out, err := androidShell(serial, "cmd package resolve-activity --brief -a android.intent.action.MAIN -c "+category+" "+name)
		if err != nil {
			return "", err
		}
		lines := strings.Fields(out)
		if len(lines) > 0 && androidComponentPattern.MatchString(lines[len(lines)-1]) {
			return lines[len(lines)-1], nil
		}
	}
	return "", cli.Refused(name+" has no launcher activity on "+serial+", or is not installed", "name it as "+name+"/.Activity")
}

func androidForeground(serial string) (androidActivity, error) {
	out, err := androidShell(serial, "dumpsys activity activities")
	if err != nil {
		return androidActivity{}, err
	}
	found := androidResumedPattern.FindStringSubmatch(out)
	if found == nil {
		return androidActivity{}, cli.Refused("no activity is in the foreground of "+serial, "")
	}
	return androidActivity{Package: found[1], Activity: found[2]}, nil
}

func androidStream(ctx context.Context, out io.Writer, keep *regexp.Regexp, serial string, args []string) error {
	adb, err := adbPath()
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, adb, append([]string{"-s", serial}, args...)...)
	piped, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(piped)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		if line := scanner.Text(); keep == nil || keep.MatchString(line) {
			if _, err := io.WriteString(out, line+"\n"); err != nil {
				return err
			}
		}
	}
	err = command.Wait()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil
	}
	if err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "adb logcat failed: " + strings.TrimSpace(stderr.String()), Cause: err}
	}
	return scanner.Err()
}

func androidStateDir(serial string) string {
	return filepath.Join(tempRoot(), androidKind, slugify(serial))
}

func androidRunning(serial string) (androidRecording, bool) {
	var running androidRecording
	raw, err := os.ReadFile(filepath.Join(androidStateDir(serial), androidRecordState))
	if err != nil || json.Unmarshal(raw, &running) != nil {
		return androidRecording{}, false
	}
	return running, true
}

func androidRecordScript() string {
	options := "--time-limit " + strconv.Itoa(androidRecordLimit)
	if androidSize != "" {
		options += " --size " + androidSize
	}
	if androidBitRate > 0 {
		options += " --bit-rate " + strconv.Itoa(androidBitRate)
	}
	return `cd ` + androidRecordRemote + ` || exit 1
i=1000
while [ -f running ]; do
  i=$((i+1))
  screenrecord ` + options + ` part-$i.mp4 >>log 2>&1 &
  echo $! > pid
  wait $! || break
done
touch done
`
}

func androidRecordStart(serial string, name string) (androidRecordStatus, error) {
	if running, found := androidRunning(serial); found {
		return androidRecordStatus{}, cli.Refused("a recording named "+running.Name+" runs on "+serial+", stop it first", "nimon android record stop")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return androidRecordStatus{}, cli.Refused("ffmpeg is not on PATH", "nimon tools install ffmpeg")
	}
	dir := androidRecordRemote
	out, err := androidShell(serial, "if [ -f "+dir+"/running ] && kill -0 $(cat "+dir+"/pid) 2>/dev/null; then echo busy; else rm -rf "+dir+" && mkdir -p "+dir+" && touch "+dir+"/running; fi")
	if err != nil {
		return androidRecordStatus{}, err
	}
	if strings.TrimSpace(out) == "busy" {
		return androidRecordStatus{}, cli.Refused("another nimon is recording "+serial, "nimon android record stop on the machine that started it")
	}
	if _, err := adbRun(strings.NewReader(androidRecordScript()), "-s", serial, "shell", "cat > "+dir+"/run.sh"); err != nil {
		return androidRecordStatus{}, err
	}
	out, err = androidShell(serial, "cd "+dir+" && (setsid sh run.sh </dev/null >/dev/null 2>&1 &) ; sleep 1; if kill -0 $(cat pid) 2>/dev/null; then echo started; else cat log; fi")
	if err != nil {
		return androidRecordStatus{}, err
	}
	if strings.TrimSpace(out) != "started" {
		_, _ = androidShell(serial, "rm -rf "+dir)
		return androidRecordStatus{}, &cli.Error{Code: cli.ExitFailure, Message: "screenrecord did not start on " + serial + ": " + strings.TrimSpace(out)}
	}
	started := time.Now()
	local := recordingDir(androidStateDir(serial), started, name)
	if err := os.MkdirAll(local, 0o755); err != nil {
		return androidRecordStatus{}, err
	}
	running := androidRecording{Serial: serial, Name: name, Dir: local, Started: started}
	if err := writeJSON(filepath.Join(androidStateDir(serial), androidRecordState), running); err != nil {
		return androidRecordStatus{}, err
	}
	return androidRecordStatus{Recording: true, Serial: serial, Name: name, Dir: local}, nil
}

func androidRecordPull(serial string, running androidRecording) ([]string, error) {
	dir := androidRecordRemote
	stop := "cd " + dir + " || exit 1; rm -f running; last=; n=0; while [ ! -f done ] && [ $n -lt 100 ]; do p=$(cat pid); if [ \"$p\" != \"$last\" ]; then kill -INT $p 2>/dev/null; last=$p; fi; sleep 0.2; n=$((n+1)); done; ls part-*.mp4 2>/dev/null; true"
	out, err := androidShell(serial, stop)
	if err != nil {
		return nil, err
	}
	var parts []string
	for _, name := range strings.Fields(out) {
		local := filepath.Join(running.Dir, filepath.Base(name))
		if _, err := adbDevice(serial, "pull", dir+"/"+name, local); err != nil {
			return nil, err
		}
		if _, _, _, err := probeVideo(local); err == nil {
			parts = append(parts, local)
		} else {
			trace("%s holds no video and is left out", name)
		}
	}
	if _, err := androidShell(serial, "rm -rf "+dir); err != nil {
		return nil, err
	}
	return parts, nil
}

func androidJoin(dir string, name string, parts []string) (string, error) {
	var list strings.Builder
	for index, part := range parts {
		list.WriteString("file " + shellQuote(part) + "\n")
		if index < len(parts)-1 {
			list.WriteString("duration " + strconv.Itoa(androidRecordLimit) + "\n")
		}
	}
	listFile := filepath.Join(dir, "parts.txt")
	if err := os.WriteFile(listFile, []byte(list.String()), 0o644); err != nil {
		return "", err
	}
	mp4 := filepath.Join(dir, name+".mp4")
	out, err := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-f", "concat", "-safe", "0", "-i", listFile, "-c", "copy", "-movflags", "+faststart", mp4).CombinedOutput()
	if err != nil {
		return "", &cli.Error{Code: cli.ExitFailure, Message: "ffmpeg did not join the parts under " + dir + ": " + strings.TrimSpace(string(out)), Cause: err}
	}
	for _, file := range append(parts, listFile) {
		_ = os.Remove(file)
	}
	return mp4, nil
}

func androidCompose(dir string, name string, mp4 string, parts int, wantMP4 bool, wantGIF bool) (androidVideo, error) {
	_, _, duration, err := probeVideo(mp4)
	if err != nil {
		return androidVideo{}, err
	}
	video := androidVideo{Dir: dir, MP4: mp4, Parts: parts, Duration: round2(duration)}
	if wantGIF {
		if video.GIF, err = renderGIF(dir, name, mp4); err != nil {
			return androidVideo{}, err
		}
		if !wantMP4 {
			video.MP4 = ""
		}
	}
	return video, nil
}

func androidRecordStop(serial string) (androidVideo, error) {
	running, found := androidRunning(serial)
	if !found {
		return androidVideo{}, cli.Refused("no recording runs on "+serial, "nimon android record start")
	}
	parts, err := androidRecordPull(serial, running)
	if err != nil {
		return androidVideo{}, err
	}
	if err := os.Remove(filepath.Join(androidStateDir(serial), androidRecordState)); err != nil {
		return androidVideo{}, err
	}
	if len(parts) == 0 {
		return androidVideo{}, &cli.Error{Code: cli.ExitFailure, Message: "screenrecord on " + serial + " wrote no video, a screen that did not change records no frames"}
	}
	mp4, err := androidJoin(running.Dir, running.Name, parts)
	if err != nil {
		return androidVideo{}, err
	}
	wantMP4, wantGIF := formatsWanted()
	return androidCompose(running.Dir, running.Name, mp4, len(parts), wantMP4, wantGIF)
}

func androidRecordingDir(id string) (string, error) {
	if filepath.IsAbs(id) {
		return id, nil
	}
	for _, pattern := range []string{filepath.Join(tempRoot(), androidKind, "*", id), filepath.Join(storeRoot(), androidKind+"-*", cacheRecordings, id)} {
		if found, _ := filepath.Glob(pattern); len(found) > 0 {
			return found[0], nil
		}
	}
	return "", cli.Refused("no Android recording "+id, "nimon android record stop prints its folder")
}

func androidExport(id string) (androidVideo, error) {
	dir, err := androidRecordingDir(id)
	if err != nil {
		return androidVideo{}, err
	}
	found, _ := filepath.Glob(filepath.Join(dir, "*.mp4"))
	if len(found) != 1 {
		return androidVideo{}, cli.Refused(dir+" holds no finished recording", "nimon android record stop")
	}
	if inside(filepath.Join(tempRoot(), androidKind), dir) {
		root, err := keepStore()
		if err != nil {
			return androidVideo{}, err
		}
		kept := filepath.Join(root, androidKind+"-"+filepath.Base(filepath.Dir(dir)), cacheRecordings, filepath.Base(dir))
		if err := moveTree(dir, kept); err != nil {
			return androidVideo{}, err
		}
		dir = kept
	}
	mp4 := filepath.Join(dir, filepath.Base(found[0]))
	format := strings.ToLower(exportFormat)
	return androidCompose(dir, strings.TrimSuffix(filepath.Base(mp4), ".mp4"), mp4, 1, format == "" || strings.Contains(format, "mp4"), strings.Contains(format, "gif"))
}

var androidCmd = &cobra.Command{
	Use:     "android",
	Short:   "Drive an Android device or emulator over adb: screenshot, screen recording, remote, gamepad and touch input, the UI tree, apps and logcat",
	GroupID: groupProject,
}

var androidDevicesCmd = &cobra.Command{
	Use:         "devices",
	Short:       "List the Android devices adb knows, with serial or host:port, state, model and product",
	Example:     "  nimon android devices",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		listed, err := androidDevices()
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), listed)
	},
}

var androidConnectCmd = &cobra.Command{
	Use:     "connect <host:port>",
	Short:   "Connect adb to an Android device over TCP, so --serial host:port reaches it",
	Example: "  nimon android connect 192.168.1.20:5555",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := adbRun(nil, "connect", args[0])
		if err != nil {
			return err
		}
		answer := strings.TrimSpace(string(out))
		if !strings.HasPrefix(answer, "connected to") && !strings.HasPrefix(answer, "already connected to") {
			return cli.Refused(answer, "switch network debugging on on the device and accept its prompt")
		}
		return desktopDone(cmd, map[string]any{"serial": args[0], "connected": true}, answer)
	},
}

var androidShotCmd = &cobra.Command{
	Use:         "shot [--out file] [--region x,y,w,h] [--max-side px]",
	Short:       "A png of the screen of an Android device; the reply's scale is png pixels per screen pixel, so a point of the picture divided by it is a point to tap",
	Example:     "  nimon android shot --out tv.png\n  nimon android shot --serial 192.168.1.20:5555 --max-side 1280",
	Annotations: map[string]string{"mcp": "read", cli.AnnotationMCPImage: "path"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var region box
		if androidRegion != "" {
			var err error
			if region, err = parseRect(androidRegion); err != nil {
				return err
			}
		}
		if androidMaxSide < 0 {
			return cli.Rejected("--max-side is a number of pixels, got "+strconv.Itoa(androidMaxSide), "")
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		file := picturePath(androidOut)
		if androidOut == "" {
			dir, err := storePath(androidKind+"://"+slugify(serial), "shots")
			if err != nil {
				return err
			}
			file = filepath.Join(dir, "screen-"+time.Now().Format("150405.000")+".png")
		}
		raw, err := androidCapture(serial)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, raw, 0o644); err != nil {
			return err
		}
		img, err := pictureRead(file)
		if err != nil {
			return err
		}
		scale := 1.0
		if androidRegion != "" {
			if img, err = pictureCrop(img, region, 1); err != nil {
				return err
			}
		}
		if androidMaxSide > 0 {
			full := img.Bounds().Dx()
			img = pictureShrink(img, androidMaxSide)
			scale = float64(img.Bounds().Dx()) / float64(full)
		}
		if androidRegion != "" || androidMaxSide > 0 {
			if err := pictureWrite(file, img); err != nil {
				return err
			}
		}
		reply := androidShot{Box: strconv.Itoa(img.Bounds().Dx()) + "x" + strconv.Itoa(img.Bounds().Dy()), Path: file, Scale: round2(scale)}
		return desktopDone(cmd, reply, file)
	},
}

var androidTreeCmd = &cobra.Command{
	Use:         "tree [--depth n]",
	Short:       "The UI tree of the screen of an Android device from uiautomator: class, resource id, text, content description, frame, clickable, enabled and focused per element",
	Example:     "  nimon android tree --depth 6",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		serial, err := androidPick()
		if err != nil {
			return err
		}
		root, err := androidTree(serial)
		if err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			if androidDepth > 0 {
				root = androidPruned(root, androidDepth)
			}
			return printValue(cmd.OutOrStdout(), root)
		}
		var out strings.Builder
		androidOutline(&out, root, 0, androidDepth)
		cmd.Print(out.String())
		return nil
	},
}

var androidTapCmd = &cobra.Command{
	Use:         "tap <target|@x,y> [--hold duration]",
	Short:       "Tap on an Android device: a resource id, a text, a content description or a class:name of the UI tree, or @x,y a point in screen pixels; --hold makes it a long press",
	Example:     "  nimon android tap \"Settings\"\n  nimon android tap @960,540 --hold 1s",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if androidHold < 0 || androidHold > androidHoldCeiling {
			return cli.Rejected("--hold is a duration up to "+androidHoldCeiling.String()+", got "+androidHold.String(), "")
		}
		tapped := androidTapped{Element: args[0], HeldMS: androidHold.Milliseconds()}
		atPoint := strings.HasPrefix(args[0], "@")
		if atPoint {
			var err error
			if tapped.X, tapped.Y, err = androidPoint(args[0]); err != nil {
				return err
			}
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		if !atPoint {
			element, err := androidResolve(serial, args[0])
			if err != nil {
				return err
			}
			tapped.Element = element.label()
			tapped.X, tapped.Y = element.Frame.X+element.Frame.W/2, element.Frame.Y+element.Frame.H/2
		}
		if androidHold > 0 {
			err = androidSwipe(serial, tapped.X, tapped.Y, tapped.X, tapped.Y, androidHold)
		} else {
			_, err = androidShell(serial, "input tap "+androidPixel(tapped.X)+" "+androidPixel(tapped.Y))
		}
		if err != nil {
			return err
		}
		return desktopDone(cmd, tapped, tapped.Element+" tapped at "+ftoa(tapped.X)+","+ftoa(tapped.Y))
	},
}

var androidSwipeCmd = &cobra.Command{
	Use:         "swipe <from x,y> <to x,y> [--duration d]",
	Short:       "Swipe between two points of an Android screen in pixels, over --duration",
	Example:     "  nimon android swipe 960,900 960,200 --duration 500ms",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if androidDuration <= 0 || androidDuration > androidHoldCeiling {
			return cli.Rejected("--duration is a positive duration up to "+androidHoldCeiling.String()+", got "+androidDuration.String(), "")
		}
		fromX, fromY, err := androidPoint(args[0])
		if err != nil {
			return err
		}
		toX, toY, err := androidPoint(args[1])
		if err != nil {
			return err
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		if err := androidSwipe(serial, fromX, fromY, toX, toY, androidDuration); err != nil {
			return err
		}
		return desktopDone(cmd, map[string]any{"from": args[0], "to": args[1], "duration_ms": androidDuration.Milliseconds()}, "swiped "+args[0]+" to "+args[1])
	},
}

var androidPressCmd = &cobra.Command{
	Use:         "press <key>... [--long] [--repeat n]",
	Short:       "Press keys on an Android device in order: TV remote up, down, left, right, center, back, home, menu, media keys such as play_pause, gamepad button_a to button_mode, a letter, a digit or any KEYCODE_ name",
	Example:     "  nimon android press down down center\n  nimon android press button_a\n  nimon android press center --long",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if androidRepeat < 1 || androidRepeat > androidRepeatCeiling {
			return cli.Rejected("--repeat is 1 to "+strconv.Itoa(androidRepeatCeiling)+", got "+strconv.Itoa(androidRepeat), "")
		}
		commands := []string{}
		for _, name := range args {
			source, code, err := androidKey(name)
			if err != nil {
				return err
			}
			line := "input " + source + " keyevent "
			if androidLong {
				line += "--longpress "
			}
			commands = append(commands, line+code)
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		script := strings.Join(commands, " && ")
		for range androidRepeat {
			if _, err := androidShell(serial, script); err != nil {
				return err
			}
		}
		return desktopDone(cmd, map[string]any{"pressed": args, "long": androidLong, "times": androidRepeat}, "pressed "+strings.Join(args, " "))
	},
}

var androidTypeCmd = &cobra.Command{
	Use:         "type <text>",
	Short:       "Type printable ASCII text into the focused field of an Android device",
	Example:     "  nimon android type \"hello world\"",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		script, err := androidTypeScript(args[0])
		if err != nil {
			return err
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		if _, err := androidShell(serial, script); err != nil {
			return err
		}
		return desktopDone(cmd, map[string]any{"typed": len(args[0])}, "typed "+strconv.Itoa(len(args[0]))+" characters")
	},
}

var androidLaunchCmd = &cobra.Command{
	Use:         "launch <package[/activity]>",
	Short:       "Launch an app on an Android device by its package, its TV or phone launcher activity, or a named activity",
	Example:     "  nimon android launch com.android.settings",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		serial, err := androidPick()
		if err != nil {
			return err
		}
		component, err := androidComponent(serial, args[0])
		if err != nil {
			return err
		}
		out, err := androidShell(serial, "am start -n "+shellQuote(component)+" 2>&1")
		if err != nil {
			return err
		}
		if strings.Contains(out, "Error") {
			return cli.Refused(strings.TrimSpace(out), "")
		}
		return desktopDone(cmd, map[string]any{"launched": component}, "launched "+component)
	},
}

var androidStopCmd = &cobra.Command{
	Use:         "stop <package>",
	Short:       "Force stop an app on an Android device",
	Example:     "  nimon android stop com.example.game",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := androidCheckPackage(args[0]); err != nil {
			return err
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		if _, err := androidShell(serial, "am force-stop "+args[0]); err != nil {
			return err
		}
		return desktopDone(cmd, map[string]any{"stopped": args[0]}, "stopped "+args[0])
	},
}

var androidActivityCmd = &cobra.Command{
	Use:         "activity",
	Short:       "The package and activity in the foreground of an Android device",
	Example:     "  nimon android activity",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		serial, err := androidPick()
		if err != nil {
			return err
		}
		foreground, err := androidForeground(serial)
		if err != nil {
			return err
		}
		return desktopDone(cmd, foreground, foreground.Package+"/"+foreground.Activity)
	},
}

var androidLogcatCmd = &cobra.Command{
	Use:         "logcat [tag:priority]... [--grep re] [--lines n] [--follow duration]",
	Short:       "The log of an Android device: the last --lines lines, or new lines for --follow, filtered by logcat tag:priority specs and --grep",
	Example:     "  nimon android logcat ActivityManager:I \"*:S\"\n  nimon android logcat --follow 30s --grep \"FATAL|Exception\"",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if androidLines < 1 {
			return cli.Rejected("--lines is 1 or more, got "+strconv.Itoa(androidLines), "")
		}
		if androidFollow < 0 || androidFollow > androidFollowCeiling {
			return cli.Rejected("--follow is a duration up to "+androidFollowCeiling.String()+", got "+androidFollow.String(), "")
		}
		for _, spec := range args {
			if !androidSpecPattern.MatchString(spec) {
				return cli.Rejected("a filter is tag or tag:priority such as ActivityManager:I or *:S, got "+spec, "")
			}
		}
		var keep *regexp.Regexp
		if androidGrep != "" {
			var err error
			if keep, err = regexp.Compile(androidGrep); err != nil {
				return cli.Rejected("--grep is not a regular expression: "+err.Error(), "")
			}
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		logcat := []string{"logcat", "-v", "time", "-d", "-t", strconv.Itoa(androidLines)}
		ctx := context.Background()
		if androidFollow > 0 {
			logcat = []string{"logcat", "-v", "time", "-T", "1"}
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, androidFollow)
			defer cancel()
		}
		return androidStream(ctx, cmd.OutOrStdout(), keep, serial, append(logcat, args...))
	},
}

var androidInstallCmd = &cobra.Command{
	Use:         "install <apk> [--downgrade] [--grant]",
	Short:       "Install an apk on an Android device, replacing the installed one",
	Example:     "  nimon android install app-release.apk --grant",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		apk := picturePath(args[0])
		if !strings.EqualFold(filepath.Ext(apk), ".apk") || !fileExists(apk) {
			return cli.Rejected(args[0]+" is not an apk file", "")
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		install := []string{"install", "-r"}
		if androidDowngrade {
			install = append(install, "-d")
		}
		if androidGrant {
			install = append(install, "-g")
		}
		out, err := adbDevice(serial, append(install, apk)...)
		if err != nil {
			return err
		}
		if !strings.Contains(string(out), "Success") {
			return cli.Refused(strings.TrimSpace(string(out)), "")
		}
		return desktopDone(cmd, map[string]any{"installed": apk, "serial": serial}, "installed "+apk)
	},
}

var androidRecordCmd = &cobra.Command{
	Use:   "record",
	Short: "Record the screen of an Android device to mp4 and gif, past screenrecord's three minutes by chaining parts",
}

var androidRecordStartCmd = &cobra.Command{
	Use:     "start [--name s] [--size WxH] [--bit-rate n]",
	Short:   "Start recording the screen of an Android device; it runs on the device until record stop",
	Example: "  nimon android record start --name menu",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if androidSize != "" && !androidSizePattern.MatchString(androidSize) {
			return cli.Rejected("--size is WxH, got "+androidSize, "")
		}
		if androidBitRate < 0 {
			return cli.Rejected("--bit-rate is bits per second, got "+strconv.Itoa(androidBitRate), "")
		}
		serial, err := androidPick()
		if err != nil {
			return err
		}
		status, err := androidRecordStart(serial, slugify(recordName))
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), status)
	},
}

var androidRecordStopCmd = &cobra.Command{
	Use:     "stop [--mp4] [--gif]",
	Short:   "Stop the screen recording of an Android device, pull its parts and join them into one video in the temp folder, --mp4 and --gif pick the formats, NIMON_RECORD_FORMAT",
	Example: "  nimon android record stop --mp4",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		serial, err := androidPick()
		if err != nil {
			return err
		}
		video, err := androidRecordStop(serial)
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), video)
	},
}

var androidRecordStatusCmd = &cobra.Command{
	Use:     "status",
	Short:   "Whether a screen recording runs on an Android device, its name and length",
	Example: "  nimon android record status",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		serial, err := androidPick()
		if err != nil {
			return err
		}
		status := androidRecordStatus{Serial: serial}
		if running, found := androidRunning(serial); found {
			status = androidRecordStatus{Recording: true, Serial: serial, Name: running.Name, Dir: running.Dir, Duration: round2(time.Since(running.Started).Seconds())}
			out, err := androidShell(serial, "ls "+androidRecordRemote+"/part-*.mp4 2>/dev/null; true")
			if err != nil {
				return err
			}
			status.Parts = len(strings.Fields(out))
		}
		return printValue(cmd.OutOrStdout(), status)
	},
}

var androidRecordExportCmd = &cobra.Command{
	Use:     "export <id> [--format mp4,gif]",
	Short:   "Keep a finished Android recording: move it from the temp folder to <store>/android-<serial>/recordings and write the formats asked",
	Example: "  nimon android record export 20261226-101500-menu --format mp4,gif",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		video, err := androidExport(args[0])
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), video)
	},
}

func init() {
	androidCmd.PersistentFlags().StringVar(&androidSerial, "serial", "", "the device, its adb serial or host:port, "+androidSerialEnv+", the only ready device by default")
	androidShotCmd.Flags().StringVar(&androidOut, "out", "", "where the png is written, a temp-named file in the store by default")
	androidShotCmd.Flags().StringVar(&androidRegion, "region", "", "keep x,y,w,h of the screen in pixels")
	androidShotCmd.Flags().IntVar(&androidMaxSide, "max-side", 0, "shrink the longer side to this many pixels")
	androidTreeCmd.Flags().IntVar(&androidDepth, "depth", 0, "levels of the tree to print, 0 for all")
	androidTapCmd.Flags().DurationVar(&androidHold, "hold", 0, "keep the finger down this long, a long press")
	androidSwipeCmd.Flags().DurationVar(&androidDuration, "duration", androidSwipeDefault, "how long the swipe takes")
	androidPressCmd.Flags().BoolVar(&androidLong, "long", false, "long press each key")
	androidPressCmd.Flags().IntVar(&androidRepeat, "repeat", 1, "press the keys this many times")
	androidLogcatCmd.Flags().StringVar(&androidGrep, "grep", "", "keep only the lines matching this regular expression")
	androidLogcatCmd.Flags().IntVar(&androidLines, "lines", androidLogcatDefault, "how many of the last log lines to read, before the filters, without --follow")
	androidLogcatCmd.Flags().DurationVar(&androidFollow, "follow", 0, "print new lines for this long instead of the last ones")
	androidInstallCmd.Flags().BoolVar(&androidDowngrade, "downgrade", false, "allow an older version code, debuggable apps only")
	androidInstallCmd.Flags().BoolVar(&androidGrant, "grant", false, "grant every runtime permission")
	androidRecordStartCmd.Flags().StringVar(&recordName, "name", "", "the recording name")
	androidRecordStartCmd.Flags().StringVar(&androidSize, "size", "", "the video size WxH, the screen's by default")
	androidRecordStartCmd.Flags().IntVar(&androidBitRate, "bit-rate", 0, "bits per second, screenrecord's default when 0")
	androidRecordStopCmd.Flags().BoolVar(&recordMP4, "mp4", false, "write an mp4")
	androidRecordStopCmd.Flags().BoolVar(&recordGIF, "gif", false, "write a gif")
	androidRecordExportCmd.Flags().StringVar(&exportFormat, "format", "mp4", "mp4, gif or mp4,gif")
	androidRecordCmd.AddCommand(androidRecordStartCmd, androidRecordStopCmd, androidRecordStatusCmd, androidRecordExportCmd)
	androidCmd.AddCommand(androidDevicesCmd, androidConnectCmd, androidShotCmd, androidTreeCmd, androidTapCmd, androidSwipeCmd, androidPressCmd, androidTypeCmd,
		androidLaunchCmd, androidStopCmd, androidActivityCmd, androidLogcatCmd, androidInstallCmd, androidRecordCmd)
	rootCmd.AddCommand(androidCmd)
}
