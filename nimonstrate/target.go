package nimonstrate

import (
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
)

type box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type hit struct {
	Ref  int     `json:"ref,omitempty"`
	Box  box     `json:"box"`
	CX   float64 `json:"cx"`
	CY   float64 `json:"cy"`
	Role string  `json:"role,omitempty"`
	Name string  `json:"name,omitempty"`
	Tag  string  `json:"tag,omitempty"`
	Href string  `json:"href,omitempty"`
	Post string  `json:"post,omitempty"`
}

func parsePoint(target string) (float64, float64, bool) {
	if !strings.HasPrefix(target, "@") {
		return 0, 0, false
	}
	xs, ys, found := strings.Cut(strings.TrimPrefix(target, "@"), ",")
	if !found {
		return 0, 0, false
	}
	x, errX := strconv.ParseFloat(strings.TrimSpace(xs), 64)
	y, errY := strconv.ParseFloat(strings.TrimSpace(ys), 64)
	if errX != nil || errY != nil {
		return 0, 0, false
	}
	return x, y, true
}

func (s *Session) resolve(target string) (hit, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return hit{}, cli.Rejected("a target is needed, such as role=button[name=\"Save\"], text=\"Apply\", nim=handle, css=.foo, ref=3 or @x,y", "")
	}
	if x, y, ok := parsePoint(target); ok {
		return hit{Box: box{X: x, Y: y}, CX: x, CY: y}, nil
	}
	if strings.HasPrefix(target, "@") {
		return hit{}, cli.Rejected("coordinates look like @640,312, got "+target, "")
	}
	var found *hit
	if err := s.overlayInto(&found, "resolve", target); err != nil {
		return hit{}, err
	}
	if found == nil {
		return hit{}, &cli.Error{Code: cli.ExitRefused, Message: "nothing on the page matches " + target + ", run nimon snapshot --a11y to see what is there"}
	}
	return *found, nil
}

func (s *Session) resolveWithin(target string, timeout time.Duration) (hit, error) {
	deadline := time.Now().Add(timeout)
	for {
		found, err := s.resolve(target)
		if err == nil || cli.ExitCode(err) == cli.ExitRejected || time.Now().After(deadline) {
			return found, err
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func parseDuration(text string, fallback time.Duration) (time.Duration, error) {
	if strings.TrimSpace(text) == "" {
		return fallback, nil
	}
	if ms, err := strconv.Atoi(text); err == nil {
		return time.Duration(ms) * time.Millisecond, nil
	}
	parsed, err := time.ParseDuration(text)
	if err != nil {
		return 0, cli.Rejected(text+" is not a duration like 800ms or 2s", "")
	}
	return parsed, nil
}
