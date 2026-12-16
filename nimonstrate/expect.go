package nimonstrate

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
)

const (
	pixelThreshold = 32
	pixelShare     = 0.002
)

type expectRequest struct {
	Target  string `json:"target"`
	Kind    string `json:"kind"`
	Arg     string `json:"arg,omitempty"`
	Not     bool   `json:"not,omitempty"`
	Timeout string `json:"timeout,omitempty"`
	Update  bool   `json:"update,omitempty"`
}

type expectReply struct {
	Kind   string `json:"kind"`
	Arg    string `json:"arg,omitempty"`
	Not    bool   `json:"not,omitempty"`
	Actual string `json:"actual"`
}

type probeReply struct {
	Found bool `json:"found"`
	Value any  `json:"value"`
}

type assertion func() (bool, string, error)

func onPage(target string) bool {
	return target == "" || target == "page"
}

func parseExpect(text string) (string, string) {
	if strings.HasPrefix(text, "count") {
		return "count", strings.TrimPrefix(text, "count")
	}
	kind, arg, _ := strings.Cut(text, ":")
	if len(arg) >= 2 && (arg[0] == '"' || arg[0] == '\'') && arg[len(arg)-1] == arg[0] {
		arg = arg[1 : len(arg)-1]
	}
	return kind, arg
}

func (s *Session) probe(target string, what string, arg string) (probeReply, error) {
	var reply probeReply
	err := s.overlayInto(&reply, "probe", target, what, arg)
	return reply, err
}

func matchText(actual string, wanted string, exact bool) (bool, error) {
	if len(wanted) > 1 && strings.HasPrefix(wanted, "/") && strings.LastIndex(wanted, "/") > 0 {
		end := strings.LastIndex(wanted, "/")
		pattern := wanted[1:end]
		if strings.Contains(wanted[end+1:], "i") {
			pattern = "(?i)" + pattern
		}
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return false, cli.Rejected("unreadable pattern "+wanted+": "+err.Error(), "")
		}
		return compiled.MatchString(actual), nil
	}
	if exact {
		return strings.Join(strings.Fields(actual), " ") == strings.Join(strings.Fields(wanted), " "), nil
	}
	return strings.Contains(actual, wanted), nil
}

func probeText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}
	raw, _ := json.Marshal(value)
	return string(raw)
}

func (s *Session) flag(target string, what string, wanted bool) assertion {
	return func() (bool, string, error) {
		reply, err := s.probe(target, what, "")
		if err != nil {
			return false, "", err
		}
		if !reply.Found {
			return what == "visible" && !wanted, "not on the page", nil
		}
		return reply.Value == wanted, what + " is " + probeText(reply.Value), nil
	}
}

func (s *Session) read(target string, what string, arg string, holds func(string) (bool, error)) assertion {
	return func() (bool, string, error) {
		reply, err := s.probe(target, what, arg)
		if err != nil {
			return false, "", err
		}
		if !reply.Found {
			return false, "not on the page", nil
		}
		if reply.Value == nil {
			return false, what + " " + arg + " is not set", nil
		}
		actual := probeText(reply.Value)
		ok, err := holds(actual)
		return ok, strconv.Quote(actual), err
	}
}

func (s *Session) pageValue(expression string) (string, error) {
	var value string
	err := s.pageEval(expression, &value)
	return value, err
}

func (s *Session) assertion(request expectRequest) (assertion, error) {
	target, arg := request.Target, request.Arg
	whole := onPage(target)
	switch request.Kind {
	case "visible", "hidden", "enabled", "disabled", "editable", "checked", "unchecked", "focused":
		if whole {
			return nil, cli.Rejected(request.Kind+" needs a target", "")
		}
		what, wanted := request.Kind, true
		switch request.Kind {
		case "hidden":
			what, wanted = "visible", false
		case "disabled":
			what, wanted = "enabled", false
		case "unchecked":
			what, wanted = "checked", false
		}
		return s.flag(target, what, wanted), nil
	case "text", "exact":
		exact := request.Kind == "exact"
		if whole {
			return func() (bool, string, error) {
				body, err := s.pageValue("document.body ? document.body.innerText : ''")
				if err != nil {
					return false, "", err
				}
				ok, err := matchText(body, arg, exact)
				return ok, "the page text", err
			}, nil
		}
		return s.read(target, "text", "", func(actual string) (bool, error) { return matchText(actual, arg, exact) }), nil
	case "value":
		return s.read(target, "value", "", func(actual string) (bool, error) { return matchText(actual, arg, true) }), nil
	case "attr":
		name, wanted, compared := strings.Cut(arg, "=")
		return s.read(target, "attr", name, func(actual string) (bool, error) {
			if !compared {
				return true, nil
			}
			return matchText(actual, strings.Trim(wanted, "'\""), true)
		}), nil
	case "class":
		return s.read(target, "class", "", func(actual string) (bool, error) {
			if strings.HasPrefix(arg, "/") {
				return matchText(actual, arg, false)
			}
			for _, token := range strings.Fields(actual) {
				if token == arg {
					return true, nil
				}
			}
			return false, nil
		}), nil
	case "css":
		property, wanted, found := strings.Cut(arg, "=")
		if !found {
			return nil, cli.Rejected("css looks like css:color=rgb(0, 0, 0)", "")
		}
		return s.read(target, "css", strings.TrimSpace(property), func(actual string) (bool, error) {
			return matchText(actual, strings.Trim(strings.TrimSpace(wanted), "'\""), true)
		}), nil
	case "count":
		op, number, err := parseCount(arg)
		if err != nil {
			return nil, err
		}
		return func() (bool, string, error) {
			var count int
			if err := s.overlayInto(&count, "count", target); err != nil {
				return false, "", err
			}
			return compare(count, op, number), strconv.Itoa(count) + " matches", nil
		}, nil
	case "url", "title":
		return func() (bool, string, error) {
			location, title := s.pageInfo()
			actual := location
			if request.Kind == "title" {
				actual = title
			}
			ok, err := matchText(actual, arg, false)
			return ok, strconv.Quote(actual), err
		}, nil
	case "js":
		return func() (bool, string, error) {
			result, exception, err := s.driver.evaluate(callable(arg))
			if err != nil {
				return false, "", err
			}
			if exception != "" {
				return false, "", &cli.Error{Code: cli.ExitFailure, Message: "the expression threw: " + exception}
			}
			raw := "undefined"
			if len(result) > 0 {
				raw = string(result)
			}
			return raw != "false" && raw != "null" && raw != "0" && raw != `""` && raw != "undefined", raw, nil
		}, nil
	case "console":
		if !whole {
			return nil, cli.Rejected("console reads the page, expect page console:<str>", "")
		}
		if _, err := matchText("", arg, false); err != nil {
			return nil, err
		}
		return func() (bool, string, error) {
			s.mu.Lock()
			lines := append([]logLine{}, s.console...)
			s.mu.Unlock()
			for _, line := range lines {
				ok, err := matchText(line.Text, arg, false)
				if err != nil {
					return false, "", err
				}
				if ok {
					first, _, _ := strings.Cut(line.Text, "\n")
					return true, strconv.Quote(first), nil
				}
			}
			return false, strconv.Itoa(len(lines)) + " console lines, none match", nil
		}, nil
	case "screenshot":
		return s.screenshotAssertion(target, arg, request.Update), nil
	}
	return nil, cli.Rejected("expect visible, hidden, enabled, disabled, editable, checked, unchecked, focused, text:, exact:, value:, attr:, class:, css:, count<op><n>, url:, title:, js:, console: or screenshot:", "")
}

func (s *Session) expect(request expectRequest) (any, error) {
	s.step("expect", request.Target, request.Kind+" "+request.Arg)
	limit, err := patience(request.Timeout)
	if err != nil {
		return nil, err
	}
	holds, err := s.assertion(request)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(limit)
	for {
		ok, actual, err := holds()
		if err != nil {
			return nil, err
		}
		if ok != request.Not {
			return expectReply{Kind: request.Kind, Arg: request.Arg, Not: request.Not, Actual: actual}, nil
		}
		if time.Now().After(deadline) {
			wanted := request.Kind
			if request.Arg != "" {
				wanted += ":" + request.Arg
			}
			if request.Not {
				wanted = "not " + wanted
			}
			subject := request.Target
			if onPage(subject) {
				subject = "the page"
			}
			message := "expected " + subject + " " + wanted + ", got " + actual + " after " + limit.String()
			if actual == "not on the page" {
				message += s.closest(request.Target)
			}
			return nil, &cli.Error{Code: cli.ExitFailure, Message: message}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *Session) capture(target string) ([]byte, error) {
	_, _ = s.overlay("hide", true)
	defer func() { _, _ = s.overlay("hide", false) }()
	var clip *box
	if !onPage(target) {
		found, err := s.resolve(target)
		if err != nil {
			return nil, err
		}
		if found.Box.W < 1 || found.Box.H < 1 {
			return nil, cli.Refused(target+" has no size to capture", "")
		}
		clip = &found.Box
	}
	return s.driver.capture(clip, false)
}

func (s *Session) screenshotAssertion(target string, baseline string, update bool) assertion {
	return func() (bool, string, error) {
		raw, err := s.capture(target)
		if err != nil {
			return false, "", err
		}
		if err := os.MkdirAll(filepath.Dir(baseline), 0o755); err != nil {
			return false, "", err
		}
		stored, err := os.ReadFile(baseline)
		if os.IsNotExist(err) || update {
			if err := os.WriteFile(baseline, raw, 0o644); err != nil {
				return false, "", err
			}
			if update {
				return true, "wrote " + baseline, nil
			}
			return false, "", cli.Refused("no baseline yet, wrote "+baseline, "Look at it, then run again; --update-snapshots rewrites a baseline.")
		}
		if err != nil {
			return false, "", err
		}
		share, diff, err := pixelDiff(stored, raw)
		if err != nil {
			return false, err.Error(), nil
		}
		if share <= pixelShare {
			return true, strconv.FormatFloat(share*100, 'f', 2, 64) + "% of pixels differ", nil
		}
		dir, err := s.store("shots")
		if err != nil {
			return false, "", err
		}
		stem := filepath.Join(dir, strings.TrimSuffix(filepath.Base(baseline), ".png"))
		_ = os.WriteFile(stem+"-actual.png", raw, 0o644)
		_ = os.WriteFile(stem+"-diff.png", diff, 0o644)
		return false, strconv.FormatFloat(share*100, 'f', 2, 64) + "% of pixels differ, see " + stem + "-diff.png", nil
	}
}

func pixelDiff(want []byte, got []byte) (float64, []byte, error) {
	a, err := png.Decode(bytes.NewReader(want))
	if err != nil {
		return 1, nil, err
	}
	b, err := png.Decode(bytes.NewReader(got))
	if err != nil {
		return 1, nil, err
	}
	if a.Bounds().Size() != b.Bounds().Size() {
		return 1, nil, cli.Refused("the size is "+b.Bounds().Size().String()+", the baseline "+a.Bounds().Size().String(), "")
	}
	bounds := a.Bounds()
	marked := image.NewRGBA(bounds)
	changed := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			if far(ar, br) || far(ag, bg) || far(ab, bb) {
				changed++
				marked.Set(x, y, color.RGBA{R: 255, A: 255})
				continue
			}
			gray := uint8((ar + ag + ab) / 3 >> 8)
			marked.Set(x, y, color.RGBA{R: gray, G: gray, B: gray, A: 64})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, marked); err != nil {
		return 1, nil, err
	}
	return float64(changed) / float64(bounds.Dx()*bounds.Dy()), out.Bytes(), nil
}

func far(a uint32, b uint32) bool {
	diff := int(a>>8) - int(b>>8)
	return diff > pixelThreshold || diff < -pixelThreshold
}

func parseCount(text string) (string, int, error) {
	text = strings.TrimSpace(text)
	for _, op := range []string{">=", "<=", "==", "!=", ">", "<", "="} {
		if strings.HasPrefix(text, op) {
			number, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(text, op)))
			if err != nil {
				return "", 0, cli.Rejected("count looks like count>=3, got "+text, "")
			}
			if op == "=" {
				op = "=="
			}
			return op, number, nil
		}
	}
	number, err := strconv.Atoi(text)
	if err != nil {
		return "", 0, cli.Rejected("count looks like count>=3, got "+text, "")
	}
	return "==", number, nil
}

func compare(count int, op string, number int) bool {
	switch op {
	case ">=":
		return count >= number
	case "<=":
		return count <= number
	case ">":
		return count > number
	case "<":
		return count < number
	case "!=":
		return count != number
	}
	return count == number
}

func (s *Session) secretField(target string) bool {
	if sensitiveField.MatchString(target) {
		return true
	}
	if target == "" {
		raw, err := s.eval(`(document.activeElement || {}).type === 'password'`)
		return err == nil && string(raw) == "true"
	}
	reply, err := s.probe(target, "attr", "type")
	return err == nil && reply.Value == "password"
}
