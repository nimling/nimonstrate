package nimonstrate

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const autoPrompt = `Drive the browser session that nimon holds open toward this goal, then stop.

Goal: %s

The session is named %s; every nimon command you run reaches it. Read the manual first with ` + "`nimon help`" + `. Look at the page with ` + "`nimon look`" + `, and with ` + "`nimon look marks`" + ` when a target has no name, then Read the png it prints. Batch the steps of one intent in one ` + "`nimon run`" + ` call. Caption each step of intent before acting. Prefer ref=<n>, role=, text= and label= targets; never guess coordinates when a mark exists. Stop after at most %d commands.

Answer with two lines: a first line that is exactly DONE or BLOCKED, then one sentence on what you saw.`

var (
	autoMaxSteps int
	autoModel    string
	autoRecord   bool
	autoPost     bool
)

var autoCmd = &cobra.Command{
	Use:     "auto <goal>",
	Short:   "Let the claude cli drive the open session toward a goal with the nimon skill",
	Example: "  nimon auto \"apply the coupon SUMMER25\" --post --record",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAuto(cmd, args[0])
	},
}

func claudePath() (string, error) {
	path, err := exec.LookPath("claude")
	if err != nil {
		return "", cli.Refused("the claude cli is not on the path, auto and chart --describe run through it: https://claude.com/claude-code", "")
	}
	return path, nil
}

func runClaudePrint(cmd *cobra.Command, prompt string, tools []string, live bool) (string, error) {
	path, err := claudePath()
	if err != nil {
		return "", err
	}
	argv := []string{"-p", prompt, "--output-format", "text", "--allowedTools"}
	argv = append(argv, tools...)
	if autoModel != "" {
		argv = append(argv, "--model", autoModel)
	}
	run := exec.CommandContext(cmd.Context(), path, argv...)
	run.Dir = workDir()
	own, err := cli.Executable()
	if err != nil {
		return "", err
	}
	run.Env = append(os.Environ(), "NIMON_NO_BANNER=true", "NIMON_NO_COLOR=true", "NIMON_SESSION="+sessionName(), "PATH="+filepath.Dir(own)+string(os.PathListSeparator)+os.Getenv("PATH"))
	run.Stdin = nil
	var out strings.Builder
	if live {
		run.Stdout = cmd.OutOrStdout()
	} else {
		run.Stdout = &out
	}
	run.Stderr = cmd.ErrOrStderr()
	if err := run.Run(); err != nil {
		return out.String(), &cli.Error{Code: cli.ExitFailure, Message: "claude -p failed", Cause: err}
	}
	return out.String(), nil
}

func keptRecord(text string) (string, error) {
	result, err := keepComposed(text)
	if err != nil {
		return text, err
	}
	raw, err := json.MarshalIndent(result, "", "  ")
	return string(raw), err
}

func runAuto(cmd *cobra.Command, goal string) error {
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return err
	}
	if autoRecord {
		if _, err := runOwn("record", "start", "--name", "auto "+goal); err != nil {
			return err
		}
	}
	prompt := fmt.Sprintf(autoPrompt, goal, sessionName(), autoMaxSteps)
	if autoPost {
		if err := call("mode", modeRequest{Mode: modePost}, nil); err != nil {
			return err
		}
		defer func() { _ = call("mode", modeRequest{Mode: status.Mode}, nil) }()
		networkDir, err := storePath(status.URL, "network")
		if err != nil {
			return err
		}
		prompt += "\n\n" + postGuard(networkDir)
	}
	_, err := runClaudePrint(cmd, prompt, []string{"Bash(nimon:*)", "Read"}, true)
	if autoRecord {
		text, stopErr := runOwn("record", "stop", "--json")
		if stopErr == nil {
			text, stopErr = keptRecord(text)
		}
		if stopErr != nil && err == nil {
			err = stopErr
		}
		if text != "" {
			cmd.Println(text)
		}
	}
	return err
}

func init() {
	autoCmd.Flags().IntVar(&autoMaxSteps, "max-steps", 25, "ask claude to stop after this many commands")
	autoCmd.Flags().StringVar(&autoModel, "model", "", "the claude model, passed to claude --model")
	autoCmd.Flags().BoolVar(&autoRecord, "record", false, "record the run, compose it at the end and keep the recording under <store>/<host>/recordings")
	autoCmd.Flags().BoolVar(&autoPost, "post", false, "run in post mode: forms are filled and submitted, and each submit is written with what was sent and received to <store>/<host>/network")
	rootCmd.AddCommand(autoCmd)
}
