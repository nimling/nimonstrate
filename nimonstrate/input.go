package nimonstrate

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"github.com/nimling/nimbody/cli"
)

const moveHz = 60

func (s *Session) executor() context.Context {
	return cdp.WithExecutor(s.ctx, chromedp.FromContext(s.ctx).Target)
}

func (s *Session) browserExecutor() context.Context {
	return cdp.WithExecutor(s.ctx, chromedp.FromContext(s.ctx).Browser)
}

func (s *Session) cursor() (float64, float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cursorX, s.cursorY
}

func (s *Session) setCursor(x float64, y float64) {
	s.mu.Lock()
	s.cursorX, s.cursorY = x, y
	s.mu.Unlock()
}

func ease(t float64) float64 {
	return t * t * (3 - 2*t)
}

func (s *Session) travel(distance float64) time.Duration {
	s.mu.Lock()
	speed := s.speed
	s.mu.Unlock()
	if speed <= 0 {
		speed = 1
	}
	ms := 120 + 160*math.Log2(distance/40+1)
	return time.Duration(ms/speed) * time.Millisecond
}

func (s *Session) moveTo(x float64, y float64, button input.MouseButton) error {
	fromX, fromY := s.cursor()
	distance := math.Hypot(x-fromX, y-fromY)
	s.mu.Lock()
	instant := s.instant
	s.mu.Unlock()
	if distance < 1 || instant {
		return s.mouse(input.MouseMoved, x, y, button, 0)
	}
	duration := s.travel(distance)
	steps := int(math.Max(2, float64(duration)/float64(time.Second)*moveHz))
	bendX := (fromY - y) * 0.15
	bendY := (x - fromX) * 0.15
	controlX := (fromX+x)/2 + bendX
	controlY := (fromY+y)/2 + bendY
	tick := duration / time.Duration(steps)
	for i := 1; i <= steps; i++ {
		t := ease(float64(i) / float64(steps))
		px := (1-t)*(1-t)*fromX + 2*(1-t)*t*controlX + t*t*x
		py := (1-t)*(1-t)*fromY + 2*(1-t)*t*controlY + t*t*y
		if err := s.mouse(input.MouseMoved, px, py, button, 0); err != nil {
			return err
		}
		time.Sleep(tick)
	}
	return nil
}

func (s *Session) mouse(kind input.MouseType, x float64, y float64, button input.MouseButton, count int64) error {
	params := input.DispatchMouseEvent(kind, x, y).WithButton(button)
	if count > 0 {
		params = params.WithClickCount(count)
	}
	if kind == input.MouseMoved && button != input.None {
		params = params.WithButtons(1)
	}
	if err := params.Do(s.executor()); err != nil {
		return err
	}
	if kind == input.MouseMoved {
		s.setCursor(x, y)
		_, _ = s.overlay("cursor", x, y)
	}
	return nil
}

func (s *Session) click(target string, button input.MouseButton, count int64, timeout string) (hit, error) {
	found, err := s.actionable(target, needEnabled, timeout)
	if err != nil {
		return hit{}, err
	}
	if err := s.guardClick(found); err != nil {
		return hit{}, err
	}
	if err := s.moveTo(found.CX, found.CY, input.None); err != nil {
		return hit{}, err
	}
	_, _ = s.overlay("press", found.CX, found.CY)
	for i := int64(1); i <= count; i++ {
		if err := s.mouse(input.MousePressed, found.CX, found.CY, button, i); err != nil {
			return hit{}, err
		}
		time.Sleep(40 * time.Millisecond)
		if err := s.mouse(input.MouseReleased, found.CX, found.CY, button, i); err != nil {
			return hit{}, err
		}
		if i < count {
			time.Sleep(80 * time.Millisecond)
		}
	}
	_, _ = s.overlay("release")
	s.afterAction()
	return found, nil
}

func (s *Session) hover(target string, timeout string) (hit, error) {
	found, err := s.actionable(target, needReceives, timeout)
	if err != nil {
		return hit{}, err
	}
	if err := s.moveTo(found.CX, found.CY, input.None); err != nil {
		return hit{}, err
	}
	s.afterAction()
	return found, nil
}

func (s *Session) drag(from string, to string, timeout string) error {
	if err := s.guardInput("drag"); err != nil {
		return err
	}
	start, err := s.actionable(from, needReceives, timeout)
	if err != nil {
		return err
	}
	end, err := s.actionable(to, needVisible, timeout)
	if err != nil {
		return err
	}
	if err := s.moveTo(start.CX, start.CY, input.None); err != nil {
		return err
	}
	_, _ = s.overlay("press", start.CX, start.CY)
	if err := s.mouse(input.MousePressed, start.CX, start.CY, input.Left, 1); err != nil {
		return err
	}
	time.Sleep(80 * time.Millisecond)
	if err := s.moveTo(end.CX, end.CY, input.Left); err != nil {
		return err
	}
	time.Sleep(80 * time.Millisecond)
	if err := s.mouse(input.MouseReleased, end.CX, end.CY, input.Left, 1); err != nil {
		return err
	}
	_, _ = s.overlay("release")
	s.afterAction()
	return nil
}

func (s *Session) scroll(target string, dy float64, timeout string) error {
	x, y := s.cursor()
	if target != "" {
		found, err := s.actionable(target, needVisible, timeout)
		if err != nil {
			return err
		}
		if err := s.moveTo(found.CX, found.CY, input.None); err != nil {
			return err
		}
		x, y = found.CX, found.CY
	}
	remaining := dy
	for math.Abs(remaining) > 0.5 {
		step := math.Copysign(math.Min(math.Abs(remaining), 120), remaining)
		if err := input.DispatchMouseEvent(input.MouseWheel, x, y).WithDeltaY(step).Do(s.executor()); err != nil {
			return err
		}
		remaining -= step
		time.Sleep(16 * time.Millisecond)
	}
	s.afterAction()
	return nil
}

func (s *Session) typeText(target string, text string, delay time.Duration, timeout string) error {
	if err := s.guardInput("type"); err != nil {
		return err
	}
	if target != "" {
		if _, err := s.click(target, input.Left, 1, timeout); err != nil {
			return err
		}
	}
	s.mu.Lock()
	instant := s.instant
	s.mu.Unlock()
	if instant {
		if err := input.InsertText(text).Do(s.executor()); err != nil {
			return err
		}
		s.afterAction()
		return nil
	}
	for _, r := range text {
		ch := string(r)
		if err := input.InsertText(ch).Do(s.executor()); err != nil {
			return err
		}
		_, _ = s.overlay("typed", ch)
		time.Sleep(delay)
	}
	s.afterAction()
	return nil
}

var namedKeys = map[string]string{
	"enter":      kb.Enter,
	"return":     kb.Enter,
	"tab":        kb.Tab,
	"escape":     kb.Escape,
	"esc":        kb.Escape,
	"backspace":  kb.Backspace,
	"delete":     kb.Delete,
	"space":      " ",
	"arrowup":    kb.ArrowUp,
	"arrowdown":  kb.ArrowDown,
	"arrowleft":  kb.ArrowLeft,
	"arrowright": kb.ArrowRight,
	"up":         kb.ArrowUp,
	"down":       kb.ArrowDown,
	"left":       kb.ArrowLeft,
	"right":      kb.ArrowRight,
	"home":       kb.Home,
	"end":        kb.End,
	"pageup":     kb.PageUp,
	"pagedown":   kb.PageDown,
	"f1":         kb.F1,
	"f2":         kb.F2,
	"f3":         kb.F3,
	"f4":         kb.F4,
	"f5":         kb.F5,
	"f6":         kb.F6,
	"f7":         kb.F7,
	"f8":         kb.F8,
	"f9":         kb.F9,
	"f10":        kb.F10,
	"f11":        kb.F11,
	"f12":        kb.F12,
}

var modifierKeys = map[string]input.Modifier{
	"meta":    input.ModifierMeta,
	"cmd":     input.ModifierMeta,
	"command": input.ModifierMeta,
	"ctrl":    input.ModifierCtrl,
	"control": input.ModifierCtrl,
	"alt":     input.ModifierAlt,
	"option":  input.ModifierAlt,
	"shift":   input.ModifierShift,
}

var modifierLabels = map[input.Modifier]string{
	input.ModifierMeta:  "⌘",
	input.ModifierCtrl:  "⌃",
	input.ModifierAlt:   "⌥",
	input.ModifierShift: "⇧",
}

func parseKeys(text string) (string, []input.Modifier, string, error) {
	parts := splitKeys(text)
	if len(parts) == 0 {
		return "", nil, "", cli.Rejected("name a key such as Enter, Tab or Meta+K", "")
	}
	var modifiers []input.Modifier
	var labels []string
	key := ""
	for index, part := range parts {
		lower := strings.ToLower(part)
		if modifier, found := modifierKeys[lower]; found && index < len(parts)-1 {
			modifiers = append(modifiers, modifier)
			labels = append(labels, modifierLabels[modifier])
			continue
		}
		if named, found := namedKeys[lower]; found {
			key = named
			labels = append(labels, part)
			continue
		}
		if len([]rune(part)) == 1 {
			key = strings.ToLower(part)
			labels = append(labels, strings.ToUpper(part))
			continue
		}
		return "", nil, "", cli.Rejected("unknown key "+part, "")
	}
	if key == "" {
		return "", nil, "", cli.Rejected("a chord ends with a key, got "+text, "")
	}
	return key, modifiers, strings.Join(labels, " "), nil
}

func (s *Session) press(text string) (string, error) {
	key, modifiers, label, err := parseKeys(text)
	if err != nil {
		return "", err
	}
	if err := s.guardKey(key, modifiers, label); err != nil {
		return "", err
	}
	_, _ = s.overlay("key", label)
	if err := chromedp.Run(s.ctx, chromedp.KeyEvent(key, chromedp.KeyModifiers(modifiers...))); err != nil {
		return "", err
	}
	s.afterAction()
	return label, nil
}

func (s *Session) selectOption(target string, value string, timeout string) error {
	if err := s.guardInput("select"); err != nil {
		return err
	}
	found, err := s.click(target, input.Left, 1, timeout)
	if err != nil {
		return err
	}
	if _, err := s.press("Escape"); err != nil {
		return err
	}
	var outcome string
	err = chromedp.Run(s.ctx, chromedp.Evaluate(selectScript(found.CX, found.CY, value), &outcome))
	if err != nil {
		return err
	}
	if outcome != "" {
		return cli.Refused(outcome, "")
	}
	_, _ = s.overlay("caption", value, 900)
	s.afterAction()
	return nil
}

func selectScript(x float64, y float64, value string) string {
	raw := strconv.Quote(value)
	return `(() => {
	let el = document.elementFromPoint(` + ftoa(x) + `, ` + ftoa(y) + `);
	while (el && el.tagName !== 'SELECT') el = el.parentElement;
	if (!el) return 'no select element under the target';
	const wanted = ` + raw + `;
	let option = Array.from(el.options).find(o => o.value === wanted) || Array.from(el.options).find(o => o.text.trim() === wanted);
	if (!option) return 'no option ' + wanted + ' in the select, the options are ' + Array.from(el.options).map(o => o.value || o.text).join(', ');
	el.value = option.value;
	el.dispatchEvent(new Event('input', {bubbles: true}));
	el.dispatchEvent(new Event('change', {bubbles: true}));
	return '';
})()`
}

func ftoa(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

func (s *Session) upload(target string, files []string, timeout string) error {
	if err := s.guardInput("upload"); err != nil {
		return err
	}
	object, backend, err := s.elementObject(target, timeout)
	if err != nil {
		return err
	}
	isFile, err := s.callOn(object, "function() { return this instanceof HTMLInputElement && this.type === 'file' }")
	if err != nil {
		return err
	}
	if string(isFile) != "true" {
		if _, backend, err = s.elementObject(target+" >> css=input[type=file]", "0"); err != nil {
			return cli.Refused(target+" is not a file input and holds none", "")
		}
	}
	if err := dom.SetFileInputFiles(files).WithBackendNodeID(backend).Do(s.executor()); err != nil {
		return cli.Refused("the files were not set: "+err.Error(), "")
	}
	_, _ = s.overlay("caption", strings.Join(files, ", "), 1200)
	s.afterAction()
	return nil
}

const fillScript = `function() {
	const direct = ['date', 'time', 'datetime-local', 'month', 'week', 'color', 'range'];
	this.focus();
	if (this instanceof HTMLInputElement && direct.includes(this.type)) return 'direct';
	if (this instanceof HTMLInputElement || this instanceof HTMLTextAreaElement) { this.select(); return 'select'; }
	const range = document.createRange();
	range.selectNodeContents(this);
	const selection = getSelection();
	selection.removeAllRanges();
	selection.addRange(range);
	return 'select';
}`

const fillDirectScript = `function(value) {
	const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
	setter.call(this, value);
	this.dispatchEvent(new Event('input', {bubbles: true}));
	this.dispatchEvent(new Event('change', {bubbles: true}));
}`

func (s *Session) fill(target string, value string, timeout string) error {
	if err := s.guardInput("fill"); err != nil {
		return err
	}
	found, err := s.actionable(target, needEditable, timeout)
	if err != nil {
		return err
	}
	if err := s.moveTo(found.CX, found.CY, input.None); err != nil {
		return err
	}
	object, _, err := s.elementObject(target, timeout)
	if err != nil {
		return err
	}
	defer s.release(object)
	mode, err := s.callOn(object, fillScript)
	if err != nil {
		return err
	}
	if string(mode) == `"direct"` {
		if _, err := s.callOn(object, fillDirectScript, value); err != nil {
			return err
		}
		s.afterAction()
		return nil
	}
	if value == "" {
		if err := chromedp.Run(s.ctx, chromedp.KeyEvent(kb.Backspace)); err != nil {
			return err
		}
		s.afterAction()
		return nil
	}
	s.mu.Lock()
	delay := s.typing
	s.mu.Unlock()
	return s.typeText("", value, delay, timeout)
}

func (s *Session) check(target string, on bool, timeout string) (hit, error) {
	reply, err := s.probe(target, "checked", "")
	if err != nil {
		return hit{}, err
	}
	if reply.Found && reply.Value == on {
		found, err := s.actionable(target, needVisible, timeout)
		return found, err
	}
	found, err := s.click(target, input.Left, 1, timeout)
	if err != nil {
		return hit{}, err
	}
	deadline := time.Now().Add(time.Second)
	for {
		reply, err := s.probe(target, "checked", "")
		if err != nil {
			return hit{}, err
		}
		if reply.Value == on {
			return found, nil
		}
		if time.Now().After(deadline) {
			return hit{}, cli.Refused("clicking "+target+" did not change its checked state", "")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *Session) afterAction() {
	s.settleVisual(0)
	if s.recorder != nil {
		s.recorder.redact(s)
		s.mu.Lock()
		hold := s.hold
		if s.instant {
			hold = 0
		}
		s.mu.Unlock()
		time.Sleep(hold)
	}
}
