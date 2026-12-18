package nimonstrate

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

type runStep struct {
	Step    int    `json:"step"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Output  string `json:"output,omitempty"`
}

var runKeepGoing bool

const (
	runsDirName = "runs"
	runKeepAge  = 10 * time.Minute
)

type runPicture struct {
	Path string `json:"path"`
}

func runKeep() string {
	return filepath.Join(tempRoot(), runsDirName, time.Now().Format("20060102-150405.000")+"-"+strconv.Itoa(os.Getpid()))
}

func rescuePictures(steps []runStep, dir string) {
	sessions := filepath.Join(tempRoot(), sessionsDirName)
	for index := range steps {
		var picture runPicture
		if json.Unmarshal([]byte(steps[index].Output), &picture) != nil || !inside(sessions, picture.Path) || !fileExists(picture.Path) {
			continue
		}
		kept := filepath.Join(dir, strconv.Itoa(steps[index].Step)+"-"+filepath.Base(picture.Path))
		if os.MkdirAll(dir, 0o755) != nil || os.Rename(picture.Path, kept) != nil {
			continue
		}
		from, _ := json.Marshal(picture.Path)
		to, _ := json.Marshal(kept)
		steps[index].Output = strings.Replace(steps[index].Output, string(from), string(to), 1)
	}
}

var runCmd = &cobra.Command{
	Use:         "run <command>... | -",
	Annotations: map[string]string{cli.AnnotationMCPImage: "output.path"},
	Short:       "Run several commands in one call, each argument one command line, or lines on stdin with -; stops at the first failure",
	Long: `Run several nimon commands in one call, so one tool call carries a whole step of a flow.
Each argument is one command line in the cli grammar; with - the lines come from stdin, one per line.

  nimon run 'caption "Apply the coupon"' 'type label="Coupon" SUMMER25' 'click role=button[name="Apply"]' 'expect css=#out text:"Discount applied"'

The run stops at the first command that fails and exits with its code, unless --keep-going.
A close line removes the temp shots of its session, so the pictures of the steps before it are moved to a runs folder under the temp folder first, where they live for ten minutes.`,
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
		kept := runKeep()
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
			if len(parts) > 0 && parts[0] == "close" {
				rescuePictures(steps, kept)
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
