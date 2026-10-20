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

type reportItem struct {
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Route    string `json:"route"`
	Severity string `json:"severity,omitempty"`
	File     string `json:"file"`
}

type snapshot struct {
	Taken time.Time       `json:"taken"`
	Keys  map[string]bool `json:"keys"`
}

func reportItems(host string) []reportItem {
	var items []reportItem
	kinds := map[string]string{"features": "feature", "bugs": "bug", "security": "finding", "data": "data"}
	for _, kindDir := range []string{"features", "bugs", "security", "data"} {
		for _, root := range hostRoots(host) {
			dir := filepath.Join(root, kindDir)
			rows, err := readStore(dir)
			if err != nil {
				continue
			}
			for _, row := range rows {
				head := frontmatter(row.File)
				title := head[kinds[kindDir]]
				if title == "" {
					title = head["region"]
				}
				if title == "" {
					title = strings.TrimSuffix(filepath.Base(row.File), ".md")
				}
				items = append(items, reportItem{Kind: kindDir, Title: title, Route: head["route"], Severity: head["severity"], File: row.File})
			}
		}
	}
	return items
}

func snapshotPath(host string) (string, error) {
	root, err := storeRoot(false)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, host, ".report-snapshot.json"), nil
}

func itemKey(item reportItem) string {
	return item.Kind + "|" + item.Route + "|" + item.Title
}

func rollup(items []reportItem, kind string) ([]string, [][2]string) {
	byTitle := map[string]map[string]bool{}
	for _, item := range items {
		if item.Kind != kind {
			continue
		}
		if byTitle[item.Title] == nil {
			byTitle[item.Title] = map[string]bool{}
		}
		byTitle[item.Title][item.Route] = true
	}
	routes := map[string]bool{}
	for _, item := range items {
		routes[item.Route] = true
	}
	total := len(routes)
	var siteWide []string
	var perPage [][2]string
	for title, on := range byTitle {
		if total > 2 && len(on) >= total-1 {
			siteWide = append(siteWide, title)
		} else {
			for route := range on {
				perPage = append(perPage, [2]string{title, route})
			}
		}
	}
	sort.Strings(siteWide)
	sort.Slice(perPage, func(i, j int) bool {
		if perPage[i][1] != perPage[j][1] {
			return perPage[i][1] < perPage[j][1]
		}
		return perPage[i][0] < perPage[j][0]
	})
	return siteWide, perPage
}

var reportCmd = &cobra.Command{
	Use:     "report [url]",
	Short:   "One document of everything on record for a host: features, data, prep, security and bugs, with findings that recur on every page rolled up, and what changed since the last report",
	GroupID: groupProject,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		pageURL := ""
		if len(args) == 1 {
			pageURL = args[0]
		} else {
			var status statusReply
			if err := call("status", nil, &status); err != nil {
				return err
			}
			pageURL = status.URL
		}
		host := hostSlug(pageURL)
		items := reportItems(host)
		if len(items) == 0 {
			return cli.Refused("nothing on record for "+host+"; nimon explore site, collect site, prep site or security site writes it", "")
		}

		routes := map[string]bool{}
		counts := map[string]int{}
		for _, item := range items {
			routes[item.Route] = true
			counts[item.Kind]++
		}

		var out strings.Builder
		out.WriteString("---\nreport: " + yamlString(host) + "\nhost: " + yamlString(host) + "\npages: " + strconv.Itoa(len(routes)) + "\ntaken: " + time.Now().Format(time.RFC3339) + "\n---\n\n# " + host + "\n\n")
		out.WriteString(strconv.Itoa(len(routes)) + " pages. " + strconv.Itoa(counts["features"]) + " features, " + strconv.Itoa(counts["data"]) + " data collections, " + strconv.Itoa(counts["security"]) + " security findings, " + strconv.Itoa(counts["bugs"]) + " bugs.\n")

		snapPath, _ := snapshotPath(host)
		var prior snapshot
		if raw, err := os.ReadFile(snapPath); err == nil {
			_ = json.Unmarshal(raw, &prior)
		}
		if prior.Keys != nil {
			now := map[string]bool{}
			for _, item := range items {
				now[itemKey(item)] = true
			}
			var added, removed []string
			for key := range now {
				if !prior.Keys[key] {
					added = append(added, key)
				}
			}
			for key := range prior.Keys {
				if !now[key] {
					removed = append(removed, key)
				}
			}
			sort.Strings(added)
			sort.Strings(removed)
			out.WriteString("\n## Changes since " + prior.Taken.Format("2006-01-02 15:04") + "\n\n")
			if len(added) == 0 && len(removed) == 0 {
				out.WriteString("Nothing changed.\n")
			}
			for _, key := range added {
				out.WriteString("- new: " + keyLabel(key) + "\n")
			}
			for _, key := range removed {
				out.WriteString("- gone: " + keyLabel(key) + "\n")
			}
		}

		titles := map[string]string{"features": "Features", "data": "Data", "security": "Security", "bugs": "Bugs"}
		for _, kind := range []string{"security", "bugs", "features", "data"} {
			siteWide, perPage := rollup(items, kind)
			if len(siteWide) == 0 && len(perPage) == 0 {
				continue
			}
			out.WriteString("\n## " + titles[kind] + "\n\n")
			if len(siteWide) > 0 {
				out.WriteString("On every page:\n")
				for _, title := range siteWide {
					out.WriteString("- " + title + "\n")
				}
				out.WriteString("\n")
			}
			lastRoute := ""
			for _, pair := range perPage {
				if pair[1] != lastRoute {
					out.WriteString("`" + pair[1] + "`:\n")
					lastRoute = pair[1]
				}
				out.WriteString("- " + pair[0] + "\n")
			}
		}

		for _, root := range hostRoots(host) {
			if raw, err := os.ReadFile(filepath.Join(root, "prep", "index.md")); err == nil {
				out.WriteString("\n## Prep\n\n" + strings.TrimSpace(string(raw)) + "\n")
				break
			}
		}

		root, err := storeRoot(false)
		if err != nil {
			return err
		}
		path := filepath.Join(root, host, "report.md")
		if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
			return err
		}
		keys := map[string]bool{}
		for _, item := range items {
			keys[itemKey(item)] = true
		}
		if raw, err := json.MarshalIndent(snapshot{Taken: time.Now(), Keys: keys}, "", "  "); err == nil {
			_ = os.WriteFile(snapPath, raw, 0o644)
		}
		cmd.Println(path)
		return nil
	},
}

func keyLabel(key string) string {
	parts := strings.SplitN(key, "|", 3)
	if len(parts) != 3 {
		return key
	}
	return parts[2] + " (" + strings.TrimSuffix(parts[0], "s") + " on `" + parts[1] + "`)"
}

func init() {
	rootCmd.AddCommand(reportCmd)
}
