package nimonstrate

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

type storyStep struct {
	Number   int      `json:"number"`
	Prose    string   `json:"prose"`
	Commands []string `json:"commands"`
}

type storyTest struct {
	Name  string      `json:"name"`
	Steps []storyStep `json:"steps"`
}

type story struct {
	Name       string                 `json:"name"`
	Path       string                 `json:"path"`
	Title      string                 `json:"title"`
	Host       string                 `json:"host,omitempty"`
	Start      string                 `json:"start,omitempty"`
	Services   []string               `json:"services,omitempty"`
	Pace       string                 `json:"pace,omitempty"`
	LastRun    string                 `json:"last_run,omitempty"`
	LastResult string                 `json:"last_result,omitempty"`
	Video      string                 `json:"video,omitempty"`
	BaseURL    string                 `json:"base_url,omitempty"`
	Viewport   string                 `json:"viewport,omitempty"`
	Storage    string                 `json:"storage,omitempty"`
	Timeout    string                 `json:"timeout,omitempty"`
	Retries    string                 `json:"retries,omitempty"`
	Steps      []storyStep            `json:"steps"`
	Tests      []storyTest            `json:"tests,omitempty"`
	Hooks      map[string][]storyStep `json:"hooks,omitempty"`
	Unmapped   []string               `json:"unmapped,omitempty"`
}

var stepPattern = regexp.MustCompile(`^(\d+)\.\s+(.*)$`)

func storyHome(start string) (string, error) {
	pageURL := ""
	if start != "" {
		if resolved, err := resolveRoute(start); err == nil {
			pageURL = resolved
		}
	}
	if pageURL == "" {
		var status statusReply
		if err := call("status", nil, &status); err == nil {
			pageURL = status.URL
		}
	}
	return storePath(pageURL, "stories")
}

func storyPath(name string) string {
	if strings.HasSuffix(name, ".md") && (filepath.IsAbs(name) || strings.Contains(name, string(os.PathSeparator))) {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(workDir(), name)
	}
	slug := strings.TrimSuffix(name, ".md")
	for _, dir := range storeKinds("stories") {
		path := filepath.Join(dir, slug+".md")
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return slug
}

var hookNames = []string{"before all", "before each", "after each", "after all"}

type storySection struct {
	name  string
	steps []storyStep
}

func parseStory(path string) (story, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return story{}, cli.Refused("no story called "+path+"; nimon story list shows them", "")
	}
	result := story{Name: strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".md"), ".nimon"), Path: path}
	head := frontmatter(path)
	result.Title = head["story"]
	result.Host = head["host"]
	result.Start = head["start"]
	result.Pace = head["pace"]
	result.BaseURL = head["base_url"]
	result.Viewport = head["viewport"]
	result.Storage = head["storage"]
	result.Timeout = head["timeout"]
	result.Retries = head["retries"]
	result.LastRun = head["last_run"]
	result.LastResult = head["last_result"]
	result.Video = head["video"]
	for _, name := range strings.Split(head["services"], ",") {
		if name = strings.TrimSpace(name); name != "" {
			result.Services = append(result.Services, name)
		}
	}
	body := string(raw)
	if strings.HasPrefix(body, "---\n") {
		if end := strings.Index(body[4:], "\n---"); end >= 0 {
			body = body[4+end+4:]
		}
	}
	sections := []storySection{{}}
	inFence := false
	scanner := bufio.NewScanner(strings.NewReader(body))
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		current := &sections[len(sections)-1]
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			if inFence && len(current.steps) == 0 && current.name != "" {
				current.steps = append(current.steps, storyStep{Number: 1})
			}
			continue
		}
		if inFence {
			if n := len(current.steps); n > 0 && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				current.steps[n-1].Commands = append(current.steps[n-1].Commands, trimmed)
			}
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			sections = append(sections, storySection{name: strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))})
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			if result.Title == "" {
				result.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			}
			continue
		}
		if match := stepPattern.FindStringSubmatch(trimmed); match != nil {
			number, _ := strconv.Atoi(match[1])
			current.steps = append(current.steps, storyStep{Number: number, Prose: strings.TrimSpace(match[2])})
		} else if n := len(current.steps); n > 0 && trimmed != "" && strings.HasPrefix(line, " ") {
			current.steps[n-1].Prose = strings.TrimSpace(current.steps[n-1].Prose + " " + trimmed)
		}
	}
	result.Steps = sections[0].steps
	for _, section := range sections[1:] {
		if hook := strings.ToLower(section.name); slices.Contains(hookNames, hook) {
			if result.Hooks == nil {
				result.Hooks = map[string][]storyStep{}
			}
			result.Hooks[hook] = append(result.Hooks[hook], section.steps...)
			continue
		}
		result.Tests = append(result.Tests, storyTest{Name: section.name, Steps: section.steps})
	}
	if result.Title == "" {
		result.Title = result.Name
	}
	return result, scanner.Err()
}

func writeSteps(out *strings.Builder, steps []storyStep) {
	for _, step := range steps {
		if step.Prose != "" {
			out.WriteString(strconv.Itoa(step.Number) + ". " + step.Prose + "\n")
		}
		if len(step.Commands) > 0 {
			indent := "   "
			if step.Prose == "" {
				indent = ""
			}
			out.WriteString(indent + "```\n")
			for _, command := range step.Commands {
				out.WriteString(indent + command + "\n")
			}
			out.WriteString(indent + "```\n")
		}
	}
}

func writeStory(sc story) error {
	var out strings.Builder
	writeSpec(&out, sc)
	if err := os.MkdirAll(filepath.Dir(sc.Path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(sc.Path, []byte(out.String()), 0o644)
}

func writeSpec(out *strings.Builder, sc story) {
	out.WriteString("---\n")
	out.WriteString("story: " + yamlString(sc.Title) + "\n")
	for _, field := range [][2]string{{"host", sc.Host}, {"start", sc.Start}, {"services", strings.Join(sc.Services, ", ")}, {"base_url", sc.BaseURL}, {"viewport", sc.Viewport}, {"storage", sc.Storage}, {"timeout", sc.Timeout}, {"retries", sc.Retries}, {"pace", sc.Pace}} {
		if field[1] != "" {
			out.WriteString(field[0] + ": " + yamlString(field[1]) + "\n")
		}
	}
	if sc.LastRun != "" {
		out.WriteString("last_run: " + yamlString(sc.LastRun) + "\n")
		out.WriteString("last_result: " + yamlString(sc.LastResult) + "\n")
	}
	if sc.Video != "" {
		out.WriteString("video: " + yamlString(sc.Video) + "\n")
	}
	out.WriteString("---\n\n# " + sc.Title + "\n\n")
	if len(sc.Unmapped) > 0 {
		out.WriteString("Not imported, line by line:\n\n")
		for _, line := range sc.Unmapped {
			out.WriteString("- " + line + "\n")
		}
		out.WriteString("\n")
	}
	writeSteps(out, sc.Steps)
	sections := func(names ...string) {
		for _, hook := range names {
			if steps, found := sc.Hooks[hook]; found {
				out.WriteString("\n## " + strings.ToUpper(hook[:1]) + hook[1:] + "\n\n")
				writeSteps(out, steps)
			}
		}
	}
	sections("before all", "before each")
	for _, test := range sc.Tests {
		out.WriteString("\n## " + test.Name + "\n\n")
		writeSteps(out, test.Steps)
	}
	sections("after each", "after all")
}

func listStories() ([]story, error) {
	var stories []story
	for _, dir := range storeKinds("stories") {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			sc, err := parseStory(filepath.Join(dir, entry.Name()))
			if err != nil {
				return nil, err
			}
			stories = append(stories, sc)
		}
	}
	sort.Slice(stories, func(i, j int) bool { return stories[i].Path < stories[j].Path })
	return stories, nil
}
func unresolved(sc story) []storyStep {
	var steps []storyStep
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
		return nil, cli.Rejected("unclosed quote in: "+line, "")
	}
	if pending {
		args = append(args, current.String())
	}
	return args, nil
}

func runOwn(args ...string) (string, error) {
	executable, err := cli.Executable()
	if err != nil {
		return "", err
	}
	argv := append(append([]string{}, args...), "--no-banner", "--no-color")
	if sessionFlag != "" && !slices.Contains(args, "--session") {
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
		return text, &cli.Error{Code: cli.ExitFailure, Message: text}
	}
	return text, nil
}

var (
	storyEvery      string
	storySpeed      string
	storyTyping     string
	storyStart      string
	storyServices   string
	storyUnresolved bool
	storyStrict     bool
	storyNoRecord   bool
)

var storyCmd = &cobra.Command{
	Use:     "story",
	Short:   "Processes written in natural language under " + projectDirName + "/<host>/stories, run as tests and recorded",
	GroupID: groupProject,
}

var storyNewCmd = &cobra.Command{
	Use:   "new <name> [step]...",
	Short: "Write a story skeleton with its prose steps, --start names the route it opens",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if existing := storyPath(args[0]); strings.HasSuffix(existing, ".md") {
			return cli.Refused(existing+" already exists, edit it or pick another name", "")
		}
		home, err := storyHome(storyStart)
		if err != nil {
			return err
		}
		path := filepath.Join(home, slugify(args[0])+".md")
		sc := story{Name: slugify(args[0]), Path: path, Title: strings.ReplaceAll(args[0], "-", " "), Host: filepath.Base(filepath.Dir(home)), Start: storyStart}
		for _, name := range strings.Split(storyServices, ",") {
			if name = strings.TrimSpace(name); name != "" {
				sc.Services = append(sc.Services, name)
			}
		}
		for index, prose := range args[1:] {
			sc.Steps = append(sc.Steps, storyStep{Number: index + 1, Prose: prose})
		}
		if err := writeStory(sc); err != nil {
			return err
		}
		cmd.Println("wrote " + path)
		return nil
	},
}

type storyRow struct {
	Name       string `json:"name"`
	Title      string `json:"title"`
	Start      string `json:"start,omitempty"`
	Steps      int    `json:"steps"`
	Unresolved int    `json:"unresolved"`
}

var storyListCmd = &cobra.Command{
	Use:   "list",
	Short: "Every story, its start route, steps and how many are still prose only",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		stories, err := listStories()
		if err != nil {
			return err
		}
		var rows []storyRow
		for _, sc := range stories {
			open := len(unresolved(sc))
			if storyUnresolved && open == 0 {
				continue
			}
			rows = append(rows, storyRow{Name: sc.Name, Title: sc.Title, Start: sc.Start, Steps: len(sc.Steps), Unresolved: open})
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var storyResolveCmd = &cobra.Command{
	Use:         "resolve <name>",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Print the next prose only step and the elements on its page, so the agent writes its commands back",
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		sc, err := parseStory(storyPath(args[0]))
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
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), map[string]any{"story": sc.Name, "step": step, "hits": reply.Hits})
		}
		cmd.Println(style.Bold("Step "+strconv.Itoa(step.Number)) + "  " + step.Prose)
		cmd.Println(style.Dim("write its commands in a fenced block under the step in " + sc.Path))
		return printValue(cmd.OutOrStdout(), reply.Hits)
	},
}

func ensureOpen(sc story, cmd *cobra.Command) error {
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

type storyOutcome struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Step   int    `json:"step,omitempty"`
	Detail string `json:"detail,omitempty"`
	MP4    string `json:"mp4,omitempty"`
	GIF    string `json:"gif,omitempty"`
	Report string `json:"report,omitempty"`
}

func runStory(sc story, cmd *cobra.Command) storyOutcome {
	outcome := playStory(sc, cmd)
	sc.LastRun = time.Now().Format(time.RFC3339)
	sc.LastResult = "passed"
	if !outcome.Passed {
		sc.LastResult = "failed at step " + strconv.Itoa(outcome.Step) + ": " + clip(outcome.Detail)
	}
	if outcome.MP4 != "" {
		sc.Video = outcome.MP4
	}
	if outcome.GIF != "" {
		sc.Video = outcome.GIF
	}
	if strings.HasSuffix(sc.Path, ".md") {
		_ = writeStory(sc)
	}
	return outcome
}

func playStory(sc story, cmd *cobra.Command) storyOutcome {
	outcome := storyOutcome{Name: sc.Name, Passed: true}
	if open := unresolved(sc); len(open) > 0 && storyStrict {
		return storyOutcome{Name: sc.Name, Step: open[0].Number, Detail: "step " + strconv.Itoa(open[0].Number) + " has no commands: " + open[0].Prose}
	}
	if err := ensureOpen(sc, cmd); err != nil {
		return storyOutcome{Name: sc.Name, Detail: err.Error()}
	}
	pace := []string{"pace"}
	for _, part := range strings.Split(sc.Pace, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(part), " ")
		if found && (key == "cursor" || key == "typing" || key == "settle") {
			pace = append(pace, "--"+strings.Replace(key, "cursor", "speed", 1), strings.TrimSpace(value))
		}
	}
	if storySpeed != "" {
		pace = append(pace, "--speed", storySpeed)
	}
	if storyTyping != "" {
		pace = append(pace, "--typing", storyTyping)
	}
	if len(pace) > 1 {
		if _, err := runOwn(pace...); err != nil {
			return storyOutcome{Name: sc.Name, Detail: err.Error()}
		}
	}
	if !storyNoRecord {
		if _, err := runOwn("record", "start", "--name", sc.Name); err != nil {
			return storyOutcome{Name: sc.Name, Detail: err.Error()}
		}
	}
	for _, step := range sc.Steps {
		if len(step.Commands) == 0 {
			outcome = storyOutcome{Name: sc.Name, Step: step.Number, Detail: "stopped at the prose only step " + strconv.Itoa(step.Number) + ": " + step.Prose + ", run nimon story resolve " + sc.Name}
			break
		}
		if _, err := runOwn("caption", step.Prose); err != nil {
			outcome = storyOutcome{Name: sc.Name, Step: step.Number, Detail: err.Error()}
			break
		}
		failed := false
		for _, line := range step.Commands {
			args, err := splitCommand(line)
			if err != nil {
				outcome = storyOutcome{Name: sc.Name, Step: step.Number, Detail: err.Error()}
				failed = true
				break
			}
			if _, err := runOwn(args...); err != nil {
				outcome = storyOutcome{Name: sc.Name, Step: step.Number, Detail: line + ": " + err.Error()}
				failed = true
				break
			}
		}
		if failed {
			break
		}
	}
	if !storyNoRecord {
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
			result, keepErr := keepComposed(text)
			if keepErr != nil {
				outcome.Detail = strings.TrimSpace(outcome.Detail + " " + keepErr.Error())
				outcome.Passed = false
			}
			outcome.MP4, outcome.GIF, outcome.Report = result.MP4, result.GIF, result.Report
		}
	}
	return outcome
}

var storyRunCmd = &cobra.Command{
	Use:   "run <name>...",
	Short: "Run stories with no model: services up, open the start, record, each step's commands, compose",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		every, err := parseDuration(storyEvery, 0)
		if err != nil {
			return err
		}
		for round := 1; ; round++ {
			var outcomes []storyOutcome
			failed := false
			for _, name := range args {
				sc, err := parseStory(storyPath(name))
				if err != nil {
					return err
				}
				outcome := runStory(sc, cmd)
				failed = failed || !outcome.Passed
				outcomes = append(outcomes, outcome)
			}
			if err := printValue(cmd.OutOrStdout(), outcomes); err != nil {
				return err
			}
			if every == 0 {
				if failed {
					return &cli.Error{Code: cli.ExitFailure, Message: "a story failed, see the detail above"}
				}
				return nil
			}
			cmd.Println(style.Dim("round " + strconv.Itoa(round) + " done, next in " + every.String()))
			select {
			case <-cmd.Context().Done():
				return nil
			case <-time.After(every):
			}
		}
	},
}

var targetCommands = map[string]int{
	"click": 0, "tap": 0, "move": 0, "select": 0, "upload": 0, "spotlight": 0, "focus": 0, "blur": 0, "dispatch": 0, "zoom": 0, "expect": 0, "wait": 0, "drag": 0,
}

type staleRow struct {
	Name   string `json:"name"`
	Step   int    `json:"step"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

var storyCheckCmd = &cobra.Command{
	Use:   "check [name]...",
	Short: "Resolve every target in every command on its route and list the stale ones, non zero when any",
	RunE: func(cmd *cobra.Command, args []string) error {
		var stories []story
		if len(args) == 0 {
			all, err := listStories()
			if err != nil {
				return err
			}
			stories = all
		}
		for _, name := range args {
			sc, err := parseStory(storyPath(name))
			if err != nil {
				return err
			}
			stories = append(stories, sc)
		}
		var stale []staleRow
		for _, sc := range stories {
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
		return &cli.Error{Code: cli.ExitFailure, Message: strconv.Itoa(len(stale)) + " targets no longer resolve"}
	},
}

func init() {
	storyNewCmd.Flags().StringVar(&storyStart, "start", "", "the route the story opens first")
	storyNewCmd.Flags().StringVar(&storyServices, "services", "", "services to bring up first, comma separated")
	storyListCmd.Flags().BoolVar(&storyUnresolved, "unresolved", false, "only stories with prose only steps")
	storyRunCmd.Flags().BoolVar(&storyStrict, "strict", false, "refuse a story with a prose only step")
	storyRunCmd.Flags().BoolVar(&storyNoRecord, "no-record", false, "run without recording")
	storyRunCmd.Flags().StringVar(&storyEvery, "every", "", "run again on this interval until interrupted, such as 30m")
	storyRunCmd.Flags().StringVar(&storySpeed, "speed", "", "cursor speed multiplier for this run, over the story's pace")
	storyRunCmd.Flags().StringVar(&storyTyping, "typing", "", "delay between typed keys for this run, such as 80ms")
	storyRunCmd.Flags().BoolVar(&recordMP4, "mp4", false, "write an mp4")
	storyRunCmd.Flags().BoolVar(&recordGIF, "gif", false, "write a gif")
	storyCmd.AddCommand(storyNewCmd, storyListCmd, storyResolveCmd, storyRunCmd, storyCheckCmd)
	rootCmd.AddCommand(storyCmd)
}
