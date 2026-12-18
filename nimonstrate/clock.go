package nimonstrate

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

//go:embed clock.js
var clockSource string

var (
	ticksPattern = regexp.MustCompile(`^(\d\d:){0,2}\d\d?$`)
	timeLayouts  = []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", time.RFC1123, time.RFC1123Z, "Mon Jan 2 2006 15:04:05 GMT-0700", "January 2, 2006 15:04:05", "January 2, 2006"}
)

type clockRequest struct {
	Action string          `json:"action"`
	Value  json.RawMessage `json:"value,omitempty"`
}

func parseTicks(value json.RawMessage) (int64, error) {
	var number float64
	if json.Unmarshal(value, &number) == nil {
		return int64(number), nil
	}
	var text string
	if json.Unmarshal(value, &text) != nil || text == "" {
		return 0, nil
	}
	parts := strings.Split(text, ":")
	if len(parts) > 3 || !ticksPattern.MatchString(text) {
		return 0, cli.Rejected("Clock only understands numbers, 'mm:ss' and 'hh:mm:ss'", "")
	}
	var millis int64
	for index := len(parts) - 1; index >= 0; index-- {
		parsed, _ := strconv.Atoi(parts[index])
		if parsed >= 60 {
			return 0, cli.Rejected("Invalid time "+text, "")
		}
		weight := int64(1)
		for step := 0; step < len(parts)-1-index; step++ {
			weight *= 60
		}
		millis += int64(parsed) * weight
	}
	return millis * 1000, nil
}

func parseTime(value json.RawMessage) (int64, error) {
	var number float64
	if json.Unmarshal(value, &number) == nil {
		return int64(number), nil
	}
	var text string
	if json.Unmarshal(value, &text) != nil || text == "" {
		return 0, nil
	}
	if parsed, err := strconv.ParseFloat(text, 64); err == nil {
		return int64(parsed), nil
	}
	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed.UnixMilli(), nil
		}
	}
	return 0, cli.Rejected("Invalid date: "+text, "")
}

func (s *Session) clockEnsure() error {
	s.mu.Lock()
	installed := len(s.clockScripts) > 0
	s.mu.Unlock()
	if installed {
		return nil
	}
	name := "chromium"
	if s.firefox() {
		name = "firefox"
	}
	script := "(() => {\nconst module = {};\n" + clockSource + "\nif (!globalThis.__pwClock)\n  globalThis.__pwClock = (module.exports.inject())(globalThis, " + strconv.Quote(name) + ");\n})();"
	id, err := s.driver.addScript(script)
	if err != nil {
		return err
	}
	if err := s.pageEval(script, nil); err != nil {
		return err
	}
	s.mu.Lock()
	s.clockScripts = append(s.clockScripts, id)
	s.mu.Unlock()
	return nil
}

func (s *Session) clockRun(call string, logged string) error {
	if err := s.clockEnsure(); err != nil {
		return err
	}
	id, err := s.driver.addScript("globalThis.__pwClock.controller.log(" + logged + ")")
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.clockScripts = append(s.clockScripts, id)
	s.mu.Unlock()
	return s.pageEval("globalThis.__pwClock.controller."+call, nil)
}

func (s *Session) clock(request clockRequest) (map[string]string, error) {
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	reply := map[string]string{"clock": request.Action}
	timed := func(parse func(json.RawMessage) (int64, error)) (string, error) {
		millis, err := parse(request.Value)
		return strconv.FormatInt(millis, 10), err
	}
	switch request.Action {
	case "install":
		stamp := now
		if len(request.Value) > 0 {
			given, err := timed(parseTime)
			if err != nil {
				return nil, err
			}
			stamp = given
		}
		reply["time"] = stamp
		return reply, s.clockRun("install("+stamp+")", "'install', "+now+", "+stamp)
	case "fastForward", "runFor":
		ticks, err := timed(parseTicks)
		if err != nil {
			return nil, err
		}
		return reply, s.clockRun(request.Action+"("+ticks+")", "'"+request.Action+"', "+now+", "+ticks)
	case "pauseAt", "setFixedTime", "setSystemTime":
		stamp, err := timed(parseTime)
		if err != nil {
			return nil, err
		}
		return reply, s.clockRun(request.Action+"("+stamp+")", "'"+request.Action+"', "+now+", "+stamp)
	case "resume":
		return reply, s.clockRun("resume()", "'resume', "+now)
	case "uninstall":
		s.mu.Lock()
		ids := s.clockScripts
		s.clockScripts = nil
		s.mu.Unlock()
		for _, id := range ids {
			_ = s.driver.removeScript(id)
		}
		if len(ids) > 0 {
			_ = s.pageEval("globalThis.__pwClock && globalThis.__pwClock.controller.uninstall()", nil)
		}
		return reply, nil
	}
	return nil, cli.Rejected("clock is install, fastForward, runFor, pauseAt, resume, setFixedTime, setSystemTime or uninstall, got "+request.Action, "")
}

var clockCmd = &cobra.Command{
	Use:     "clock",
	Short:   "Control the time the page sees, after Playwright's page.clock: install a fake clock, move it forward, pause it at a time, resume it or fix the time",
	GroupID: groupBrowser,
}

func init() {
	ops["clock"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[clockRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.clock(request)
	}
	for _, action := range []struct {
		name    string
		short   string
		arg     string
		need    bool
		example string
	}{
		{"install", "Install the fake clock at a time, a number of milliseconds or a date, the real time when none is given; timers and Date follow it from the next navigation too", "[time]", false, "2024-02-02T08:00:00"},
		{"fastForward", "Jump the clock forward by ticks, a number of milliseconds or mm:ss or hh:mm:ss, firing every due timer once", "<ticks>", true, "30:00"},
		{"runFor", "Advance the clock by ticks, firing every timer on the way in order", "<ticks>", true, "5000"},
		{"pauseAt", "Jump the clock to a time and stop it there until resumed", "<time>", true, "2024-02-02T10:00:00"},
		{"resume", "Let the paused clock run in real time again", "", false, ""},
		{"setFixedTime", "Make Date.now() return this time always, while timers run on", "<time>", true, "2024-02-02T10:00:00"},
		{"setSystemTime", "Set the time Date.now() starts from, and let it run on", "<time>", true, "2024-02-02T10:00:00"},
		{"uninstall", "Remove the fake clock and the times it moved to, so the page keeps real time from its next navigation on", "", false, ""},
	} {
		name, need, example := action.name, action.need, action.example
		clockCmd.AddCommand(&cobra.Command{
			Use:     name + " " + action.arg,
			Short:   action.short,
			Example: strings.TrimSpace("  nimon clock " + name + " " + example),
			Args: func(cmd *cobra.Command, args []string) error {
				if need {
					return cobra.ExactArgs(1)(cmd, args)
				}
				return cobra.MaximumNArgs(1)(cmd, args)
			},
			RunE: func(cmd *cobra.Command, args []string) error {
				request := clockRequest{Action: name}
				if len(args) == 1 {
					raw, err := json.Marshal(args[0])
					if err != nil {
						return err
					}
					request.Value = raw
				}
				return remote("clock", request)(cmd, args)
			},
		})
	}
	rootCmd.AddCommand(clockCmd)
}
