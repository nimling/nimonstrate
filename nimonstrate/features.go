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

func featuresDir(global bool, pageURL string) (string, error) {
	if exploreOut != "" {
		return exploreOut, nil
	}
	return storePath(global, pageURL, "features")
}

func featureStores() []string {
	return storeKinds("features")
}

func bugStores() []string {
	return storeKinds("bugs")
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
		files, err := os.ReadDir(filepath.Join(dir, page.Name()))
		if err != nil {
			return nil, err
		}
		for _, entry := range files {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") || strings.HasSuffix(entry.Name(), ".design.md") || entry.Name() == "index.md" {
				continue
			}
			file := filepath.Join(dir, page.Name(), entry.Name())
			head := frontmatter(file)
			title := head["feature"]
			if title == "" {
				title = head["bug"]
			}
			if title == "" {
				title = head["network"]
			}
			if title == "" {
				title = strings.TrimSuffix(entry.Name(), ".md")
			}
			kind := head["kind"]
			if head["severity"] != "" {
				kind = head["severity"] + " " + kind
			}
			rows = append(rows, featureRow{Feature: title, Kind: kind, Route: head["route"], Store: dir, File: file})
		}
	}
	return rows, nil
}

func frontmatter(file string) map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile(file)
	if err != nil || !strings.HasPrefix(string(raw), "---\n") {
		return out
	}
	body := string(raw)[4:]
	end := strings.Index(body, "\n---")
	if end < 0 {
		return out
	}
	for _, line := range strings.Split(body[:end], "\n") {
		key, value, found := strings.Cut(line, ":")
		if found && !strings.HasPrefix(line, " ") {
			out[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "\"")
		}
	}
	return out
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

func bundle(stores []string, wanted string) (string, int, error) {
	var out strings.Builder
	count := 0
	for _, dir := range stores {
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
		text, count, err := bundle(featureStores(), args[0])
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no features on record for "+args[0]+"; nimon explore page "+args[0]+" writes them", "")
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
		text, count, err := bundle(featureStores(), wanted)
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no features on record", "")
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

var bugsCmd = &cobra.Command{
	Use:     "bugs",
	Short:   "The bug files review wrote, under <store>/<host>/bugs",
	GroupID: groupProject,
}

var bugsListCmd = &cobra.Command{
	Use:   "list [route|url]",
	Short: "Every bug on record, or those of one route, severity first",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		var rows []featureRow
		for _, dir := range bugStores() {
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
		rank := map[string]int{"high": 0, "medium": 1, "low": 2}
		sort.Slice(rows, func(i, j int) bool {
			ri, rj := rank[strings.Fields(rows[i].Kind + " x")[0]], rank[strings.Fields(rows[j].Kind + " x")[0]]
			if ri != rj {
				return ri < rj
			}
			return rows[i].File < rows[j].File
		})
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var bugsShowCmd = &cobra.Command{
	Use:   "show <route|url>",
	Short: "The bug files of one page in full",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		text, count, err := bundle(bugStores(), args[0])
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no bugs on record for "+args[0]+"; nimon review page "+args[0]+" writes them", "")
		}
		cmd.Print(text)
		return nil
	},
}

var bugsExportCmd = &cobra.Command{
	Use:   "export [route|url]",
	Short: "Every bug file, or those of one route, as one markdown document, to stdout or --out",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		text, count, err := bundle(bugStores(), wanted)
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no bugs on record", "")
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
		cmd.Println("wrote " + featuresOut + ", " + strconv.Itoa(count) + " bugs")
		return nil
	},
}

func init() {
	bugsExportCmd.Flags().StringVar(&featuresOut, "out", "", "write the document here instead of stdout")
	bugsCmd.AddCommand(bugsListCmd, bugsShowCmd, bugsExportCmd)
	rootCmd.AddCommand(bugsCmd)
}
