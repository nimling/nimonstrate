package nimonstrate

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
)

const maskColor = "#FF00FF"

type expectRequest struct {
	Target        string   `json:"target"`
	Kind          string   `json:"kind"`
	Arg           string   `json:"arg,omitempty"`
	Not           bool     `json:"not,omitempty"`
	Timeout       string   `json:"timeout,omitempty"`
	Update        bool     `json:"update,omitempty"`
	IgnoreCase    bool     `json:"ignoreCase,omitempty"`
	UseInnerText  bool     `json:"useInnerText,omitempty"`
	Message       string   `json:"message,omitempty"`
	Mask          []string `json:"mask,omitempty"`
	Threshold     *float64 `json:"threshold,omitempty"`
	MaxDiffPixels *int     `json:"maxDiffPixels,omitempty"`
	MaxDiffRatio  *float64 `json:"maxDiffPixelRatio,omitempty"`
	Animations    string   `json:"animations,omitempty"`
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

type ariaReply struct {
	Found    bool   `json:"found"`
	Matches  bool   `json:"matches"`
	Received string `json:"received"`
}

type assertion func() (bool, string, error)

type textMatch struct {
	substring  bool
	normalize  bool
	ignoreCase bool
}

var regexFlags = regexp.MustCompile(`^[dgimsuvy]*$`)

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
	err := s.targetInto(&reply, "probe", target, what, arg)
	return reply, err
}

func normalizeWhiteSpace(text string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("\u200b", "", "\u00ad", "").Replace(text)), " ")
}

func textPattern(wanted string) (string, string, bool) {
	end := strings.LastIndex(wanted, "/")
	if len(wanted) < 2 || !strings.HasPrefix(wanted, "/") || end <= 0 || !regexFlags.MatchString(wanted[end+1:]) {
		return "", "", false
	}
	return wanted[1:end], wanted[end+1:], true
}

func matchText(actual string, wanted string, how textMatch) (bool, error) {
	if pattern, flags, ok := textPattern(wanted); ok {
		inline := ""
		for _, flag := range "ism" {
			if strings.ContainsRune(flags, flag) || (flag == 'i' && how.ignoreCase) {
				inline += string(flag)
			}
		}
		if inline != "" {
			pattern = "(?" + inline + ")" + pattern
		}
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return false, cli.Rejected("unreadable pattern "+wanted+": "+err.Error(), "")
		}
		return compiled.MatchString(actual), nil
	}
	normal := func(text string) string {
		if how.normalize {
			text = normalizeWhiteSpace(text)
		}
		if how.ignoreCase {
			text = strings.ToLower(text)
		}
		return text
	}
	if how.substring {
		return strings.Contains(normal(actual), normal(wanted)), nil
	}
	return normal(actual) == normal(wanted), nil
}

func matchSequence(actual []string, wanted []string, how textMatch, sameLength bool) (bool, error) {
	if sameLength && len(actual) != len(wanted) {
		return false, nil
	}
	next := 0
	for _, one := range actual {
		if next == len(wanted) {
			break
		}
		held, err := matchText(one, wanted[next], how)
		if err != nil {
			return false, err
		}
		if held {
			next++
		}
	}
	return next == len(wanted), nil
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
		if reply.Value == "error" {
			return false, "", cli.Refused(target+" is not a checkbox or radio button", "")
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

func wantedList(arg string) ([]string, bool, error) {
	if !strings.HasPrefix(strings.TrimSpace(arg), "[") {
		return nil, false, nil
	}
	var list []string
	if err := json.Unmarshal([]byte(arg), &list); err != nil {
		return nil, true, cli.Rejected("a list is a json array of strings, a string in /slashes/ a regular expression, got "+arg, "")
	}
	return list, true, nil
}

func expectedURL(arg string) (string, error) {
	if _, _, ok := textPattern(arg); ok || !strings.HasPrefix(arg, "/") {
		return arg, nil
	}
	return resolveRoute(arg)
}

func (s *Session) assertion(request expectRequest) (assertion, error) {
	target, arg := request.Target, request.Arg
	whole := onPage(target)
	normalized := textMatch{normalize: true, ignoreCase: request.IgnoreCase}
	exact := textMatch{ignoreCase: request.IgnoreCase}
	switch request.Kind {
	case "visible", "hidden", "enabled", "disabled", "editable", "checked", "unchecked", "focused", "empty":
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
		case "checked":
			if arg == "indeterminate" {
				what = "indeterminate"
			} else if arg != "" {
				return nil, cli.Rejected("checked takes nothing or checked:indeterminate, got "+arg, "")
			}
		}
		return s.flag(target, what, wanted), nil
	case "in-viewport":
		ratio := 0.0
		if arg != "" {
			parsed, err := strconv.ParseFloat(arg, 64)
			if err != nil || parsed < 0 || parsed > 1 {
				return nil, cli.Rejected("in-viewport takes a ratio from 0 to 1, in-viewport:0.5, got "+arg, "")
			}
			ratio = parsed
		}
		return func() (bool, string, error) {
			reply, err := s.probe(target, "in-viewport", "")
			if err != nil || !reply.Found {
				return false, "not on the page", err
			}
			share, _ := reply.Value.(float64)
			return share > 0 && share > ratio-1e-9, "viewport ratio " + probeText(share), nil
		}, nil
	case "text", "contain-text":
		how := normalized
		how.substring = request.Kind == "contain-text"
		if list, isList, err := wantedList(arg); isList {
			if err != nil {
				return nil, err
			}
			return func() (bool, string, error) {
				var texts []string
				frame, rest, err := s.frameFor(target)
				if err == nil {
					err = s.frameInto(frame, &texts, "texts", rest, request.UseInnerText)
				}
				if err != nil {
					return false, "", err
				}
				ok, err := matchSequence(texts, list, how, !how.substring)
				raw, _ := json.Marshal(texts)
				return ok, string(raw), err
			}, nil
		}
		if whole {
			return func() (bool, string, error) {
				body, err := s.pageValue("document.body ? document.body.innerText : ''")
				if err != nil {
					return false, "", err
				}
				ok, err := matchText(body, arg, how)
				return ok, "the page text", err
			}, nil
		}
		inner := ""
		if request.UseInnerText {
			inner = "inner"
		}
		return s.read(target, "text", inner, func(actual string) (bool, error) { return matchText(actual, arg, how) }), nil
	case "value", "id", "role":
		return s.read(target, request.Kind, "", func(actual string) (bool, error) { return matchText(actual, arg, exact) }), nil
	case "accessible-name", "accessible-description":
		return s.read(target, request.Kind, "", func(actual string) (bool, error) { return matchText(actual, arg, normalized) }), nil
	case "values":
		list, isList, err := wantedList(arg)
		if err != nil || !isList {
			return nil, cli.Rejected(`values takes a json array, values:["red","green"]`, "")
		}
		return func() (bool, string, error) {
			reply, err := s.probe(target, "values", "")
			if err != nil || !reply.Found {
				return false, "not on the page", err
			}
			raw, _ := json.Marshal(reply.Value)
			var values []string
			if err := json.Unmarshal(raw, &values); err != nil {
				return false, "", err
			}
			if len(values) != len(list) {
				return false, string(raw), nil
			}
			for index, value := range values {
				if held, err := matchText(value, list[index], exact); err != nil || !held {
					return false, string(raw), err
				}
			}
			return true, string(raw), nil
		}, nil
	case "js-property":
		name, wanted, found := strings.Cut(arg, "=")
		var expected any
		if !found || json.Unmarshal([]byte(wanted), &expected) != nil {
			return nil, cli.Rejected(`js-property looks like js-property:checked=true or js-property:dataset.state="open", the value in json`, "")
		}
		return func() (bool, string, error) {
			reply, err := s.probe(target, "js-property", name)
			if err != nil || !reply.Found {
				return false, "not on the page", err
			}
			raw, _ := json.Marshal(reply.Value)
			return reflect.DeepEqual(reply.Value, expected), string(raw), nil
		}, nil
	case "attr":
		name, wanted, compared := strings.Cut(arg, "=")
		return s.read(target, "attr", name, func(actual string) (bool, error) {
			if !compared {
				return true, nil
			}
			return matchText(actual, strings.Trim(wanted, "'\""), exact)
		}), nil
	case "class", "contain-class":
		if request.Kind == "contain-class" {
			if _, _, ok := textPattern(arg); ok {
				return nil, cli.Rejected("contain-class takes class names, not a regular expression", "")
			}
		}
		return s.read(target, "class", "", func(actual string) (bool, error) {
			if strings.HasPrefix(arg, "/") {
				return matchText(actual, arg, textMatch{substring: true})
			}
			tokens := strings.Fields(actual)
			for _, name := range strings.Fields(arg) {
				held := false
				for _, token := range tokens {
					held = held || token == name
				}
				if !held {
					return false, nil
				}
			}
			return true, nil
		}), nil
	case "css":
		property, wanted, found := strings.Cut(arg, "=")
		if !found {
			return nil, cli.Rejected("css looks like css:color=rgb(0, 0, 0)", "")
		}
		return s.read(target, "css", strings.TrimSpace(property), func(actual string) (bool, error) {
			return matchText(actual, strings.Trim(strings.TrimSpace(wanted), "'\""), exact)
		}), nil
	case "count":
		op, number, err := parseCount(arg)
		if err != nil {
			return nil, err
		}
		return func() (bool, string, error) {
			var count int
			if err := s.targetInto(&count, "count", target); err != nil {
				return false, "", err
			}
			return compare(count, op, number), strconv.Itoa(count) + " matches", nil
		}, nil
	case "url", "title":
		wanted, how := arg, normalized
		if request.Kind == "url" {
			resolved, err := expectedURL(arg)
			if err != nil {
				return nil, err
			}
			wanted, how = resolved, exact
			if _, _, ok := textPattern(wanted); !ok && strings.Contains(wanted, "*") {
				glob, err := urlMatcher(wanted)
				if err != nil {
					return nil, cli.Rejected("unreadable url pattern "+wanted, "")
				}
				wanted = "/" + glob.String() + "/"
			}
		}
		return func() (bool, string, error) {
			location, title := s.pageInfo()
			actual := location
			if request.Kind == "title" {
				actual = title
			}
			ok, err := matchText(actual, wanted, how)
			return ok, strconv.Quote(actual), err
		}, nil
	case "aria":
		if strings.TrimSpace(arg) == "" {
			return nil, cli.Rejected("aria takes the YAML of an aria snapshot, aria:'- heading \"Shop\"' or aria:@file.yml", "")
		}
		return func() (bool, string, error) {
			var reply ariaReply
			if err := s.targetInto(&reply, "matchAria", orDefault(target, "page"), arg); err != nil {
				return false, "", cli.Rejected(strings.TrimPrefix(err.Error(), "overlay: "), "")
			}
			if !reply.Found {
				return false, "not on the page", nil
			}
			return reply.Matches, "\n" + reply.Received, nil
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
		contains := textMatch{substring: true, ignoreCase: request.IgnoreCase}
		if _, err := matchText("", arg, contains); err != nil {
			return nil, err
		}
		return func() (bool, string, error) {
			s.mu.Lock()
			lines := append([]logLine{}, s.console...)
			s.mu.Unlock()
			for _, line := range lines {
				ok, err := matchText(line.Text, arg, contains)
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
		return s.screenshotAssertion(request), nil
	}
	return nil, cli.Rejected("expect visible, hidden, enabled, disabled, editable, checked, checked:indeterminate, unchecked, focused, empty, in-viewport[:ratio], text:, contain-text:, value:, values:, id:, role:, accessible-name:, accessible-description:, js-property:<name>=<json>, attr:, class:, contain-class:, css:, count<op><n>, url:, title:, aria:, js:, console: or screenshot:", "")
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
			if request.Message != "" {
				message = request.Message + "\n" + message
			}
			return nil, &cli.Error{Code: cli.ExitFailure, Message: message}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *Session) capture(target string, mask []string, animations string) ([]byte, error) {
	if animations != "" && animations != "allow" && animations != "disabled" {
		return nil, cli.Rejected("--animations is allow or disabled, got "+animations, "")
	}
	_, _ = s.overlay("hide", true)
	defer func() { _, _ = s.overlay("hide", false) }()
	if _, err := s.overlay("prepareForScreenshots", animations == "disabled", true); err != nil {
		return nil, err
	}
	defer func() { _, _ = s.overlay("cleanupScreenshots") }()
	if len(mask) > 0 {
		if _, err := s.overlay("mask", mask, maskColor); err != nil {
			return nil, err
		}
		defer func() { _, _ = s.overlay("mask", []string{}, maskColor) }()
	}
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

type compareOptions struct {
	threshold     float64
	maxDiffPixels *int
	maxDiffRatio  *float64
}

func (s *Session) screenshotAssertion(request expectRequest) assertion {
	baseline := request.Arg
	options := compareOptions{threshold: 0.2, maxDiffPixels: request.MaxDiffPixels, maxDiffRatio: request.MaxDiffRatio}
	if request.Threshold != nil {
		options.threshold = *request.Threshold
	}
	return func() (bool, string, error) {
		raw, err := s.capture(request.Target, request.Mask, request.Animations)
		if err != nil {
			return false, "", err
		}
		if err := os.MkdirAll(filepath.Dir(baseline), 0o755); err != nil {
			return false, "", err
		}
		stored, err := os.ReadFile(baseline)
		if os.IsNotExist(err) || request.Update {
			if err := os.WriteFile(baseline, raw, 0o644); err != nil {
				return false, "", err
			}
			if request.Update {
				return true, "wrote " + baseline, nil
			}
			return false, "", cli.Refused("no baseline yet, wrote "+baseline, "Look at it, then run again; --update-snapshots rewrites a baseline.")
		}
		if err != nil {
			return false, "", err
		}
		problem, diff, err := compareImages(stored, raw, options)
		if err != nil {
			return false, err.Error(), nil
		}
		if problem == "" {
			return true, "the screenshot matches", nil
		}
		dir, err := s.store("shots")
		if err != nil {
			return false, "", err
		}
		stem := filepath.Join(dir, strings.TrimSuffix(filepath.Base(baseline), ".png"))
		_ = os.WriteFile(stem+"-actual.png", raw, 0o644)
		_ = os.WriteFile(stem+"-diff.png", diff, 0o644)
		return false, problem + " see " + stem + "-diff.png", nil
	}
}

func pixels(raw []byte) (*image.NRGBA, error) {
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, decoded.Bounds().Dx(), decoded.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return out, nil
}

func padImage(picture *image.NRGBA, width int, height int) *image.NRGBA {
	if picture.Rect.Dx() == width && picture.Rect.Dy() == height {
		return picture
	}
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(out, picture.Rect, picture, image.Point{}, draw.Src)
	return out
}

func compareImages(expectedRaw []byte, actualRaw []byte, options compareOptions) (string, []byte, error) {
	if !bytes.HasPrefix(expectedRaw, []byte("\x89PNG\r\n\x1a\n")) {
		return "", nil, cli.Refused("could not decode the baseline as png", "")
	}
	expected, err := pixels(expectedRaw)
	if err != nil {
		return "", nil, err
	}
	actual, err := pixels(actualRaw)
	if err != nil {
		return "", nil, err
	}
	width, height := max(expected.Rect.Dx(), actual.Rect.Dx()), max(expected.Rect.Dy(), actual.Rect.Dy())
	sizes := ""
	if expected.Rect.Dx() != actual.Rect.Dx() || expected.Rect.Dy() != actual.Rect.Dy() {
		sizes = "Expected an image " + strconv.Itoa(expected.Rect.Dx()) + "px by " + strconv.Itoa(expected.Rect.Dy()) + "px, received " + strconv.Itoa(actual.Rect.Dx()) + "px by " + strconv.Itoa(actual.Rect.Dy()) + "px. "
	}
	expectedWidth, expectedHeight := expected.Rect.Dx(), expected.Rect.Dy()
	expected, actual = padImage(expected, width, height), padImage(actual, width, height)
	diff := image.NewNRGBA(image.Rect(0, 0, width, height))
	count := pixelmatch(expected.Pix, actual.Pix, diff.Pix, width, height, options.threshold)
	limit := 0.0
	switch {
	case options.maxDiffPixels != nil && options.maxDiffRatio != nil:
		limit = math.Min(float64(*options.maxDiffPixels), float64(expectedWidth*expectedHeight)**options.maxDiffRatio)
	case options.maxDiffPixels != nil:
		limit = float64(*options.maxDiffPixels)
	case options.maxDiffRatio != nil:
		limit = float64(expectedWidth*expectedHeight) * *options.maxDiffRatio
	}
	ratio := math.Ceil(float64(count)/float64(expectedWidth*expectedHeight)*100) / 100
	mismatch := ""
	if float64(count) > limit {
		mismatch = strconv.Itoa(count) + " pixels (ratio " + strconv.FormatFloat(ratio, 'f', 2, 64) + " of all image pixels) are different."
	}
	if sizes == "" && mismatch == "" {
		return "", nil, nil
	}
	var out bytes.Buffer
	if err := png.Encode(&out, diff); err != nil {
		return "", nil, err
	}
	return sizes + mismatch, out.Bytes(), nil
}

func pixelmatch(img1 []byte, img2 []byte, output []byte, width int, height int, threshold float64) int {
	identical := bytes.Equal(img1, img2)
	if identical {
		for i := 0; i < width*height; i++ {
			grayPixel(img1, 4*i, 0.1, output)
		}
		return 0
	}
	maxDelta := 35215 * threshold * threshold
	diff := 0
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pos := (y*width + x) * 4
			delta := colorDelta(img1, img2, pos, pos, false)
			switch {
			case math.Abs(delta) <= maxDelta:
				grayPixel(img1, pos, 0.1, output)
			case antialiased(img1, x, y, width, height, img2) || antialiased(img2, x, y, width, height, img1):
				setPixel(output, pos, color.NRGBA{R: 255, G: 255, A: 255})
			default:
				setPixel(output, pos, color.NRGBA{R: 255, A: 255})
				diff++
			}
		}
	}
	return diff
}

func antialiased(img []byte, x1 int, y1 int, width int, height int, img2 []byte) bool {
	x0, y0 := max(x1-1, 0), max(y1-1, 0)
	x2, y2 := min(x1+1, width-1), min(y1+1, height-1)
	pos := (y1*width + x1) * 4
	zeroes := 0
	if x1 == x0 || x1 == x2 || y1 == y0 || y1 == y2 {
		zeroes = 1
	}
	least, most := 0.0, 0.0
	var minX, minY, maxX, maxY int
	for x := x0; x <= x2; x++ {
		for y := y0; y <= y2; y++ {
			if x == x1 && y == y1 {
				continue
			}
			delta := colorDelta(img, img, pos, (y*width+x)*4, true)
			switch {
			case delta == 0:
				zeroes++
				if zeroes > 2 {
					return false
				}
			case delta < least:
				least, minX, minY = delta, x, y
			case delta > most:
				most, maxX, maxY = delta, x, y
			}
		}
	}
	if least == 0 || most == 0 {
		return false
	}
	return (manySiblings(img, minX, minY, width, height) && manySiblings(img2, minX, minY, width, height)) || (manySiblings(img, maxX, maxY, width, height) && manySiblings(img2, maxX, maxY, width, height))
}

func manySiblings(img []byte, x1 int, y1 int, width int, height int) bool {
	x0, y0 := max(x1-1, 0), max(y1-1, 0)
	x2, y2 := min(x1+1, width-1), min(y1+1, height-1)
	pos := (y1*width + x1) * 4
	zeroes := 0
	if x1 == x0 || x1 == x2 || y1 == y0 || y1 == y2 {
		zeroes = 1
	}
	for x := x0; x <= x2; x++ {
		for y := y0; y <= y2; y++ {
			if x == x1 && y == y1 {
				continue
			}
			other := (y*width + x) * 4
			if bytes.Equal(img[pos:pos+4], img[other:other+4]) {
				zeroes++
			}
			if zeroes > 2 {
				return true
			}
		}
	}
	return false
}

func blend(c float64, a float64) float64 {
	return 255 + (c-255)*a
}

func rgb2y(r float64, g float64, b float64) float64 {
	return r*0.29889531 + g*0.58662247 + b*0.11448223
}

func colorDelta(img1 []byte, img2 []byte, k int, m int, yOnly bool) float64 {
	r1, g1, b1, a1 := float64(img1[k]), float64(img1[k+1]), float64(img1[k+2]), float64(img1[k+3])
	r2, g2, b2, a2 := float64(img2[m]), float64(img2[m+1]), float64(img2[m+2]), float64(img2[m+3])
	if a1 == a2 && r1 == r2 && g1 == g2 && b1 == b2 {
		return 0
	}
	if a1 < 255 {
		a1 /= 255
		r1, g1, b1 = blend(r1, a1), blend(g1, a1), blend(b1, a1)
	}
	if a2 < 255 {
		a2 /= 255
		r2, g2, b2 = blend(r2, a2), blend(g2, a2), blend(b2, a2)
	}
	y1, y2 := rgb2y(r1, g1, b1), rgb2y(r2, g2, b2)
	y := y1 - y2
	if yOnly {
		return y
	}
	i := (r1*0.59597799 - g1*0.2741761 - b1*0.32180189) - (r2*0.59597799 - g2*0.2741761 - b2*0.32180189)
	q := (r1*0.21147017 - g1*0.52261711 + b1*0.31114694) - (r2*0.21147017 - g2*0.52261711 + b2*0.31114694)
	delta := 0.5053*y*y + 0.299*i*i + 0.1957*q*q
	if y1 > y2 {
		return -delta
	}
	return delta
}

func setPixel(output []byte, pos int, value color.NRGBA) {
	output[pos], output[pos+1], output[pos+2], output[pos+3] = value.R, value.G, value.B, value.A
}

func grayPixel(img []byte, i int, alpha float64, output []byte) {
	value := uint8(blend(rgb2y(float64(img[i]), float64(img[i+1]), float64(img[i+2])), alpha*float64(img[i+3])/255))
	setPixel(output, i, color.NRGBA{R: value, G: value, B: value, A: 255})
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
