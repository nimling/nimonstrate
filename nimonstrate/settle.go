package nimonstrate

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

const settleScript = `(() => {
	const shown = (e) => { const r = e.getBoundingClientRect(); if (r.width === 0 || r.height === 0) return false; const s = getComputedStyle(e); return s.visibility !== 'hidden' && s.display !== 'none' && Number(s.opacity) > 0.05; };
	const animations = document.getAnimations ? document.getAnimations().filter((a) => a.playState === 'running' && !(a.effect && a.effect.getTiming && a.effect.getTiming().iterations === Infinity)).length : 0;
	const busy = Array.from(document.querySelectorAll('[aria-busy="true"]')).filter(shown).length;
	const spinners = Array.from(document.querySelectorAll('[role="progressbar"], [class*="spinner" i], [class*="loader" i], [class*="skeleton" i], [class*="shimmer" i], [class*="is-loading" i]')).filter(shown).length;
	const images = Array.from(document.images).filter((i) => !i.complete && shown(i)).length;
	const shape = document.documentElement.scrollHeight + ':' + document.getElementsByTagName('*').length;
	return { animations, busy, spinners, images, fonts: document.fonts ? document.fonts.status : 'loaded', ready: document.readyState, shape };
})()`

type visualState struct {
	Animations int    `json:"animations"`
	Busy       int    `json:"busy"`
	Spinners   int    `json:"spinners"`
	Images     int    `json:"images"`
	Fonts      string `json:"fonts"`
	Ready      string `json:"ready"`
	Shape      string `json:"shape"`
}

func (v visualState) still() bool {
	return v.Animations == 0 && v.Busy == 0 && v.Spinners == 0 && v.Images == 0 && v.Fonts == "loaded" && v.Ready == "complete"
}

func (s *Session) settleVisual(limit time.Duration) visualState {
	if limit == 0 {
		s.mu.Lock()
		limit = s.settleBy
		s.mu.Unlock()
	}
	if limit <= 0 {
		return visualState{}
	}
	deadline := time.Now().Add(limit)
	var last visualState
	stable := 0
	for {
		var state visualState
		if err := chromedp.Run(s.ctx, chromedp.Evaluate(settleScript, &state)); err != nil {
			return state
		}
		if state.still() && state.Shape == last.Shape {
			stable++
		} else {
			stable = 0
		}
		last = state
		if stable >= 2 || time.Now().After(deadline) {
			return state
		}
		time.Sleep(80 * time.Millisecond)
	}
}

type paceRequest struct {
	Mode    string `json:"mode,omitempty"`
	Instant string `json:"instant,omitempty"`
	Cursor  string `json:"cursor,omitempty"`
	Typing  string `json:"typing,omitempty"`
	Settle  string `json:"settle,omitempty"`
	Hold    string `json:"hold,omitempty"`
}

type paceReply struct {
	Mode    string  `json:"mode"`
	Instant bool    `json:"instant"`
	Cursor  float64 `json:"cursor"`
	Typing  string  `json:"typing"`
	Settle  string  `json:"settle"`
	Hold    string  `json:"hold"`
}

var pace paceRequest

var paceCmd = &cobra.Command{
	Use:     "pace [fast|human]",
	Short:   "The pace of the session: fast, the default, or human, the paced cursor and typing a recording uses; flags tune the speed, typing, settle and hold, bare prints them",
	Example: "  nimon pace human\n  nimon pace fast\n  nimon pace --typing 80ms",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := pace
		if len(args) == 1 {
			request.Mode = args[0]
		}
		return remote("pace", request)(cmd, args)
	},
}

var stillCmd = &cobra.Command{
	Use:         "still [--for 4s]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Wait until animations, transitions, spinners, busy regions, images and fonts have finished and the layout holds",
	GroupID:     groupBrowser,
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("still", paceRequest{Settle: stillFor})(cmd, args)
	},
}

var stillFor string

func init() {
	ops["pace"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[paceRequest](payload)
		if err != nil {
			return nil, err
		}
		switch request.Mode {
		case paceFast, paceHuman:
			s.applyPace(request.Mode == paceHuman)
		case "":
		default:
			return nil, cli.Rejected("pace is fast or human, got "+request.Mode, "")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		switch request.Instant {
		case "on", "true":
			s.instant = true
		case "off", "false":
			s.instant = false
		case "":
		default:
			return nil, cli.Rejected("--instant is on or off", "")
		}
		if request.Cursor != "" {
			speed, err := strconv.ParseFloat(request.Cursor, 64)
			if err != nil || speed <= 0 {
				return nil, cli.Rejected("--speed is a multiplier above zero, such as 0.5 or 2", "")
			}
			s.speed = speed
		}
		for _, item := range []struct {
			value  string
			target *time.Duration
		}{{request.Typing, &s.typing}, {request.Settle, &s.settleBy}, {request.Hold, &s.hold}} {
			if item.value == "" {
				continue
			}
			parsed, err := parseDuration(item.value, 0)
			if err != nil {
				return nil, err
			}
			*item.target = parsed
		}
		return paceReply{Mode: map[bool]string{true: paceHuman, false: paceFast}[s.human], Instant: s.instant, Cursor: s.speed, Typing: s.typing.String(), Settle: s.settleBy.String(), Hold: s.hold.String()}, nil
	}
	ops["still"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[paceRequest](payload)
		if err != nil {
			return nil, err
		}
		limit, err := parseDuration(request.Settle, 0)
		if err != nil {
			return nil, err
		}
		if limit == 0 {
			limit = settingDuration("NIMON_SETTLE", 4*time.Second)
		}
		started := time.Now()
		state := s.settleVisual(limit)
		return map[string]any{"still": state.still(), "waited": time.Since(started).Round(time.Millisecond).String(), "state": state}, nil
	}
	paceCmd.Flags().StringVar(&pace.Instant, "instant", "", "on: the cursor jumps, text lands at once and recordings do not hold; off: natural motion")
	paceCmd.Flags().StringVar(&pace.Cursor, "speed", "", "cursor speed multiplier, 1 is natural, 0.5 slower, 2 faster")
	paceCmd.Flags().StringVar(&pace.Typing, "typing", "", "delay between typed keys, such as 80ms")
	paceCmd.Flags().StringVar(&pace.Settle, "settle", "", "the longest an action waits for the page to go still, 0 turns it off")
	paceCmd.Flags().StringVar(&pace.Hold, "hold", "", "how long a recording holds on each settled result")
	stillCmd.Flags().StringVar(&stillFor, "for", "", "the longest to wait, NIMON_SETTLE by default")
	rootCmd.AddCommand(paceCmd, stillCmd)
}

const (
	paceFast  = "fast"
	paceHuman = "human"
)

func human() bool {
	return Setting("NIMON_PACE") == paceHuman
}

func (s *Session) applyPace(paced bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.human = paced
	s.instant = !paced
	if !paced {
		s.typing, s.settleBy, s.hold = 0, 0, 0
		return
	}
	s.typing = settingDuration("NIMON_TYPING_DELAY", 40*time.Millisecond)
	s.settleBy = settingDuration("NIMON_SETTLE", 4*time.Second)
	s.hold = settingDuration("NIMON_RECORD_HOLD", 400*time.Millisecond)
}

func instantFor(cmd *cobra.Command) func() {
	if human() {
		return func() {}
	}
	var before paceReply
	if err := call("pace", paceRequest{}, &before); err != nil {
		return func() {}
	}
	_ = call("pace", paceRequest{Instant: "on"}, nil)
	return func() {
		if !before.Instant {
			_ = call("pace", paceRequest{Instant: "off"}, nil)
		}
	}
}
