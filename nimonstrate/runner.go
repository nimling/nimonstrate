package nimonstrate

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/nimling/nimbody/v2/respond"
	"github.com/nimling/nimbody/v2/stream"
	"github.com/spf13/cobra"
)

const (
	clientImport = "@playwright/test"
	specSuffix   = ".nimon.md"
	traceOff     = "off"
	traceOn      = "on"
	traceFail    = "failure"
	statusPass   = "passed"
	statusFail   = "failed"
	statusFlaky  = "flaky"
	statusSkip   = "skipped"
)

var skippedDirs = map[string]bool{storeDirName: true, "node_modules": true, ".git": true, "dist": true, "build": true, "vendor": true, "recordings": true, "shots": true, "run": true, "test-results": true}

type specCase struct {
	ID       string
	File     string
	Story    *story
	Test     string
	Steps    []storyStep
	Ts       bool
	Index    int
	Skip     bool
	Group    string
	Serial   bool
	Origin   string
	Project  string
	Needs    []string
	Settings specTest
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
	Port     int
}

var runFlags runOptions

var tsSuffixes = []string{playSuffix, ".spec.ts", ".test.ts"}

func scripted(name string) bool {
	return slices.ContainsFunc(tsSuffixes, func(suffix string) bool { return strings.HasSuffix(name, suffix) })
}

func discovered(path string, name string, configured bool) bool {
	if strings.HasSuffix(name, specSuffix) || strings.HasSuffix(name, playSuffix) || (configured && scriptName.MatchString(name)) {
		return true
	}
	if !scripted(name) {
		return false
	}
	raw, err := os.ReadFile(path)
	return err == nil && bytes.Contains(raw, []byte(clientImport))
}

func specFiles(dir string) ([]string, error) {
	var files []string
	configured := playwrightConfig() != ""
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() && path != dir && skippedDirs[entry.Name()] {
			return filepath.SkipDir
		}
		if !entry.IsDir() && discovered(path, entry.Name(), configured) {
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
		if _, err := os.Stat(path); err == nil && (strings.HasSuffix(path, ".md") || scripted(path) || (playwrightConfig() != "" && scriptName.MatchString(path))) {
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

func expandSpecs(files []string, options runOptions) ([]specCase, *pwConfig, error) {
	grep := options.Grep
	var pattern *regexp.Regexp
	if grep != "" {
		compiled, err := regexp.Compile(grep)
		if err != nil {
			return nil, nil, cli.Rejected("unreadable --grep "+grep+": "+err.Error(), "")
		}
		pattern = compiled
	}
	var cases []specCase
	listed, config, err := collectSpecs(slices.DeleteFunc(slices.Clone(files), func(file string) bool { return !scriptName.MatchString(file) }), options)
	if err != nil {
		return nil, config, err
	}
	for _, file := range slices.Sorted(maps.Keys(listed)) {
		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	runs := []pwRun{{}}
	if config.file != "" {
		if runs, err = config.projects(); err != nil {
			return nil, config, err
		}
	}
	for _, file := range files {
		if scriptName.MatchString(file) {
			for _, run := range runs {
				if config.file != "" && !run.holds(file) {
					continue
				}
				sc := &story{Name: relative(file), Path: file, Title: relative(file), Retries: strconv.Itoa(run.retries)}
				for _, found := range listed[file] {
					id := relative(file) + " › " + strings.Join(found.TitlePath, " › ")
					if run.name != "" {
						id = "[" + run.name + "] › " + id
					}
					if pattern != nil && !pattern.MatchString(id) && !pattern.MatchString(file) {
						continue
					}
					cases = append(cases, specCase{ID: id, File: file, Story: sc, Test: found.Title, Ts: true, Index: found.Index, Skip: found.Skip, Group: found.Group, Serial: found.Serial, Origin: config.origin, Project: run.name, Needs: run.needs, Settings: run.settings})
				}
			}
			continue
		}
		parsed, err := parseStory(file)
		if err != nil {
			return nil, config, err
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
	return cases, config, nil
}

var (
	placeholder     = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)((?:\.[A-Za-z0-9_-]+)*)\}`)
	valueName       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	scriptAssertion = regexp.MustCompile(`(^|\s)['"]?js:`)
)

type carried map[string]any

func jsonAt(value any, path string) (any, bool) {
	if path == "" {
		return value, true
	}
	for _, key := range strings.Split(path, ".") {
		switch typed := value.(type) {
		case map[string]any:
			inner, found := typed[key]
			if !found {
				return nil, false
			}
			value = inner
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			value = typed[index]
		default:
			return nil, false
		}
	}
	return value, true
}

func scriptLine(command string) bool {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}
	return fields[0] == "eval" || (fields[0] == "expect" && scriptAssertion.MatchString(command))
}

func (c carried) fill(line string, script bool) (string, error) {
	var failure error
	filled := placeholder.ReplaceAllStringFunc(line, func(found string) string {
		parts := placeholder.FindStringSubmatch(found)
		root, kept := c[parts[1]]
		if !kept && script {
			return found
		}
		if !kept {
			if failure == nil {
				failure = cli.Rejected("no value is called "+parts[1]+", an earlier line of the test keeps one with --as "+parts[1], "")
			}
			return found
		}
		value, present := jsonAt(root, strings.TrimPrefix(parts[2], "."))
		if !present {
			if failure == nil {
				failure = cli.Rejected(parts[1]+" has nothing at "+strings.TrimPrefix(parts[2], "."), "")
			}
			return found
		}
		return probeText(value)
	})
	return filled, failure
}

func (c carried) keep(name string, command string, text string) error {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return cli.Rejected("--as "+name+" keeps json and "+command+" printed "+clip(redactBody(text, "")), "")
	}
	c[name] = value
	return nil
}

func takeAs(args []string) ([]string, string, error) {
	var kept []string
	name := ""
	for index := 0; index < len(args); index++ {
		switch arg := args[index]; {
		case arg == "--as":
			if index+1 == len(args) {
				return nil, "", cli.Rejected("--as needs a name", "")
			}
			index++
			name = args[index]
		case strings.HasPrefix(arg, "--as="):
			name = strings.TrimPrefix(arg, "--as=")
		default:
			kept = append(kept, arg)
		}
	}
	if name != "" && !valueName.MatchString(name) {
		return nil, "", cli.Rejected("--as takes a name of letters, digits and underscores, got "+name, "")
	}
	return kept, name, nil
}

type worker struct {
	index   int
	session string
	options runOptions
	seen    map[string]*story
	failed  map[string]string
	values  carried
	shared  map[string]carried
}

func (w *worker) line(command string, sc *story) ([]string, string, error) {
	view := carried{}
	maps.Copy(view, w.shared[sc.Path])
	maps.Copy(view, w.values)
	command, err := view.fill(command, scriptLine(command))
	if err != nil {
		return nil, "", err
	}
	args, err := splitCommand(command)
	if err != nil {
		return nil, "", err
	}
	if len(args) > 0 && (args[0] == "tests" || args[0] == "story" || args[0] == "open" || args[0] == "close") {
		return nil, "", cli.Rejected(args[0]+" does not run inside a test", "")
	}
	args, name, err := takeAs(args)
	if err != nil {
		return nil, "", err
	}
	if name != "" && len(args) > 0 && args[0] == "eval" {
		args = append(args, "--full")
	}
	args = append(args, "--session", w.session)
	if base := orDefault(sc.BaseURL, Setting("NIMON_BASE_URL")); base != "" {
		args = append(args, "--base-url", base)
	}
	if sc.Timeout != "" {
		args = append(args, "--timeout", sc.Timeout)
	}
	return args, name, nil
}

func (w *worker) run(section string, steps []storyStep, sc *story, attempt int, dir string, trace *[]traceStep) error {
	for _, step := range steps {
		for _, command := range step.Commands {
			args, name, err := w.line(command, sc)
			if err != nil {
				return &cli.Error{Code: cli.ExitFailure, Message: section + " step " + strconv.Itoa(step.Number) + ", " + command + ": " + err.Error()}
			}
			started := time.Now()
			text, err := runOwn(args...)
			if err == nil && name != "" {
				kept := w.values
				if section == "before all" {
					if w.shared[sc.Path] == nil {
						w.shared[sc.Path] = carried{}
					}
					kept = w.shared[sc.Path]
				}
				if err = kept.keep(name, command, text); err != nil {
					text = err.Error()
				}
			}
			entry := traceStep{Attempt: attempt, Section: section, Step: step.Number, Prose: step.Prose, Command: command, OK: err == nil, Ms: time.Since(started).Milliseconds(), Output: clip(redactBody(text, ""))}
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
	clear(w.values)
	viewport := sc.Viewport
	if viewport == "" {
		viewport = Setting("NIMON_VIEWPORT")
	}
	setup := [][]string{{"network", "unroute"}, {"emulate", "--clear"}, {"init-script", "--clear"}, {"clock", "uninstall"}, {"inspect", "clear"}, {"storage", "clear"}, {"resize", viewport}}
	if sc.Storage != "" {
		setup = append(setup, []string{"storage", "load", sc.Storage})
	}
	for _, args := range setup {
		if text, err := runOwn(append(args, "--session", w.session)...); err != nil {
			return "", &cli.Error{Code: cli.ExitFailure, Message: strings.Join(args, " ") + ": " + text}
		}
	}
	if _, seen := w.seen[test.File]; !seen && !test.Ts {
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
	var failure error
	if test.Ts {
		failure = w.script(test, attempt, dir, trace)
	} else {
		if sc.Start != "" {
			args, _, err := w.line("go "+quoteArg(sc.Start), sc)
			if err != nil {
				return "", err
			}
			if text, err := runOwn(args...); err != nil {
				return "", &cli.Error{Code: cli.ExitFailure, Message: "start " + sc.Start + ": " + text}
			}
		}
		failure = w.run("before each", sc.Hooks["before each"], sc, attempt, dir, trace)
		if failure == nil {
			failure = w.run("test", test.Steps, sc, attempt, dir, trace)
		}
		if err := w.run("after each", sc.Hooks["after each"], sc, attempt, dir, trace); err != nil && failure == nil {
			failure = err
		}
	}
	if w.options.Video {
		text, err := runOwn("record", "stop", "--mp4", "--json", "--session", w.session)
		var composed composeResult
		if err == nil && jsonInto(text, &composed) == nil {
			video = composed.MP4
		}
		into := dir
		if into == "" {
			into = w.options.Output
		}
		if kept := filepath.Join(into, filepath.Base(video)); video != "" && moveTree(video, kept) == nil {
			video = kept
		}
	}
	return video, failure
}

var errSkipped = errors.New("skipped")

type specListed struct {
	Title     string   `json:"title"`
	TitlePath []string `json:"titlePath"`
	Skip      bool     `json:"skip"`
	Group     string   `json:"group"`
	Serial    bool     `json:"serial"`
	Index     int      `json:"index"`
}

type specReport struct {
	Tests  []specListed    `json:"tests"`
	Status string          `json:"status"`
	Error  string          `json:"error"`
	Config json.RawMessage `json:"config"`
}

func specRequestFor(file string, origin string, worker int, index int, list bool) specRequest {
	return specRequest{File: file, Origin: origin, Worker: worker, Test: index, List: list, Base: Setting("NIMON_BASE_URL"), Timeout: Setting("NIMON_TIMEOUT")}
}

func specOrigin(config *pwConfig) (string, error) {
	if err := config.serve(); err != nil {
		return "", err
	}
	base := Setting("NIMON_BASE_URL")
	if base == "" {
		return "", nil
	}
	served := func() string {
		client := http.Client{Timeout: 2 * time.Second}
		response, err := client.Get(strings.TrimRight(base, "/") + clientPath)
		if err != nil {
			return ""
		}
		defer response.Body.Close()
		parsed, err := url.Parse(base)
		if err != nil || response.StatusCode != http.StatusOK || !strings.Contains(response.Header.Get("Content-Type"), "javascript") {
			return ""
		}
		return parsed.Scheme + "://" + parsed.Host
	}
	if firstRaw(config.WebServer) != nil {
		return served(), nil
	}
	if origin := served(); origin != "" {
		return origin, nil
	}
	if _, err := os.Stat(servicesPath()); err != nil {
		return "", nil
	}
	services, err := readServices()
	if err != nil {
		return "", err
	}
	for _, entry := range services {
		if _, err := serviceUp(entry); err != nil {
			return "", err
		}
	}
	return served(), nil
}

func loadedReport(reply specReply, file string) (specReport, error) {
	var report specReport
	if err := json.Unmarshal(reply.Report, &report); err != nil {
		return report, err
	}
	if report.Error != "" {
		return report, cli.Rejected(relative(file)+" does not load: "+report.Error, "")
	}
	return report, nil
}

func collectSpecs(files []string, options runOptions) (map[string][]specListed, *pwConfig, error) {
	config := &pwConfig{}
	if len(files) == 0 {
		return nil, config, nil
	}
	w := &worker{session: sessionName() + "-list-" + strconv.Itoa(os.Getpid()), options: options}
	if err := w.open(false); err != nil {
		return nil, config, err
	}
	defer w.finish()
	if file := playwrightConfig(); file != "" {
		var reply specReply
		if err := callOn(w.session, "spec", specRequestFor(file, "", 0, -1, true), &reply); err != nil {
			return nil, config, err
		}
		report, err := loadedReport(reply, file)
		if err != nil {
			return nil, config, err
		}
		if err := json.Unmarshal(report.Config, config); err != nil {
			return nil, config, cli.Rejected(relative(file)+" exports no config Playwright reads: "+err.Error(), "")
		}
		config.file, config.raw = file, report.Config
		runs, err := config.projects()
		if err != nil {
			return nil, config, err
		}
		files = slices.DeleteFunc(files, func(file string) bool {
			return !slices.ContainsFunc(runs, func(run pwRun) bool { return run.holds(file) })
		})
		needed := map[string]bool{}
		var need func(name string)
		need = func(name string) {
			if needed[name] {
				return
			}
			needed[name] = true
			for _, run := range runs {
				if run.name == name {
					for _, next := range run.needs {
						need(next)
					}
				}
			}
		}
		for _, run := range runs {
			if slices.ContainsFunc(files, run.holds) {
				for _, name := range run.needs {
					need(name)
				}
			}
		}
		for _, run := range runs {
			if !needed[run.name] {
				continue
			}
			found, err := specFiles(run.dir)
			if err != nil {
				return nil, config, err
			}
			for _, file := range found {
				if run.holds(file) && !slices.Contains(files, file) {
					files = append(files, file)
				}
			}
		}
		if base := config.baseURL(); base != "" && Setting("NIMON_BASE_URL") == "" {
			if err := os.Setenv("NIMON_BASE_URL", base); err != nil {
				return nil, config, err
			}
		}
	} else {
		files = slices.DeleteFunc(files, func(file string) bool { return !scripted(file) })
	}
	origin, err := specOrigin(config)
	if err != nil {
		return nil, config, err
	}
	config.origin = origin
	listed := map[string][]specListed{}
	for _, file := range files {
		var reply specReply
		if err := callOn(w.session, "spec", specRequestFor(file, origin, 0, -1, true), &reply); err != nil {
			return nil, config, err
		}
		report, err := loadedReport(reply, file)
		if err != nil {
			return nil, config, err
		}
		listed[file] = report.Tests
	}
	return listed, config, nil
}

func (w *worker) script(test specCase, attempt int, dir string, trace *[]traceStep) error {
	var reply specReply
	request := specRequestFor(test.File, test.Origin, w.index, test.Index, false)
	request.Run = test.Settings
	err := callOn(w.session, "spec", request, &reply)
	for _, step := range reply.Steps {
		step.Attempt, step.Step = attempt, len(*trace)+1
		*trace = append(*trace, step)
	}
	for _, attached := range reply.Attached {
		if dir == "" {
			break
		}
		name := slugify(attached.Name) + map[string]string{"text/html": ".html", "application/json": ".json"}[attached.ContentType]
		path := filepath.Join(dir, "a"+strconv.Itoa(attempt)+"-"+name)
		entry := traceStep{Attempt: attempt, Section: "test", Step: len(*trace) + 1, Command: "attach " + attached.Name, OK: true, Output: path}
		if writeErr := os.WriteFile(path, []byte(attached.Body), 0o644); writeErr != nil {
			entry.OK, entry.Output = false, writeErr.Error()
		}
		*trace = append(*trace, entry)
	}
	var report specReport
	if err == nil {
		err = json.Unmarshal(reply.Report, &report)
	}
	switch {
	case err == nil && report.Error == "" && report.Status == statusSkip:
		return errSkipped
	case err == nil && report.Error == "" && report.Status != statusFail:
		return nil
	case err == nil:
		err = &cli.Error{Code: cli.ExitFailure, Message: report.Error}
	}
	if dir != "" && w.options.Trace != traceOff && len(*trace) > 0 {
		shot := filepath.Join(dir, "a"+strconv.Itoa(attempt)+"-failure.png")
		if _, shotErr := runOwn("shot", "--file", shot, "--session", w.session); shotErr == nil {
			(*trace)[len(*trace)-1].Shot = shot
		}
	}
	if closeErr := callOn(w.session, "spec", specRequest{File: test.File, Close: true}, nil); closeErr != nil {
		err = &cli.Error{Code: cli.ExitFailure, Message: err.Error() + "\n" + closeErr.Error()}
	}
	return err
}

func (w *worker) finish() {
	for file, sc := range w.seen {
		if w.failed[file] == "" {
			var trace []traceStep
			_ = w.run("after all", sc.Hooks["after all"], sc, 1, "", &trace)
		}
	}
	_ = callOn(w.session, "spec", specRequest{Close: true}, nil)
	_, _ = runOwn("close", "--session", w.session)
}

func (w *worker) open(headed bool) error {
	if w.options.Port != 0 {
		if err := w.attach(headed); err != nil {
			return &cli.Error{Code: cli.ExitFailure, Message: "worker " + strconv.Itoa(w.index) + " did not attach: " + err.Error()}
		}
	} else {
		args := []string{"open", "--session", w.session, "--isolated", "--headless=" + strconv.FormatBool(!headed), "--owner", strconv.Itoa(os.Getpid()), "--idle", "10m"}
		if text, err := runOwn(args...); err != nil {
			return &cli.Error{Code: cli.ExitFailure, Message: "worker " + strconv.Itoa(w.index) + " did not open: " + text}
		}
	}
	pace := []string{"pace", paceFast, "--session", w.session}
	if text, err := runOwn(pace...); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "worker " + strconv.Itoa(w.index) + ": " + text}
	}
	return nil
}

func runSpecs(cmd *cobra.Command, cases []specCase, config *pwConfig, options runOptions) ([]caseResult, error) {
	if options.Update {
		if err := os.Setenv("NIMON_UPDATE_SNAPSHOTS", "true"); err != nil {
			return nil, err
		}
	}
	report := stream.Report(cmd.ErrOrStderr())
	pool := make([]*worker, options.Workers)
	for index := range pool {
		pool[index] = &worker{index: index, session: sessionName() + "-test-" + strconv.Itoa(os.Getpid()) + "-" + strconv.Itoa(index), options: options, seen: map[string]*story{}, failed: map[string]string{}, values: carried{}, shared: map[string]carried{}}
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
		for _, w := range pool[1:] {
			closing.Add(1)
			go func() { defer closing.Done(); w.finish() }()
		}
		closing.Wait()
		pool[0].finish()
	}()
	if openErr != nil {
		return nil, openErr
	}
	results := make([]caseResult, len(cases))
	setups, err := config.globals(config.GlobalSetup)
	if err != nil {
		return nil, err
	}
	for _, file := range setups {
		if err := pool[0].global(config, file); err != nil {
			return nil, err
		}
	}
	phase := func(indexes []int) {
		var groups [][]int
		grouped := map[string]int{}
		for _, index := range indexes {
			test := cases[index]
			key := test.Project + "\x00" + test.File + "\x00" + test.Group
			if test.Group == "" {
				groups = append(groups, []int{index})
				continue
			}
			at, found := grouped[key]
			if !found {
				at = len(groups)
				grouped[key] = at
				groups = append(groups, nil)
			}
			groups[at] = append(groups[at], index)
		}
		jobs := make(chan []int)
		var wait sync.WaitGroup
		for _, w := range pool {
			wait.Add(1)
			go func() {
				defer wait.Done()
				for group := range jobs {
					for position, index := range group {
						results[index] = w.execute(cases[index], options, report)
						if !cases[index].Serial || results[index].Status != statusFail {
							continue
						}
						for _, rest := range group[position+1:] {
							results[rest] = caseResult{Test: cases[rest].ID, File: cases[rest].File, Worker: w.index, Status: statusSkip, Error: "an earlier test of the serial group failed"}
						}
						break
					}
				}
			}()
		}
	feed:
		for _, group := range groups {
			select {
			case jobs <- group:
			case <-cmd.Context().Done():
				break feed
			}
		}
		close(jobs)
		wait.Wait()
	}
	done, failed := map[string]bool{}, map[string]bool{}
	pending := make([]int, len(cases))
	for index := range pending {
		pending[index] = index
		for _, name := range cases[index].Needs {
			done[name] = done[name] || !slices.ContainsFunc(cases, func(test specCase) bool { return test.Project == name })
		}
	}
	for len(pending) > 0 && cmd.Context().Err() == nil {
		var ready, later, running []int
		for _, index := range pending {
			if slices.ContainsFunc(cases[index].Needs, func(name string) bool { return !done[name] }) {
				later = append(later, index)
				continue
			}
			ready = append(ready, index)
		}
		if len(ready) == 0 {
			for _, index := range later {
				results[index] = caseResult{Test: cases[index].ID, File: cases[index].File, Status: statusSkip, Error: "the project " + cases[index].Project + " depends on a project that never runs: " + strings.Join(cases[index].Needs, ", ")}
			}
			break
		}
		for _, index := range ready {
			if at := slices.IndexFunc(cases[index].Needs, func(name string) bool { return failed[name] }); at >= 0 {
				results[index] = caseResult{Test: cases[index].ID, File: cases[index].File, Status: statusSkip, Error: "the project " + cases[index].Needs[at] + " it depends on failed"}
				failed[cases[index].Project] = true
				continue
			}
			running = append(running, index)
		}
		phase(running)
		for _, index := range ready {
			done[cases[index].Project] = true
			if results[index].Status == statusFail {
				failed[cases[index].Project] = true
			}
		}
		pending = later
	}
	teardowns, err := config.globals(config.GlobalTeardown)
	if err != nil {
		return nil, err
	}
	for _, file := range teardowns {
		began := time.Now()
		if err := pool[0].global(config, file); err != nil {
			results = append(results, caseResult{Test: "globalTeardown " + relative(file), File: file, Status: statusFail, Attempts: 1, Ms: time.Since(began).Milliseconds(), Error: err.Error()})
		}
	}
	return results, cmd.Context().Err()
}

func (w *worker) global(config *pwConfig, file string) error {
	request := specRequestFor(file, config.origin, w.index, -1, false)
	request.Call, request.Global = true, config.raw
	var reply specReply
	if err := callOn(w.session, "spec", request, &reply); err != nil {
		return err
	}
	var report specReport
	if err := json.Unmarshal(reply.Report, &report); err != nil {
		return err
	}
	if report.Error != "" {
		return &cli.Error{Code: cli.ExitFailure, Message: relative(file) + ": " + report.Error}
	}
	return nil
}

func (w *worker) execute(test specCase, options runOptions, report func(respond.Step)) caseResult {
	if test.Skip {
		return caseResult{Test: test.ID, File: test.File, Worker: w.index, Status: statusSkip}
	}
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
		if errors.Is(err, errSkipped) {
			result.Status, result.Error = statusSkip, ""
			break
		}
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
	Skipped   *struct{}     `xml:"skipped,omitempty"`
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
		if result.Status == statusSkip {
			entry.Skipped = &struct{}{}
		}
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
	Skipped int          `json:"skipped"`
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
	dir := filepath.Join(tempRoot(), resultsDirName, filepath.Base(workDir())+"-"+shortHash(workDir()))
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
	cases, config, err := expandSpecs(files, options)
	if config != nil {
		defer config.stop()
	}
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
	results, err := runSpecs(cmd, cases, config, options)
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
		case statusSkip:
			summary.Skipped++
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
	cmd.PrintErrln(strconv.Itoa(summary.Passed) + " passed, " + strconv.Itoa(summary.Flaky) + " flaky, " + strconv.Itoa(summary.Skipped) + " skipped, " + strconv.Itoa(summary.Failed) + " failed in " + (time.Duration(summary.Ms) * time.Millisecond).Round(10*time.Millisecond).String() + " on " + strconv.Itoa(summary.Workers) + " workers; results in " + options.Output)
	if summary.Failed > 0 {
		return &cli.Error{Code: cli.ExitFailure, Message: strconv.Itoa(summary.Failed) + " of " + strconv.Itoa(len(results)) + " tests failed"}
	}
	return nil
}

func (w *worker) attach(headed bool) error {
	process, err := directProcess(w.options.Port, 0)
	if err != nil {
		return err
	}
	ws := bidiURL(process.Port)
	if kind := kindNamed(process.Name); kind == nil || !kind.BiDi {
		if _, ws, err = processTabs(process); err != nil {
			return err
		}
	}
	width, height, err := parseViewport(Setting("NIMON_VIEWPORT"))
	if err != nil {
		return err
	}
	scale, scaleDefault, err := sessionScale("", !headed)
	if err != nil {
		return err
	}
	options := serveOptions{Session: w.session, Attach: ws, Browser: process.Name, Width: width, Height: height, Scale: scale, ScaleDefault: scaleDefault, Owner: os.Getpid(), Idle: "10m", Isolated: true, Pace: paceFast}
	return spawnDaemon(context.Background(), options)
}
