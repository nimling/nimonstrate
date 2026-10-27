package nimonstrate

import (
	"bufio"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type runStep struct {
	Step    int    `json:"step"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Output  string `json:"output,omitempty"`
}

var runKeepGoing bool

var runCmd = &cobra.Command{
	Use:   "run <command>... | -",
	Short: "Run several commands in one call, each argument one command line, or lines on stdin with -; stops at the first failure",
	Long: `Run several nimon commands in one call, so one tool call carries a whole step of a flow.
Each argument is one command line in the cli grammar; with - the lines come from stdin, one per line.

  nimon run 'caption "Apply the coupon"' 'type label="Coupon" SUMMER25' 'click role=button[name="Apply"]' 'expect css=#out text:"Discount applied"'

The run stops at the first command that fails and exits with its code, unless --keep-going.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		lines := args
		if len(args) == 1 && args[0] == "-" {
			lines = nil
			scanner := bufio.NewScanner(cmd.InOrStdin())
			scanner.Buffer(make([]byte, 0, 1<<16), 1<<22)
			for scanner.Scan() {
				if line := strings.TrimSpace(scanner.Text()); line != "" && !strings.HasPrefix(line, "#") {
					lines = append(lines, line)
				}
			}
		}
		var steps []runStep
		var failed error
		for index, line := range lines {
			parts, err := splitCommand(line)
			if err != nil {
				steps = append(steps, runStep{Step: index + 1, Command: line, Output: err.Error()})
				failed = err
				break
			}
			if len(parts) > 0 && parts[0] == "run" {
				steps = append(steps, runStep{Step: index + 1, Command: line, Output: "run does not nest"})
				failed = cli.Rejected("run does not nest", "")
				break
			}
			text, err := runOwn(parts...)
			steps = append(steps, runStep{Step: index + 1, Command: line, OK: err == nil, Output: text})
			if err != nil && !runKeepGoing {
				failed = err
				break
			}
			if err != nil {
				failed = err
			}
		}
		if machine(cmd.OutOrStdout()) {
			if err := printValue(cmd.OutOrStdout(), steps); err != nil {
				return err
			}
		} else {
			out := cmd.OutOrStdout()
			for _, step := range steps {
				mark := style.Green("ok  ")
				if !step.OK {
					mark = style.Red("fail")
				}
				_, _ = out.Write([]byte(mark + " " + strconv.Itoa(step.Step) + ". " + step.Command + "\n"))
				if step.Output != "" {
					_, _ = out.Write([]byte(style.Dim(indent(step.Output)) + "\n"))
				}
			}
		}
		if failed != nil {
			return &cli.Error{Code: cli.ExitCode(failed), Message: "step " + strconv.Itoa(len(steps)) + " failed"}
		}
		return nil
	},
}

func indent(text string) string {
	return "    " + strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n    ")
}

func init() {
	runCmd.Flags().BoolVar(&runKeepGoing, "keep-going", false, "run every line even after a failure")
}
