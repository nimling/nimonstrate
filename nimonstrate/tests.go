package nimonstrate

import (
	"regexp"
	"strconv"
	"strings"
)

type tagExpect struct {
	Kind string `json:"kind"`
	Arg  string `json:"arg,omitempty"`
	Op   string `json:"op,omitempty"`
	N    int    `json:"n,omitempty"`
}

type tagStep struct {
	Order  int        `json:"order"`
	Action string     `json:"action,omitempty"`
	Arg    string     `json:"arg,omitempty"`
	Expect *tagExpect `json:"expect,omitempty"`
	Label  string     `json:"label,omitempty"`
	Handle string     `json:"handle,omitempty"`
	CSS    string     `json:"css"`
}

type tagTest struct {
	ID    string    `json:"id"`
	Start string    `json:"start,omitempty"`
	Steps []tagStep `json:"steps"`
}

type testsListRequest struct {
	Route string `json:"route,omitempty"`
	Check bool   `json:"check,omitempty"`
}

type testRow struct {
	ID    string `json:"id"`
	Start string `json:"start,omitempty"`
	Steps int    `json:"steps"`
	Stale string `json:"stale,omitempty"`
}

func (s *Session) testsList(request testsListRequest) ([]testRow, error) {
	if request.Route != "" {
		if _, err := s.navigate(request.Route); err != nil {
			return nil, err
		}
	}
	tests, err := s.tests()
	if err != nil {
		return nil, err
	}
	rows := make([]testRow, 0, len(tests))
	for _, test := range tests {
		row := testRow{ID: test.ID, Start: test.Start, Steps: len(test.Steps)}
		if request.Check {
			var stale []string
			for _, step := range test.Steps {
				if _, err := s.resolve(stepTarget(step)); err != nil {
					stale = append(stale, "#"+itoa(step.Order))
				}
			}
			row.Stale = strings.Join(stale, " ")
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func stepTarget(step tagStep) string {
	if step.Handle != "" {
		return "nim=" + step.Handle
	}
	return "css=" + step.CSS
}

func itoa(value int) string {
	return ftoa(float64(value))[:len(ftoa(float64(value)))-3]
}

type testsRunRequest struct {
	IDs []string `json:"ids"`
}

type testOutcome struct {
	ID     string `json:"id"`
	Step   int    `json:"step,omitempty"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

func (s *Session) testsRun(request testsRunRequest) ([]testOutcome, error) {
	tests, err := s.tests()
	if err != nil {
		return nil, err
	}
	byID := map[string]tagTest{}
	for _, test := range tests {
		byID[test.ID] = test
	}
	var outcomes []testOutcome
	for _, id := range request.IDs {
		test, found := byID[id]
		if !found {
			outcomes = append(outcomes, testOutcome{ID: id, Detail: "no test " + id + " is tagged on this page"})
			continue
		}
		if test.Start != "" {
			if _, err := s.navigate(test.Start); err != nil {
				outcomes = append(outcomes, testOutcome{ID: id, Detail: err.Error()})
				continue
			}
		}
		outcome := testOutcome{ID: id, Passed: true}
		for _, step := range test.Steps {
			if err := s.runStep(id, step); err != nil {
				outcome = testOutcome{ID: id, Step: step.Order, Detail: err.Error()}
				break
			}
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, nil
}

func (s *Session) runStep(id string, step tagStep) error {
	target := stepTarget(step)
	s.step("test", id+"#"+itoa(step.Order), step.Action)
	if step.Label != "" {
		_, _ = s.overlay("caption", step.Label, 0)
	}
	found, err := s.actionable(target, needVisible, "")
	if err != nil {
		return err
	}
	_, _ = s.overlay("spotlight", found.Box, map[string]any{})
	switch step.Action {
	case "click":
		_, err = s.click(clickRequest{Target: target})
	case "check", "uncheck":
		_, err = s.check(target, step.Action == "check", "")
	case "dblclick":
		_, err = s.click(clickRequest{Target: target, Count: 2})
	case "hover", "spot":
		_, err = s.hover(target, "")
	case "focus":
		_, err = s.hover(target, "")
		if err == nil {
			_, err = s.press("Tab")
		}
	case "type":
		err = s.fill(target, step.Arg, "")
	case "press":
		_, err = s.click(clickRequest{Target: target})
		if err == nil {
			_, err = s.press(step.Arg)
		}
	case "select":
		_, err = s.selectOption(target, []selectOption{{ValueOrLabel: &step.Arg}}, "")
	case "zoom":
		if s.recorder != nil {
			_, err = s.zoom(zoomRequest{Target: target})
		}
	}
	if err != nil {
		return err
	}
	if step.Expect != nil {
		kind, arg := step.Expect.Kind, strings.Trim(step.Expect.Arg, "'\"")
		switch kind {
		case "count":
			arg = step.Expect.Op + strconv.Itoa(step.Expect.N)
		case "text":
			kind = "contain-text"
		case "url":
			arg = "/" + regexp.QuoteMeta(arg) + "/"
		}
		expectTarget := target
		if kind == "url" || (kind == "contain-text" && step.Action != "") {
			expectTarget = ""
		}
		if kind == "count" {
			expectTarget = "css=" + step.CSS
		}
		if _, err := s.expect(expectRequest{Target: expectTarget, Kind: kind, Arg: arg}); err != nil {
			return err
		}
	}
	_, _ = s.overlay("spotlight", nil, map[string]any{})
	return nil
}
