package nimonstrate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

type change struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	URL     string   `json:"url,omitempty"`
	Branch  string   `json:"branch,omitempty"`
	Body    string   `json:"body"`
	Commits []string `json:"commits"`
	Files   []string `json:"files"`
	Labels  []string `json:"labels,omitempty"`
}

type surface struct {
	File   string   `json:"file"`
	Routes []string `json:"routes"`
	Tests  []string `json:"tests"`
	Start  string   `json:"start,omitempty"`
	Path   string   `json:"path"`
}

type manifest struct {
	Files map[string][]manifestEntry `json:"files"`
	Tests map[string]manifestTest    `json:"tests"`
}

type manifestEntry struct {
	Test   string `json:"test"`
	Order  int    `json:"order"`
	Handle string `json:"handle,omitempty"`
	Start  string `json:"start,omitempty"`
}

type manifestTest struct {
	Files []string `json:"files"`
	Start string   `json:"start,omitempty"`
}

var fixPattern = regexp.MustCompile(`(?i)\b(fix|fixes|fixed|bug|broken|regression|crash|wrong|incorrect)\b`)
var checklistPattern = regexp.MustCompile(`(?m)^\s*[-*]\s*\[[ xX]\]\s*(.+)$`)

func ghJSON(args []string, into any) error {
	cmd := exec.Command("gh", args...)
	cmd.Dir = workDir()
	raw, err := cmd.Output()
	if err != nil {
		detail := err.Error()
		if exit, ok := err.(*exec.ExitError); ok {
			detail = strings.TrimSpace(string(exit.Stderr))
		}
		return cli.Refused("gh "+strings.Join(args, " ")+" failed: "+detail, "")
	}
	return json.Unmarshal(raw, into)
}

func gitLines(args ...string) ([]string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = workDir()
	raw, err := cmd.Output()
	if err != nil {
		return nil, cli.Refused("git "+strings.Join(args, " ")+" failed in "+workDir(), "")
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func readChange(ref string) (change, string, error) {
	if number, err := strconv.Atoi(strings.TrimPrefix(ref, "#")); err == nil {
		var view struct {
			Title       string `json:"title"`
			Body        string `json:"body"`
			URL         string `json:"url"`
			HeadRefName string `json:"headRefName"`
			Files       []struct {
				Path string `json:"path"`
			} `json:"files"`
			Commits []struct {
				MessageHeadline string `json:"messageHeadline"`
			} `json:"commits"`
			Labels []struct {
				Name string `json:"name"`
			} `json:"labels"`
		}
		if err := ghJSON([]string{"pr", "view", strconv.Itoa(number), "--json", "title,body,url,headRefName,files,commits,labels"}, &view); err != nil {
			return change{}, "", err
		}
		result := change{Key: "pr-" + strconv.Itoa(number), Kind: "pull request", Title: view.Title, Body: view.Body, URL: view.URL, Branch: view.HeadRefName}
		for _, file := range view.Files {
			result.Files = append(result.Files, file.Path)
		}
		for _, commit := range view.Commits {
			result.Commits = append(result.Commits, commit.MessageHeadline)
		}
		for _, label := range view.Labels {
			result.Labels = append(result.Labels, label.Name)
		}
		diff, _ := exec.Command("gh", "pr", "diff", strconv.Itoa(number)).Output()
		return result, string(diff), nil
	}

	from, to, isRange := strings.Cut(ref, "..")
	if !isRange {
		from, to = ref+"^", ref
	}
	files, err := gitLines("diff", "--name-only", from, to)
	if err != nil {
		return change{}, "", err
	}
	commits, err := gitLines("log", "--format=%s", from+".."+to)
	if err != nil {
		return change{}, "", err
	}
	bodyLines, _ := gitLines("log", "--format=%B", from+".."+to)
	title := ref
	if len(commits) > 0 {
		title = commits[0]
	}
	key := strings.NewReplacer("..", "-", "/", "-", "^", "").Replace(ref)
	if short, shortErr := gitLines("rev-parse", "--short", to); shortErr == nil && len(short) == 1 {
		key = short[0]
		if isRange {
			if base, baseErr := gitLines("rev-parse", "--short", from); baseErr == nil && len(base) == 1 {
				key = base[0] + "-" + short[0]
			}
		}
	}
	kind := "commit"
	if isRange {
		kind = "range"
	}
	diff, _ := exec.Command("git", "-C", workDir(), "diff", from, to).Output()
	return change{Key: key, Kind: kind, Title: title, Body: strings.Join(bodyLines, "\n"), Files: files, Commits: commits}, string(diff), nil
}

func classify(c change) string {
	text := c.Title + " " + strings.Join(c.Labels, " ") + " " + c.Body
	if fixPattern.MatchString(text) {
		return "fix"
	}
	return "feature"
}

func routeGlobs() []struct {
	pattern *regexp.Regexp
	route   string
} {
	var globs []struct {
		pattern *regexp.Regexp
		route   string
	}
	for _, pair := range strings.Split(Setting("NIMON_ROUTES"), ",") {
		glob, route, found := strings.Cut(strings.TrimSpace(pair), "=")
		if !found || glob == "" {
			continue
		}
		expression := regexp.QuoteMeta(glob)
		expression = strings.ReplaceAll(expression, `\*\*/`, `(?:.*/)?`)
		expression = strings.ReplaceAll(expression, `\*\*`, `.*`)
		expression = strings.ReplaceAll(expression, `\*`, `[^/]*`)
		pattern, err := regexp.Compile("^" + expression + "$")
		if err != nil {
			continue
		}
		globs = append(globs, struct {
			pattern *regexp.Regexp
			route   string
		}{pattern, route})
	}
	return globs
}

func readManifest() manifest {
	var m manifest
	raw, err := os.ReadFile(filepath.Join(workDir(), projectDirName, "manifest.json"))
	if err != nil {
		return m
	}
	_ = json.Unmarshal(raw, &m)
	return m
}

var routerPathPattern = regexp.MustCompile(`path:\s*['"]([^'"]+)['"]`)
var routerImportPattern = regexp.MustCompile(`import\(\s*['"]([^'"]+)['"]\s*\)`)

func routerRoutes(file string) []string {
	var routes []string
	stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	_ = filepath.WalkDir(workDir(), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if name == "node_modules" || name == ".git" || name == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if !(strings.Contains(path, "router") || strings.HasPrefix(name, "routes")) || !(strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".js")) {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		text := string(raw)
		for _, block := range strings.Split(text, "{") {
			if !strings.Contains(block, stem) {
				continue
			}
			importMatch := routerImportPattern.FindStringSubmatch(block)
			if importMatch == nil || !strings.Contains(importMatch[1], stem) {
				continue
			}
			if pathMatch := routerPathPattern.FindStringSubmatch(block); pathMatch != nil {
				routes = append(routes, pathMatch[1])
			}
		}
		return nil
	})
	return routes
}

func surfaceFor(file string, m manifest) surface {
	s := surface{File: file}
	for _, glob := range routeGlobs() {
		if glob.pattern.MatchString(file) {
			s.Routes = append(s.Routes, glob.route)
		}
	}
	for _, entry := range m.Files[file] {
		s.Tests = appendUnique(s.Tests, entry.Test)
		if entry.Start != "" && s.Start == "" {
			s.Start = entry.Start
		}
		if test, found := m.Tests[entry.Test]; found && test.Start != "" && s.Start == "" {
			s.Start = test.Start
		}
	}
	if len(s.Routes) == 0 {
		s.Routes = routerRoutes(file)
	}
	if s.Start == "" && len(s.Routes) > 0 {
		s.Start = s.Routes[0]
	}
	switch {
	case s.Start != "" && len(m.Files[file]) > 0:
		s.Path = "open " + s.Start + ", the tagged tests carry the path"
	case s.Start != "":
		s.Path = "open " + s.Start + " from " + Setting("NIMON_BASE_URL")
	default:
		base := Setting("NIMON_BASE_URL")
		if base == "" {
			base = "NIMON_BASE_URL, which is unset"
		}
		s.Path = "no route maps to this file: crawl the navigation with nimon look or nimon routes from " + base + ", or add a glob to NIMON_ROUTES"
	}
	return s
}

func appendUnique(list []string, value string) []string {
	for _, item := range list {
		if item == value {
			return list
		}
	}
	return append(list, value)
}

var uiFilePattern = regexp.MustCompile(`\.(vue|svelte|tsx?|jsx?|html|css|scss)$`)

func prepareChange(ref string) (string, error) {
	c, diff, err := readChange(ref)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(workDir(), projectDirName, "pr", c.Key)
	if err := os.MkdirAll(filepath.Join(dir, "stories"), 0o755); err != nil {
		return "", err
	}
	markCache(filepath.Join(workDir(), projectDirName, "pr"))
	ensureIgnored(workDir(), projectDirName+"/pr/")

	criteria := []string{}
	for _, match := range checklistPattern.FindAllStringSubmatch(c.Body, -1) {
		criteria = append(criteria, strings.TrimSpace(match[1]))
	}

	var context strings.Builder
	context.WriteString("# " + c.Title + "\n\n")
	context.WriteString(c.Kind + " `" + ref + "`")
	if c.URL != "" {
		context.WriteString(", " + c.URL)
	}
	if c.Branch != "" {
		context.WriteString(", branch `" + c.Branch + "`")
	}
	context.WriteString("\n\n## Claimed behaviour\n\n")
	if strings.TrimSpace(c.Body) == "" {
		context.WriteString("The description is empty; the commits and the diff are the only claim.\n")
	} else {
		context.WriteString(strings.TrimSpace(c.Body) + "\n")
	}
	context.WriteString("\n## Acceptance criteria\n\n")
	if len(criteria) == 0 {
		context.WriteString("None written as a checklist. Each commit below is one claim.\n")
	}
	for index, item := range criteria {
		context.WriteString(strconv.Itoa(index+1) + ". " + item + "\n")
	}
	context.WriteString("\n## Commits\n\n")
	for index, commit := range c.Commits {
		context.WriteString(strconv.Itoa(index+1) + ". " + commit + "\n")
	}
	context.WriteString("\n## Changed files\n\n")
	for index, file := range c.Files {
		context.WriteString(strconv.Itoa(index+1) + ". `" + file + "`\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "context.md"), []byte(context.String()), 0o644); err != nil {
		return "", err
	}
	if diff != "" {
		if err := os.WriteFile(filepath.Join(dir, "diff.patch"), []byte(diff), 0o644); err != nil {
			return "", err
		}
	}

	m := readManifest()
	kind := classify(c)
	var surfaces []surface
	for _, file := range c.Files {
		if !uiFilePattern.MatchString(file) {
			continue
		}
		surfaces = append(surfaces, surfaceFor(file, m))
	}
	if len(surfaces) == 0 {
		kind = "no surface"
	}

	var out strings.Builder
	out.WriteString("# Surface of " + c.Title + "\n\n")
	out.WriteString("Classified as **" + kind + "**")
	switch kind {
	case "fix":
		out.WriteString(": the words in the title, labels or body name a defect, so the run reproduces the old behaviour on main first when it can, then the fix.\n")
	case "feature":
		out.WriteString(": nothing names a defect, so the run tries the behaviour the description claims.\n")
	default:
		out.WriteString(": no changed file is a page, component, script or style, so there is nothing to click. The verdict comes from the tests the repo runs.\n")
	}
	if len(surfaces) > 0 {
		out.WriteString("\n## Files with a surface\n\n")
	}
	byRoute := map[string][]surface{}
	for index, s := range surfaces {
		out.WriteString(strconv.Itoa(index+1) + ". `" + s.File + "`\n")
		if len(s.Routes) > 0 {
			out.WriteString("   Routes: " + strings.Join(s.Routes, ", ") + "\n")
		}
		if len(s.Tests) > 0 {
			out.WriteString("   Tagged tests: " + strings.Join(s.Tests, ", ") + "\n")
		}
		out.WriteString("   Navigation: " + s.Path + "\n")
		route := s.Start
		if route == "" {
			route = "(no route)"
		}
		byRoute[route] = append(byRoute[route], s)
	}

	routes := make([]string, 0, len(byRoute))
	for route := range byRoute {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	var proposed []string
	for _, route := range routes {
		group := byRoute[route]
		slug := slugify(c.Key + " " + route)
		sc := story{Name: slug, Path: filepath.Join(dir, "stories", slug+".md"), Title: c.Title + " at " + route}
		if route != "(no route)" {
			sc.Start = route
			sc.Steps = append(sc.Steps, storyStep{Number: 1, Prose: "Open " + route + " and confirm the page renders without console errors."})
		} else {
			sc.Steps = append(sc.Steps, storyStep{Number: 1, Prose: "Find where " + group[0].File + " renders by crawling the navigation, then open it."})
		}
		var tests []string
		for _, s := range group {
			for _, test := range s.Tests {
				tests = appendUnique(tests, test)
			}
		}
		if len(tests) > 0 {
			sc.Steps = append(sc.Steps, storyStep{Number: len(sc.Steps) + 1, Prose: "Run the tagged tests " + strings.Join(tests, ", ") + ".", Commands: []string{"tests run " + strings.Join(tests, " ")}})
		}
		if len(criteria) > 0 {
			for _, item := range criteria {
				sc.Steps = append(sc.Steps, storyStep{Number: len(sc.Steps) + 1, Prose: "Verify: " + item})
			}
		} else {
			sc.Steps = append(sc.Steps, storyStep{Number: len(sc.Steps) + 1, Prose: "Try what the change claims: " + c.Title + "."})
		}
		if kind == "fix" {
			sc.Steps = append(sc.Steps, storyStep{Number: len(sc.Steps) + 1, Prose: "Confirm the defect named in the description no longer happens."})
		}
		if err := writeStory(sc); err != nil {
			return "", err
		}
		proposed = append(proposed, sc.Path)
	}
	if len(proposed) > 0 {
		out.WriteString("\n## Proposed stories\n\n")
		for index, path := range proposed {
			out.WriteString(strconv.Itoa(index+1) + ". `" + path + "`\n")
		}
		out.WriteString("\nProse only. Keep, edit or drop them, then `nimon story resolve <path>` and `nimon story run <path> --mp4 --gif`.\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "surface.md"), []byte(out.String()), 0o644); err != nil {
		return "", err
	}
	return dir, nil
}

var prCmd = &cobra.Command{
	Use:     "pr",
	Short:   "A pull request, a commit or a range: what it claims, the surface it changes and the stories that try it",
	GroupID: groupProject,
}

var prPrepareCmd = &cobra.Command{
	Use:   "prepare <n|sha|from..to>",
	Short: "Write context.md, surface.md, diff.patch and the proposed stories under " + projectDirName + "/pr/<key>/",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := prepareChange(args[0])
		if err != nil {
			return err
		}
		entries, _ := os.ReadDir(dir)
		var files []string
		for _, entry := range entries {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), map[string]any{"dir": dir, "files": files})
		}
		for _, file := range files {
			cmd.Println(file)
		}
		return nil
	},
}

func init() {
	prCmd.AddCommand(prPrepareCmd)
	rootCmd.AddCommand(prCmd)
}
