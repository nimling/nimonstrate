package nimonstrate

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

const (
	historyDir    = "history"
	exportNimonMD = "nimon.md"
	exportTest    = "test"
	exportPW      = "playwright"
	secretValue   = "<secret>"
)

var unrecorded = map[string]bool{"history": true, "serve": true, "run": true, "sessions": true, "doctor": true, "browsers": true}

type historyStep struct {
	At      time.Time `json:"at"`
	Session string    `json:"session"`
	Project string    `json:"project"`
	Command string    `json:"command"`
	Args    []string  `json:"args"`
	Base    string    `json:"base_url,omitempty"`
	OK      bool      `json:"ok"`
	Code    int       `json:"code"`
	Ms      int64     `json:"ms"`
	Secret  bool      `json:"secret,omitempty"`
}

type historyRow struct {
	ID      string    `json:"id"`
	Session string    `json:"session"`
	Project string    `json:"project"`
	Steps   int       `json:"steps"`
	Failed  int       `json:"failed"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
}

type stepRow struct {
	Step    int    `json:"step"`
	At      string `json:"at"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Code    int    `json:"code"`
	Ms      int64  `json:"ms"`
}

func historyRoot() (string, error) {
	root, err := storeRoot(false)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, historyDir), nil
}

func projectName() string {
	if root := ProjectRoot(); root != "" {
		return filepath.Base(root)
	}
	return "global"
}

func recordable(cmd *cobra.Command) bool {
	if cmd == nil || cmd.Parent() == nil || !cmd.Runnable() {
		return false
	}
	top := cmd
	for top.Parent() != nil && top.Parent() != rootCmd {
		top = top.Parent()
	}
	return !cli.Tooling[top.Name()] && !unrecorded[top.Name()]
}

func maskRequest(value string, header bool) string {
	if header {
		name, _, found := strings.Cut(value, ":")
		if found && sensitiveHeader.MatchString(strings.ToLower(strings.TrimSpace(name))) {
			return strings.TrimSpace(name) + ":" + redacted
		}
		return value
	}
	var parsed any
	if json.Unmarshal([]byte(value), &parsed) != nil {
		return value
	}
	var out strings.Builder
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(redactValue(parsed)) != nil {
		return value
	}
	return strings.TrimSpace(out.String())
}

func maskSecrets(args []string, secret bool) []string {
	masked := append([]string{}, args...)
	if len(masked) > 0 && masked[0] == "request" {
		for index := 1; index < len(masked); index++ {
			flag, value, joined := strings.Cut(masked[index], "=")
			switch {
			case (flag == "--data" || flag == "--header") && joined:
				masked[index] = flag + "=" + maskRequest(value, flag == "--header")
			case (flag == "--data" || flag == "--header") && index+1 < len(masked):
				masked[index+1] = maskRequest(masked[index+1], flag == "--header")
			}
		}
		return masked
	}
	if len(masked) < 2 || (masked[0] != "fill" && masked[0] != "type") {
		return masked
	}
	if secret || sensitiveField.MatchString(strings.Join(masked[1:len(masked)-1], " ")) {
		masked[len(masked)-1] = secretValue
	}
	return masked
}

func recordStep(cmd *cobra.Command, args []string, code int, started time.Time, secret bool) {
	if !recordable(cmd) {
		return
	}
	root, err := historyRoot()
	if err != nil {
		return
	}
	kept := commandArgs(args)
	kept = maskSecrets(kept, secret)
	step := historyStep{At: started, Session: sessionName(), Project: projectName(), Args: kept, Base: Setting("NIMON_BASE_URL"), OK: code == cli.ExitOK, Code: code, Ms: time.Since(started).Milliseconds(), Secret: secret}
	_ = appendHistory(root, step)
	pruneHistory(root)
	if project := ProjectRoot(); project != "" && strings.HasPrefix(root, project) {
		rel, _ := filepath.Rel(project, filepath.Dir(root))
		ensureIgnored(project, rel+"/history/")
	}
}

func appendHistory(root string, step historyStep) error {
	quoted := make([]string, len(step.Args))
	for index, arg := range step.Args {
		quoted[index] = quoteArg(arg)
	}
	step.Command = strings.Join(quoted, " ")
	dir := filepath.Join(root, step.At.Format("2006-01-02"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(step)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, slugify(step.Session)+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(append(raw, '\n'))
	return err
}

func pruneHistory(root string) {
	days, err := strconv.Atoi(Setting("NIMON_HISTORY_DAYS"))
	if err != nil || days <= 0 {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() < cutoff {
			_ = os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
}

func readSteps(path string) ([]historyStep, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var steps []historyStep
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for scanner.Scan() {
		var step historyStep
		if json.Unmarshal(scanner.Bytes(), &step) == nil {
			steps = append(steps, step)
		}
	}
	return steps, scanner.Err()
}

func historyIDs() (map[string]string, error) {
	root, err := historyRoot()
	if err != nil {
		return nil, err
	}
	files, _ := filepath.Glob(filepath.Join(root, "*", "*.jsonl"))
	ids := map[string]string{}
	for _, file := range files {
		ids[filepath.Base(filepath.Dir(file))+"/"+strings.TrimSuffix(filepath.Base(file), ".jsonl")] = file
	}
	return ids, nil
}

func historySteps(id string) ([]historyStep, error) {
	ids, err := historyIDs()
	if err != nil {
		return nil, err
	}
	path, found := ids[id]
	if !found {
		return nil, cli.Refused("no history called "+id, "Run nimon history list to see the ids.")
	}
	return readSteps(path)
}

var (
	historySession string
	historyProject string
	historyAs      string
	historyFile    string
	historyName    string
)

var historyCmd = &cobra.Command{
	Use:     "history",
	Short:   "Every step every session took in this project, recorded on its own, listed, shown and exported as a test",
	GroupID: groupProject,
}

var historyListCmd = &cobra.Command{
	Use:         "list",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The recorded sessions of the project, newest first: id, session, project, steps, failed steps and when",
	Example:     "  nimon history list --session checkout",
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ids, err := historyIDs()
		if err != nil {
			return err
		}
		rows := []historyRow{}
		for id, path := range ids {
			steps, err := readSteps(path)
			if err != nil || len(steps) == 0 {
				continue
			}
			row := historyRow{ID: id, Session: steps[0].Session, Project: steps[0].Project, Steps: len(steps), First: steps[0].At, Last: steps[len(steps)-1].At}
			for _, step := range steps {
				if !step.OK {
					row.Failed++
				}
			}
			if (historySession != "" && row.Session != historySession) || (historyProject != "" && row.Project != historyProject) {
				continue
			}
			rows = append(rows, row)
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Last.After(rows[j].Last) })
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var historyShowCmd = &cobra.Command{
	Use:         "show <id>",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The steps of one recorded session: when, the command, whether it passed and how long it took",
	Example:     "  nimon history show 2026-10-27/checkout",
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		steps, err := historySteps(args[0])
		if err != nil {
			return err
		}
		rows := make([]stepRow, len(steps))
		for index, step := range steps {
			rows[index] = stepRow{Step: index + 1, At: step.At.Format("15:04:05.000"), Command: step.Command, OK: step.OK, Code: step.Code, Ms: step.Ms}
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

type exportReply struct {
	File     string   `json:"file"`
	Steps    int      `json:"steps"`
	Skipped  []string `json:"skipped,omitempty"`
	Unmapped []string `json:"unmapped,omitempty"`
}

var historyExportCmd = &cobra.Command{
	Use:   "export <id>",
	Short: "Write a recorded session as a test: the passing steps that act or assert, as a .nimon.md, a Playwright style .nimon.ts or a Playwright .spec.ts",
	Long: `Write a recorded session as a test, so a check done through nimon is never written by hand.
The passing go, click, fill, type, press, select, check, expect, wait, resize and network steps are kept; reading
steps such as look and shot are left out, failed steps are skipped and named, and a masked secret is exported as
<secret> to fill in. --as nimon.md writes the markdown test, test a .nimon.ts in the Playwright style nimon runs,
playwright a .spec.ts for Playwright itself; a step the target form cannot say is listed as unmapped.`,
	Example: "  nimon history export 2026-10-27/checkout --as nimon.md --file tests/checkout.nimon.md",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		steps, err := historySteps(args[0])
		if err != nil {
			return err
		}
		name := historyName
		if name == "" {
			name = strings.ReplaceAll(filepath.Base(args[0]), "-", " ")
		}
		reply, body, err := exportSteps(steps, name, historyAs)
		if err != nil {
			return err
		}
		file := historyFile
		if file == "" {
			file = filepath.Join("tests", slugify(name)+map[string]string{exportNimonMD: specSuffix, exportTest: playSuffix, exportPW: ".spec.ts"}[historyAs])
		}
		if !filepath.IsAbs(file) {
			file = filepath.Join(workDir(), file)
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			return err
		}
		reply.File = file
		return printValue(cmd.OutOrStdout(), reply)
	},
}

func init() {
	historyListCmd.Flags().StringVar(&historySession, "session", "", "only this session")
	historyListCmd.Flags().StringVar(&historyProject, "project", "", "only this project")
	historyExportCmd.Flags().StringVar(&historyAs, "as", exportNimonMD, "nimon.md, test for a Playwright style .nimon.ts, or playwright for a .spec.ts")
	historyExportCmd.Flags().StringVar(&historyFile, "file", "", "where to write it, tests/<name> by default")
	historyExportCmd.Flags().StringVar(&historyName, "name", "", "the test name, the session name by default")
	historyCmd.AddCommand(historyListCmd, historyShowCmd, historyExportCmd)
	rootCmd.AddCommand(historyCmd)
}

var exported = map[string]bool{"go": true, "open": true, "click": true, "move": true, "drag": true, "scroll": true, "type": true, "fill": true, "check": true, "uncheck": true, "press": true, "select": true, "upload": true, "wait": true, "expect": true, "resize": true, "eval": true, "network": true, "storage": true, "dialog": true, "still": true}

func exportSteps(steps []historyStep, name string, as string) (exportReply, string, error) {
	if as != exportNimonMD && as != exportTest && as != exportPW {
		return exportReply{}, "", cli.Rejected("--as is nimon.md, test or playwright, got "+as, "")
	}
	reply := exportReply{}
	base := ""
	var lines [][]string
	for index, step := range steps {
		label := "step " + strconv.Itoa(index+1) + ": " + step.Command
		if len(step.Args) == 0 || !exported[step.Args[0]] {
			continue
		}
		if !step.OK {
			reply.Skipped = append(reply.Skipped, label+" failed")
			continue
		}
		args := step.Args
		if args[0] == "open" {
			if len(args) < 2 || strings.HasPrefix(args[1], "-") {
				continue
			}
			args = []string{"go", args[1]}
		}
		if args[0] == "network" && len(args) > 1 && !slices.Contains([]string{"wait", "route", "unroute"}, args[1]) {
			continue
		}
		if base == "" && step.Base != "" {
			base = step.Base
		}
		if step.Secret || slices.Contains(args, secretValue) {
			reply.Skipped = append(reply.Skipped, label+" types a secret, exported as "+secretValue+" to fill in")
		}
		lines = append(lines, args)
	}
	reply.Steps = len(lines)
	if as == exportNimonMD {
		step := storyStep{Number: 1, Prose: "Recorded by nimon and exported from its history."}
		for _, line := range lines {
			quoted := make([]string, len(line))
			for index, arg := range line {
				quoted[index] = quoteArg(arg)
			}
			step.Commands = append(step.Commands, strings.Join(quoted, " "))
		}
		var out strings.Builder
		sc := story{Title: name, BaseURL: base, Tests: []storyTest{{Name: name, Steps: []storyStep{step}}}}
		writeSpec(&out, sc)
		return reply, out.String(), nil
	}
	body, missed := playwrightSource(lines, name, base)
	reply.Unmapped = missed
	return reply, body, nil
}
