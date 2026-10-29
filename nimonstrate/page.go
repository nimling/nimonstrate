package nimonstrate

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/nimling/nimbody/cli"
)

type navigateRequest struct {
	Target  string `json:"target"`
	History string `json:"history,omitempty"`
}

type navigateReply struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

func resolveRoute(target string) (string, error) {
	target = strings.TrimSpace(target)
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "about:") || strings.HasPrefix(target, "file://") {
		return target, nil
	}
	base := strings.TrimRight(Setting("NIMON_BASE_URL"), "/")
	if base == "" {
		return "", cli.Refused("a route needs NIMON_BASE_URL, set it with nimon config set base_url=http://localhost:4200, in a local .nimon with --local after nimon config init, or pass a full url", "")
	}
	if !strings.HasPrefix(target, "/") {
		target = "/" + target
	}
	return base + target, nil
}

func (s *Session) navigate(target string) (navigateReply, error) {
	url, err := resolveRoute(target)
	if err != nil {
		return navigateReply{}, err
	}
	s.step("go", target, "")
	if err := chromedp.Run(s.ctx, chromedp.Navigate(url)); err != nil {
		return navigateReply{}, &cli.Error{Code: cli.ExitFailure, Message: "could not open " + url, Cause: err}
	}
	return s.arrived()
}

func (s *Session) history(direction string) (navigateReply, error) {
	step, known := map[string]int64{"back": -1, "forward": 1, "reload": 0}[direction]
	if !known {
		return navigateReply{}, cli.Refused("history is back, forward or reload", "")
	}
	s.step("go", direction, "")
	move := chromedp.ActionFunc(func(ctx context.Context) error {
		if step == 0 {
			return page.Reload().Do(ctx)
		}
		current, entries, err := page.GetNavigationHistory().Do(ctx)
		if err != nil {
			return err
		}
		next := current + step
		if next < 0 || next >= int64(len(entries)) {
			return cli.Refused("there is no page to go "+direction+" to", "")
		}
		return page.NavigateToHistoryEntry(entries[next].ID).Do(ctx)
	})
	if err := chromedp.Run(s.ctx, move); err != nil {
		var refused *cli.Error
		if errors.As(err, &refused) {
			return navigateReply{}, err
		}
		return navigateReply{}, &cli.Error{Code: cli.ExitFailure, Message: "could not go " + direction, Cause: err}
	}
	return s.arrived()
}

func (s *Session) arrived() (navigateReply, error) {
	s.settle(500 * time.Millisecond)
	if err := s.ensureWorld(); err != nil {
		return navigateReply{}, err
	}
	x, y := s.cursor()
	_, _ = s.overlay("cursor", x, y)
	s.armDownloads()
	s.afterAction()
	location, title := s.pageInfo()
	return navigateReply{URL: location, Title: title}, nil
}

func (s *Session) settle(quiet time.Duration) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		if err := chromedp.Run(s.ctx, chromedp.Evaluate("document.readyState", &state)); err == nil && state == "complete" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	timer := time.NewTimer(quiet)
	defer timer.Stop()
	for {
		select {
		case <-s.loaded:
			timer.Reset(quiet)
		case <-timer.C:
			return
		}
	}
}

type waitRequest struct {
	Target  string `json:"target,omitempty"`
	Text    string `json:"text,omitempty"`
	URL     string `json:"url,omitempty"`
	Idle    bool   `json:"idle,omitempty"`
	Gone    string `json:"gone,omitempty"`
	Timeout string `json:"timeout,omitempty"`
}

func (s *Session) wait(request waitRequest) (any, error) {
	timeout, err := patience(request.Timeout)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	switch {
	case request.Target != "":
		found, err := s.resolveWithin(request.Target, timeout)
		if err != nil {
			return nil, err
		}
		return found, nil
	case request.Gone != "":
		for time.Now().Before(deadline) {
			if _, err := s.resolve(request.Gone); err != nil {
				if cli.ExitCode(err) == cli.ExitRejected {
					return nil, err
				}
				return map[string]string{"gone": request.Gone}, nil
			}
			time.Sleep(150 * time.Millisecond)
		}
		return nil, cli.Refused(request.Gone+" is still on the page after "+timeout.String(), "")
	case request.Text != "":
		for time.Now().Before(deadline) {
			var present bool
			script := "document.body && document.body.innerText.includes(" + strconv.Quote(request.Text) + ")"
			if err := chromedp.Run(s.ctx, chromedp.Evaluate(script, &present)); err == nil && present {
				return map[string]string{"text": request.Text}, nil
			}
			time.Sleep(150 * time.Millisecond)
		}
		return nil, cli.Refused("the text "+strconv.Quote(request.Text)+" did not appear within "+timeout.String(), "")
	case request.URL != "":
		for time.Now().Before(deadline) {
			location, _ := s.pageInfo()
			if strings.Contains(location, request.URL) {
				return map[string]string{"url": location}, nil
			}
			time.Sleep(150 * time.Millisecond)
		}
		location, _ := s.pageInfo()
		return nil, cli.Refused("the url is "+location+", not "+request.URL+", after "+timeout.String(), "")
	case request.Idle:
		s.settle(700 * time.Millisecond)
		return map[string]bool{"idle": true}, nil
	}
	return nil, cli.Rejected("wait needs a target, --text, --url, --gone or --idle", "")
}

func (s *Session) screenshot(file string, hideOverlay bool) (string, error) {
	if file == "" {
		dir, err := s.store("shots")
		if err != nil {
			return "", err
		}
		file = filepath.Join(dir, time.Now().Format("20060102-150405.000")+".png")
	} else if !filepath.IsAbs(file) {
		file = filepath.Join(workDir(), file)
	}
	if hideOverlay {
		_, _ = s.overlay("hide", true)
		defer func() { _, _ = s.overlay("hide", false) }()
	}
	raw, err := page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatPng).Do(s.executor())
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		return "", err
	}
	return file, nil
}

func workDir() string {
	if root := ProjectRoot(); root != "" {
		return root
	}
	dir, _ := os.Getwd()
	return dir
}

type snapshotRequest struct {
	Marks bool `json:"marks"`
	A11y  bool `json:"a11y"`
	Clean bool `json:"clean"`
}

type snapshotReply struct {
	Path string `json:"path,omitempty"`
	Hits []hit  `json:"hits"`
}

func (s *Session) snapshot(request snapshotRequest) (snapshotReply, error) {
	var hits []hit
	if err := s.overlayInto(&hits, "snapshot", map[string]bool{"marks": request.Marks}); err != nil {
		return snapshotReply{}, err
	}
	s.mu.Lock()
	s.snapHits = hits
	s.mu.Unlock()
	reply := snapshotReply{Hits: hits}
	if request.A11y {
		return reply, nil
	}
	path, err := s.screenshot("", request.Clean)
	if err != nil {
		return snapshotReply{}, err
	}
	if request.Marks {
		_, _ = s.overlay("clear")
	}
	reply.Path = path
	return reply, nil
}

type captionRequest struct {
	Text string `json:"text"`
	For  string `json:"for,omitempty"`
}

func (s *Session) caption(request captionRequest) error {
	ms := 0
	if request.For != "" {
		duration, err := parseDuration(request.For, 0)
		if err != nil {
			return err
		}
		ms = int(duration / time.Millisecond)
	}
	s.step("caption", request.Text, "")
	_, err := s.overlay("caption", request.Text, ms)
	return err
}

type focusRequest struct {
	Target string  `json:"target,omitempty"`
	Off    bool    `json:"off,omitempty"`
	Dim    float64 `json:"dim,omitempty"`
	Pad    int     `json:"pad,omitempty"`
	Radius int     `json:"radius,omitempty"`
	For    string  `json:"for,omitempty"`
}

func (s *Session) focus(request focusRequest) (any, error) {
	if request.Off {
		s.step("focus", "off", "")
		_, err := s.overlay("focus", nil, map[string]any{})
		return map[string]string{"focus": "off"}, err
	}
	found, err := s.resolve(request.Target)
	if err != nil {
		return nil, err
	}
	options := map[string]any{}
	if request.Dim > 0 {
		options["dim"] = request.Dim
	}
	if request.Pad > 0 {
		options["pad"] = request.Pad
	}
	if request.Radius > 0 {
		options["radius"] = request.Radius
	}
	s.step("focus", request.Target, "")
	if _, err := s.overlay("focus", found.Box, options); err != nil {
		return nil, err
	}
	if request.For != "" {
		duration, err := parseDuration(request.For, 0)
		if err != nil {
			return nil, err
		}
		time.Sleep(duration)
		_, _ = s.overlay("focus", nil, map[string]any{})
	}
	return found, nil
}

type zoomRequest struct {
	Target   string  `json:"target,omitempty"`
	Rect     string  `json:"rect,omitempty"`
	Scale    float64 `json:"scale,omitempty"`
	Duration string  `json:"duration,omitempty"`
	Reset    bool    `json:"reset,omitempty"`
}

func (s *Session) zoom(request zoomRequest) (any, error) {
	if s.recorder == nil {
		return nil, cli.Refused("zoom is applied when the recording is composed, start one with nimon record start", "")
	}
	duration, err := parseDuration(request.Duration, 0)
	if err != nil {
		return nil, err
	}
	if duration == 0 {
		duration, _ = parseDuration(Setting("NIMON_ZOOM_DURATION"), 600*time.Millisecond)
	}
	if request.Reset {
		s.step("zoom", "reset", "")
		s.recorder.camera(nil, 1, duration)
		return map[string]string{"zoom": "reset"}, nil
	}
	scale := request.Scale
	if scale <= 0 {
		scale, _ = strconv.ParseFloat(Setting("NIMON_ZOOM_SCALE"), 64)
	}
	var target box
	if request.Rect != "" {
		parts := strings.Split(request.Rect, ",")
		if len(parts) != 4 {
			return nil, cli.Rejected("a rect looks like x,y,w,h, got "+request.Rect, "")
		}
		values := make([]float64, 4)
		for index, part := range parts {
			value, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil {
				return nil, cli.Rejected("a rect looks like x,y,w,h, got "+request.Rect, "")
			}
			values[index] = value
		}
		target = box{X: values[0], Y: values[1], W: values[2], H: values[3]}
	} else {
		found, err := s.resolve(request.Target)
		if err != nil {
			return nil, err
		}
		target = found.Box
	}
	s.step("zoom", request.Target+request.Rect, ftoa(scale))
	s.recorder.camera(&target, scale, duration)
	return map[string]any{"box": target, "scale": scale}, nil
}

type overlayRequest struct {
	What  string `json:"what"`
	On    bool   `json:"on"`
	Burst string `json:"burst,omitempty"`
	When  string `json:"when,omitempty"`
	Emoji string `json:"emoji,omitempty"`
}

func (s *Session) overlayToggle(request overlayRequest) error {
	switch request.What {
	case "keys":
		_, err := s.overlay("configure", map[string]any{"keysShow": request.On})
		return err
	case "cursor":
		size, _ := strconv.Atoi(Setting("NIMON_CURSOR_SIZE"))
		if !request.On {
			size = 0
		}
		_, err := s.overlay("configure", map[string]any{"cursorSize": size})
		return err
	case "all":
		_, err := s.overlay("show", request.On)
		return err
	case "burst":
		options := map[string]any{"burst": request.Burst}
		if request.When != "" {
			options["burstWhen"] = request.When
		}
		if request.Emoji != "" {
			options["burstEmoji"] = request.Emoji
		}
		_, err := s.overlay("configure", options)
		return err
	}
	return cli.Rejected("overlay toggles keys, cursor, all or burst", "")
}

type inspectRequest struct {
	What string `json:"what"`
}

func (s *Session) inspect(request inspectRequest) (any, error) {
	switch request.What {
	case "console":
		s.mu.Lock()
		defer s.mu.Unlock()
		return append([]logLine{}, s.console...), nil
	case "network":
		s.mu.Lock()
		defer s.mu.Unlock()
		return append([]logLine{}, s.requests...), nil
	case "a11y":
		var rows []map[string]any
		if err := s.overlayInto(&rows, "a11y"); err != nil {
			return nil, err
		}
		return rows, nil
	case "clear":
		s.mu.Lock()
		s.console, s.requests, s.exchanges = nil, nil, nil
		s.mu.Unlock()
		return map[string]bool{"cleared": true}, nil
	}
	return nil, cli.Rejected("inspect console, network, a11y or clear", "")
}

func (s *Session) handleDialog(accept bool, text string) error {
	if accept {
		if err := s.guardInput("accepting a dialog"); err != nil {
			return err
		}
	}
	params := page.HandleJavaScriptDialog(accept)
	if text != "" {
		params = params.WithPromptText(text)
	}
	if err := params.Do(s.executor()); err != nil {
		return cli.Refused("no dialog is open", "")
	}
	s.mu.Lock()
	s.dialog = ""
	s.mu.Unlock()
	return nil
}

func (s *Session) tests() ([]tagTest, error) {
	var tests []tagTest
	if err := s.overlayInto(&tests, "tests"); err != nil {
		return nil, err
	}
	return tests, nil
}

func (s *Session) step(kind string, target string, detail string) {
	s.markAction(kind)
	if s.recorder != nil {
		s.recorder.step(kind, target, detail)
	}
	s.notePost(kind, target, detail)
}

func rawString(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	return string(raw)
}
