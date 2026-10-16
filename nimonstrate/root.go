package nimonstrate

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	verbGet     = "get"
	verbPut     = "put"
	verbInstall = "install"
	groupTool   = "tool"
)

var (
	envFile      string
	jsonFlag     bool
	noBannerFlag bool
	noColorFlag  bool
	verboseFlag  bool
)

var rootCmd = &cobra.Command{
	Use:           "nimonstrate",
	Short:         "Drive a real browser through a feature and record it",
	Long:          "Drive a real browser on this machine through a feature or a fix with a drawn cursor and keyboard, and record it with click, keystroke and spotlight illustrations and zoom.",
	SilenceUsage:  true,
	SilenceErrors: true,
	Args:          cobra.NoArgs,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if err := LoadFiles(); err != nil {
			return err
		}
		jsonFlag = Setting("NIMONSTRATE_OUTPUT") == outputJSON
		noBannerFlag = SettingBool("NIMONSTRATE_NO_BANNER")
		noColorFlag = SettingBool("NIMONSTRATE_NO_COLOR")
		verboseFlag = SettingBool("NIMONSTRATE_VERBOSE")
		styled = colorAllowed()
		traceConfig()
		if noBannerFlag || jsonFlag {
			bannerSuppressed.Store(true)
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

func usageTemplate() string {
	return bold("Usage:") + `{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

` + bold("Aliases:") + `
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

` + bold("Examples:") + `
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$root := .}}{{range $group := .Groups}}

` + bold("{{.Title}}") + `{{range $c := $root.Commands}}{{if (and (eq $c.GroupID $group.ID) (or $c.IsAvailableCommand (eq $c.Name "help")))}}
  ` + accent("{{rpad $c.Name $c.NamePadding }}") + ` {{$c.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

` + bold("Commands:") + `{{range $c := .Commands}}{{if (and (eq $c.GroupID "") (or $c.IsAvailableCommand (eq $c.Name "help")))}}
  ` + accent("{{rpad $c.Name $c.NamePadding }}") + ` {{$c.Short}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

` + bold("Flags:") + `
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

` + bold("Global flags:") + `
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

` + dim(`Run "{{.CommandPath}} [command] -h" for one command, "nimonstrate help" for the manual.`) + `{{end}}
`
}

var helpCmd = &cobra.Command{
	Use:     "help [command]",
	Short:   "The full manual, or the help of one command",
	GroupID: groupTool,
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) == 0 {
			cmd.Print(manual())
			return
		}

		target, _, err := rootCmd.Find(args)
		if err != nil || target == nil {
			cmd.Println(warn("unknown command " + strings.Join(args, " ")))
			return
		}
		target.InitDefaultHelpFlag()
		_ = target.Help()
	},
}

func manual() string {
	body := SkillDocument
	if strings.HasPrefix(body, "---") {
		if end := strings.Index(body[3:], "\n---"); end >= 0 {
			body = body[3+end+4:]
		}
	}

	var out strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		switch {
		case strings.HasPrefix(line, "```"):
			continue
		case strings.HasPrefix(line, "## "):
			out.WriteString("\n" + bold(strings.TrimPrefix(line, "## ")) + "\n")
		case strings.HasPrefix(line, "# "):
			out.WriteString(bold(accent(strings.TrimPrefix(line, "# "))) + "\n")
		default:
			out.WriteString(line + "\n")
		}
	}
	return out.String()
}

func init() {
	flags := rootCmd.PersistentFlags()
	rootFlags = flags
	flags.StringVar(&envFile, "env", "", "dotenv file to load over every other layer")
	flags.BoolVar(&jsonFlag, "json", false, "print json instead of a table, NIMONSTRATE_OUTPUT=json")
	flags.BoolVar(&noBannerFlag, "no-banner", false, "never print the banner, NIMONSTRATE_NO_BANNER")
	flags.BoolVar(&noColorFlag, "no-color", false, "never colour the output, NIMONSTRATE_NO_COLOR")
	flags.BoolVar(&verboseFlag, "verbose", false, "print the call chain to stderr, NIMONSTRATE_VERBOSE")

	rootCmd.Version = Version()
	rootCmd.SetVersionTemplate("{{.Name}} {{.Version}}\n")

	rootCmd.AddGroup(&cobra.Group{ID: groupTool, Title: "Tooling:"})
	rootCmd.SetHelpCommand(helpCmd)
	rootCmd.SetCompletionCommandGroupID(groupTool)
	rootCmd.SetUsageTemplate(usageTemplate())

	for _, cmd := range []*cobra.Command{doctorCmd, configCmd, skillCmd, pluginCmd, mcpCmd, completionCmd, versionCmd} {
		cmd.GroupID = groupTool
		rootCmd.AddCommand(cmd)
	}

	baseHelp := rootCmd.HelpFunc()
	rootCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if cmd == cmd.Root() {
			printBanner(cmd.OutOrStdout())
		}
		baseHelp(cmd, args)
	})
}

func resetFlags(cmd *cobra.Command) {
	reset := func(flag *pflag.Flag) {
		if slice, ok := flag.Value.(pflag.SliceValue); ok {
			_ = slice.Replace(nil)
		} else {
			_ = flag.Value.Set(flag.DefValue)
		}
		flag.Changed = false
	}
	cmd.Flags().VisitAll(reset)
	cmd.PersistentFlags().VisitAll(reset)
	for _, child := range cmd.Commands() {
		resetFlags(child)
	}
}

func Run(args []string, out io.Writer, errOut io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	resetFlags(rootCmd)
	bannerSuppressed.Store(false)
	defer resetFlags(rootCmd)

	rootCmd.SetArgs(args)
	rootCmd.SetOut(out)
	rootCmd.SetErr(errOut)
	traceOut = errOut

	cmd, err := rootCmd.ExecuteContextC(ctx)
	if err == nil {
		return exitOK
	}
	if incomplete(cmd) {
		cmd.SetOut(errOut)
		defer cmd.SetOut(nil)
		_ = cmd.Help()
		return exitRejected
	}

	fmt.Fprintln(errOut, fail(err.Error()))
	return ExitCode(err)
}

func incomplete(cmd *cobra.Command) bool {
	if cmd == nil || cmd.Args == nil || len(cmd.Flags().Args()) > 0 {
		return false
	}
	return cmd.Args(cmd, nil) != nil
}
