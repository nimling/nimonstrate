package nimonstrate

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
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

func (s *Session) elementObject(target string, timeout string) (runtime.RemoteObjectID, cdp.BackendNodeID, error) {
	limit, err := patience(timeout)
	if err != nil {
		return "", 0, err
	}
	if err := s.ensureWorld(); err != nil {
		return "", 0, err
	}
	raw, err := json.Marshal(target)
	if err != nil {
		return "", 0, err
	}
	executor := s.executor()
	deadline := time.Now().Add(limit)
	for {
		s.mu.Lock()
		world := s.world
		s.mu.Unlock()
		result, exception, err := runtime.Evaluate("__nimonstrate.element(" + string(raw) + ")").WithContextID(world).Do(executor)
		if err != nil {
			return "", 0, err
		}
		if exception != nil {
			return "", 0, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exceptionText(exception)}
		}
		if result != nil && result.ObjectID != "" {
			node, err := dom.DescribeNode().WithObjectID(result.ObjectID).Do(executor)
			_ = runtime.ReleaseObject(result.ObjectID).Do(executor)
			if err != nil {
				return "", 0, err
			}
			main, err := dom.ResolveNode().WithBackendNodeID(node.BackendNodeID).Do(executor)
			if err != nil {
				return "", 0, err
			}
			return main.ObjectID, node.BackendNodeID, nil
		}
		if time.Now().After(deadline) {
			return "", 0, &cli.Error{Code: cli.ExitRefused, Message: "nothing on the page matches " + target + " after " + limit.String(), Hint: "Run nimon look to see what the page holds."}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *Session) release(object runtime.RemoteObjectID) {
	_ = runtime.ReleaseObject(object).Do(s.executor())
}

func (s *Session) callOn(object runtime.RemoteObjectID, function string, args ...any) (json.RawMessage, error) {
	params := runtime.CallFunctionOn(function).WithObjectID(object).WithReturnByValue(true).WithAwaitPromise(true)
	var arguments []*runtime.CallArgument
	for _, arg := range args {
		raw, err := json.Marshal(arg)
		if err != nil {
			return nil, err
		}
		arguments = append(arguments, &runtime.CallArgument{Value: raw})
	}
	result, exception, err := params.WithArguments(arguments).Do(s.executor())
	if err != nil {
		return nil, err
	}
	if exception != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "the function threw: " + exceptionText(exception)}
	}
	if result == nil || len(result.Value) == 0 {
		return json.RawMessage("null"), nil
	}
	return json.RawMessage(result.Value), nil
}

func (s *Session) evaluate(request evalRequest) (json.RawMessage, error) {
	if err := s.guardInput("eval"); err != nil {
		return nil, err
	}
	if request.Target != "" {
		object, _, err := s.elementObject(request.Target, request.Timeout)
		if err != nil {
			return nil, err
		}
		defer s.release(object)
		return s.callOn(object, "function() { return ("+strings.TrimSpace(request.Expression)+")(this) }")
	}
	result, exception, err := runtime.Evaluate(callable(request.Expression)).WithReturnByValue(true).WithAwaitPromise(true).Do(s.executor())
	if err != nil {
		return nil, err
	}
	if exception != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "the expression threw: " + exceptionText(exception)}
	}
	if result == nil || len(result.Value) == 0 {
		return json.RawMessage("null"), nil
	}
	return json.RawMessage(result.Value), nil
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
