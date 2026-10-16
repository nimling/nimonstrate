package nimonstrate

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type scenarioStep struct {
	Number   int      `json:"number"`
	Prose    string   `json:"prose"`
	Commands []string `json:"commands"`
}

type scenario struct {
	Name     string         `json:"name"`
	Path     string         `json:"path"`
	Title    string         `json:"title"`
	Start    string         `json:"start,omitempty"`
	Services []string       `json:"services,omitempty"`
	Steps    []scenarioStep `json:"steps"`
}

var stepPattern = regexp.MustCompile(`^(\d+)\.\s+(.*)$`)

func scenarioDir() string {
	dir := Setting("NIMONSTRATE_SCENARIO_DIR")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(workDir(), dir)
	}
	return dir
}

func scenarioPath(name string) string {
	if strings.HasSuffix(name, ".md") && (filepath.IsAbs(name) || strings.Contains(name, string(os.PathSeparator))) {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(workDir(), name)
	}
	return filepath.Join(scenarioDir(), strings.TrimSuffix(name, ".md")+".md")
}

func parseScenario(path string) (scenario, error) {
	file, err := os.Open(path)
	if err != nil {
		return scenario{}, refused("no scenario at " + path)
	}
	defer file.Close()

	result := scenario{Name: strings.TrimSuffix(filepath.Base(path), ".md"), Path: path}
	var current *scenarioStep
	inFence := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			if current != nil && trimmed != "" {
				current.Commands = append(current.Commands, trimmed)
			}
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "# "):
			result.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		case strings.HasPrefix(trimmed, "Start:"):
			result.Start = strings.TrimSpace(strings.TrimPrefix(trimmed, "Start:"))
		case strings.HasPrefix(trimmed, "Services:"):
			for _, name := range strings.Split(strings.TrimPrefix(trimmed, "Services:"), ",") {
				if name = strings.TrimSpace(name); name != "" {
					result.Services = append(result.Services, name)
				}
			}
		default:
			if match := stepPattern.FindStringSubmatch(trimmed); match != nil {
				number, _ := strconv.Atoi(match[1])
				result.Steps = append(result.Steps, scenarioStep{Number: number, Prose: strings.TrimSpace(match[2])})
				current = &result.Steps[len(result.Steps)-1]
			} else if current != nil && trimmed != "" && strings.HasPrefix(line, " ") {
				current.Prose += " " + trimmed
			}
		}
	}
	if result.Title == "" {
		result.Title = result.Name
	}
	return result, scanner.Err()
}

func writeScenario(sc scenario) error {
	var out strings.Builder
	out.WriteString("# " + sc.Title + "\n\n")
	if sc.Start != "" {
		out.WriteString("Start: " + sc.Start + "\n")
	}
	if len(sc.Services) > 0 {
		out.WriteString("Services: " + strings.Join(sc.Services, ", ") + "\n")
	}
	if sc.Start != "" || len(sc.Services) > 0 {
		out.WriteString("\n")
	}
	for _, step := range sc.Steps {
		out.WriteString(strconv.Itoa(step.Number) + ". " + step.Prose + "\n")
		if len(step.Commands) > 0 {
			out.WriteString("   ```\n")
			for _, command := range step.Commands {
				out.WriteString("   " + command + "\n")
			}
			out.WriteString("   ```\n")
		}
	}
	if err := os.MkdirAll(filepath.Dir(sc.Path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(sc.Path, []byte(out.String()), 0o644)
}

func listScenarios() ([]scenario, error) {
	entries, err := os.ReadDir(scenarioDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var scenarios []scenario
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		sc, err := parseScenario(filepath.Join(scenarioDir(), entry.Name()))
		if err != nil {
			return nil, err
		}
		scenarios = append(scenarios, sc)
	}
	sort.Slice(scenarios, func(i, j int) bool { return scenarios[i].Name < scenarios[j].Name })
	return scenarios, nil
}

func unresolved(sc scenario) []scenarioStep {
	var steps []scenarioStep
	for _, step := range sc.Steps {
		if len(step.Commands) == 0 {
			steps = append(steps, step)
		}
	}
	return steps
}

func splitCommand(line string) ([]string, error) {
	var args []string
	var current strings.Builder
	quote := rune(0)
	escaped := false
	pending := false
	for _, r := range line {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
			pending = true
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			pending = true
		case r == ' ' || r == '\t':
			if pending {
				args = append(args, current.String())
				current.Reset()
				pending = false
			}
		default:
			current.WriteRune(r)
			pending = true
		}
	}
	if quote != 0 {
		return nil, rejected("unclosed quote in: " + line)
	}
	if pending {
		args = append(args, current.String())
	}
	return args, nil
}

func runOwn(args ...string) (string, error) {
	executable, err := resolvedExecutable()
	if err != nil {
		return "", err
	}
	argv := append(append([]string{}, args...), "--no-banner", "--no-color")
	if sessionFlag != "" {
		argv = append(argv, "--session", sessionFlag)
	}
	cmd := exec.Command(executable, argv...)
	cmd.Env = os.Environ()
	cmd.Dir = workDir()
	raw, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(raw))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, &codedError{code: exitFailure, message: text}
	}
	return text, nil
}

var (
	scenarioStart      string
	scenarioServices   string
	scenarioUnresolved bool
	scenarioStrict     bool
	scenarioNoRecord   bool
)

var scenarioCmd = &cobra.Command{
	Use:     "scenario",
	Short:   "Processes written in natural language under " + projectDirName + "/scenarios, run as tests and recorded",
	GroupID: groupProject,
}

var scenarioNewCmd = &cobra.Command{
	Use:   "new <name> [step]...",
	Short: "Write a scenario skeleton with its prose steps, --start names the route it opens",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := scenarioPath(args[0])
		if _, err := os.Stat(path); err == nil {
			return refused(path + " already exists, edit it or pick another name")
		}
		sc := scenario{Name: strings.TrimSuffix(filepath.Base(path), ".md"), Path: path, Title: strings.ReplaceAll(args[0], "-", " "), Start: scenarioStart}
		for _, name := range strings.Split(scenarioServices, ",") {
			if name = strings.TrimSpace(name); name != "" {
				sc.Services = append(sc.Services, name)
			}
		}
		for index, prose := range args[1:] {
			sc.Steps = append(sc.Steps, scenarioStep{Number: index + 1, Prose: prose})
		}
		if err := writeScenario(sc); err != nil {
			return err
		}
		cmd.Println("wrote " + path)
		return nil
	},
}

type scenarioRow struct {
	Name       string `json:"name"`
	Title      string `json:"title"`
	Start      string `json:"start,omitempty"`
	Steps      int    `json:"steps"`
	Unresolved int    `json:"unresolved"`
}

var scenarioListCmd = &cobra.Command{
	Use:   "list",
	Short: "Every scenario, its start route, steps and how many are still prose only",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		scenarios, err := listScenarios()
		if err != nil {
			return err
		}
		var rows []scenarioRow
		for _, sc := range scenarios {
			open := len(unresolved(sc))
			if scenarioUnresolved && open == 0 {
				continue
			}
			rows = append(rows, scenarioRow{Name: sc.Name, Title: sc.Title, Start: sc.Start, Steps: len(sc.Steps), Unresolved: open})
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var scenarioResolveCmd = &cobra.Command{
	Use:   "resolve <name>",
	Short: "Print the next prose only step and the elements on its page, so the agent writes its commands back",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		sc, err := parseScenario(scenarioPath(args[0]))
		if err != nil {
			return err
		}
		open := unresolved(sc)
		if len(open) == 0 {
			cmd.Println("every step of " + sc.Name + " is resolved")
			return nil
		}
		step := open[0]
		if err := ensureOpen(sc, cmd); err != nil {
			return err
		}
		var reply snapshotReply
		if err := call("snapshot", snapshotRequest{A11y: true}, &reply); err != nil {
			return err
		}
		if jsonFlag {
			return printValue(cmd.OutOrStdout(), map[string]any{"scenario": sc.Name, "step": step, "hits": reply.Hits})
		}
		cmd.Println(bold("Step "+strconv.Itoa(step.Number)) + "  " + step.Prose)
		cmd.Println(dim("write its commands in a fenced block under the step in " + sc.Path))
		return printValue(cmd.OutOrStdout(), reply.Hits)
	},
}

func ensureOpen(sc scenario, cmd *cobra.Command) error {
	for _, name := range sc.Services {
		services, err := pickServices([]string{name})
		if err != nil {
			return err
		}
		for _, entry := range services {
			if _, err := serviceUp(entry); err != nil {
				return err
			}
		}
	}
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		if _, err := runOwn("open"); err != nil {
			return err
		}
	}
	if sc.Start != "" {
		if _, err := runOwn("go", sc.Start); err != nil {
			return err
		}
	}
	return nil
}

type scenarioOutcome struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Step   int    `json:"step,omitempty"`
	Detail string `json:"detail,omitempty"`
	MP4    string `json:"mp4,omitempty"`
	GIF    string `json:"gif,omitempty"`
	Report string `json:"report,omitempty"`
}

func runScenario(sc scenario, cmd *cobra.Command) scenarioOutcome {
	outcome := scenarioOutcome{Name: sc.Name, Passed: true}
	if open := unresolved(sc); len(open) > 0 && scenarioStrict {
		return scenarioOutcome{Name: sc.Name, Step: open[0].Number, Detail: "step " + strconv.Itoa(open[0].Number) + " has no commands: " + open[0].Prose}
	}
	if err := ensureOpen(sc, cmd); err != nil {
		return scenarioOutcome{Name: sc.Name, Detail: err.Error()}
	}
	if !scenarioNoRecord {
		if _, err := runOwn("record", "start", "--name", sc.Name); err != nil {
			return scenarioOutcome{Name: sc.Name, Detail: err.Error()}
		}
	}
	for _, step := range sc.Steps {
		if len(step.Commands) == 0 {
			outcome = scenarioOutcome{Name: sc.Name, Step: step.Number, Detail: "stopped at the prose only step " + strconv.Itoa(step.Number) + ": " + step.Prose + ", run nimonstrate scenario resolve " + sc.Name}
			break
		}
		if _, err := runOwn("caption", step.Prose); err != nil {
			outcome = scenarioOutcome{Name: sc.Name, Step: step.Number, Detail: err.Error()}
			break
		}
		failed := false
		for _, line := range step.Commands {
			args, err := splitCommand(line)
			if err != nil {
				outcome = scenarioOutcome{Name: sc.Name, Step: step.Number, Detail: err.Error()}
				failed = true
				break
			}
			if _, err := runOwn(args...); err != nil {
				outcome = scenarioOutcome{Name: sc.Name, Step: step.Number, Detail: line + ": " + err.Error()}
				failed = true
				break
			}
		}
		if failed {
			break
		}
	}
	if !scenarioNoRecord {
		stopArgs := []string{"record", "stop", "--json"}
		if recordMP4 {
			stopArgs = append(stopArgs, "--mp4")
		}
		if recordGIF {
			stopArgs = append(stopArgs, "--gif")
		}
		text, err := runOwn(stopArgs...)
		if err != nil {
			outcome.Detail = strings.TrimSpace(outcome.Detail + " " + err.Error())
			outcome.Passed = false
		} else {
			var result composeResult
			if decodeErr := jsonInto(text, &result); decodeErr == nil {
				outcome.MP4, outcome.GIF, outcome.Report = result.MP4, result.GIF, result.Report
			}
		}
	}
	return outcome
}

var scenarioRunCmd = &cobra.Command{
	Use:   "run <name>...",
	Short: "Run scenarios with no model: services up, open the start, record, each step's commands, compose",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var outcomes []scenarioOutcome
		failed := false
		for _, name := range args {
			sc, err := parseScenario(scenarioPath(name))
			if err != nil {
				return err
			}
			outcome := runScenario(sc, cmd)
			failed = failed || !outcome.Passed
			outcomes = append(outcomes, outcome)
		}
		if err := printValue(cmd.OutOrStdout(), outcomes); err != nil {
			return err
		}
		if failed {
			return &codedError{code: exitFailure, message: "a scenario failed, see the detail above"}
		}
		return nil
	},
}

var targetCommands = map[string]int{
	"click": 0, "dblclick": 0, "rightclick": 0, "hover": 0, "move": 0, "select": 0, "upload": 0, "focus": 0, "zoom": 0, "expect": 0, "wait": 0, "drag": 0,
}

type staleRow struct {
	Name   string `json:"name"`
	Step   int    `json:"step"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

var scenarioCheckCmd = &cobra.Command{
	Use:   "check [name]...",
	Short: "Resolve every target in every command on its route and list the stale ones, non zero when any",
	RunE: func(cmd *cobra.Command, args []string) error {
		var scenarios []scenario
		if len(args) == 0 {
			all, err := listScenarios()
			if err != nil {
				return err
			}
			scenarios = all
		}
		for _, name := range args {
			sc, err := parseScenario(scenarioPath(name))
			if err != nil {
				return err
			}
			scenarios = append(scenarios, sc)
		}
		var stale []staleRow
		for _, sc := range scenarios {
			if err := ensureOpen(sc, cmd); err != nil {
				return err
			}
			for _, step := range sc.Steps {
				for _, line := range step.Commands {
					parts, err := splitCommand(line)
					if err != nil || len(parts) < 2 {
						continue
					}
					if _, takes := targetCommands[parts[0]]; !takes {
						continue
					}
					targets := []string{parts[1]}
					if parts[0] == "drag" && len(parts) > 2 {
						targets = append(targets, parts[2])
					}
					if parts[0] == "type" && len(parts) > 2 {
						targets = []string{parts[1]}
					}
					for _, target := range targets {
						if target == "off" || target == "reset" || strings.HasPrefix(target, "--") || strings.HasPrefix(target, "@") || strings.Count(target, ",") == 3 {
							continue
						}
						var found hit
						if err := call("resolve", navigateRequest{Target: target}, &found); err != nil {
							stale = append(stale, staleRow{Name: sc.Name, Step: step.Number, Target: target, Detail: err.Error()})
						}
					}
				}
			}
		}
		if len(stale) == 0 {
			cmd.Println("every target resolves")
			return nil
		}
		if err := printValue(cmd.OutOrStdout(), stale); err != nil {
			return err
		}
		return &codedError{code: exitFailure, message: strconv.Itoa(len(stale)) + " targets no longer resolve"}
	},
}

func init() {
	scenarioNewCmd.Flags().StringVar(&scenarioStart, "start", "", "the route the scenario opens first")
	scenarioNewCmd.Flags().StringVar(&scenarioServices, "services", "", "services to bring up first, comma separated")
	scenarioListCmd.Flags().BoolVar(&scenarioUnresolved, "unresolved", false, "only scenarios with prose only steps")
	scenarioRunCmd.Flags().BoolVar(&scenarioStrict, "strict", false, "refuse a scenario with a prose only step")
	scenarioRunCmd.Flags().BoolVar(&scenarioNoRecord, "no-record", false, "run without recording")
	scenarioRunCmd.Flags().BoolVar(&recordMP4, "mp4", false, "write an mp4")
	scenarioRunCmd.Flags().BoolVar(&recordGIF, "gif", false, "write a gif")
	scenarioCmd.AddCommand(scenarioNewCmd, scenarioListCmd, scenarioResolveCmd, scenarioRunCmd, scenarioCheckCmd)
	rootCmd.AddCommand(scenarioCmd)
}
