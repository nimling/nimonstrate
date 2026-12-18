package nimonstrate

import (
	"os/exec"
	"strings"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

type machineTool struct {
	Name    string
	Role    string
	Brew    []string
	Missing string
}

var machineTools = []machineTool{
	{Name: "ffmpeg", Role: "encodes mp4 and gif", Brew: []string{"ffmpeg"}, Missing: stateBroken},
	{Name: "claude", Role: "drives auto and chart --describe, and installs the plugin", Brew: []string{"--cask", "claude-code"}, Missing: stateBroken},
	{Name: "gh", Role: "reads pull requests for pr prepare", Brew: []string{"gh"}, Missing: stateWarn},
}

var toolsCmd = &cobra.Command{
	Use:         "tools",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Whether the browser, ffmpeg, claude and gh are on this machine, and the command that installs each one missing",
	Example:     "  nimon tools",
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return printChecks(cmd, toolRows())
	},
}

var toolsInstallCmd = &cobra.Command{
	Use:         "install [ffmpeg|claude|gh ...]",
	Annotations: map[string]string{"mcp": "write"},
	Short:       "Install ffmpeg, claude and gh with Homebrew, every one missing or the ones named, then show the status",
	Example:     "  nimon tools install\n  nimon tools install ffmpeg gh",
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := map[string]bool{}
		for _, name := range args {
			known := false
			for _, tool := range machineTools {
				known = known || tool.Name == name
			}
			if !known {
				return &cli.Error{Code: cli.ExitRejected, Message: "no tool " + name + ", one of ffmpeg, claude or gh"}
			}
			wanted[name] = true
		}

		var missing []machineTool
		for _, tool := range machineTools {
			if len(wanted) > 0 && !wanted[tool.Name] {
				continue
			}
			if _, err := exec.LookPath(tool.Name); err != nil {
				missing = append(missing, tool)
			}
		}
		if len(missing) > 0 {
			brew, err := exec.LookPath("brew")
			if err != nil {
				return &cli.Error{Code: cli.ExitFailure, Message: "brew is not on the path, install Homebrew from https://brew.sh and run nimon tools install again"}
			}
			for _, tool := range missing {
				install := exec.CommandContext(cmd.Context(), brew, append([]string{"install"}, tool.Brew...)...)
				install.Stdout = cmd.ErrOrStderr()
				install.Stderr = cmd.ErrOrStderr()
				if err := install.Run(); err != nil {
					return &cli.Error{Code: cli.ExitFailure, Message: "brew install " + strings.Join(tool.Brew, " ") + " failed: " + err.Error()}
				}
			}
		}
		return printChecks(cmd, toolRows())
	},
}

func toolRows() []checkRow {
	rows := []checkRow{checkBrowser()}
	for _, tool := range machineTools {
		rows = append(rows, checkTool(tool))
	}
	return rows
}

func init() {
	toolsCmd.AddCommand(toolsInstallCmd)
}
