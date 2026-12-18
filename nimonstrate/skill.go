package nimonstrate

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

//go:embed skill
var skillFiles embed.FS

var skillTree, _ = fs.Sub(skillFiles, "skill")

//go:embed skill/nimon/SKILL.md
var SkillDocument string

var skillCmd = cli.SkillTreeCommand(pluginName, skillTree)

func installSkills(cmd *cobra.Command, project bool) error {
	written, err := cli.InstallSkillTree(skillTree, project)
	for _, dir := range written {
		fmt.Fprintln(cmd.ErrOrStderr(), "wrote "+dir)
	}
	return err
}
