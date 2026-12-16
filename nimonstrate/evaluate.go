package nimonstrate

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

var functionPattern = regexp.MustCompile(`^(async\s+)?(function\b|\([^)]*\)\s*=>|[A-Za-z_$][\w$]*\s*=>)`)

type evalRequest struct {
	Expression string `json:"expression"`
	Target     string `json:"target,omitempty"`
	Timeout    string `json:"timeout,omitempty"`
}

func callable(expression string) string {
	expression = strings.TrimSpace(expression)
	if functionPattern.MatchString(expression) {
		return "(" + expression + ")()"
	}
	return expression
}

func exceptionText(exception *runtime.ExceptionDetails) string {
	if exception.Exception != nil && exception.Exception.Description != "" {
		return exception.Exception.Description
	}
	return exception.Text
}

func (s *Session) elementObject(target string, timeout string) (handle, error) {
	limit, err := patience(timeout)
	if err != nil {
		return handle{}, err
	}
	if err := s.ensureWorld(); err != nil {
		return handle{}, err
	}
	deadline := time.Now().Add(limit)
	for {
		frame, rest, err := s.frameFor(target)
		if err != nil {
			return handle{}, err
		}
		found, ok, err := s.driver.element(frame.id, rest)
		if err != nil {
			return handle{}, err
		}
		if ok {
			return found, nil
		}
		if time.Now().After(deadline) {
			return handle{}, &cli.Error{Code: cli.ExitRefused, Message: "nothing on the page matches " + target + " after " + limit.String() + s.closest(target), Hint: "Run nimon look to see what the page holds."}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *Session) release(object handle) {
	s.driver.release(object)
}

func (s *Session) callOn(object handle, function string, args ...any) (json.RawMessage, error) {
	return s.driver.callOn(object, function, args...)
}

func (s *Session) evaluate(request evalRequest) (json.RawMessage, error) {
	if err := s.guardInput("eval"); err != nil {
		return nil, err
	}
	if request.Target != "" {
		object, err := s.elementObject(request.Target, request.Timeout)
		if err != nil {
			return nil, err
		}
		defer s.release(object)
		return s.callOn(object, "function() { return ("+strings.TrimSpace(request.Expression)+")(this) }")
	}
	result, exception, err := s.driver.evaluate(callable(request.Expression))
	if err != nil {
		return nil, err
	}
	if exception != "" {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "the expression threw: " + exception}
	}
	if len(result) == 0 {
		return json.RawMessage("null"), nil
	}
	return result, nil
}

var evalOn string

var evalCmd = &cobra.Command{
	Use:     "eval <expression|function>",
	Short:   "Run javascript in the page and print what it returns; with --on, a function called with the element",
	Example: "  nimon eval 'document.title'\n  nimon eval '() => [...document.querySelectorAll(\"tr\")].length'\n  nimon eval --on 'role=heading[level=1]' 'el => el.textContent'",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var result json.RawMessage
		if err := call("eval", evalRequest{Expression: args[0], Target: evalOn, Timeout: Setting("NIMON_TIMEOUT")}, &result); err != nil {
			return err
		}
		var value any
		if err := json.Unmarshal(result, &value); err != nil {
			return err
		}
		if text, ok := value.(string); ok && !machine(cmd.OutOrStdout()) {
			cmd.Println(text)
			return nil
		}
		return printValue(cmd.OutOrStdout(), value)
	},
}

func init() {
	ops["eval"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[evalRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("eval", request.Target, strconv.Quote(clip(request.Expression)))
		return s.evaluate(request)
	}
	evalCmd.Flags().StringVar(&evalOn, "on", "", "a target; the function is called with its element")
	rootCmd.AddCommand(evalCmd)
}
