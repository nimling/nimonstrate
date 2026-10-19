package nimonstrate

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type feature struct {
	Title       string   `json:"title"`
	Feature     string   `json:"feature"`
	Kind        string   `json:"kind"`
	Route       string   `json:"route"`
	URL         string   `json:"url"`
	Region      string   `json:"region"`
	Where       []string `json:"where"`
	Description string   `json:"description"`
	File        string   `json:"file"`
}

func quoteTarget(form string, value string) string {
	return form + "=" + strconv.Quote(value)
}

func controlTarget(control chartControl) string {
	if control.Selector != "" {
		return "css=" + control.Selector
	}
	if control.Name == "" {
		return "css=" + control.Tag
	}
	return "role=" + control.Role + "[name=" + strconv.Quote(control.Name) + "]"
}

func regionLabel(region chartRegion) string {
	if region.Name != "" {
		return region.Role + " " + strconv.Quote(region.Name)
	}
	return region.Role
}

func featuresOf(c chart) []feature {
	var out []feature
	seenAction := map[string]bool{}
	seenNav := map[string]bool{}
	for _, region := range c.Regions {
		for _, form := range region.Forms {
			name := form.Name
			if name == "" && form.Submit != "" {
				name = form.Submit
			}
			if name == "" && len(form.Fields) > 0 {
				name = form.Fields[0].Label
			}
			if name == "" {
				name = "Form in " + regionLabel(region)
			}
			var where []string
			var fields []string
			for _, field := range form.Fields {
				if field.Label != "" {
					where = append(where, quoteTarget("label", field.Label))
				}
				text := field.Label
				if text == "" {
					text = "an unlabelled " + field.Type
				}
				if field.Required {
					text += " (required)"
				}
				if len(field.Options) > 0 {
					text += " with the options " + strings.Join(field.Options, ", ")
				}
				fields = append(fields, text)
			}
			if form.Submit != "" {
				where = append(where, "role=button[name="+strconv.Quote(form.Submit)+"]")
			}
			description := "A form in the " + regionLabel(region) + " region"
			if len(fields) > 0 {
				description += " with the fields " + strings.Join(fields, "; ")
			}
			if form.Submit != "" {
				description += ", submitted with " + strconv.Quote(form.Submit)
			}
			description += ".\n\n## How to\n\n"
			for index, field := range form.Fields {
				label := field.Label
				if label == "" {
					label = "the " + field.Type
				}
				description += strconv.Itoa(index+1) + ". Fill in " + label + ".\n"
			}
			if form.Submit != "" {
				description += strconv.Itoa(len(form.Fields)+1) + ". Click " + strconv.Quote(form.Submit) + ".\n"
			}
			out = append(out, feature{Feature: name, Kind: "form", Route: c.Route, URL: c.URL, Region: region.Role, Where: where, Description: strings.TrimRight(description, "\n")})
		}
		var links []chartControl
		for _, control := range region.Controls {
			switch {
			case control.Tag == "input" || control.Tag == "select" || control.Tag == "textarea":
			case control.Role == "link":
				links = append(links, control)
			case control.Name != "":
				if seenAction[control.Name] || len(control.Name) > 80 {
					continue
				}
				seenAction[control.Name] = true
				out = append(out, feature{Feature: control.Name, Kind: "action", Route: c.Route, URL: c.URL, Region: region.Role, Where: []string{controlTarget(control)}, Description: "A " + control.Role + " labelled " + strconv.Quote(control.Name) + " in the " + regionLabel(region) + " region.\n\n## How to\n\n1. Click " + strconv.Quote(control.Name) + ".\n2. Read what the page then shows, and chart that view too if it is new."})
			}
		}
		if len(links) > 2 && !seenNav[region.Role] {
			seenNav[region.Role] = true
			var where, names []string
			for _, control := range links {
				where = append(where, controlTarget(control))
				text := strconv.Quote(control.Name)
				if control.Href != "" {
					text += " → " + control.Href
				}
				names = append(names, text)
			}
			out = append(out, feature{Feature: "Navigation in " + regionLabel(region), Kind: "navigation", Route: c.Route, URL: c.URL, Region: region.Role, Where: where, Description: "The " + regionLabel(region) + " region links to " + strings.Join(names, ", ") + "."})
		}
	}
	return out
}

func (f feature) markdown() string {
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("feature: " + yamlString(f.Feature) + "\n")
	out.WriteString("kind: " + f.Kind + "\n")
	out.WriteString("host: " + yamlString(hostSlug(f.URL)) + "\n")
	out.WriteString("page: " + yamlString(f.Title) + "\n")
	out.WriteString("route: " + yamlString(f.Route) + "\n")
	out.WriteString("url: " + yamlString(f.URL) + "\n")
	out.WriteString("region: " + f.Region + "\n")
	out.WriteString("where:\n")
	for _, target := range f.Where {
		out.WriteString("  - " + yamlString(target) + "\n")
	}
	out.WriteString("---\n\n")
	out.WriteString(f.Description + "\n")
	return out.String()
}

func yamlString(value string) string {
	if value == "" || strings.ContainsAny(value, ":#\"'{}[],&*?|<>=!%@`\n") || strings.HasPrefix(value, "-") || strings.TrimSpace(value) != value {
		return strconv.Quote(value)
	}
	return value
}

func routeSlug(route string) string {
	slug := slugify(route)
	if slug == "recording" {
		return "home"
	}
	return slug
}

func writeFeatures(dir string, c chart) ([]feature, error) {
	features := featuresOf(c)
	for index := range features {
		features[index].Title = c.Title
	}
	pageDir := filepath.Join(dir, routeSlug(c.Route))
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return nil, err
	}
	for _, previous := range mdFiles(pageDir) {
		if frontmatter(previous)["feature"] != "" {
			if err := os.Remove(previous); err != nil {
				return nil, err
			}
		}
	}
	if entries, err := os.ReadDir(pageDir); err == nil {
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".design.md") || strings.HasSuffix(entry.Name(), ".png") {
				_ = os.Remove(filepath.Join(pageDir, entry.Name()))
			}
		}
	}
	used := map[string]int{}
	for index := range features {
		slug := slugify(features[index].Feature)
		if len(slug) > 60 {
			slug = slug[:60]
		}
		used[slug]++
		if used[slug] > 1 {
			slug += "-" + strconv.Itoa(used[slug])
		}
		features[index].File = filepath.Join(pageDir, slug+".md")
		if err := os.WriteFile(features[index].File, []byte(features[index].markdown()), 0o644); err != nil {
			return nil, err
		}
	}
	return features, nil
}

const explorePrompt = `You are documenting the features of one web page for a product reader, and you may poke around the page to learn them. The page is open in the browser nimon holds, in read mode: the session refuses typing, selecting, uploading and any click that looks like it saves, creates, deletes or sends, so open menus, tabs, panels, dialogs and links freely with nimon commands, and never try to lift the guard. Its structural chart is below, and a screenshot is at %s, which you Read first.

Feature files already exist under %s, one per feature, each a markdown file with yaml frontmatter: feature, kind (form, action, navigation, content, flow or state), route, url, region, and where, a list of nimon target expressions such as label="Coupon" or role=button[name="Apply"]. They were derived from the DOM, so their names and descriptions are mechanical.

Do this, with Read, Edit and nimon only, writing only inside that folder:
1. Look around with nimon: ` + "`nimon look`" + `, ` + "`nimon run`" + ` with click on menus, tabs and disclosure controls, ` + "`nimon move`" + ` to see hover states, ` + "`nimon shot`" + ` and Read the png when a state has to be seen. Return to the route with ` + "`nimon go <url>`" + ` before you finish.
2. Open each file. Keep the frontmatter keys. Give the feature a name a person would use, and write the body as a paragraph on what the feature does, then a heading ` + "`## How to`" + ` with numbered steps a person follows, each naming the control as it is labelled, then a heading ` + "`## Notes`" + ` only when a state, a precondition or a pitfall exists. Rename the file to match the new name when it changes.
3. Add a file in the same shape for every feature you found that the chart missed: a flow spanning several controls, a state the page shows, a dialog, a menu.
4. Write nothing speculative; a feature you did not see does not exist. Say nothing when you are done.

%s`

var (
	exploreDepth    int
	exploreMax      int
	exploreOut      string
	exploreGlobal   bool
	exploreForce    bool
	exploreNoData   bool
	exploreSecurity bool
	exploreDesign   bool
)

var exploreCmd = &cobra.Command{
	Use:     "explore",
	Short:   "Walk a page or a site and write one markdown file per feature, with frontmatter for where it is and what it does",
	GroupID: groupProject,
}

var explorePageCmd = &cobra.Command{
	Use:   "page [route|url]",
	Short: "The features of one page, named and described by the claude cli, under " + projectDirName + "/features",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return explore(cmd, args, false, true)
	},
}

var exploreSiteCmd = &cobra.Command{
	Use:   "site [route|url]",
	Short: "The features of the page and every page it links to, named and described by the claude cli",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return explore(cmd, args, true, true)
	},
}

var exploreListCmd = &cobra.Command{
	Use:   "list [route|url]",
	Short: "The features of one page as the DOM walk finds them, mechanical names, no model",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return explore(cmd, args, false, false)
	},
}

var exploreScanCmd = &cobra.Command{
	Use:   "scan [route|url]",
	Short: "Follow every internal link as far as it goes and write the features of every page, mechanical, no model",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return explore(cmd, args, true, false)
	},
}

func explore(cmd *cobra.Command, args []string, site bool, describe bool) error {
	if err := arrive(args); err != nil {
		return err
	}
	defer instantFor(cmd)()
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return err
	}
	dir, err := featuresDir(exploreGlobal, status.URL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := call("mode", modeRequest{Mode: modeRead}, nil); err != nil {
		return err
	}
	defer func() { _ = call("mode", modeRequest{Mode: status.Mode}, nil) }()
	chartDepth, chartMax = exploreDepth, exploreMax
	first, err := chartNow(cmd, false)
	if err != nil {
		return err
	}
	pages := []chartOutput{first}
	if site {
		more, err := crawl(cmd, first)
		if err != nil {
			return err
		}
		pages = append(pages, more...)
	}
	model, modelPath, err := loadSite(exploreGlobal, status.URL)
	if err != nil {
		return err
	}
	changes := map[string]pageChange{}
	for _, page := range pages {
		changes[page.Chart.Route] = model.learn(page.Chart)
	}
	if err := model.save(modelPath); err != nil {
		return err
	}
	if err := writeShared(dir, model, pages); err != nil {
		return err
	}
	var all []feature
	var index strings.Builder
	index.WriteString("# Features\n\n")
	for _, page := range pages {
		change := changes[page.Chart.Route]
		if change.State == "unchanged" && !exploreForce {
			if kept, err := readFeatures(filepath.Join(dir, routeSlug(page.Chart.Route)), page.Chart); err == nil && len(kept) > 0 {
				all = append(all, kept...)
				index.WriteString("## " + page.Chart.Title + " `" + page.Chart.Route + "`\n\nunchanged since the last visit, " + strconv.Itoa(len(kept)) + " features kept\n\n")
				cmd.Println(filepath.Join(dir, routeSlug(page.Chart.Route)) + ": unchanged, kept")
				continue
			}
		}
		if err := call("go", navigateRequest{Target: page.Chart.URL}, nil); err != nil {
			return err
		}
		trimmed := model.trim(page.Chart)
		features, err := writeFeatures(dir, trimmed)
		if err != nil {
			return err
		}
		if !exploreNoData {
			var found []collection
			if err := call("collect", nil, &found); err == nil && len(found) > 0 {
				if dataDir, err := storePath(exploreGlobal, page.Chart.URL, "data"); err == nil {
					_, _ = writeCollections(dataDir, page.Chart, found)
				}
			}
		}
		if exploreSecurity {
			if findings := auditViaCall(page.Chart); len(findings) > 0 {
				if secDir, err := storePath(exploreGlobal, page.Chart.URL, "security"); err == nil {
					_, _ = writeFindings(secDir, page.Chart, findings)
				}
			}
		}
		if describe {
			if err := describeFeatures(cmd, filepath.Join(dir, routeSlug(page.Chart.Route)), trimmed.markdown()+changeNote(change)); err != nil {
				return err
			}
			features, err = readFeatures(filepath.Join(dir, routeSlug(page.Chart.Route)), page.Chart)
			if err != nil {
				return err
			}
		}
		if exploreDesign {
			for _, f := range features {
				if len(f.Where) > 0 {
					captureDesignFor(f.File, f.Where[0])
				}
			}
		}
		all = append(all, features...)
		index.WriteString("## " + page.Chart.Title + " `" + page.Chart.Route + "`\n\n")
		for number, f := range features {
			rel, _ := filepath.Rel(dir, f.File)
			index.WriteString(strconv.Itoa(number+1) + ". [" + f.Feature + "](" + rel + "), " + f.Kind + "\n")
		}
		index.WriteString("\n")
		cmd.Println(filepath.Join(dir, routeSlug(page.Chart.Route)) + ": " + strconv.Itoa(len(features)) + " features")
	}
	if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(index.String()), 0o644); err != nil {
		return err
	}
	if jsonFlag {
		return printValue(cmd.OutOrStdout(), all)
	}
	cmd.Println(filepath.Join(dir, "index.md"))
	return nil
}

func describeFeatures(cmd *cobra.Command, pageDir string, markdown string) error {
	var reply map[string]string
	if err := call("shot", shotRequest{Clean: true}, &reply); err != nil {
		return err
	}
	prompt := strings.Replace(explorePrompt, "%s", reply["path"], 1)
	prompt = strings.Replace(prompt, "%s", pageDir, 1)
	prompt = strings.Replace(prompt, "%s", markdown, 1)
	_, err := runClaudePrint(cmd, prompt, []string{"Read", "Edit(" + pageDir + "/**)", "Bash(mv " + pageDir + "/*)", "Bash(nimon:*)"}, false)
	return err
}

func readFeatures(pageDir string, c chart) ([]feature, error) {
	entries, err := os.ReadDir(pageDir)
	if err != nil {
		return nil, err
	}
	var out []feature
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(pageDir, entry.Name()))
		if err != nil {
			return nil, err
		}
		f := feature{File: filepath.Join(pageDir, entry.Name()), Route: c.Route, URL: c.URL}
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
					case "feature":
						f.Feature = value
					case "kind":
						f.Kind = value
					case "region":
						f.Region = value
					}
				}
				f.Description = strings.TrimSpace(body[4+end+4:])
			}
		}
		if f.Feature == "" {
			f.Feature = strings.TrimSuffix(entry.Name(), ".md")
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out, nil
}

func init() {
	exploreSiteCmd.Flags().IntVar(&exploreDepth, "depth", 2, "how many links deep the walk goes")
	exploreSiteCmd.Flags().IntVar(&exploreMax, "max", 30, "the most pages the walk visits")
	exploreScanCmd.Flags().IntVar(&exploreDepth, "depth", 0, "how many links deep the walk goes, 0 is as far as it goes")
	exploreScanCmd.Flags().IntVar(&exploreMax, "max", 500, "the most pages the walk visits")
	for _, sub := range []*cobra.Command{explorePageCmd, exploreSiteCmd, exploreListCmd, exploreScanCmd} {
		sub.Flags().StringVar(&exploreOut, "out", "", "the folder for the feature files, default "+projectDirName+"/features in a project, else ~/"+projectDirName+"/features/<host>")
		sub.Flags().BoolVar(&exploreGlobal, "global", false, "write under ~/"+projectDirName+"/<host> even inside a project")
		sub.Flags().BoolVar(&exploreForce, "force", false, "visit a page again even when nothing changed since the last visit")
		sub.Flags().BoolVar(&exploreNoData, "no-data", false, "do not collect the page's data along the way")
		sub.Flags().BoolVar(&exploreSecurity, "security", false, "audit each page's frontend security along the way, into <store>/<host>/security")
		sub.Flags().BoolVar(&exploreDesign, "design", false, "capture each feature's element: a clipped image and its computed tokens beside the feature file")
	}
	exploreCmd.AddCommand(explorePageCmd, exploreSiteCmd, exploreListCmd, exploreScanCmd)
	rootCmd.AddCommand(exploreCmd)
}

func changeNote(change pageChange) string {
	var out strings.Builder
	if len(change.Shared) > 0 {
		out.WriteString("\nRegions shared with other pages of this site are left out above and documented once under _shared: " + strings.Join(change.Shared, ", ") + ".\n")
	}
	switch change.State {
	case "changed":
		out.WriteString("\nSince the last visit these regions changed: " + strings.Join(change.Changed, ", ") + ". Everything else is as documented; spend your effort on what changed.\n")
	case "unchanged":
		out.WriteString("\nNothing changed since the last visit.\n")
	}
	return out.String()
}

func writeShared(dir string, model *siteModel, pages []chartOutput) error {
	sharedDir := filepath.Join(dir, "_shared")
	written := map[string]bool{}
	for _, page := range pages {
		for _, region := range page.Chart.Regions {
			key := regionKey(region)
			if !model.isShared(region) || written[key] {
				continue
			}
			written[key] = true
			if err := os.MkdirAll(sharedDir, 0o755); err != nil {
				return err
			}
			entry := model.Shared[key]
			name := region.Role
			if region.Name != "" {
				name += " " + region.Name
			}
			single := chart{Title: page.Chart.Title, URL: page.Chart.URL, Route: page.Chart.Route, Regions: []chartRegion{region}}
			features := featuresOf(single)
			var out strings.Builder
			out.WriteString("---\nregion: " + yamlString(name) + "\nkind: shared\nhost: " + yamlString(hostSlug(page.Chart.URL)) + "\nselector: " + yamlString(region.Selector) + "\npages:\n")
			for _, route := range entry.Pages {
				out.WriteString("  - " + yamlString(route) + "\n")
			}
			out.WriteString("---\n\n")
			out.WriteString("The " + name + " region appears on " + strconv.Itoa(len(entry.Pages)) + " pages of this site with the same controls.\n")
			for _, f := range features {
				out.WriteString("\n## " + f.Feature + "\n\n" + f.Description + "\n")
				if len(f.Where) > 0 {
					out.WriteString("\nWhere: " + strings.Join(f.Where, ", ") + "\n")
				}
			}
			slug := slugify(name)
			if slug == "recording" {
				slug = region.Role
			}
			if err := os.WriteFile(filepath.Join(sharedDir, slug+"-"+region.Signature[:6]+".md"), []byte(out.String()), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}
