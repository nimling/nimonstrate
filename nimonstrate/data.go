package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type collection struct {
	Name      string              `json:"name"`
	Kind      string              `json:"kind"`
	Component string              `json:"component"`
	Selector  string              `json:"selector"`
	Region    string              `json:"region"`
	Fields    []string            `json:"fields"`
	Items     []map[string]string `json:"items"`
	File      string              `json:"file,omitempty"`
}

func (s *Session) collect() ([]collection, error) {
	var out []collection
	if err := s.overlayInto(&out, "collect"); err != nil {
		return nil, err
	}
	return out, nil
}

func cellEscape(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "|", "\\|"), "\n", " ")
}

func (c collection) markdown(page chart) string {
	var out strings.Builder
	title := orDefault(c.Name, c.Component)
	out.WriteString("---\n")
	out.WriteString("data: " + yamlString(title) + "\n")
	out.WriteString("kind: " + c.Kind + "\n")
	out.WriteString("host: " + yamlString(hostSlug(page.URL)) + "\n")
	out.WriteString("page: " + yamlString(page.Title) + "\n")
	out.WriteString("route: " + yamlString(page.Route) + "\n")
	out.WriteString("url: " + yamlString(page.URL) + "\n")
	out.WriteString("region: " + yamlString(c.Region) + "\n")
	out.WriteString("component: " + yamlString(c.Component) + "\n")
	out.WriteString("where: " + yamlString("css="+c.Selector) + "\n")
	out.WriteString("count: " + strconv.Itoa(len(c.Items)) + "\n")
	out.WriteString("fields:\n")
	for _, field := range c.Fields {
		out.WriteString("  - " + yamlString(field) + "\n")
	}
	out.WriteString("collected: " + time.Now().Format(time.RFC3339) + "\n")
	out.WriteString("---\n\n# " + title + "\n\n")
	out.WriteString(strconv.Itoa(len(c.Items)) + " items from the `" + c.Component + "` component in the " + c.Region + " region of " + page.Title + ". Item n is `" + c.Selector + " > :nth-child(n)` for a list.\n\n")
	out.WriteString("| # | " + strings.Join(func() []string {
		var escaped []string
		for _, field := range c.Fields {
			escaped = append(escaped, cellEscape(field))
		}
		return escaped
	}(), " | ") + " |\n")
	out.WriteString("|---|" + strings.Repeat("---|", len(c.Fields)) + "\n")
	for index, item := range c.Items {
		cells := []string{strconv.Itoa(index + 1)}
		for _, field := range c.Fields {
			cells = append(cells, cellEscape(item[field]))
		}
		out.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	return out.String()
}

func writeCollections(dir string, page chart, collections []collection) ([]collection, error) {
	pageDir := filepath.Join(dir, routeSlug(page.Route))
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return nil, err
	}
	for _, previous := range mdFiles(pageDir) {
		if frontmatter(previous)["data"] != "" {
			if err := os.Remove(previous); err != nil {
				return nil, err
			}
		}
	}
	used := map[string]int{}
	for index := range collections {
		slug := slugify(orDefault(collections[index].Name, collections[index].Component))
		if len(slug) > 60 {
			slug = slug[:60]
		}
		used[slug]++
		if used[slug] > 1 {
			slug += "-" + strconv.Itoa(used[slug])
		}
		collections[index].File = filepath.Join(pageDir, slug+".md")
		if err := os.WriteFile(collections[index].File, []byte(collections[index].markdown(page)), 0o644); err != nil {
			return nil, err
		}
	}
	return collections, nil
}

func collectInto(cmd *cobra.Command, global bool, pages []chartOutput) (int, error) {
	total := 0
	for _, page := range pages {
		if err := call("go", navigateRequest{Target: page.Chart.URL}, nil); err != nil {
			return total, err
		}
		var found []collection
		if err := call("collect", nil, &found); err != nil {
			return total, err
		}
		dir := collectOut
		if dir == "" {
			stored, err := storePath(global, page.Chart.URL, "data")
			if err != nil {
				return total, err
			}
			dir = stored
		}
		written, err := writeCollections(dir, page.Chart, found)
		if err != nil {
			return total, err
		}
		items := 0
		for _, c := range written {
			items += len(c.Items)
		}
		total += len(written)
		cmd.Println(filepath.Join(dir, routeSlug(page.Chart.Route)) + ": " + strconv.Itoa(len(written)) + " collections, " + strconv.Itoa(items) + " items")
	}
	return total, nil
}

var (
	collectGlobal bool
	collectOut    string
	collectDepth  int
	collectMax    int
)

var collectCmd = &cobra.Command{
	Use:     "collect",
	Short:   "Extract the data a page shows, tables, definition lists and repeated components, into <store>/<host>/data with where each came from",
	GroupID: groupProject,
}

func runCollect(cmd *cobra.Command, args []string, site bool) error {
	done, err := arrive(args)
	defer done()
	if err != nil {
		return err
	}
	defer instantFor(cmd)()
	chartDepth, chartMax = collectDepth, collectMax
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
	total, err := collectInto(cmd, collectGlobal, pages)
	if err != nil {
		return err
	}
	cmd.Println(strconv.Itoa(total) + " collections over " + strconv.Itoa(len(pages)) + " pages")
	return nil
}

var collectPageCmd = &cobra.Command{
	Use:   "page [route|url]",
	Short: "Collect the data of one page",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runCollect(cmd, args, false)
	},
}

var collectSiteCmd = &cobra.Command{
	Use:   "site [route|url]",
	Short: "Collect the data of the page and every page its links and tab bars lead to",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runCollect(cmd, args, true)
	},
}

var dataCmd = &cobra.Command{
	Use:     "data",
	Short:   "The collections collect and explore wrote, under <store>/<host>/data",
	GroupID: groupProject,
}

var dataListCmd = &cobra.Command{
	Use:   "list [route|url]",
	Short: "Every collection on record, or those of one route",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		type row struct {
			Data      string `json:"data"`
			Kind      string `json:"kind"`
			Count     string `json:"count"`
			Component string `json:"component"`
			Route     string `json:"route"`
			File      string `json:"file"`
		}
		var rows []row
		for _, dir := range storeKinds("data") {
			found, err := readStore(dir)
			if err != nil {
				return err
			}
			for _, entry := range found {
				if !matchRoute(wanted, entry.Route, entry.File) {
					continue
				}
				head := frontmatter(entry.File)
				rows = append(rows, row{Data: head["data"], Kind: head["kind"], Count: head["count"], Component: head["component"], Route: head["route"], File: entry.File})
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].File < rows[j].File })
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var dataShowCmd = &cobra.Command{
	Use:   "show <route|url>",
	Short: "The collections of one page in full",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		text, count, err := bundle(storeKinds("data"), args[0])
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no data on record for "+args[0]+"; nimon collect page "+args[0]+" writes it", "")
		}
		cmd.Print(text)
		return nil
	},
}

var dataExportCmd = &cobra.Command{
	Use:   "export [route|url]",
	Short: "Every collection, or those of one route, as one markdown document, to stdout or --out",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		text, count, err := bundle(storeKinds("data"), wanted)
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no data on record", "")
		}
		if featuresOut == "" {
			cmd.Print(text)
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(featuresOut), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(featuresOut, []byte(text), 0o644); err != nil {
			return err
		}
		cmd.Println("wrote " + featuresOut + ", " + strconv.Itoa(count) + " collections")
		return nil
	},
}

func init() {
	ops["collect"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.collect()
	}
	collectSiteCmd.Flags().IntVar(&collectDepth, "depth", 0, "how many links deep the walk goes, 0 is as far as it goes")
	collectSiteCmd.Flags().IntVar(&collectMax, "max", 200, "the most pages the walk visits")
	for _, sub := range []*cobra.Command{collectPageCmd, collectSiteCmd} {
		sub.Flags().BoolVar(&collectGlobal, "global", false, "write under ~/"+projectDirName+"/<host> even inside a project")
		sub.Flags().StringVar(&collectOut, "out", "", "the folder for the collection files, default <store>/<host>/data")
	}
	dataExportCmd.Flags().StringVar(&featuresOut, "out", "", "write the document here instead of stdout")
	collectCmd.AddCommand(collectPageCmd, collectSiteCmd)
	dataCmd.AddCommand(dataListCmd, dataShowCmd, dataExportCmd)
	rootCmd.AddCommand(collectCmd, dataCmd)
}
