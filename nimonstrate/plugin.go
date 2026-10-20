package nimonstrate

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

const pluginName = "nimon"

var claudePlugin = cli.Plugin{
	Name:        pluginName,
	Owner:       "Nimtech",
	Description: "Drive a real browser through a feature or a fix and record it: the nimon and nimon-pr skills and an mcp server exposing every command as a tool.",
	Skill:       SkillDocument,
	Version:     Version,
}

var pluginCmd = cli.PluginCommand(claudePlugin)

func init() {
	install, _, _ := pluginCmd.Find([]string{verbInstall})
	install.PreRunE = func(cmd *cobra.Command, args []string) error {
		dir, err := claudePlugin.Dir()
		if err != nil {
			return err
		}
		path := filepath.Join(dir, "skills", pluginName+"-pr", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(PRSkillDocument), 0o644)
	}
	install.PostRun = func(cmd *cobra.Command, args []string) {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		for name := range skillDocuments {
			standalone := filepath.Join(home, ".claude", "skills", name)
			if _, err := os.Stat(standalone); err == nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "a standalone "+name+" skill is installed beside the plugin, remove it: rm -r "+standalone)
			}
		}
	}
}
