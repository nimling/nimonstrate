package nimonstrate

import "github.com/spf13/cobra"

var build = "dev"

func Version() string {
	return build
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the build version",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.Println(Version())
		return nil
	},
}
