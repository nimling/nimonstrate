package nimonstrate

import (
	"io"
	"os"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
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
	noBannerFlag bool
	noColorFlag  bool
	verboseFlag  bool
)

const mcpInstructions = "The nimon tools drive a real browser on this machine. Carry a whole step of a flow in one run call, one command line per argument, instead of one call per action. A picture comes back in the result of shot, look marks and run, so a png is never read from disk afterwards. Read a page with look before a shot, and close the session when the flow is done. The android tools drive an Android device over adb, and pick it with serial when more than one is ready. A tool that changes a page the user is signed in to needs the user's confirmation first."

var rootCmd = &cobra.Command{
	Use:           "nimon",
	Annotations:   map[string]string{cli.AnnotationMCPInstructions: mcpInstructions},
	Short:         "Drive a real browser through a feature and record it",
	Long:          "Drive a real browser on this machine through a feature or a fix with a drawn cursor and keyboard, and record it with click, keystroke and spotlight illustrations and zoom.",
	SilenceUsage:  true,
	SilenceErrors: true,
	Args:          cobra.NoArgs,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if flag := cmd.Flags().Lookup("as"); flag != nil && flag.Changed && flag == rootFlags.Lookup("as") {
			return cli.Rejected("--as keeps a result for the lines after it in a test, so it works in a line of a test run by nimon tests run", "")
		}
		if err := settings.Load(cmd); err != nil {
			return err
		}
		output.JSON = Setting("NIMON_OUTPUT") == outputJSON
		if err := settings.Guard(cmd, args); err != nil {
			return err
		}
		noBannerFlag = SettingBool("NIMON_NO_BANNER")
		noColorFlag = SettingBool("NIMON_NO_COLOR")
		verboseFlag = SettingBool("NIMON_VERBOSE")
		if pace := Setting("NIMON_PACE"); pace != paceFast && pace != paceHuman {
			return cli.Rejected("--pace is fast or human, got "+pace, "")
		}
		if noColorFlag {
			os.Setenv("NO_COLOR", "1")
		}
		styled = cli.Colour(os.Stdout)
		style = cli.StyleFor(os.Stdout)
		traceConfig()
		if noBannerFlag || output.JSON {
			bannerSuppressed.Store(true)
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

func usageTemplate() string {
	return style.Bold("Usage:") + `{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

` + style.Bold("Aliases:") + `
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

` + style.Bold("Examples:") + `
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$root := .}}{{range $group := .Groups}}

` + style.Bold("{{.Title}}") + `{{range $c := $root.Commands}}{{if (and (eq $c.GroupID $group.ID) (or $c.IsAvailableCommand (eq $c.Name "help")))}}
  ` + style.Accent("{{rpad $c.Name $c.NamePadding }}") + ` {{$c.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

` + style.Bold("Commands:") + `{{range $c := .Commands}}{{if (and (eq $c.GroupID "") (or $c.IsAvailableCommand (eq $c.Name "help")))}}
  ` + style.Accent("{{rpad $c.Name $c.NamePadding }}") + ` {{$c.Short}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

` + style.Bold("Flags:") + `
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

` + style.Bold("Global flags:") + `
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

` + style.Dim(`Run "{{.CommandPath}} [command] -h" for one command, "nimon help" for the manual.`) + `{{end}}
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
			cmd.Println(style.Warn("unknown command " + strings.Join(args, " ")))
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
			out.WriteString("\n" + style.Bold(strings.TrimPrefix(line, "## ")) + "\n")
		case strings.HasPrefix(line, "# "):
			out.WriteString(style.Bold(style.Accent(strings.TrimPrefix(line, "# "))) + "\n")
		default:
			out.WriteString(line + "\n")
		}
	}
	return out.String()
}

func init() {
	flags := rootCmd.PersistentFlags()
	rootFlags = flags
	settings.Flags(rootCmd)
	output.Flags(rootCmd)
	flags.BoolVar(&noBannerFlag, "no-banner", false, "never print the banner, NIMON_NO_BANNER")
	flags.BoolVar(&noColorFlag, "no-color", false, "never colour the output, NIMON_NO_COLOR")
	flags.BoolVar(&verboseFlag, "verbose", false, "print the call chain to stderr, NIMON_VERBOSE")
	flags.String("timeout", "", "how long an action waits for its target and an expect for its assertion, NIMON_TIMEOUT, "+defaultTimeout+" by default")
	flags.String("base-url", "", "the base a route resolves against, NIMON_BASE_URL")
	flags.String("as", "", "in a test, keep the json this line prints under this name for ${name.path} in the lines after it, until the test ends")

	rootCmd.Version = Version()
	rootCmd.SetVersionTemplate("{{.Name}} {{.Version}}\n")

	rootCmd.AddGroup(&cobra.Group{ID: groupTool, Title: "Tooling:"})
	rootCmd.SetHelpCommand(helpCmd)
	rootCmd.SetCompletionCommandGroupID(groupTool)
	rootCmd.SetUsageTemplate(usageTemplate())

	for _, cmd := range []*cobra.Command{doctorCmd, toolsCmd, configCmd, skillCmd, pluginCmd, mcpCmd, completionCmd, versionCmd} {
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
	resetFlags(rootCmd)
	bannerSuppressed.Store(false)
	defer resetFlags(rootCmd)

	rootCmd.SetArgs(args)
	rootCmd.SetOut(out)
	rootCmd.SetErr(errOut)
	traceOut = errOut

	typedSecret = false
	started := time.Now()
	code := cli.Execute(rootCmd)
	if cmd, _, err := rootCmd.Find(args); err == nil {
		recordStep(cmd, args, code, started, typedSecret)
		if code == cli.ExitOK {
			journalCommand(cmd, args)
		}
	}
	return code
}
