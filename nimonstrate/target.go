package nimonstrate

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/nimling/nimbody/v2/cli"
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

type frameScope struct {
	id string
	x  float64
	y  float64
}

type frameCrossing struct {
	Owner string  `json:"owner"`
	Rest  string  `json:"rest"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

func (s *Session) frameFor(target string) (frameScope, string, error) {
	frame := frameScope{}
	for strings.Contains(target, frameEntry) {
		var crossing *frameCrossing
		if err := s.frameInto(frame, &crossing, "crossing", target); err != nil {
			return frame, "", err
		}
		if crossing == nil {
			break
		}
		child, err := s.driver.childFrame(frame.id, crossing.Owner)
		if err != nil {
			return frame, "", err
		}
		frame, target = frameScope{id: child, x: crossing.X, y: crossing.Y}, crossing.Rest
	}
	return frame, target, nil
}

func (s *Session) targetInto(result any, method string, target string, args ...any) error {
	frame, rest, err := s.frameFor(target)
	if err != nil {
		return err
	}
	return s.frameInto(frame, result, method, append([]any{rest}, args...)...)
}

const frameEntry = "enter-frame"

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
	if err := s.targetInto(&found, "resolve", target); err != nil {
		return hit{}, err
	}
	if found == nil {
		return hit{}, &cli.Error{Code: cli.ExitRefused, Message: "nothing on the page matches " + target + ", run nimon snapshot --a11y to see what is there" + s.closest(target)}
	}
	return *found, nil
}

func (s *Session) closest(target string) string {
	var rows []a11yRow
	if err := s.overlayInto(&rows, "a11y"); err != nil {
		return ""
	}
	return closestTargets(rows, target)
}

func closestTargets(rows []a11yRow, target string) string {
	part := strings.TrimSpace(target)
	if i := strings.LastIndex(part, ">>"); i >= 0 {
		part = strings.TrimSpace(part[i+2:])
	}
	kind, value, found := strings.Cut(part, "=")
	if !found {
		kind, value = "text", part
	}
	role := ""
	if strings.TrimSpace(kind) == "role" {
		var attrs string
		role, attrs, _ = strings.Cut(value, "[")
		role = strings.TrimSpace(role)
		value = ""
		if _, after, ok := strings.Cut(attrs, "name="); ok {
			if quoted, err := strconv.QuotedPrefix(after); err == nil {
				value, _ = strconv.Unquote(quoted)
			} else {
				value, _, _ = strings.Cut(after, "]")
			}
		}
	}
	value = strings.TrimSpace(value)
	if n := len(value); n > 2 && (value[0] == '"' || value[0] == '\'') && value[n-2] == value[0] && (value[n-1] == 'i' || value[n-1] == 's') {
		value = value[:n-1]
	}
	want := nameWords(strings.Trim(value, `"'/`))
	type scored struct {
		target string
		score  float64
	}
	ranked := []scored{}
	seen := map[string]bool{}
	for _, row := range rows {
		if !row.Named {
			continue
		}
		line := "role=" + row.Role + "[name=" + quoteName(strings.Join(strings.Fields(row.Name), " ")) + "]"
		if seen[line] {
			continue
		}
		seen[line] = true
		score := closeness(want, nameWords(row.Name))
		if role != "" && row.Role == role {
			score++
		}
		ranked = append(ranked, scored{line, score})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	if len(ranked) > 5 {
		ranked = ranked[:5]
	}
	if len(ranked) == 0 {
		return ""
	}
	out := "\nclosest on the page:"
	for _, one := range ranked {
		out += "\n  " + one.target
	}
	return out
}

func nameWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func closeness(want []string, name []string) float64 {
	if len(want) == 0 || len(name) == 0 {
		return 0
	}
	wanted, named := strings.Join(want, " "), strings.Join(name, " ")
	switch {
	case wanted == named:
		return 4
	case strings.Contains(named, wanted) || strings.Contains(wanted, named):
		return 3
	}
	shared := 0
	for _, w := range want {
		for _, n := range name {
			if strings.HasPrefix(n, w) || strings.HasPrefix(w, n) {
				shared++
				break
			}
		}
	}
	a, b := []rune(wanted), []rune(named)
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			next := min(row[j]+1, row[j-1]+1, diagonal+cost)
			diagonal, row[j] = row[j], next
		}
	}
	return 2*float64(shared)/float64(len(want)) + 1 - float64(row[len(b)])/float64(max(len(a), len(b)))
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
	Stable   bool   `json:"stable"`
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
	for {
		var state *targetState
		if err := s.targetInto(&state, "state", target); err != nil {
			return hit{}, err
		}
		if state != nil {
			switch {
			case !state.Visible:
				why = "it is not visible"
			case !state.Stable:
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
			message := target + " is not ready after " + limit.String() + ": " + why
			if state == nil {
				message += s.closest(target)
			}
			return hit{}, &cli.Error{Code: cli.ExitRefused, Message: message, Hint: "Run nimon look to see what the page holds, or raise --timeout."}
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
