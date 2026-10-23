package nimonstrate

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type bug struct {
	Title    string   `json:"title"`
	Bug      string   `json:"bug"`
	Severity string   `json:"severity"`
	Kind     string   `json:"kind"`
	Route    string   `json:"route"`
	URL      string   `json:"url"`
	Where    []string `json:"where"`
	Evidence string   `json:"evidence,omitempty"`
	Steps    []string `json:"steps"`
	Expected string   `json:"expected"`
	Actual   string   `json:"actual"`
	File     string   `json:"file"`
}

type a11yRow struct {
	Role  string `json:"role"`
	Name  string `json:"name"`
	Box   box    `json:"box"`
	Named bool   `json:"named"`
}

func (b bug) markdown() string {
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("bug: " + yamlString(b.Bug) + "\n")
	out.WriteString("severity: " + b.Severity + "\n")
	out.WriteString("kind: " + b.Kind + "\n")
	out.WriteString("host: " + yamlString(hostSlug(b.URL)) + "\n")
	out.WriteString("page: " + yamlString(b.Title) + "\n")
	out.WriteString("route: " + yamlString(b.Route) + "\n")
	out.WriteString("url: " + yamlString(b.URL) + "\n")
	out.WriteString("where:\n")
	for _, target := range b.Where {
		out.WriteString("  - " + yamlString(target) + "\n")
	}
	if b.Evidence != "" {
		out.WriteString("evidence: " + yamlString(b.Evidence) + "\n")
	}
	out.WriteString("---\n\n")
	out.WriteString("## Steps\n\n")
	for index, step := range b.Steps {
		out.WriteString(strconv.Itoa(index+1) + ". " + step + "\n")
	}
	out.WriteString("\n## Expected\n\n" + b.Expected + "\n\n## Actual\n\n" + b.Actual + "\n")
	if b.Evidence != "" {
		out.WriteString("\n![evidence](" + filepath.Base(b.Evidence) + ")\n")
	}
	return out.String()
}

func mechanicalBugs(c chart, console []logLine, requests []logLine, a11y []a11yRow) []bug {
	var out []bug
	open := func(route string) []string { return []string{"Open " + route + "."} }
	for _, line := range console {
		if line.Kind != "exception" && line.Kind != "error" {
			continue
		}
		out = append(out, bug{Bug: "Console " + line.Kind + ": " + clip(line.Text), Severity: "medium", Kind: "console", Route: c.Route, URL: c.URL, Steps: append(open(c.Route), "Read the browser console."), Expected: "No error in the console.", Actual: line.Text})
	}
	for _, line := range requests {
		detail := line.Text
		if line.URL != "" {
			detail = strconv.Itoa(line.Status) + " " + line.URL
		}
		out = append(out, bug{Bug: "Request failed: " + clip(detail), Severity: "medium", Kind: "network", Route: c.Route, URL: c.URL, Steps: append(open(c.Route), "Watch the network requests."), Expected: "Every request the page makes succeeds.", Actual: detail})
	}
	for _, row := range a11y {
		if row.Named {
			continue
		}
		out = append(out, bug{Bug: "A " + row.Role + " without an accessible name", Severity: "low", Kind: "a11y", Route: c.Route, URL: c.URL, Where: []string{"@" + ftoa(row.Box.X+row.Box.W/2) + "," + ftoa(row.Box.Y+row.Box.H/2)}, Steps: append(open(c.Route), "Read the control with a screen reader, or hover it."), Expected: "Every interactive control carries a name a screen reader can say.", Actual: "The " + row.Role + " at " + ftoa(row.Box.X) + "," + ftoa(row.Box.Y) + " has no name."})
	}
	unnamedImages := 0
	for _, image := range c.Images {
		if !image.Named {
			unnamedImages++
		}
	}
	if unnamedImages > 0 {
		out = append(out, bug{Bug: strconv.Itoa(unnamedImages) + " images without alt text", Severity: "low", Kind: "a11y", Route: c.Route, URL: c.URL, Where: []string{"css=img:not([alt]), img[alt='']"}, Steps: append(open(c.Route), "Inspect the images."), Expected: "Every image carries alt text, empty only when decorative.", Actual: strconv.Itoa(unnamedImages) + " images carry none."})
	}
	for _, region := range c.Regions {
		for _, form := range region.Forms {
			for _, field := range form.Fields {
				if field.Label == "" {
					out = append(out, bug{Bug: "An unlabelled " + field.Type + " field in " + regionLabel(region), Severity: "low", Kind: "a11y", Route: c.Route, URL: c.URL, Where: []string{"css=" + field.Type}, Steps: append(open(c.Route), "Find the "+field.Type+" field in the "+regionLabel(region)+" region."), Expected: "Every field has a visible label.", Actual: "The " + field.Type + " field has no label."})
				}
			}
		}
	}
	if c.Design.Page.W > c.Design.Viewport.W {
		out = append(out, bug{Bug: "The page scrolls sideways", Severity: "medium", Kind: "visual", Route: c.Route, URL: c.URL, Steps: append(open(c.Route), "Scroll to the right."), Expected: "The page fits the viewport width.", Actual: "The page is " + strconv.Itoa(c.Design.Page.W) + "px wide in a " + strconv.Itoa(c.Design.Viewport.W) + "px viewport."})
	}
	if strings.TrimSpace(c.Title) == "" {
		out = append(out, bug{Bug: "The page has no title", Severity: "low", Kind: "content", Route: c.Route, URL: c.URL, Steps: open(c.Route), Expected: "The tab shows a title naming the page.", Actual: "The title is empty."})
	}
	if c.Lang == "" {
		out = append(out, bug{Bug: "The page declares no language", Severity: "low", Kind: "a11y", Route: c.Route, URL: c.URL, Steps: append(open(c.Route), "Read the html element."), Expected: "The html element carries a lang attribute.", Actual: "No lang attribute."})
	}
	if len(c.Headings) > 0 && c.Headings[0].Level != 1 {
		out = append(out, bug{Bug: "The first heading is not an h1", Severity: "low", Kind: "a11y", Route: c.Route, URL: c.URL, Where: []string{"text=" + strconv.Quote(c.Headings[0].Text)}, Steps: append(open(c.Route), "Read the heading outline."), Expected: "The outline starts at h1.", Actual: "It starts at h" + strconv.Itoa(c.Headings[0].Level) + " " + strconv.Quote(c.Headings[0].Text) + "."})
	}
	return out
}

func writeBugs(dir string, c chart, bugs []bug, shot string) ([]bug, error) {
	pageDir := filepath.Join(dir, routeSlug(c.Route))
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return nil, err
	}
	used := map[string]int{}
	for index := range bugs {
		bugs[index].Title = c.Title
		slug := slugify(bugs[index].Bug)
		if len(slug) > 60 {
			slug = slug[:60]
		}
		used[slug]++
		if used[slug] > 1 {
			slug += "-" + strconv.Itoa(used[slug])
		}
		bugs[index].File = filepath.Join(pageDir, slug+".md")
		if shot != "" && bugs[index].Evidence == "" {
			bugs[index].Evidence = shot
		}
		if err := os.WriteFile(bugs[index].File, []byte(bugs[index].markdown()), 0o644); err != nil {
			return nil, err
		}
	}
	return bugs, nil
}

const reviewPrompt = `You are a careful human tester evaluating one web page, in the browser nimon holds. %s Its structural chart is below, a screenshot is at %s, which you Read first, and the feature files under %s describe what the page is meant to do; read them.

Bug files already exist under %s, one per defect found mechanically: console errors, failed requests, controls without a name, images without alt text, unlabelled fields, sideways scrolling, missing title or language. Each is a markdown file with yaml frontmatter: bug, severity (low, medium or high), kind (visual, design, functional, a11y, performance, content, console or network), route, url, where, a list of nimon targets, and evidence, a png path, then the sections Steps, Expected and Actual.

Do this, with Read, Edit and nimon only, writing only inside the bugs folder:
1. Test the page as a person would: ` + "`nimon look`" + `, open every menu, tab, panel and dialog with ` + "`nimon run`" + `, hover with ` + "`nimon move`" + `, resize nothing, and watch ` + "`nimon inspect console`" + ` and ` + "`nimon inspect network`" + ` after each action. Compare what you see with the feature files and the screenshot.
2. For every defect you find, whether visual, functional, text, a11y or a broken state, write a bug file in the same shape, with steps a person can repeat, the control names as labelled, what was expected and what happened. Evidence: %s
%s
4. File a bug of kind content for text or data that is not real: lorem ipsum or placeholder copy, an untranslated key such as home.title, undefined, null or NaN on screen, two languages mixed in one view, dates, names, counts or claims that contradict each other or the rest of the page, and anything that reads as invented rather than drawn from the product.
5. Open each mechanical bug file, confirm it on the page, and sharpen its steps, expected and actual; delete nothing, but set severity low and add a line "Not reproducible: <why>" to Actual when you cannot see it.
6. Write nothing speculative. Return to the route with ` + "`nimon go <url>`" + ` before you finish, and say nothing when done.

%s`

const reviewDesignCheck = "3. Judge the design against %s: every colour, font, radius, shadow and spacing step comes from that system, and a component looks and behaves as its siblings do on the other pages. File a bug of kind design for a value off the system, a foreign font, uneven spacing or alignment, a component that differs from its siblings, regions that overlap, clip, collapse or break the layout, text that overflows its box, body text under 4.5:1 contrast, browser default focus rings, scrollbars or selection on a themed page, and these anti-patterns: same size icon and heading cards as the page structure, nested cards, the hero metric template, an eyebrow label above a heading, gradient text, glass or blur as decoration, a coloured border down one side of a card, list item or alert, hard offset shadows, emoji or unicode glyphs standing in for icons, and monospace as a costume."

const (
	evidenceShot = "run `nimon shot <file>` into the bugs folder right after the defect shows, and put that path in the evidence key."
	evidenceGif  = "run `nimon record start --name <bug>` before reproducing, reproduce it, then `nimon record stop --gif`, and put the gif path it prints in the evidence key; a `nimon shot` into the bugs folder is the fallback."
	evidenceNone = "none; leave the evidence key out."
)

var (
	reviewGif      bool
	reviewDesign   bool
	reviewNoShot   bool
	reviewWrite    bool
	reviewPost     bool
	reviewGlobal   bool
	reviewOut      string
	reviewDepth    int
	reviewMax      int
	reviewWorker   bool
	reviewStored   bool
	reviewRepo     string
	reviewParallel int
)

var reviewCmd = &cobra.Command{
	Use:     "review",
	Short:   "Tester mode: the features of a page as explore writes them, plus one bug file per defect with evidence, into <store>/<host>/bugs",
	GroupID: groupProject,
}

var reviewPageCmd = &cobra.Command{
	Use:     "page [route|url]",
	Short:   "Evaluate one page: mechanical checks, then the claude cli tests it like a person and writes the bugs it finds",
	Example: "  nimon review page /checkout --post",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return review(cmd, args, false)
	},
}

var reviewSiteCmd = &cobra.Command{
	Use:     "site [route|url]",
	Short:   "Evaluate the page and every page it links to: discovery first, then several pages at once in tabs of one browser",
	Example: "  nimon review site / --parallel 3 --repo ../web",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return review(cmd, args, true)
	},
}

func review(cmd *cobra.Command, args []string, site bool) error {
	if reviewWrite && reviewPost {
		return cli.Rejected("--write and --post are two modes; pick one", "")
	}
	exploreGlobal = reviewGlobal
	if reviewOut != "" {
		exploreOut = filepath.Join(reviewOut, "features")
	}
	exploreDepth, exploreMax = reviewDepth, reviewMax
	exploreWorker, exploreStored, exploreRepo, exploreParallel = reviewWorker, reviewStored, reviewRepo, reviewParallel
	if (reviewWrite || reviewPost) && !cmd.Flags().Changed("parallel") {
		exploreParallel = 1
	}
	done, err := arrive(args)
	defer done()
	if err != nil {
		return err
	}
	if site {
		exploreStage = "review"
		return explore(cmd, nil, true, true)
	}
	if err := explore(cmd, nil, false, true); err != nil {
		return err
	}
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return err
	}
	bugsDir, err := bugsDirFor(status.URL)
	if err != nil {
		return err
	}
	featuresRoot, err := featuresDir(reviewGlobal, status.URL)
	if err != nil {
		return err
	}
	mode := modeRead
	if reviewWrite {
		mode = modeWrite
	}
	if reviewPost {
		mode = modePost
	}
	if err := call("mode", modeRequest{Mode: mode}, nil); err != nil {
		return err
	}
	defer func() { _ = call("mode", modeRequest{Mode: status.Mode}, nil) }()
	model, _, err := loadSite(reviewGlobal, status.URL)
	if err != nil {
		return err
	}
	entry, err := reviewPage(cmd, bugsDir, featuresRoot, model)
	if err != nil {
		return err
	}
	if reviewWorker {
		return nil
	}
	return writeEvaluation(cmd, bugsDir, featuresRoot, []chart{entry.Chart})
}

func bugsDirFor(pageURL string) (string, error) {
	if reviewOut != "" {
		dir := filepath.Join(reviewOut, "bugs")
		return dir, os.MkdirAll(dir, 0o755)
	}
	return storePath(reviewGlobal, pageURL, "bugs")
}

func reviewPage(cmd *cobra.Command, bugsDir string, featuresRoot string, model *siteModel) (chartOutput, error) {
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return chartOutput{}, err
	}
	if err := call("inspect", inspectRequest{What: "clear"}, nil); err != nil {
		return chartOutput{}, err
	}
	if err := call("go", navigateRequest{Target: status.URL}, nil); err != nil {
		return chartOutput{}, err
	}
	if err := call("wait", waitRequest{Idle: true, Timeout: "10s"}, nil); err != nil {
		return chartOutput{}, err
	}
	entry, err := chartNow(cmd, false)
	if err != nil {
		return chartOutput{}, err
	}
	change := model.learn(entry.Chart)
	if reviewWorker {
		list, _ := readRoutes(reviewGlobal, entry.Chart.URL)
		change = list.change(entry.Chart.Route)
	}
	var console, requests []logLine
	_ = call("inspect", inspectRequest{What: "console"}, &console)
	_ = call("inspect", inspectRequest{What: "network"}, &requests)
	var a11y []a11yRow
	_ = call("inspect", inspectRequest{What: "a11y"}, &a11y)
	pageDir := filepath.Join(bugsDir, routeSlug(entry.Chart.Route))
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return chartOutput{}, err
	}
	shot := ""
	if !reviewNoShot {
		var reply map[string]string
		if err := call("shot", shotRequest{File: filepath.Join(pageDir, "page.png"), Clean: true}, &reply); err == nil {
			shot = reply["path"]
		}
	}
	if _, err := writeBugs(bugsDir, entry.Chart, mechanicalBugs(entry.Chart, console, requests, a11y), shot); err != nil {
		return chartOutput{}, err
	}
	console, requests, a11y = nil, nil, nil
	evidence := evidenceShot
	if reviewGif {
		evidence = evidenceGif
	}
	if reviewNoShot && !reviewGif {
		evidence = evidenceNone
	}
	guard := "The session is in read mode: it refuses typing, selecting, uploading and any click that looks like it saves, creates, deletes or sends; never try to lift it."
	if reviewWrite {
		guard = "The session is in write mode: you may fill forms and submit, but create nothing a person would have to clean up and delete nothing."
	}
	if reviewPost {
		networkDir, err := storePath(false, entry.Chart.URL, "network")
		if err != nil {
			return chartOutput{}, err
		}
		guard = postGuard(filepath.Join(networkDir, routeSlug(entry.Chart.Route)))
	}
	designCheck := strings.Replace(reviewDesignCheck, "%s", designSource(ProjectRoot()), 1)
	prompt := reviewPrompt
	for _, value := range []string{guard, shot, filepath.Join(featuresRoot, routeSlug(entry.Chart.Route)), pageDir, evidence, designCheck, model.trim(entry.Chart).markdown() + changeNote(change)} {
		prompt = strings.Replace(prompt, "%s", value, 1)
	}
	if _, err := runClaudePrint(cmd, prompt, []string{"Read", "Edit(" + pageDir + "/**)", "Bash(mv " + pageDir + "/*)", "Bash(nimon:*)"}, false); err != nil {
		return chartOutput{}, err
	}
	if err := call("status", nil, nil); err != nil {
		return chartOutput{}, &cli.Error{Code: cli.ExitFailure, Message: "the browser session was lost while " + entry.Chart.Route + " was tested; its bugs are partial: " + err.Error()}
	}
	bugs, err := readBugs(pageDir, entry.Chart)
	if err != nil {
		return chartOutput{}, err
	}
	if reviewDesign {
		for _, b := range bugs {
			raw, readErr := os.ReadFile(b.File)
			if readErr != nil {
				continue
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if t := strings.TrimSpace(strings.TrimPrefix(line, "  - ")); strings.HasPrefix(line, "  - ") && t != "" {
					captureDesignFor(b.File, strings.Trim(t, "\""))
					break
				}
			}
		}
	}
	cmd.Println(pageDir + ": " + strconv.Itoa(len(bugs)) + " bugs")
	return entry, nil
}

func writeEvaluation(cmd *cobra.Command, bugsDir string, featuresRoot string, charts []chart) error {
	var index strings.Builder
	index.WriteString("# Evaluation\n\n")
	total := 0
	for _, c := range charts {
		bugs, _ := readBugs(filepath.Join(bugsDir, routeSlug(c.Route)), c)
		total += len(bugs)
		index.WriteString("## " + c.Title + " `" + c.Route + "`\n\n")
		index.WriteString(strconv.Itoa(len(bugs)) + " bugs, features in `" + filepath.Join(featuresRoot, routeSlug(c.Route)) + "`\n\n")
		for number, b := range bugs {
			rel, _ := filepath.Rel(bugsDir, b.File)
			index.WriteString(strconv.Itoa(number+1) + ". [" + b.Bug + "](" + rel + "), " + b.Severity + ", " + b.Kind + "\n")
		}
		index.WriteString("\n")
	}
	if err := os.WriteFile(filepath.Join(bugsDir, "evaluation.md"), []byte(index.String()), 0o644); err != nil {
		return err
	}
	cmd.Println(filepath.Join(bugsDir, "evaluation.md") + ": " + strconv.Itoa(total) + " bugs over " + strconv.Itoa(len(charts)) + " pages")
	return nil
}

func readBugs(pageDir string, c chart) ([]bug, error) {
	entries, err := os.ReadDir(pageDir)
	if err != nil {
		return nil, err
	}
	var out []bug
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(pageDir, entry.Name()))
		if err != nil {
			return nil, err
		}
		b := bug{File: filepath.Join(pageDir, entry.Name()), Route: c.Route, URL: c.URL, Severity: "low", Kind: "functional"}
		body := string(raw)
		if strings.HasPrefix(body, "---\n") {
			if end := strings.Index(body[4:], "\n---"); end >= 0 {
				for _, line := range strings.Split(body[4:4+end], "\n") {
					key, value, found := strings.Cut(line, ":")
					if !found {
						continue
					}
					value = strings.Trim(strings.TrimSpace(value), "\"")
					switch strings.TrimSpace(key) {
					case "bug":
						b.Bug = value
					case "severity":
						b.Severity = value
					case "kind":
						b.Kind = value
					case "evidence":
						b.Evidence = value
					}
				}
			}
		}
		if b.Bug == "" {
			b.Bug = strings.TrimSuffix(entry.Name(), ".md")
		}
		out = append(out, b)
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Severity] != rank[out[j].Severity] {
			return rank[out[i].Severity] < rank[out[j].Severity]
		}
		return out[i].File < out[j].File
	})
	return out, nil
}

func init() {
	reviewSiteCmd.Flags().IntVar(&reviewDepth, "depth", 2, "how many links deep the walk goes")
	reviewSiteCmd.Flags().IntVar(&reviewMax, "max", 30, "the most pages the walk visits")
	reviewSiteCmd.Flags().IntVar(&reviewParallel, "parallel", defaultParallel, "how many pages are tested at once, each in its own tab of the one browser; 1 with --write or --post unless given")
	reviewSiteCmd.Flags().StringVar(&reviewRepo, "repo", "", "also read the routes of this repository's file router (src/pages, pages, web/src/pages, app/pages or src/routes) and test their union with the walk")
	reviewSiteCmd.Flags().BoolVar(&reviewStored, "stored", false, "read the route list the last discovery stored in <store>/<host>/"+routesFileName+" instead of walking the site again")
	reviewPageCmd.Flags().BoolVar(&reviewWorker, "worker", false, "one page of a site run: read the stored route list, write no shared files")
	_ = reviewPageCmd.Flags().MarkHidden("worker")
	for _, sub := range []*cobra.Command{reviewPageCmd, reviewSiteCmd} {
		sub.Flags().BoolVar(&reviewGif, "gif", false, "record each reproduction as a gif instead of a screenshot")
		sub.Flags().BoolVar(&reviewDesign, "design", false, "capture the element of each bug: a clipped image and its computed tokens")
		sub.Flags().BoolVar(&reviewNoShot, "no-shot", false, "no screenshots as evidence")
		sub.Flags().BoolVar(&reviewWrite, "write", false, "test in write mode: forms may be filled and submitted")
		sub.Flags().BoolVar(&reviewPost, "post", false, "test in post mode: every form is filled and submitted, and each submit is written with what was sent and received to <store>/<host>/network")
		sub.Flags().BoolVar(&reviewGlobal, "global", false, "write under ~/"+projectDirName+"/<host> even inside a project")
		sub.Flags().StringVar(&reviewOut, "out", "", "the folder for features and bugs, default <store>/<host>")
	}
	reviewCmd.AddCommand(reviewPageCmd, reviewSiteCmd)
	rootCmd.AddCommand(reviewCmd)
}

func postGuard(dir string) string {
	return "The session is in post mode: fill every form with realistic values and submit it, and try one wrong value to see the validation; anything that deletes, pays or signs out is refused, never try to lift it. Each submit waits for the page to answer and writes a post record, with what was sent and received and how the page answered, under " + dir + "; Read each one after a submit and write a bug when a request failed, the answer is wrong, or the page did not tell the person what happened."
}

func designSource(root string) string {
	design := filepath.Join(root, "DESIGN.md")
	if root == "" || !fileExists(design) {
		return "the rest of the site and the measured design in the chart"
	}
	source := "the design system in " + design + ", which you Read first"
	if product := filepath.Join(root, "PRODUCT.md"); fileExists(product) {
		source += ", with " + product + " as the product it serves"
	}
	return source
}
