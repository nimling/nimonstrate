package nimonstrate

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/input"
)

type pageDriver struct {
	driver
	overlay  func(frame string, expression string) string
	children map[string]string
	calls    []string
	called   []any
}

func (d *pageDriver) ensureWorld() error { return nil }

func (d *pageDriver) eval(expression string) (json.RawMessage, error) {
	return d.frameEval("", expression)
}

func (d *pageDriver) frameEval(frame string, expression string) (json.RawMessage, error) {
	d.calls = append(d.calls, "eval "+frame+" "+expression)
	if d.overlay != nil {
		if reply := d.overlay(frame, expression); reply != "" {
			return json.RawMessage(reply), nil
		}
	}
	return json.RawMessage("null"), nil
}

func (d *pageDriver) childFrame(frame string, owner string) (string, error) {
	d.calls = append(d.calls, "child "+frame+" "+owner)
	return d.children[frame+" "+owner], nil
}

func (d *pageDriver) element(frame string, target string) (handle, bool, error) {
	d.calls = append(d.calls, "element "+frame+" "+target)
	return handle{frame: frame}, true, nil
}

func (d *pageDriver) callOn(target handle, function string, args ...any) (json.RawMessage, error) {
	d.calls = append(d.calls, "call "+target.frame)
	d.called = append(d.called, args...)
	if strings.Contains(function, "selected.push") {
		return json.RawMessage(`{"values":["s","l"]}`), nil
	}
	return json.RawMessage(`""`), nil
}

func (d *pageDriver) release(handle) {}

func (d *pageDriver) mouse(kind input.MouseType, x float64, y float64, button input.MouseButton, count int64, modifiers input.Modifier) error {
	d.calls = append(d.calls, "mouse "+string(kind)+" "+ftoa(x)+","+ftoa(y)+" "+string(button)+" "+itoa(int(count))+" "+itoa(int(modifiers)))
	return nil
}

func (d *pageDriver) wheel(x float64, y float64, dx float64, dy float64) error {
	d.calls = append(d.calls, "wheel "+ftoa(dx)+","+ftoa(dy))
	return nil
}

func (d *pageDriver) touch(x float64, y float64) error {
	d.calls = append(d.calls, "touch "+ftoa(x)+","+ftoa(y))
	return nil
}

func (d *pageDriver) key(key string, modifiers []input.Modifier) error {
	d.calls = append(d.calls, "key "+key)
	return nil
}

func (d *pageDriver) keyDown(key string, modifiers []input.Modifier) error {
	d.calls = append(d.calls, "down "+key)
	return nil
}

func (d *pageDriver) keyUp(key string, modifiers []input.Modifier) error {
	d.calls = append(d.calls, "up "+key)
	return nil
}

func (d *pageDriver) insertText(text string) error {
	d.calls = append(d.calls, "insert "+text)
	return nil
}

func (d *pageDriver) kept(prefix string) []string {
	var out []string
	for _, call := range d.calls {
		if strings.HasPrefix(call, prefix) {
			out = append(out, call)
		}
	}
	return out
}

const saveButton = `{"box":{"x":100,"y":50,"w":80,"h":20},"cx":140,"cy":60,"role":"button","name":"Save","tag":"button","visible":true,"stable":true,"enabled":true,"editable":false,"receives":true}`

func overlayAnswers(frame string, expression string) string {
	switch {
	case strings.Contains(expression, "__nimonstrate.state(") || strings.Contains(expression, "__nimonstrate.resolve("):
		return saveButton
	case strings.Contains(expression, "HitTargetInterceptor"):
		return `""`
	}
	return ""
}

func TestClickTakesPlaywrightsOptions(t *testing.T) {
	driven := &pageDriver{overlay: overlayAnswers}
	s := &Session{mode: modeWrite, instant: true, driver: driven}
	if _, err := s.click(clickRequest{Target: "role=button", Trial: true}); err != nil || len(driven.kept("mouse")) != 0 {
		t.Fatalf("a trial clicks: %v %v", err, driven.calls)
	}
	if _, err := s.click(clickRequest{Target: "role=button", Force: true, Count: 2, Delay: "1ms"}); err != nil {
		t.Fatal(err)
	}
	if len(driven.kept("eval  __nimonstrate.state(")) != 1 || len(driven.kept("eval  __nimonstrate.setupHitTargetInterceptor")) != 0 || len(driven.kept("mouse mousePressed")) != 2 {
		t.Fatalf("a forced click checks or misses a press: %v", driven.calls)
	}
	driven.calls = nil
	if _, err := s.click(clickRequest{Target: "role=button", Modifiers: []string{"Shift", "alt"}, Position: &point{X: 5, Y: 6}}); err != nil {
		t.Fatal(err)
	}
	want := []string{"down č", "down Ă", "mouse mousePressed 105.00,56.00 left 1 9", "mouse mouseReleased 105.00,56.00 left 1 9", "up Ă", "up č"}
	got := append(driven.kept("down"), driven.kept("mouse mouseP")...)
	got = append(got, driven.kept("mouse mouseR")...)
	got = append(got, driven.kept("up")...)
	if strings.Join(got, "|") != strings.Join([]string{want[0], want[1], want[2], want[3], want[4], want[5]}, "|") {
		t.Fatalf("the modifiers and the position are wrong:\n%s", strings.Join(driven.calls, "\n"))
	}
	if s.held != 0 {
		t.Fatalf("the click leaves %v held", s.held)
	}
	if _, err := s.click(clickRequest{Target: "role=button", Modifiers: []string{"Hyper"}}); err == nil || !strings.Contains(err.Error(), "Alt, Control, ControlOrMeta, Meta or Shift") {
		t.Fatalf("an unknown modifier is %v", err)
	}
}

func TestTapFocusBlurDispatchKeyboardAndMouse(t *testing.T) {
	driven := &pageDriver{overlay: overlayAnswers}
	s := &Session{mode: modeWrite, instant: true, driver: driven}
	if _, err := s.tap(clickRequest{Target: "role=button"}); err != nil || strings.Join(driven.kept("touch"), "") != "touch 140.00,60.00" {
		t.Fatalf("a tap is %v %v", err, driven.calls)
	}
	if err := s.focus("role=button", "0"); err != nil || len(driven.kept("call")) != 1 {
		t.Fatalf("focus is %v %v", err, driven.calls)
	}
	if err := s.dispatch("role=button", "click", `{"detail": 2}`, "0"); err != nil || driven.called[len(driven.called)-2] != "click" {
		t.Fatalf("dispatch is %v %v", err, driven.called)
	}
	if err := s.dispatch("role=button", "click", `{detail`, "0"); err == nil {
		t.Fatal("an init that is not json is sent")
	}
	if err := s.keyboard("down", modifierRunes[input.ModifierShift]); err != nil || s.held != input.ModifierShift {
		t.Fatalf("keyboard down Shift holds %v: %v", s.held, err)
	}
	if err := s.typeText("", "ab", 0, ""); err != nil || strings.Join(driven.kept("key"), "|") != "key a|key b" {
		t.Fatalf("type is not one key event a character: %v", driven.calls)
	}
	if err := s.keyboard("up", modifierRunes[input.ModifierShift]); err != nil || s.held != 0 {
		t.Fatalf("keyboard up Shift leaves %v", s.held)
	}
	if err := s.insert("cd", 0); err != nil || strings.Join(driven.kept("insert"), "") != "insert cd" {
		t.Fatalf("fill does not insert the text: %v", driven.calls)
	}
	if err := s.mouseAction(mouseRequest{Action: "move", X: 10, Y: 20, Steps: 2}); err != nil || strings.Join(driven.kept("mouse mouseMoved"), "|") != "mouse mouseMoved 5.00,10.00 none 0 0|mouse mouseMoved 10.00,20.00 none 0 0" {
		t.Fatalf("a move in two steps is %v", driven.kept("mouse mouseMoved"))
	}
	if err := s.mouseAction(mouseRequest{Action: "down", Button: "right"}); err != nil || s.button != input.Right {
		t.Fatalf("mouse down holds %v: %v", s.button, err)
	}
	if err := s.mouseAction(mouseRequest{Action: "up", Button: "right"}); err != nil || s.button != input.None {
		t.Fatalf("mouse up leaves %v", s.button)
	}
	if err := s.mouseAction(mouseRequest{Action: "wheel", DX: 1, DY: 300}); err != nil || strings.Join(driven.kept("wheel"), "") != "wheel 1.00,300.00" {
		t.Fatalf("a wheel is %v", driven.kept("wheel"))
	}
	if _, _, _, err := parseKeys("Shift"); err != nil {
		t.Fatalf("a modifier alone is no key: %v", err)
	}
}

func TestSelectSendsEveryOption(t *testing.T) {
	driven := &pageDriver{overlay: overlayAnswers}
	s := &Session{mode: modeWrite, instant: true, driver: driven}
	value, label, index := "s", "Large", 2
	values, err := s.selectOption("label=Sizes", []selectOption{{ValueOrLabel: &value}, {Label: &label}, {Index: &index}}, "0")
	if err != nil || strings.Join(values, ",") != "s,l" || driven.called[0] != `[{"valueOrLabel":"s"},{"label":"Large"},{"index":2}]` {
		t.Fatalf("select is %v %v %v", values, err, driven.called)
	}
}

func TestUploadSetsBuffersInThePage(t *testing.T) {
	driven := &pageDriver{overlay: overlayAnswers}
	s := &Session{mode: modeWrite, instant: true, driver: driven}
	err := s.upload("label=Avatar", nil, []filePayload{{Name: "a.png", MimeType: "image/png", Buffer: "iVBORw=="}}, "0")
	if err != nil || len(driven.called) != 1 || !strings.Contains(driven.called[0].(string), `"name":"a.png"`) {
		t.Fatalf("the buffers are not set in the page: %v %v", err, driven.called)
	}
}
