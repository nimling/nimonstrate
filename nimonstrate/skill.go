package nimonstrate

import (
	_ "embed"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

//go:embed skill/nimonstrate/SKILL.md
var SkillDocument string

//go:embed skill/nimonstrate-pr/SKILL.md
var PRSkillDocument string

var skillDocuments = map[string]string{
	pluginName:         SkillDocument,
	pluginName + "-pr": PRSkillDocument,
}

var skillProject bool

var skillCmd = &cobra.Command{
	Use:   "skill",
	Short: "The claude skills that teach an agent to drive this cli and to test a pull request with it",
}

var skillGetCmd = &cobra.Command{
	Use:   verbGet + " [" + pluginName + "|" + pluginName + "-pr]",
	Short: "Print a skill document, the cli one by default",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := pluginName
		if len(args) == 1 {
			name = args[0]
		}
		body, found := skillDocuments[name]
		if !found {
			return rejected("no skill is called " + name + ", the skills are " + pluginName + " and " + pluginName + "-pr")
		}
		cmd.Print(body)
		return nil
	},
}

var skillInstallCmd = &cobra.Command{
	Use:   verbInstall,
	Short: "Install both skills under ~/.claude/skills, or into the current project with --project",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return installSkills(cmd, !skillProject)
	},
}

func installSkills(cmd *cobra.Command, global bool) error {
	root := ".claude"
	if global {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root = filepath.Join(home, ".claude")
	}

	for name, body := range skillDocuments {
		dir := filepath.Join(root, "skills", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		path := filepath.Join(dir, "SKILL.md")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
		cmd.Println("wrote " + path)
	}
	return nil
}

func init() {
	skillInstallCmd.Flags().BoolVar(&skillProject, "project", false, "install into .claude/skills of the current directory instead of ~/.claude/skills")
	skillCmd.AddCommand(skillGetCmd, skillInstallCmd)
}
