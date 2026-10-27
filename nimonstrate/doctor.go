package nimonstrate

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type checkRow struct {
	Check  string `json:"check"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	Fix    string `json:"fix"`
}

const (
	stateOK     = "ok"
	stateWarn   = "warn"
	stateBroken = "broken"
)

var doctorCmd = &cobra.Command{
	Use:         "doctor",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Whether this machine can drive, record and publish: the browser, ffmpeg, claude, gh and the config files",
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		rows := []checkRow{
			checkBrowser(),
			checkTool("ffmpeg", "encodes mp4 and gif", "brew install ffmpeg", stateBroken),
			checkTool("claude", "drives auto and chart --describe, and installs the plugin", "https://claude.com/claude-code", stateBroken),
			checkTool("gh", "reads pull requests for pr prepare", "brew install gh", stateWarn),
			checkGlobalConfig(),
			checkProjectConfig(),
		}

		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), rows)
		}

		out := cmd.OutOrStdout()
		broken := 0
		for _, row := range rows {
			mark := style.Green
			switch row.State {
			case stateWarn:
				mark = style.Warn
			case stateBroken:
				mark = style.Red
				broken++
			}
			fmt.Fprintf(out, "  %s %s\n", mark(pad(row.Check, 10)), style.Dim(row.Detail))
			if row.Fix != "" && row.State != stateOK {
				fmt.Fprintln(out, "    "+style.Dim(row.Fix))
			}
		}
		if broken > 0 {
			return &cli.Error{Code: cli.ExitFailure, Message: "the machine is not ready, see the broken checks above"}
		}
		return nil
	},
}

func checkBrowser() checkRow {
	row := checkRow{Check: "browser", Fix: "nimon config set browser=<Brave|Chrome|Edge|Arc|Chromium|Vivaldi> or a path to a .app"}
	path, err := browserExecutable()
	if err != nil {
		row.State = stateBroken
		row.Detail = err.Error()
		return row
	}
	_, name, why := chosenBrowser()
	row.State = stateOK
	row.Detail = name + ", " + why + ": " + path
	row.Fix = ""
	return row
}

func checkTool(name string, role string, fix string, missing string) checkRow {
	row := checkRow{Check: name, Fix: fix}
	path, err := exec.LookPath(name)
	if err != nil {
		row.State = missing
		row.Detail = "not on the path, it " + role
		return row
	}
	row.State = stateOK
	row.Detail = path
	row.Fix = ""
	return row
}

func checkGlobalConfig() checkRow {
	row := checkRow{Check: "global", Fix: "nimon config set key=value writes it"}
	path := settings.Loaded.Home
	if _, err := os.Stat(path); err != nil {
		row.State = stateWarn
		row.Detail = "no " + path + ", every setting is at its default"
		return row
	}
	row.State = stateOK
	row.Detail = path + ", config " + settings.Loaded.Config
	row.Fix = ""
	return row
}

func checkProjectConfig() checkRow {
	row := checkRow{Check: "project", Fix: "nimon config init, then nimon config set --local base_url=... writes it here"}
	path := settings.Loaded.Local
	if path == "" {
		row.State = stateWarn
		row.Detail = "no " + projectDirName + "/" + cli.ConfigFile + " in effect between here and the root, the cli runs standalone"
		return row
	}
	row.State = stateOK
	row.Detail = path
	row.Fix = ""
	return row
}
