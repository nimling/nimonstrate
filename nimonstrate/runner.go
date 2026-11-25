package nimonstrate

import (
	"encoding/json"
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimling/nimbody/cli"
	"github.com/nimling/nimbody/respond"
	"github.com/nimling/nimbody/stream"
	"github.com/spf13/cobra"
)

const (
	specSuffix  = ".nimon.md"
	traceOff    = "off"
	traceOn     = "on"
	traceFail   = "failure"
	statusPass  = "passed"
	statusFail  = "failed"
	statusFlaky = "flaky"
)

var skippedDirs = map[string]bool{"node_modules": true, ".git": true, "dist": true, "build": true, "vendor": true, "recordings": true, "shots": true, "run": true, "test-results": true}

type specCase struct {
	ID    string
	File  string
	Story *story
	Test  string
	Steps []storyStep
}

type traceStep struct {
	Attempt int    `json:"attempt"`
	Section string `json:"section"`
	Step    int    `json:"step"`
	Prose   string `json:"prose,omitempty"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Ms      int64  `json:"ms"`
	Output  string `json:"output,omitempty"`
	Shot    string `json:"shot,omitempty"`
}

type caseResult struct {
	Test     string      `json:"test"`
	Status   string      `json:"status"`
	Attempts int         `json:"attempts"`
	Ms       int64       `json:"ms"`
	Worker   int         `json:"worker"`
	File     string      `json:"file"`
	Error    string      `json:"error,omitempty"`
	Trace    string      `json:"trace,omitempty"`
	Video    string      `json:"video,omitempty"`
	Steps    []traceStep `json:"steps,omitempty"`
}

type runOptions struct {
	Workers  int
	Retries  int
	Grep     string
	Reporter []string
	Output   string
	Trace    string
	Video    bool
	Headed   bool
	Update   bool
}

var runFlags runOptions

func specFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() && path != dir && skippedDirs[entry.Name()] {
			return filepath.SkipDir
		}
		if !entry.IsDir() && (strings.HasSuffix(entry.Name(), specSuffix) || strings.HasSuffix(entry.Name(), playSuffix)) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func gatherSpecs(args []string) ([]string, []string, error) {
	var files, tags []string
	if len(args) == 0 {
		stories, err := listStories()
		if err != nil {
			return nil, nil, err
		}
		for _, sc := range stories {
			files = append(files, sc.Path)
		}
		found, err := specFiles(workDir())
		if err != nil {
			return nil, nil, err
		}
		files = append(files, found...)
	}
	for _, arg := range args {
		path := arg
		if !filepath.IsAbs(path) {
			path = filepath.Join(workDir(), arg)
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			found, err := specFiles(path)
			if err != nil {
				return nil, nil, err
			}
			files = append(files, found...)
			continue
		}
		if _, err := os.Stat(path); err == nil && (strings.HasSuffix(path, ".md") || strings.HasSuffix(path, playSuffix)) {
			files = append(files, path)
			continue
		}
		if stored := storyPath(arg); strings.HasSuffix(stored, ".md") {
			files = append(files, stored)
			continue
		}
		tags = append(tags, arg)
	}
	slices.Sort(files)
	return slices.Compact(files), tags, nil
}

func expandSpecs(files []string, grep string) ([]specCase, error) {
	var pattern *regexp.Regexp
	if grep != "" {
		compiled, err := regexp.Compile(grep)
		if err != nil {
			return nil, cli.Rejected("unreadable --grep "+grep+": "+err.Error(), "")
		}
		pattern = compiled
	}
	var cases []specCase
	for _, file := range files {
		parsed, err := parseSpec(file)
		if err != nil {
			return nil, err
		}
		sc := &parsed
		tests := sc.Tests
		if len(sc.Steps) > 0 || len(tests) == 0 {
			tests = append([]storyTest{{Name: sc.Title, Steps: sc.Steps}}, tests...)
		}
		for _, test := range tests {
			id := sc.Title
			if test.Name != sc.Title {
				id += " › " + test.Name
			}
			if pattern != nil && !pattern.MatchString(id) && !pattern.MatchString(file) {
				continue
			}
			cases = append(cases, specCase{ID: id, File: file, Story: sc, Test: test.Name, Steps: test.Steps})
		}
	}
	return cases, nil
}

type worker struct {
	index   int
	session string
	options runOptions
	seen    map[string]*story
	failed  map[string]string
}

func (w *worker) line(command string, sc *story) ([]string, error) {
	args, err := splitCommand(command)
	if err != nil {
		return nil, err
	}
	if len(args) > 0 && (args[0] == "tests" || args[0] == "story" || args[0] == "open" || args[0] == "close") {
		return nil, cli.Rejected(args[0]+" does not run inside a test", "")
	}
	args = append(args, "--session", w.session)
	if base := orDefault(sc.BaseURL, Setting("NIMON_BASE_URL")); base != "" {
		args = append(args, "--base-url", base)
	}
	if sc.Timeout != "" {
		args = append(args, "--timeout", sc.Timeout)
	}
	return args, nil
}

func (w *worker) run(section string, steps []storyStep, sc *story, attempt int, dir string, trace *[]traceStep) error {
	for _, step := range steps {
		for _, command := range step.Commands {
			args, err := w.line(command, sc)
			if err != nil {
				return err
			}
			started := time.Now()
			text, err := runOwn(args...)
			entry := traceStep{Attempt: attempt, Section: section, Step: step.Number, Prose: step.Prose, Command: command, OK: err == nil, Ms: time.Since(started).Milliseconds(), Output: clip(text)}
			if dir != "" && (w.options.Trace == traceOn || (err != nil && w.options.Trace == traceFail)) {
				shot := filepath.Join(dir, "a"+strconv.Itoa(attempt)+"-"+strconv.Itoa(len(*trace)+1)+".png")
				if _, shotErr := runOwn("shot", "--file", shot, "--session", w.session); shotErr == nil {
					entry.Shot = shot
				}
			}
			*trace = append(*trace, entry)
			if err != nil {
				return &cli.Error{Code: cli.ExitFailure, Message: section + " step " + strconv.Itoa(step.Number) + ", " + command + ": " + text}
			}
		}
	}
	return nil
}

func (w *worker) attempt(test specCase, attempt int, dir string, trace *[]traceStep) (string, error) {
	sc := test.Story
	viewport := sc.Viewport
	if viewport == "" {
		viewport = Setting("NIMON_VIEWPORT")
	}
	setup := [][]string{{"network", "unroute"}, {"storage", "clear"}, {"resize", viewport}}
	if sc.Storage != "" {
		setup = append(setup, []string{"storage", "load", sc.Storage})
	}
	for _, args := range setup {
		if text, err := runOwn(append(args, "--session", w.session)...); err != nil {
			return "", &cli.Error{Code: cli.ExitFailure, Message: strings.Join(args, " ") + ": " + text}
		}
	}
	if _, seen := w.seen[test.File]; !seen {
		w.seen[test.File] = sc
		if err := w.run("before all", sc.Hooks["before all"], sc, attempt, dir, trace); err != nil {
			w.failed[test.File] = err.Error()
		}
	}
	if reason := w.failed[test.File]; reason != "" {
		return "", &cli.Error{Code: cli.ExitFailure, Message: reason}
	}
	video := ""
	if w.options.Video {
		if _, err := runOwn("record", "start", "--name", slugify(test.ID), "--session", w.session); err != nil {
			return "", err
		}
	}
	if sc.Start != "" {
		args, err := w.line("go "+quoteArg(sc.Start), sc)
		if err != nil {
			return "", err
		}
		if text, err := runOwn(args...); err != nil {
			return "", &cli.Error{Code: cli.ExitFailure, Message: "start " + sc.Start + ": " + text}
		}
	}
	failure := w.run("before each", sc.Hooks["before each"], sc, attempt, dir, trace)
	if failure == nil {
		failure = w.run("test", test.Steps, sc, attempt, dir, trace)
	}
	if err := w.run("after each", sc.Hooks["after each"], sc, attempt, dir, trace); err != nil && failure == nil {
		failure = err
	}
	if w.options.Video {
		text, err := runOwn("record", "stop", "--mp4", "--json", "--session", w.session)
		var composed composeResult
		if err == nil && jsonInto(text, &composed) == nil {
			video = composed.MP4
		}
	}
	return video, failure
}

func (w *worker) finish() {
	for file, sc := range w.seen {
		if w.failed[file] == "" {
			var trace []traceStep
			_ = w.run("after all", sc.Hooks["after all"], sc, 1, "", &trace)
		}
	}
	_, _ = runOwn("close", "--session", w.session)
}

func (w *worker) open(headed bool) error {
	args := []string{"open", "--session", w.session, "--isolated", "--headless=" + strconv.FormatBool(!headed), "--owner", strconv.Itoa(os.Getpid()), "--idle", "10m"}
	if text, err := runOwn(args...); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "worker " + strconv.Itoa(w.index) + " did not open: " + text}
	}
	pace := []string{"pace", paceFast, "--session", w.session}
	if text, err := runOwn(pace...); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "worker " + strconv.Itoa(w.index) + ": " + text}
	}
	return nil
}

func runSpecs(cmd *cobra.Command, cases []specCase, options runOptions) ([]caseResult, error) {
	if options.Update {
		if err := os.Setenv("NIMON_UPDATE_SNAPSHOTS", "true"); err != nil {
			return nil, err
		}
	}
	report := stream.Report(cmd.ErrOrStderr())
	pool := make([]*worker, options.Workers)
	for index := range pool {
		pool[index] = &worker{index: index, session: sessionName() + "-test-" + strconv.Itoa(os.Getpid()) + "-" + strconv.Itoa(index), options: options, seen: map[string]*story{}, failed: map[string]string{}}
	}
	var openErr error
	var once sync.Once
	var opening sync.WaitGroup
	for index, w := range pool {
		open := func() {
			if err := w.open(options.Headed); err != nil {
				once.Do(func() { openErr = err })
			}
		}
		if index == 0 {
			open()
			continue
		}
		opening.Add(1)
		go func() { defer opening.Done(); open() }()
	}
	opening.Wait()
	defer func() {
		var closing sync.WaitGroup
		for _, w := range pool {
			closing.Add(1)
			go func() { defer closing.Done(); w.finish() }()
		}
		closing.Wait()
	}()
	if openErr != nil {
		return nil, openErr
	}
	results := make([]caseResult, len(cases))
	jobs := make(chan int)
	var wait sync.WaitGroup
	for _, w := range pool {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range jobs {
				results[index] = w.execute(cases[index], options, report)
			}
		}()
	}
feed:
	for index := range cases {
		select {
		case jobs <- index:
		case <-cmd.Context().Done():
			break feed
		}
	}
	close(jobs)
	wait.Wait()
	return results, cmd.Context().Err()
}

func (w *worker) execute(test specCase, options runOptions, report func(respond.Step)) caseResult {
	retries := options.Retries
	if retries < 0 {
		retries, _ = strconv.Atoi(test.Story.Retries)
	}
	dir := ""
	if options.Trace != traceOff {
		dir = filepath.Join(options.Output, slugify(test.Story.Name+" "+test.ID))
		_ = os.RemoveAll(dir)
		_ = os.MkdirAll(dir, 0o755)
	}
	started := time.Now()
	step := respond.Step{ID: slugify(test.ID), Label: test.ID, Status: "running", StartedAt: started}
	report(step)
	result := caseResult{Test: test.ID, File: test.File, Worker: w.index, Trace: dir}
	var trace []traceStep
	for attempt := 1; attempt <= retries+1; attempt++ {
		result.Attempts = attempt
		video, err := w.attempt(test, attempt, dir, &trace)
		result.Video = video
		if err == nil {
			result.Status, result.Error = statusPass, ""
			if attempt > 1 {
				result.Status = statusFlaky
			}
			break
		}
		result.Status, result.Error = statusFail, err.Error()
	}
	result.Ms = time.Since(started).Milliseconds()
	result.Steps = trace
	if dir != "" {
		raw, _ := json.MarshalIndent(result, "", "  ")
		_ = os.WriteFile(filepath.Join(dir, "trace.json"), raw, 0o644)
	}
	ended := time.Now()
	step.EndedAt, step.Status = &ended, "done"
	if result.Status == statusFail {
		step.Status, step.Error = "failed", result.Error
	}
	report(step)
	return result
}

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Time     string       `xml:"time,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Time     string      `xml:"time,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

func seconds(ms int64) string {
	return strconv.FormatFloat(float64(ms)/1000, 'f', 3, 64)
}

func writeJUnit(path string, results []caseResult, total int64) error {
	suites := junitSuites{Time: seconds(total)}
	byFile := map[string]int{}
	for _, result := range results {
		index, found := byFile[result.File]
		if !found {
			index = len(suites.Suites)
			byFile[result.File] = index
			suites.Suites = append(suites.Suites, junitSuite{Name: relative(result.File)})
		}
		suite := &suites.Suites[index]
		entry := junitCase{Name: result.Test, Classname: relative(result.File), Time: seconds(result.Ms)}
		if result.Status == statusFail {
			entry.Failure = &junitFailure{Message: clip(result.Error), Text: result.Error}
			suite.Failures++
			suites.Failures++
		}
		suite.Cases = append(suite.Cases, entry)
		suite.Tests++
		suites.Tests++
		ms, _ := strconv.ParseFloat(suite.Time, 64)
		suite.Time = strconv.FormatFloat(ms+float64(result.Ms)/1000, 'f', 3, 64)
	}
	raw, err := xml.MarshalIndent(suites, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append([]byte(xml.Header), raw...), 0o644)
}

func relative(path string) string {
	if rel, err := filepath.Rel(workDir(), path); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return path
}

type runSummary struct {
	Passed  int          `json:"passed"`
	Failed  int          `json:"failed"`
	Flaky   int          `json:"flaky"`
	Ms      int64        `json:"ms"`
	Workers int          `json:"workers"`
	Output  string       `json:"output"`
	Results []caseResult `json:"results"`
}

func resultsDir(output string) (string, error) {
	if output != "" {
		if !filepath.IsAbs(output) {
			output = filepath.Join(workDir(), output)
		}
		return output, os.MkdirAll(output, 0o755)
	}
	root, err := storeRoot(false)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "test-results")
	if project := ProjectRoot(); project != "" && strings.HasPrefix(root, project) {
		rel, _ := filepath.Rel(project, root)
		ensureIgnored(project, rel+"/test-results/")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	markCache(dir)
	return dir, nil
}

func runTests(cmd *cobra.Command, files []string, options runOptions) error {
	if !slices.Contains([]string{traceOn, traceOff, traceFail}, options.Trace) {
		return cli.Rejected("--trace is on, off or failure, got "+options.Trace, "")
	}
	cases, err := expandSpecs(files, options.Grep)
	if err != nil {
		return err
	}
	if len(cases) == 0 {
		return cli.Rejected("no test matches", "Test files end in "+specSuffix+" or are stories; nimon tests list shows them.")
	}
	if options.Output, err = resultsDir(options.Output); err != nil {
		return err
	}
	if options.Workers < 1 {
		options.Workers = max(1, goruntime.NumCPU()/2)
	}
	options.Workers = min(options.Workers, len(cases))
	started := time.Now()
	results, err := runSpecs(cmd, cases, options)
	if err != nil {
		return err
	}
	summary := runSummary{Ms: time.Since(started).Milliseconds(), Workers: options.Workers, Output: options.Output, Results: results}
	for _, result := range results {
		switch result.Status {
		case statusPass:
			summary.Passed++
		case statusFlaky:
			summary.Flaky++
		default:
			summary.Failed++
		}
	}
	for _, reporter := range options.Reporter {
		switch reporter {
		case "list":
		case "junit":
			if err := writeJUnit(filepath.Join(options.Output, "junit.xml"), results, summary.Ms); err != nil {
				return err
			}
		case "json":
			raw, err := json.MarshalIndent(summary, "", "  ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(options.Output, "results.json"), raw, 0o644); err != nil {
				return err
			}
		default:
			return cli.Rejected("a reporter is list, junit or json, got "+reporter, "")
		}
	}
	rows := make([]caseResult, len(results))
	for index, result := range results {
		result.Steps = nil
		rows[index] = result
	}
	if err := printValue(cmd.OutOrStdout(), rows); err != nil {
		return err
	}
	cmd.PrintErrln(strconv.Itoa(summary.Passed) + " passed, " + strconv.Itoa(summary.Flaky) + " flaky, " + strconv.Itoa(summary.Failed) + " failed in " + (time.Duration(summary.Ms) * time.Millisecond).Round(10*time.Millisecond).String() + " on " + strconv.Itoa(summary.Workers) + " workers; results in " + options.Output)
	if summary.Failed > 0 {
		return &cli.Error{Code: cli.ExitFailure, Message: strconv.Itoa(summary.Failed) + " of " + strconv.Itoa(len(results)) + " tests failed"}
	}
	return nil
}

func parseSpec(file string) (story, error) {
	if !strings.HasSuffix(file, playSuffix) {
		return parseStory(file)
	}
	sc, missed, err := parsePlaywright(file)
	if err != nil || len(missed) == 0 {
		return sc, err
	}
	var lines []string
	for _, miss := range missed {
		lines = append(lines, "line "+strconv.Itoa(miss.Line)+" "+miss.Code+": "+miss.Why)
	}
	return sc, cli.Rejected(relative(file)+" has lines nimon cannot run: "+strings.Join(lines, "; "), "The Playwright style a "+playSuffix+" file takes is in docs/story.md.")
}
