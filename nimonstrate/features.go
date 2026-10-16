package nimonstrate

import (
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

func featuresDir(global bool, pageURL string) (string, error) {
	if exploreOut != "" {
		return exploreOut, nil
	}
	root := ProjectRoot()
	if !global && root != "" {
		return filepath.Join(root, projectDirName, "features"), nil
	}
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	host := "local"
	if parsed, err := url.Parse(pageURL); err == nil && parsed.Host != "" {
		host = parsed.Host
	}
	return filepath.Join(home, "features", host), nil
}

func featureStores() []string {
	var dirs []string
	if root := ProjectRoot(); root != "" {
		dirs = append(dirs, filepath.Join(root, projectDirName, "features"))
	}
	if home, err := homeDir(); err == nil {
		entries, _ := os.ReadDir(filepath.Join(home, "features"))
		for _, entry := range entries {
			if entry.IsDir() {
				dirs = append(dirs, filepath.Join(home, "features", entry.Name()))
			}
		}
	}
	return dirs
}

type featureRow struct {
	Feature string `json:"feature"`
	Kind    string `json:"kind"`
	Route   string `json:"route"`
	Store   string `json:"store"`
	File    string `json:"file"`
}

func readStore(dir string) ([]featureRow, error) {
	var rows []featureRow
	pages, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	for _, page := range pages {
		if !page.IsDir() {
			continue
		}
		features, err := readFeatures(filepath.Join(dir, page.Name()), chart{})
		if err != nil {
			return nil, err
		}
		for _, f := range features {
			rows = append(rows, featureRow{Feature: f.Feature, Kind: f.Kind, Route: routeOf(f.File), Store: dir, File: f.File})
		}
	}
	return rows, nil
}

func routeOf(file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "route:") {
			return strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "route:")), "\"")
		}
		if line == "---" && !strings.HasPrefix(string(raw), "---\n"+line) {
			continue
		}
	}
	return ""
}

func matchRoute(wanted string, route string, file string) bool {
	if wanted == "" {
		return true
	}
	if parsed, err := url.Parse(wanted); err == nil && parsed.Scheme != "" {
		wanted = parsed.Path
	}
	wanted = strings.TrimRight(wanted, "/")
	if wanted == "" {
		wanted = "/"
	}
	return strings.TrimRight(route, "/") == wanted || (wanted == "/" && route == "/") || filepath.Base(filepath.Dir(file)) == routeSlug(wanted)
}

var (
	featuresRoute string
	featuresOut   string
)

var featuresCmd = &cobra.Command{
	Use:     "features",
	Short:   "The feature files explore wrote, in the project's " + projectDirName + "/features or under ~/" + projectDirName + "/features/<host>",
	GroupID: groupProject,
}

var featuresListCmd = &cobra.Command{
	Use:   "list [route|url]",
	Short: "Every feature on record, or those of one route",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		var rows []featureRow
		for _, dir := range featureStores() {
			found, err := readStore(dir)
			if err != nil {
				return err
			}
			for _, row := range found {
				if matchRoute(wanted, row.Route, row.File) {
					rows = append(rows, row)
				}
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].File < rows[j].File })
		return printValue(cmd.OutOrStdout(), rows)
	},
}

func bundle(wanted string) (string, int, error) {
	var out strings.Builder
	count := 0
	for _, dir := range featureStores() {
		rows, err := readStore(dir)
		if err != nil {
			return "", 0, err
		}
		for _, row := range rows {
			if !matchRoute(wanted, row.Route, row.File) {
				continue
			}
			raw, err := os.ReadFile(row.File)
			if err != nil {
				return "", 0, err
			}
			out.WriteString(string(raw))
			if !strings.HasSuffix(string(raw), "\n") {
				out.WriteString("\n")
			}
			out.WriteString("\n")
			count++
		}
	}
	return out.String(), count, nil
}

var featuresShowCmd = &cobra.Command{
	Use:   "show <route|url>",
	Short: "The feature files of one page, frontmatter, description and how to, printed in full",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		text, count, err := bundle(args[0])
		if err != nil {
			return err
		}
		if count == 0 {
			return refused("no features on record for " + args[0] + "; nimon explore page " + args[0] + " writes them")
		}
		cmd.Print(text)
		return nil
	},
}

var featuresExportCmd = &cobra.Command{
	Use:   "export [route|url]",
	Short: "Every feature file, or those of one route, as one markdown document, to stdout or --out",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		text, count, err := bundle(wanted)
		if err != nil {
			return err
		}
		if count == 0 {
			return refused("no features on record")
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
		cmd.Println("wrote " + featuresOut + ", " + strconv.Itoa(count) + " features")
		return nil
	},
}

func init() {
	featuresExportCmd.Flags().StringVar(&featuresOut, "out", "", "write the document here instead of stdout")
	featuresCmd.AddCommand(featuresListCmd, featuresShowCmd, featuresExportCmd)
	rootCmd.AddCommand(featuresCmd)
}
