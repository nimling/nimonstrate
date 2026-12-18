package nimonstrate

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const pluginName = "nimon"

var pluginCmd = cli.PluginCommand(cli.Plugin{
	Name:        pluginName,
	Owner:       "Nimtech",
	Description: "Drive a real browser through a feature or a fix and record it: the nimon and nimon-pr skills and an mcp server exposing every command as a tool.",
	Skill:       SkillDocument,
	Tree:        skillTree,
	Version:     Version,
})

func init() {
	install, _, _ := pluginCmd.Find([]string{verbInstall})
	install.PostRun = func(cmd *cobra.Command, args []string) {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		entries, err := fs.ReadDir(skillTree, ".")
		if err != nil {
			return
		}
		for _, entry := range entries {
			standalone := filepath.Join(home, ".claude", "skills", entry.Name())
			if _, err := os.Stat(standalone); err == nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "a standalone "+entry.Name()+" skill is installed beside the plugin, remove it: rm -r "+standalone)
			}
		}
	}
}
