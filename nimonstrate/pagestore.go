package nimonstrate

import (
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type pageFile struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	File  string `json:"file"`
}

type pageRecord struct {
	Host        string     `json:"host"`
	Route       string     `json:"route"`
	URL         string     `json:"url"`
	Title       string     `json:"title,omitempty"`
	Fingerprint string     `json:"fingerprint,omitempty"`
	Visits      int        `json:"visits,omitempty"`
	Versions    []string   `json:"versions,omitempty"`
	Files       []pageFile `json:"files"`
}

func pageTarget(args []string) (string, error) {
	if len(args) == 1 {
		if strings.Contains(args[0], "://") {
			return args[0], nil
		}
		return resolveRoute(args[0])
	}
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return "", err
	}
	return status.URL, nil
}

func routeOfURL(pageURL string) string {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return pageURL
	}
	route := parsed.Path
	if route == "" {
		route = "/"
	}
	if parsed.RawQuery != "" {
		route += "?" + parsed.RawQuery
	}
	return route
}

func hostRoots(host string) []string {
	var roots []string
	if root, err := storeRoot(false); err == nil {
		roots = append(roots, filepath.Join(root, host))
	}
	if home, err := settings.Home(); err == nil {
		dir := filepath.Join(home, host)
		if len(roots) == 0 || roots[0] != dir {
			roots = append(roots, dir)
		}
	}
	var out []string
	for _, dir := range roots {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			out = append(out, dir)
		}
	}
	return out
}

func mdFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") && !strings.HasSuffix(entry.Name(), ".design.md") && entry.Name() != "index.md" && entry.Name() != "evaluation.md" {
			out = append(out, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(out)
	return out
}

func sameRoute(a string, b string) bool {
	trim := func(route string) string {
		route = strings.TrimRight(route, "/")
		if route == "" {
			return "/"
		}
		return route
	}
	return trim(a) == trim(b)
}

func gatherPage(pageURL string) pageRecord {
	host := hostSlug(pageURL)
	route := routeOfURL(pageURL)
	slug := routeSlug(route)
	record := pageRecord{Host: host, Route: route, URL: pageURL}
	add := func(kind string, file string) {
		head := frontmatter(file)
		title := orDefault(head["feature"], orDefault(head["bug"], orDefault(head["data"], orDefault(head["finding"], orDefault(head["story"], orDefault(head["region"], head["page"]))))))
		if head["severity"] != "" {
			title = head["severity"] + ": " + title
		}
		record.Files = append(record.Files, pageFile{Kind: kind, Title: orDefault(title, strings.TrimSuffix(filepath.Base(file), ".md")), File: file})
	}
	if model, _, err := loadSite(false, pageURL); err == nil {
		if page, known := model.Pages[route]; known {
			record.Title, record.Fingerprint, record.Visits = page.Title, page.Fingerprint, page.Visits
		}
		for _, v := range model.Versions {
			if sameRoute(v.Route, route) {
				record.Versions = appendUnique(record.Versions, v.Version)
			}
		}
	}
	for _, root := range hostRoots(host) {
		for _, file := range mdFiles(filepath.Join(root, "features", slug)) {
			add("feature", file)
		}
		for _, file := range mdFiles(filepath.Join(root, "features", "_shared")) {
			raw, _ := os.ReadFile(file)
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "  - ") && sameRoute(strings.Trim(strings.TrimPrefix(line, "  - "), "\""), route) {
					add("shared", file)
					break
				}
			}
		}
		for _, file := range mdFiles(filepath.Join(root, "bugs", slug)) {
			add("bug", file)
		}
		for _, file := range mdFiles(filepath.Join(root, "data", slug)) {
			add("data", file)
		}
		for _, file := range mdFiles(filepath.Join(root, "security", slug)) {
			add("security", file)
		}
		if file := filepath.Join(root, "reviews", slug+".md"); fileExists(file) {
			add("review", file)
		}
		if file := filepath.Join(root, "prep", slug+".md"); fileExists(file) {
			add("prep", file)
		}
		if file := filepath.Join(root, "cache", slug+".md"); fileExists(file) {
			add("chart", file)
		}
		for _, file := range mdFiles(filepath.Join(root, "stories")) {
			start := frontmatter(file)["start"]
			if start != "" && (sameRoute(routeOfURL(start), route) || sameRoute(start, route)) {
				add("story", file)
			}
		}
		if entries, err := os.ReadDir(filepath.Join(root, "recordings")); err == nil {
			for _, entry := range entries {
				dir := filepath.Join(root, "recordings", entry.Name())
				raw, err := os.ReadFile(filepath.Join(dir, "steps.json"))
				if err == nil && strings.Contains(string(raw), route) {
					record.Files = append(record.Files, pageFile{Kind: "recording", Title: entry.Name(), File: dir})
				}
			}
		}
	}
	return record
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

var pageOnly string

var pageCmd = &cobra.Command{
	Use:     "page",
	Short:   "Everything stored about one page: features, shared regions, bugs, reviews, prep, the cached chart, stories and recordings",
	GroupID: groupProject,
}

var pageFilesCmd = &cobra.Command{
	Use:         "files [route|url]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The stored files of the open page or the one given, by kind",
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target, err := pageTarget(args)
		if err != nil {
			return err
		}
		record := gatherPage(target)
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), record)
		}
		cmd.Println(style.Bold(orDefault(record.Title, record.Route)) + style.Dim("  "+record.Host+" "+record.Route))
		return printValue(cmd.OutOrStdout(), record.Files)
	},
}

var pageShowCmd = &cobra.Command{
	Use:   "show [route|url]",
	Short: "One markdown document of everything stored about the page, --only feature,bug,... narrows it",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target, err := pageTarget(args)
		if err != nil {
			return err
		}
		record := gatherPage(target)
		only := map[string]bool{}
		for _, kind := range strings.Split(pageOnly, ",") {
			if kind = strings.TrimSpace(kind); kind != "" {
				only[strings.TrimSuffix(kind, "s")] = true
			}
		}
		var out strings.Builder
		out.WriteString("---\nhost: " + yamlString(record.Host) + "\nroute: " + yamlString(record.Route) + "\nurl: " + yamlString(record.URL) + "\n")
		if record.Title != "" {
			out.WriteString("page: " + yamlString(record.Title) + "\nfingerprint: " + record.Fingerprint + "\nvisits: " + strconv.Itoa(record.Visits) + "\n")
		}
		if len(record.Versions) > 0 {
			out.WriteString("versions: " + yamlString(strings.Join(record.Versions, ", ")) + "\n")
		}
		out.WriteString("---\n\n# " + orDefault(record.Title, record.Route) + "\n")
		count := 0
		for _, kind := range []string{"feature", "shared", "data", "security", "bug", "review", "prep", "story", "chart", "recording"} {
			if len(only) > 0 && !only[kind] {
				continue
			}
			var files []pageFile
			for _, file := range record.Files {
				if file.Kind == kind {
					files = append(files, file)
				}
			}
			if len(files) == 0 {
				continue
			}
			out.WriteString("\n## " + strings.ToUpper(kind[:1]) + kind[1:] + "s\n")
			for _, file := range files {
				count++
				if kind == "recording" {
					out.WriteString("\n- `" + file.File + "`\n")
					continue
				}
				raw, err := os.ReadFile(file.File)
				if err != nil {
					continue
				}
				out.WriteString("\n<!-- " + file.File + " -->\n" + strings.TrimSpace(string(raw)) + "\n")
			}
		}
		if count == 0 {
			return cli.Refused("nothing stored for "+record.Host+" "+record.Route+"; nimon explore page, review page, review read, prep page or story new write it", "")
		}
		cmd.Print(out.String())
		return nil
	},
}

func init() {
	pageShowCmd.Flags().StringVar(&pageOnly, "only", "", "the kinds to include: feature, shared, data, security, bug, review, prep, story, chart, recording")
	pageCmd.AddCommand(pageShowCmd, pageFilesCmd)
	rootCmd.AddCommand(pageCmd)
}
