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

const defaultTimeout = "5s"

type need int

const (
	needVisible need = iota
	needReceives
	needEnabled
	needEditable
)

type targetState struct {
	hit
	Visible  bool   `json:"visible"`
	Enabled  bool   `json:"enabled"`
	Editable bool   `json:"editable"`
	Receives bool   `json:"receives"`
	Covered  string `json:"covered"`
}

func patience(timeout string) (time.Duration, error) {
	if timeout == "" {
		timeout = Setting("NIMON_TIMEOUT")
	}
	return parseDuration(timeout, 5*time.Second)
}

func (s *Session) actionable(target string, wanted need, timeout string) (hit, error) {
	if x, y, ok := parsePoint(target); ok {
		return hit{Box: box{X: x, Y: y}, CX: x, CY: y}, nil
	}
	if strings.HasPrefix(strings.TrimSpace(target), "@") || strings.TrimSpace(target) == "" {
		return s.resolve(target)
	}
	limit, err := patience(timeout)
	if err != nil {
		return hit{}, err
	}
	deadline := time.Now().Add(limit)
	why := "nothing on the page matches it"
	var last *box
	for {
		var state *targetState
		if err := s.overlayInto(&state, "state", target); err != nil {
			return hit{}, err
		}
		if state != nil {
			still := last != nil && *last == state.Box
			last = &state.Box
			switch {
			case !state.Visible:
				why = "it is not visible"
			case !still:
				why = "it is still moving"
			case wanted >= needEnabled && !state.Enabled:
				why = "it is disabled"
			case wanted == needEditable && !state.Editable:
				why = "it is not editable"
			case wanted >= needReceives && !state.Receives:
				why = "another element, " + state.Covered + ", would receive the click"
			default:
				return state.hit, nil
			}
		}
		if time.Now().After(deadline) {
			return hit{}, &cli.Error{Code: cli.ExitRefused, Message: target + " is not ready after " + limit.String() + ": " + why, Hint: "Run nimon look to see what the page holds, or raise --timeout."}
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func findHits(hits []hit, query string) []hit {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return hits
	}
	out := []hit{}
	for _, one := range hits {
		text := strings.ToLower(one.Role + " " + one.Name + " " + one.Href + " " + one.Tag)
		all := true
		for _, word := range words {
			all = all && strings.Contains(text, word)
		}
		if all {
			out = append(out, one)
		}
	}
	return out
}
