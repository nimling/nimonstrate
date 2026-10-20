package nimonstrate

import (
	_ "embed"
	"fmt"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

//go:embed skill/nimon/SKILL.md
var SkillDocument string

//go:embed skill/nimon-pr/SKILL.md
var PRSkillDocument string

var skillDocuments = map[string]string{
	pluginName:         SkillDocument,
	pluginName + "-pr": PRSkillDocument,
}

var skillCmd = cli.SkillCommand(pluginName, SkillDocument)

func installSkills(cmd *cobra.Command, project bool) error {
	for name, body := range skillDocuments {
		path, err := cli.InstallSkill(name, body, project)
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.ErrOrStderr(), "wrote "+path)
	}
	return nil
}

func init() {
	install, _, _ := skillCmd.Find([]string{verbInstall})
	install.Short = "Install both skills under ~/.claude/skills, or into the current project with --project"
	install.RunE = func(cmd *cobra.Command, args []string) error {
		project, err := cmd.Flags().GetBool("project")
		if err != nil {
			return err
		}
		return installSkills(cmd, project)
	}
}
