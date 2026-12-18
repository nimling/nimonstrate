package nimonstrate

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/nimling/nimbody/v2/cli"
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

var (
	evalOn   string
	evalFull bool
)

type evalClipped struct {
	Result  string `json:"result"`
	Dropped int    `json:"dropped"`
	Hint    string `json:"hint"`
}

func evalMax() (int, error) {
	limit, err := strconv.Atoi(Setting("NIMON_EVAL_MAX"))
	if err != nil || limit < 0 {
		return 0, cli.Rejected("NIMON_EVAL_MAX is "+Setting("NIMON_EVAL_MAX")+", which is not a number of characters, 0 for no bound", "")
	}
	return limit, nil
}

func clipEval(text string, limit int) (evalClipped, bool) {
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return evalClipped{}, false
	}
	dropped := len(runes) - limit
	return evalClipped{Result: string(runes[:limit]), Dropped: dropped, Hint: strconv.Itoa(dropped) + " characters dropped; pass --full or evaluate a narrower expression for the rest"}, true
}

var evalCmd = &cobra.Command{
	Use:     "eval <expression|function> [--on <target>] [--full]",
	Short:   "Run javascript in the page and print what it returns, clipped at NIMON_EVAL_MAX characters unless --full; with --on, a function called with the element",
	Example: "  nimon eval 'document.title'\n  nimon eval '() => [...document.querySelectorAll(\"tr\")].length'\n  nimon eval --on 'role=heading[level=1]' 'el => el.textContent'\n  nimon eval --full 'document.body.innerText'",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		limit, err := evalMax()
		if err != nil {
			return err
		}
		var result json.RawMessage
		if err := call("eval", evalRequest{Expression: args[0], Target: evalOn, Timeout: Setting("NIMON_TIMEOUT")}, &result); err != nil {
			return err
		}
		var value any
		if err := json.Unmarshal(result, &value); err != nil {
			return err
		}
		text, plain := value.(string)
		if !plain {
			text = string(result)
		}
		if evalFull {
			limit = 0
		}
		if clipped, over := clipEval(text, limit); over {
			if machine(cmd.OutOrStdout()) {
				return printValue(cmd.OutOrStdout(), clipped)
			}
			cmd.Println(clipped.Result)
			cmd.Println("… " + clipped.Hint)
			return nil
		}
		if plain && !machine(cmd.OutOrStdout()) {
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
	evalCmd.Flags().BoolVar(&evalFull, "full", false, "print the whole result, past NIMON_EVAL_MAX")
	rootCmd.AddCommand(evalCmd)
}
