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

const siteFileName = "site.json"

type sitePage struct {
	Title       string            `json:"title"`
	Fingerprint string            `json:"fingerprint"`
	Regions     map[string]string `json:"regions"`
	Seen        time.Time         `json:"seen"`
	Visits      int               `json:"visits"`
}

type siteRegion struct {
	Role     string   `json:"role"`
	Name     string   `json:"name,omitempty"`
	Selector string   `json:"selector"`
	Pages    []string `json:"pages"`
	Controls []string `json:"controls"`
}

type siteModel struct {
	Host      string                    `json:"host"`
	Pages     map[string]sitePage       `json:"pages"`
	Shared    map[string]siteRegion     `json:"shared"`
	Census    map[string]map[string]int `json:"census"`
	Selectors map[string]string         `json:"selectors"`
	Versions  []siteVersion             `json:"versions,omitempty"`
	Updated   time.Time                 `json:"updated"`
	dir       string
}

type pageChange struct {
	Route    string   `json:"route"`
	State    string   `json:"state"`
	Changed  []string `json:"changed,omitempty"`
	Shared   []string `json:"shared,omitempty"`
	Previous string   `json:"previous,omitempty"`
	Diff     []string `json:"diff,omitempty"`
}

func sitePathFor(global bool, pageURL string) (string, error) {
	root, err := storeRoot(global)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, hostSlug(pageURL))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, siteFileName), nil
}

func loadSite(global bool, pageURL string) (*siteModel, string, error) {
	path, err := sitePathFor(global, pageURL)
	if err != nil {
		return nil, "", err
	}
	model := &siteModel{Host: hostSlug(pageURL), Pages: map[string]sitePage{}, Shared: map[string]siteRegion{}, Census: map[string]map[string]int{}, Selectors: map[string]string{}}
	raw, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(raw, model)
	}
	model.dir = filepath.Dir(path)
	if model.Pages == nil {
		model.Pages = map[string]sitePage{}
	}
	if model.Shared == nil {
		model.Shared = map[string]siteRegion{}
	}
	if model.Census == nil {
		model.Census = map[string]map[string]int{}
	}
	if model.Selectors == nil {
		model.Selectors = map[string]string{}
	}
	return model, path, nil
}

func (m *siteModel) save(path string) error {
	m.Updated = time.Now()
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func regionKey(region chartRegion) string {
	return region.Role + ":" + region.Signature
}

func (m *siteModel) learn(c chart) pageChange {
	change := pageChange{Route: c.Route, State: "new"}
	previous, known := m.Pages[c.Route]
	regions := map[string]string{}
	for _, region := range c.Regions {
		key := regionKey(region)
		regions[region.Role+"|"+region.Name] = key
		entry, seen := m.Shared[key]
		if !seen {
			entry = siteRegion{Role: region.Role, Name: region.Name, Selector: region.Selector}
			for _, control := range region.Controls {
				entry.Controls = appendUnique(entry.Controls, control.Role+" "+strconv.Quote(control.Name))
			}
		}
		entry.Pages = appendUnique(entry.Pages, c.Route)
		m.Shared[key] = entry
		for _, control := range region.Controls {
			if control.Selector != "" && control.Name != "" {
				m.Selectors[control.Role+" "+control.Name] = control.Selector
			}
		}
	}
	for kind, classes := range c.Census {
		if m.Census[kind] == nil {
			m.Census[kind] = map[string]int{}
		}
		for class, count := range classes {
			m.Census[kind][class] += count
		}
	}
	if known {
		change.Previous = previous.Fingerprint
		if previous.Fingerprint == c.Fingerprint {
			change.State = "unchanged"
		} else {
			change.State = "changed"
			for label, key := range regions {
				if previous.Regions[label] != key {
					change.Changed = append(change.Changed, label)
				}
			}
			for label := range previous.Regions {
				if _, still := regions[label]; !still {
					change.Changed = append(change.Changed, label+" (gone)")
				}
			}
		}
	}
	for _, region := range c.Regions {
		if entry := m.Shared[regionKey(region)]; len(entry.Pages) > 1 {
			change.Shared = append(change.Shared, region.Role)
		}
	}
	sort.Strings(change.Changed)
	change.Diff = m.cache(c)
	m.Pages[c.Route] = sitePage{Title: c.Title, Fingerprint: c.Fingerprint, Regions: regions, Seen: time.Now(), Visits: previous.Visits + 1}
	return change
}

func (m *siteModel) isShared(region chartRegion) bool {
	entry, seen := m.Shared[regionKey(region)]
	return seen && len(entry.Pages) > 1 && (len(entry.Controls) > 0 || len(region.Forms) > 0)
}

func (m *siteModel) trim(c chart) chart {
	trimmed := c
	trimmed.Regions = nil
	for _, region := range c.Regions {
		if !m.isShared(region) {
			trimmed.Regions = append(trimmed.Regions, region)
		}
	}
	return trimmed
}

func (m *siteModel) summary() string {
	var out strings.Builder
	out.WriteString("# " + m.Host + "\n\n")
	out.WriteString(strconv.Itoa(len(m.Pages)) + " pages, updated " + m.Updated.Format(time.RFC3339) + "\n\n## Shared regions\n\n")
	type shared struct {
		key   string
		entry siteRegion
	}
	var list []shared
	for key, entry := range m.Shared {
		if len(entry.Pages) > 1 && len(entry.Controls) > 0 {
			list = append(list, shared{key, entry})
		}
	}
	sort.Slice(list, func(i, j int) bool { return len(list[i].entry.Pages) > len(list[j].entry.Pages) })
	for index, item := range list {
		title := item.entry.Role
		if item.entry.Name != "" {
			title += " " + strconv.Quote(item.entry.Name)
		}
		out.WriteString(strconv.Itoa(index+1) + ". " + title + " on " + strconv.Itoa(len(item.entry.Pages)) + " pages, selector `" + item.entry.Selector + "`, " + strconv.Itoa(len(item.entry.Controls)) + " controls\n")
	}
	out.WriteString("\n## Class patterns\n\n")
	for _, kind := range []string{"button", "field", "link", "item", "heading"} {
		classes := m.Census[kind]
		if len(classes) == 0 {
			continue
		}
		names := make([]string, 0, len(classes))
		for class := range classes {
			names = append(names, class)
		}
		sort.Slice(names, func(i, j int) bool { return classes[names[i]] > classes[names[j]] })
		if len(names) > 6 {
			names = names[:6]
		}
		var parts []string
		for _, class := range names {
			parts = append(parts, "."+class+" ×"+strconv.Itoa(classes[class]))
		}
		out.WriteString("- " + kind + ": " + strings.Join(parts, ", ") + "\n")
	}
	out.WriteString("\n## Pages\n\n")
	routes := make([]string, 0, len(m.Pages))
	for route := range m.Pages {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	for index, route := range routes {
		page := m.Pages[route]
		out.WriteString(strconv.Itoa(index+1) + ". `" + route + "` " + page.Title + ", seen " + strconv.Itoa(page.Visits) + "×, fingerprint " + page.Fingerprint + "\n")
	}
	if len(m.Versions) > 0 {
		out.WriteString("\n## Versions\n\n")
		for index, v := range m.Versions {
			out.WriteString(strconv.Itoa(index+1) + ". " + v.Version + " on `" + v.Route + "`, seen " + v.Seen.Format("2006-01-02") + ", fingerprint " + v.Fingerprint + "\n")
		}
	}
	out.WriteString("\n" + strconv.Itoa(len(m.Selectors)) + " selectors learned\n")
	return out.String()
}

var siteGlobal bool

var siteCmd = &cobra.Command{
	Use:     "site",
	Short:   "What nimon has learned about a host: page fingerprints, regions shared across pages, class patterns and stable selectors, in <store>/<host>/site.json",
	GroupID: groupProject,
}

var siteShowCmd = &cobra.Command{
	Use:   "show [url]",
	Short: "The model of the host the session is on, or of the url given",
	Args:  cobra.MaximumNArgs(1),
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
		model, _, err := loadSite(siteGlobal, pageURL)
		if err != nil {
			return err
		}
		if len(model.Pages) == 0 {
			return cli.Refused("nothing learned about "+hostSlug(pageURL)+" yet; nimon site learn, explore scan or chart site teach it", "")
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), model)
		}
		cmd.Print(model.summary())
		return nil
	},
}

var siteLearnCmd = &cobra.Command{
	Use:   "learn [route|url]",
	Short: "Walk the site mechanically and learn its pages, shared regions, class patterns and selectors, writing nothing else",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		done, err := arrive(args)
		defer done()
		if err != nil {
			return err
		}
		defer instantFor(cmd)()
		chartDepth, chartMax = exploreDepth, exploreMax
		first, err := chartNow(cmd, false)
		if err != nil {
			return err
		}
		more, err := crawl(cmd, first)
		if err != nil {
			return err
		}
		model, path, err := loadSite(siteGlobal, first.Chart.URL)
		if err != nil {
			return err
		}
		var changes []pageChange
		for _, page := range append([]chartOutput{first}, more...) {
			changes = append(changes, model.learn(page.Chart))
		}
		if err := model.save(path); err != nil {
			return err
		}
		if err := printValue(cmd.OutOrStdout(), changes); err != nil {
			return err
		}
		cmd.Println(path)
		return nil
	},
}

var siteDiffCmd = &cobra.Command{
	Use:   "diff [route|url]",
	Short: "What changed on the page since nimon last saw it, with no model: new, unchanged, or the regions that differ",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		done, err := arrive(args)
		defer done()
		if err != nil {
			return err
		}
		entry, err := chartNow(cmd, false)
		if err != nil {
			return err
		}
		model, path, err := loadSite(siteGlobal, entry.Chart.URL)
		if err != nil {
			return err
		}
		change := model.learn(entry.Chart)
		if err := model.save(path); err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), change)
		}
		cmd.Println(change.Route + ": " + change.State + orDefault(prefixed(", regions ", strings.Join(change.Changed, ", ")), ""))
		for _, line := range change.Diff {
			mark := style.Green
			if strings.HasPrefix(line, "- ") {
				mark = style.Red
			}
			cmd.Println(mark(line))
		}
		if len(change.Diff) == 0 && change.State != "new" {
			cmd.Println(style.Dim("no line differs from the cached chart"))
		}
		return nil
	},
}

var siteSelectorsCmd = &cobra.Command{
	Use:         "selectors [url]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The stable selector learned for every named control on the host",
	Args:        cobra.MaximumNArgs(1),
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
		model, _, err := loadSite(siteGlobal, pageURL)
		if err != nil {
			return err
		}
		type row struct {
			Control  string `json:"control"`
			Selector string `json:"selector"`
		}
		var rows []row
		for control, selector := range model.Selectors {
			rows = append(rows, row{control, selector})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Control < rows[j].Control })
		return printValue(cmd.OutOrStdout(), rows)
	},
}

func init() {
	siteLearnCmd.Flags().IntVar(&exploreDepth, "depth", 0, "how many links deep the walk goes, 0 is as far as it goes")
	siteLearnCmd.Flags().IntVar(&exploreMax, "max", 500, "the most pages the walk visits")
	for _, sub := range []*cobra.Command{siteShowCmd, siteLearnCmd, siteDiffCmd, siteSelectorsCmd} {
		sub.Flags().BoolVar(&siteGlobal, "global", false, "the model under ~/"+projectDirName+"/<host> even inside a project")
	}
	siteCmd.AddCommand(siteShowCmd, siteLearnCmd, siteDiffCmd, siteSelectorsCmd)
	rootCmd.AddCommand(siteCmd)
}

type siteVersion struct {
	Version     string    `json:"version"`
	Route       string    `json:"route"`
	Fingerprint string    `json:"fingerprint"`
	Seen        time.Time `json:"seen"`
}

func (m *siteModel) recordVersion(route string, version string, fingerprint string) {
	for _, known := range m.Versions {
		if known.Version == version && known.Route == route {
			return
		}
	}
	m.Versions = append(m.Versions, siteVersion{Version: version, Route: route, Fingerprint: fingerprint, Seen: time.Now()})
}

func (m *siteModel) cache(c chart) []string {
	if m.dir == "" {
		return nil
	}
	dir := filepath.Join(m.dir, "cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	markCache(dir)
	path := filepath.Join(dir, routeSlug(c.Route)+".md")
	now := c.markdown()
	old, err := os.ReadFile(path)
	_ = os.WriteFile(path, []byte(now), 0o644)
	if err != nil {
		return nil
	}
	return diffLines(strings.Split(strings.TrimRight(string(old), "\n"), "\n"), strings.Split(strings.TrimRight(now, "\n"), "\n"))
}

func diffLines(old []string, now []string) []string {
	n, m := len(old), len(now)
	table := make([][]int, n+1)
	for i := range table {
		table[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if old[i] == now[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else if table[i+1][j] >= table[i][j+1] {
				table[i][j] = table[i+1][j]
			} else {
				table[i][j] = table[i][j+1]
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case old[i] == now[j]:
			i++
			j++
		case table[i+1][j] >= table[i][j+1]:
			out = append(out, "- "+old[i])
			i++
		default:
			out = append(out, "+ "+now[j])
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, "- "+old[i])
	}
	for ; j < m; j++ {
		out = append(out, "+ "+now[j])
	}
	return out
}
