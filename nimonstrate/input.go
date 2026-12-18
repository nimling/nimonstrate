package nimonstrate

import (
	"encoding/json"
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp/kb"
	"github.com/nimling/nimbody/v2/cli"
)

const moveHz = 60

type keyModifier int64

const (
	keyModifierAlt   keyModifier = 1
	keyModifierCtrl  keyModifier = 2
	keyModifierMeta  keyModifier = 4
	keyModifierShift keyModifier = 8
)

type mouseKind = input.DispatchMouseEventType

const (
	mousePressed  = input.DispatchMouseEventTypeMousePressed
	mouseReleased = input.DispatchMouseEventTypeMouseReleased
	mouseMoved    = input.DispatchMouseEventTypeMouseMoved
	mouseWheel    = input.DispatchMouseEventTypeMouseWheel
)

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
		return s.mouse(mouseMoved, x, y, button, 0)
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
		if err := s.mouse(mouseMoved, px, py, button, 0); err != nil {
			return err
		}
		time.Sleep(tick)
	}
	return nil
}

func (s *Session) mouse(kind mouseKind, x float64, y float64, button input.MouseButton, count int64) error {
	s.mu.Lock()
	held := s.held
	s.mu.Unlock()
	if err := s.driver.mouse(kind, x, y, button, count, held); err != nil {
		return err
	}
	if kind == mouseMoved {
		s.setCursor(x, y)
		_, _ = s.overlay("cursor", x, y)
	}
	return nil
}

type point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func parsePosition(text string) (*point, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	x, y, ok := parsePoint("@" + strings.TrimSpace(text))
	if !ok {
		return nil, cli.Rejected("a position looks like 10,5 from the top left corner of the element, got "+text, "")
	}
	return &point{X: x, Y: y}, nil
}

var modifierRunes = map[keyModifier]string{
	keyModifierShift: "\u010d",
	keyModifierCtrl:  "\u0105",
	keyModifierAlt:   "\u0102",
	keyModifierMeta:  "\u0109",
}

func controlOrMeta() keyModifier {
	if runtime.GOOS == "darwin" {
		return keyModifierMeta
	}
	return keyModifierCtrl
}

func parseModifiers(names []string) ([]keyModifier, error) {
	var out []keyModifier
	for _, name := range names {
		modifier, found := modifierKeys[strings.ToLower(strings.TrimSpace(name))]
		if !found {
			return nil, cli.Rejected("a modifier is Alt, Control, ControlOrMeta, Meta or Shift, got "+name, "")
		}
		out = append(out, modifier)
	}
	return out, nil
}

func (s *Session) heldModifiers() []keyModifier {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []keyModifier
	for _, modifier := range []keyModifier{keyModifierAlt, keyModifierCtrl, keyModifierMeta, keyModifierShift} {
		if s.held&modifier != 0 {
			out = append(out, modifier)
		}
	}
	return out
}

func (s *Session) holdModifiers(modifiers []keyModifier) (func(), error) {
	var added []keyModifier
	release := func() {
		for index := len(added) - 1; index >= 0; index-- {
			_ = s.keyboard("up", modifierRunes[added[index]])
		}
	}
	for _, modifier := range modifiers {
		s.mu.Lock()
		held := s.held&modifier != 0
		s.mu.Unlock()
		if held {
			continue
		}
		if err := s.keyboard("down", modifierRunes[modifier]); err != nil {
			release()
			return func() {}, err
		}
		added = append(added, modifier)
	}
	return release, nil
}

func (s *Session) keyboard(action string, key string) error {
	modifier, isModifier := keyModifier(0), false
	for one, name := range modifierRunes {
		if name == key {
			modifier, isModifier = one, true
		}
	}
	var err error
	if action == "down" {
		err = s.driver.keyDown(key, s.heldModifiers())
	} else {
		err = s.driver.keyUp(key, s.heldModifiers())
	}
	if err != nil || !isModifier {
		return err
	}
	s.mu.Lock()
	if action == "down" {
		s.held |= modifier
	} else {
		s.held &^= modifier
	}
	s.mu.Unlock()
	return nil
}

func (s *Session) aim(request clickRequest, wanted need) (hit, float64, float64, error) {
	var found hit
	var err error
	if request.Force {
		found, err = s.resolve(request.Target)
	} else {
		found, err = s.actionable(request.Target, wanted, request.Timeout)
	}
	if err != nil {
		return hit{}, 0, 0, err
	}
	if request.Position != nil {
		return found, found.Box.X + request.Position.X, found.Box.Y + request.Position.Y, nil
	}
	return found, found.CX, found.CY, nil
}

func (s *Session) click(request clickRequest) (hit, error) {
	button, err := mouseButton(request.Button)
	if err != nil {
		return hit{}, err
	}
	modifiers, err := parseModifiers(request.Modifiers)
	if err != nil {
		return hit{}, err
	}
	hold, err := parseDuration(request.Delay, 40*time.Millisecond)
	if err != nil {
		return hit{}, err
	}
	count := max(request.Count, 1)
	target := request.Target
	limit, err := patience(request.Timeout)
	if err != nil {
		return hit{}, err
	}
	deadline := time.Now().Add(limit)
	_, _, atPoint := parsePoint(target)
	for {
		found, x, y, err := s.aim(request, needEnabled)
		if err != nil {
			return hit{}, err
		}
		if err := s.guardClick(found); err != nil {
			return hit{}, err
		}
		if request.Trial {
			return found, nil
		}
		if err := s.moveTo(x, y, input.MouseButtonNone); err != nil {
			return hit{}, err
		}
		blocked := ""
		checked := !atPoint && !request.Force
		if checked {
			if err := s.targetInto(&blocked, "setupHitTargetInterceptor", target, x, y); err != nil {
				return hit{}, err
			}
		}
		if blocked == "" {
			release, err := s.holdModifiers(modifiers)
			if err != nil {
				return hit{}, err
			}
			_, _ = s.overlay("press", x, y)
			for i := int64(1); i <= count; i++ {
				if err := s.mouse(mousePressed, x, y, button, i); err != nil {
					release()
					return hit{}, err
				}
				time.Sleep(hold)
				if err := s.mouse(mouseReleased, x, y, button, i); err != nil {
					release()
					return hit{}, err
				}
				if i < count {
					time.Sleep(80 * time.Millisecond)
				}
			}
			release()
			_, _ = s.overlay("release")
			if checked {
				_ = s.targetInto(&blocked, "stopHitTargetInterceptor", target)
			}
		}
		if blocked == "" {
			s.afterAction()
			return found, nil
		}
		if time.Now().After(deadline) {
			return hit{}, &cli.Error{Code: cli.ExitRefused, Message: target + " is not ready after " + limit.String() + ": " + blocked, Hint: "Run nimon look to see what the page holds, or raise --timeout."}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *Session) tap(request clickRequest) (hit, error) {
	modifiers, err := parseModifiers(request.Modifiers)
	if err != nil {
		return hit{}, err
	}
	found, x, y, err := s.aim(request, needEnabled)
	if err != nil {
		return hit{}, err
	}
	if err := s.guardClick(found); err != nil {
		return hit{}, err
	}
	if request.Trial {
		return found, nil
	}
	release, err := s.holdModifiers(modifiers)
	if err != nil {
		return hit{}, err
	}
	defer release()
	_, _ = s.overlay("press", x, y)
	if err := s.driver.touch(x, y); err != nil {
		return hit{}, err
	}
	_, _ = s.overlay("release")
	s.afterAction()
	return found, nil
}

func (s *Session) focus(target string, timeout string) error {
	object, err := s.elementObject(target, timeout)
	if err != nil {
		return err
	}
	defer s.release(object)
	_, err = s.callOn(object, "function() { this.focus() }")
	return err
}

func (s *Session) blur(target string, timeout string) error {
	object, err := s.elementObject(target, timeout)
	if err != nil {
		return err
	}
	defer s.release(object)
	_, err = s.callOn(object, "function() { this.blur() }")
	return err
}

const dispatchScript = `function(type, init) {
	const kinds = {auxclick: 'mouse', click: 'mouse', dblclick: 'mouse', mousedown: 'mouse', mouseeenter: 'mouse', mouseleave: 'mouse', mousemove: 'mouse', mouseout: 'mouse', mouseover: 'mouse', mouseup: 'mouse', mousewheel: 'mouse',
		keydown: 'keyboard', keyup: 'keyboard', keypress: 'keyboard', textInput: 'keyboard',
		touchstart: 'touch', touchmove: 'touch', touchend: 'touch', touchcancel: 'touch',
		pointerover: 'pointer', pointerout: 'pointer', pointerenter: 'pointer', pointerleave: 'pointer', pointerdown: 'pointer', pointerup: 'pointer', pointermove: 'pointer', pointercancel: 'pointer', gotpointercapture: 'pointer', lostpointercapture: 'pointer',
		focus: 'focus', blur: 'focus',
		drag: 'drag', dragstart: 'drag', dragend: 'drag', dragover: 'drag', dragenter: 'drag', dragleave: 'drag', dragexit: 'drag', drop: 'drag',
		wheel: 'wheel', deviceorientation: 'deviceorientation', deviceorientationabsolute: 'deviceorientation', devicemotion: 'devicemotion'};
	const eventInit = {bubbles: true, cancelable: true, composed: true, ...JSON.parse(init || '{}')};
	const touches = (list) => list && list.map((t) => t instanceof Touch ? t : new Touch({...t, target: t.target || this}));
	let event;
	switch (kinds[type]) {
	case 'mouse': event = new MouseEvent(type, eventInit); break;
	case 'keyboard': event = new KeyboardEvent(type, eventInit); break;
	case 'touch':
		eventInit.target = eventInit.target || this;
		eventInit.touches = touches(eventInit.touches);
		eventInit.targetTouches = touches(eventInit.targetTouches);
		eventInit.changedTouches = touches(eventInit.changedTouches);
		event = new TouchEvent(type, eventInit);
		break;
	case 'pointer': event = new PointerEvent(type, eventInit); break;
	case 'focus': event = new FocusEvent(type, eventInit); break;
	case 'drag': event = new DragEvent(type, eventInit); break;
	case 'wheel': event = new WheelEvent(type, eventInit); break;
	case 'deviceorientation': event = new DeviceOrientationEvent(type, eventInit); break;
	case 'devicemotion': event = new DeviceMotionEvent(type, eventInit); break;
	default: event = new Event(type, eventInit);
	}
	this.dispatchEvent(event);
}`

func (s *Session) dispatch(target string, event string, init string, timeout string) error {
	if init != "" && !json.Valid([]byte(init)) {
		return cli.Rejected("--init is a json object such as {\"detail\": 1}, got "+init, "")
	}
	object, err := s.elementObject(target, timeout)
	if err != nil {
		return err
	}
	defer s.release(object)
	_, err = s.callOn(object, dispatchScript, event, init)
	return err
}

type mouseRequest struct {
	Action string  `json:"action"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Button string  `json:"button,omitempty"`
	Count  int64   `json:"count,omitempty"`
	Steps  int     `json:"steps,omitempty"`
	DX     float64 `json:"dx,omitempty"`
	DY     float64 `json:"dy,omitempty"`
}

func (s *Session) mouseAction(request mouseRequest) error {
	button, err := mouseButton(request.Button)
	if err != nil {
		return err
	}
	x, y := s.cursor()
	s.mu.Lock()
	pressed := s.button
	s.mu.Unlock()
	if pressed == "" {
		pressed = input.MouseButtonNone
	}
	switch request.Action {
	case "move":
		if request.Steps <= 1 {
			return s.moveTo(request.X, request.Y, pressed)
		}
		for i := 1; i <= request.Steps; i++ {
			step := float64(i) / float64(request.Steps)
			if err := s.mouse(mouseMoved, x+(request.X-x)*step, y+(request.Y-y)*step, pressed, 0); err != nil {
				return err
			}
		}
		return nil
	case "down", "up":
		kind := mousePressed
		if request.Action == "up" {
			kind = mouseReleased
		}
		if err := s.mouse(kind, x, y, button, max(request.Count, 1)); err != nil {
			return err
		}
		s.mu.Lock()
		s.button = button
		if request.Action == "up" {
			s.button = input.MouseButtonNone
		}
		s.mu.Unlock()
		if request.Action == "down" {
			_, _ = s.overlay("press", x, y)
		} else {
			_, _ = s.overlay("release")
		}
		return nil
	case "wheel":
		return s.driver.wheel(x, y, request.DX, request.DY)
	}
	return cli.Rejected("mouse is down, up, move or wheel", "")
}

func (s *Session) hover(target string, timeout string) (hit, error) {
	found, err := s.actionable(target, needReceives, timeout)
	if err != nil {
		return hit{}, err
	}
	if err := s.moveTo(found.CX, found.CY, input.MouseButtonNone); err != nil {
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
	if err := s.moveTo(start.CX, start.CY, input.MouseButtonNone); err != nil {
		return err
	}
	_, _ = s.overlay("press", start.CX, start.CY)
	if err := s.mouse(mousePressed, start.CX, start.CY, input.MouseButtonLeft, 1); err != nil {
		return err
	}
	time.Sleep(80 * time.Millisecond)
	if err := s.moveTo(end.CX, end.CY, input.MouseButtonLeft); err != nil {
		return err
	}
	time.Sleep(80 * time.Millisecond)
	if err := s.mouse(mouseReleased, end.CX, end.CY, input.MouseButtonLeft, 1); err != nil {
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
		if err := s.moveTo(found.CX, found.CY, input.MouseButtonNone); err != nil {
			return err
		}
		x, y = found.CX, found.CY
	}
	remaining := dy
	for math.Abs(remaining) > 0.5 {
		step := math.Copysign(math.Min(math.Abs(remaining), 120), remaining)
		if err := s.driver.wheel(x, y, 0, step); err != nil {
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
		if _, err := s.click(clickRequest{Target: target, Timeout: timeout}); err != nil {
			return err
		}
	}
	s.mu.Lock()
	instant := s.instant
	s.mu.Unlock()
	for _, r := range text {
		ch := string(r)
		if err := s.driver.key(ch, s.heldModifiers()); err != nil {
			return err
		}
		if !instant {
			_, _ = s.overlay("typed", ch)
			time.Sleep(delay)
		}
	}
	s.afterAction()
	return nil
}

func (s *Session) insert(text string, delay time.Duration) error {
	s.mu.Lock()
	instant := s.instant
	s.mu.Unlock()
	if instant {
		if err := s.driver.insertText(text); err != nil {
			return err
		}
		s.afterAction()
		return nil
	}
	for _, r := range text {
		ch := string(r)
		if err := s.driver.insertText(ch); err != nil {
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
	"shift":      modifierRunes[keyModifierShift],
	"control":    modifierRunes[keyModifierCtrl],
	"alt":        modifierRunes[keyModifierAlt],
	"meta":       modifierRunes[keyModifierMeta],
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

var modifierKeys = map[string]keyModifier{
	"controlormeta": controlOrMeta(),
	"meta":          keyModifierMeta,
	"cmd":           keyModifierMeta,
	"command":       keyModifierMeta,
	"ctrl":          keyModifierCtrl,
	"control":       keyModifierCtrl,
	"alt":           keyModifierAlt,
	"option":        keyModifierAlt,
	"shift":         keyModifierShift,
}

var modifierLabels = map[keyModifier]string{
	keyModifierMeta:  "⌘",
	keyModifierCtrl:  "⌃",
	keyModifierAlt:   "⌥",
	keyModifierShift: "⇧",
}

func parseKeys(text string) (string, []keyModifier, string, error) {
	parts := splitKeys(text)
	if strings.HasSuffix(strings.TrimSpace(text), "+") {
		return "", nil, "", cli.Rejected("a chord ends with a key, got "+text, "")
	}
	if len(parts) == 0 {
		return "", nil, "", cli.Rejected("name a key such as Enter, Tab or Meta+K", "")
	}
	var modifiers []keyModifier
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
	if err := s.driver.key(key, modifiers); err != nil {
		return "", err
	}
	s.afterAction()
	return label, nil
}

type selectOption struct {
	ValueOrLabel *string `json:"valueOrLabel,omitempty"`
	Value        *string `json:"value,omitempty"`
	Label        *string `json:"label,omitempty"`
	Index        *int    `json:"index,omitempty"`
}

type selectOutcome struct {
	Values  []string `json:"values"`
	Error   string   `json:"error"`
	Options []string `json:"options"`
}

const selectScript = `function(wanted) {
	let element = this;
	if (!element.matches('a, input, textarea, button, select, [role=link], [role=button], [role=checkbox], [role=switch], [role=radio]') && !element.isContentEditable) {
		const label = element.closest('label');
		if (label && label.control) element = label.control;
	}
	if (element.nodeName.toLowerCase() !== 'select') return {error: 'Element is not a <select> element'};
	const select = element;
	const all = [...select.options];
	const normalize = (text) => text.replace(/[\u200b\u00ad]/g, '').trim().replace(/\s+/g, ' ');
	const selected = [];
	let remaining = JSON.parse(wanted);
	for (let index = 0; index < all.length; index++) {
		const option = all[index];
		const label = (text) => text === option.label || normalize(text) === normalize(option.label);
		const filter = (one) => (one.valueOrLabel === undefined || one.valueOrLabel === option.value || label(one.valueOrLabel)) && (one.value === undefined || one.value === option.value) && (one.label === undefined || label(one.label)) && (one.index === undefined || one.index === index);
		if (!remaining.some(filter)) continue;
		if (option.disabled || option.closest('optgroup[disabled]')) return {error: 'option ' + (option.value || option.label) + ' is not enabled'};
		selected.push(option);
		if (select.multiple) {
			remaining = remaining.filter((one) => !filter(one));
		} else {
			remaining = [];
			break;
		}
	}
	if (remaining.length) return {error: 'missing', options: all.map((option) => option.value || option.label)};
	select.value = undefined;
	selected.forEach((option) => option.selected = true);
	select.dispatchEvent(new Event('input', {bubbles: true, composed: true}));
	select.dispatchEvent(new Event('change', {bubbles: true}));
	return {values: selected.map((option) => option.value)};
}`

func (s *Session) selectOption(target string, options []selectOption, timeout string) ([]string, error) {
	if err := s.guardInput("select"); err != nil {
		return nil, err
	}
	wanted, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	limit, err := patience(timeout)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(limit)
	for {
		found, err := s.actionable(target, needEnabled, timeout)
		if err != nil {
			return nil, err
		}
		if err := s.moveTo(found.CX, found.CY, input.MouseButtonNone); err != nil {
			return nil, err
		}
		object, err := s.elementObject(target, timeout)
		if err != nil {
			return nil, err
		}
		raw, err := s.callOn(object, selectScript, string(wanted))
		s.release(object)
		if err != nil {
			return nil, err
		}
		var outcome selectOutcome
		if err := json.Unmarshal(raw, &outcome); err != nil {
			return nil, err
		}
		switch {
		case outcome.Error == "":
			_, _ = s.overlay("caption", strings.Join(outcome.Values, ", "), 900)
			s.afterAction()
			return outcome.Values, nil
		case outcome.Error != "missing":
			return nil, cli.Refused(outcome.Error, "")
		case time.Now().After(deadline):
			return nil, cli.Refused("no option matches "+string(wanted)+" in the select, the options are "+strings.Join(outcome.Options, ", "), "")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func ftoa(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

type filePayload struct {
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
	Buffer   string `json:"buffer"`
}

const setFilesScript = `function(payloads) {
	const files = JSON.parse(payloads).map((file) => new File([Uint8Array.from(atob(file.buffer), (c) => c.charCodeAt(0))], file.name, {type: file.mimeType}));
	if (!this.multiple && files.length > 1) return 'Non-multiple file input can only accept single file';
	const transfer = new DataTransfer();
	for (const file of files) transfer.items.add(file);
	this.files = transfer.files;
	this.dispatchEvent(new Event('input', {bubbles: true, composed: true}));
	this.dispatchEvent(new Event('change', {bubbles: true}));
	return '';
}`

func (s *Session) fillFiles(object handle, files []string, payloads []filePayload) ([]string, error) {
	if len(payloads) > 0 {
		raw, err := json.Marshal(payloads)
		if err != nil {
			return nil, err
		}
		var refused string
		reply, err := s.callOn(object, setFilesScript, string(raw))
		if err == nil {
			err = json.Unmarshal(reply, &refused)
		}
		if err != nil {
			return nil, err
		}
		if refused != "" {
			return nil, cli.Refused(refused, "")
		}
		for _, payload := range payloads {
			files = append(files, payload.Name)
		}
		return files, nil
	}
	if err := s.driver.setFiles(object, files); err != nil {
		return nil, cli.Refused("the files were not set: "+err.Error(), "")
	}
	return files, nil
}

func (s *Session) upload(target string, files []string, payloads []filePayload, timeout string) error {
	if err := s.guardInput("upload"); err != nil {
		return err
	}
	if target == "" {
		if id, found := s.pendingChooser(); found {
			if err := s.answerChooser(id, files, payloads); err != nil {
				return err
			}
			s.afterAction()
			return nil
		}
		s.mu.Lock()
		s.uploadPlan = &uploadRequest{Files: files, Payloads: payloads}
		s.mu.Unlock()
		return nil
	}
	object, err := s.elementObject(target, timeout)
	if err != nil {
		return err
	}
	isFile, err := s.callOn(object, "function() { return this instanceof HTMLInputElement && this.type === 'file' }")
	if err != nil {
		return err
	}
	if string(isFile) != "true" {
		if object, err = s.elementObject(target+" >> css=input[type=file]", "0"); err != nil {
			return cli.Refused(target+" is not a file input and holds none", "")
		}
	}
	files, err = s.fillFiles(object, files, payloads)
	if err != nil {
		return err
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
	if err := s.moveTo(found.CX, found.CY, input.MouseButtonNone); err != nil {
		return err
	}
	object, err := s.elementObject(target, timeout)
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
		if err := s.driver.key(kb.Backspace, nil); err != nil {
			return err
		}
		s.afterAction()
		return nil
	}
	s.mu.Lock()
	delay := s.typing
	s.mu.Unlock()
	return s.insert(value, delay)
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
	found, err := s.click(clickRequest{Target: target, Timeout: timeout})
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
