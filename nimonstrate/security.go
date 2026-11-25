package nimonstrate

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type auditSignal struct {
	Check    string `json:"check"`
	Severity string `json:"severity"`
	Detail   string `json:"detail"`
	Where    string `json:"where"`
}

type finding struct {
	Finding  string `json:"finding"`
	Severity string `json:"severity"`
	Area     string `json:"area"`
	Route    string `json:"route"`
	URL      string `json:"url"`
	Where    string `json:"where"`
	Detail   string `json:"detail"`
	Verify   string `json:"verify"`
	File     string `json:"file"`
}

func (s *Session) audit() ([]auditSignal, error) {
	var out []auditSignal
	if err := s.overlayInto(&out, "audit"); err != nil {
		return nil, err
	}
	return out, nil
}

func severityOfSignal(check string) string {
	if strings.Contains(check, "object id") || strings.Contains(check, "privileged UI") || strings.Contains(check, "auth state") {
		return "medium"
	}
	if strings.Contains(check, "source maps") {
		return "low"
	}
	return "high"
}

func areaOf(check string) string {
	switch {
	case strings.Contains(check, "object id"), strings.Contains(check, "privileged UI"):
		return "access-control"
	case strings.Contains(check, "cookie"), strings.Contains(check, "header"):
		return "headers"
	case strings.Contains(check, "http"):
		return "transport"
	case strings.Contains(check, "source maps"):
		return "exposure"
	default:
		return "secrets"
	}
}

func verifyFor(check string) string {
	switch {
	case strings.Contains(check, "object id"):
		return "As a user who must not see this object, request it directly and confirm the server answers 403 or 404, not the object. The client holding the id is expected; the server refusing it is the control."
	case strings.Contains(check, "privileged UI"):
		return "Call the endpoint this control triggers as a user without the right, and confirm the server refuses it. Hiding in the browser is not a control."
	case strings.Contains(check, "cookie"):
		return "Set HttpOnly, Secure and SameSite on the auth cookie so a script cannot read it and it rides only over https."
	case strings.Contains(check, "JWT"), strings.Contains(check, "bearer"), strings.Contains(check, "API key"), strings.Contains(check, "secret"):
		return "Move the credential out of anything a script can read. A session belongs in an HttpOnly cookie, not in storage, a global or the DOM."
	default:
		return ""
	}
}

func headerFindings(pageURL string, route string) []finding {
	parsed, err := url.Parse(pageURL)
	if err != nil || parsed.Scheme == "" {
		return nil
	}
	client := &http.Client{Timeout: 8 * time.Second}
	response, err := client.Get(pageURL)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	h := response.Header
	var out []finding
	add := func(name, severity, detail, verify string) {
		out = append(out, finding{Finding: name, Severity: severity, Area: "headers", Route: route, URL: pageURL, Where: "response headers", Detail: detail, Verify: verify})
	}
	if h.Get("Content-Security-Policy") == "" {
		add("no Content-Security-Policy", "medium", "the response sets no CSP, so an injected script faces no allowlist", "add a Content-Security-Policy that names the script and connect origins the app needs")
	}
	if parsed.Scheme == "https" && h.Get("Strict-Transport-Security") == "" {
		add("no HSTS", "low", "no Strict-Transport-Security, so a first request can be downgraded to http", "add Strict-Transport-Security with a long max-age")
	}
	frame := h.Get("X-Frame-Options")
	csp := h.Get("Content-Security-Policy")
	if frame == "" && !strings.Contains(csp, "frame-ancestors") {
		add("page may be framed", "medium", "no X-Frame-Options and no frame-ancestors, so another site can frame it for clickjacking", "add X-Frame-Options DENY or a frame-ancestors directive")
	}
	if h.Get("X-Content-Type-Options") == "" {
		add("no X-Content-Type-Options", "low", "no nosniff, so the browser may guess a response's type", "add X-Content-Type-Options: nosniff")
	}
	for _, cookie := range response.Cookies() {
		flags := []string{}
		if !cookie.HttpOnly {
			flags = append(flags, "not HttpOnly")
		}
		if !cookie.Secure && parsed.Scheme == "https" {
			flags = append(flags, "not Secure")
		}
		if cookie.SameSite == http.SameSiteNoneMode || cookie.SameSite == http.SameSiteDefaultMode {
			flags = append(flags, "no SameSite")
		}
		if len(flags) > 0 && looksSessionCookie(cookie.Name) {
			add("cookie "+cookie.Name+" "+strings.Join(flags, ", "), "high", "the cookie "+cookie.Name+" is set "+strings.Join(flags, ", "), "set HttpOnly, Secure and SameSite on any cookie that carries a session")
		}
	}
	return out
}

func looksSessionCookie(name string) bool {
	lower := strings.ToLower(name)
	for _, mark := range []string{"session", "token", "auth", "jwt", "sid", "refresh", "access", "csrf"} {
		if strings.Contains(lower, mark) {
			return true
		}
	}
	return false
}

func (f finding) markdown(page chart) string {
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("finding: " + yamlString(f.Finding) + "\n")
	out.WriteString("severity: " + f.Severity + "\n")
	out.WriteString("area: " + f.Area + "\n")
	out.WriteString("host: " + yamlString(hostSlug(f.URL)) + "\n")
	out.WriteString("page: " + yamlString(page.Title) + "\n")
	out.WriteString("route: " + yamlString(f.Route) + "\n")
	out.WriteString("url: " + yamlString(f.URL) + "\n")
	out.WriteString("where: " + yamlString(f.Where) + "\n")
	out.WriteString("---\n\n# " + f.Finding + "\n\n")
	out.WriteString("Severity " + f.Severity + ", " + f.Area + ", at `" + f.Where + "` on " + page.Title + ".\n\n## What\n\n" + f.Detail + "\n")
	if f.Verify != "" {
		out.WriteString("\n## Verify and fix\n\n" + f.Verify + "\n")
	}
	return out.String()
}

func auditViaCall(c chart) []finding {
	var signals []auditSignal
	if err := call("audit", nil, &signals); err != nil {
		return nil
	}
	findings := []finding{}
	for _, sig := range signals {
		severity := sig.Severity
		if severity == "" {
			severity = severityOfSignal(sig.Check)
		}
		findings = append(findings, finding{Finding: sig.Check, Severity: severity, Area: areaOf(sig.Check), Route: c.Route, URL: c.URL, Where: sig.Where, Detail: sig.Detail, Verify: verifyFor(sig.Check)})
	}
	findings = append(findings, headerFindings(c.URL, c.Route)...)
	sort.SliceStable(findings, func(i, j int) bool { return rank[findings[i].Severity] < rank[findings[j].Severity] })
	return findings
}

func writeFindings(dir string, c chart, findings []finding) ([]finding, error) {
	pageDir := filepath.Join(dir, routeSlug(c.Route))
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return nil, err
	}
	for _, previous := range mdFiles(pageDir) {
		if frontmatter(previous)["finding"] != "" {
			if err := os.Remove(previous); err != nil {
				return nil, err
			}
		}
	}
	used := map[string]int{}
	for index := range findings {
		slug := slugify(findings[index].Finding)
		if len(slug) > 60 {
			slug = slug[:60]
		}
		used[slug]++
		if used[slug] > 1 {
			slug += "-" + strconv.Itoa(used[slug])
		}
		findings[index].File = filepath.Join(pageDir, slug+".md")
		if err := os.WriteFile(findings[index].File, []byte(findings[index].markdown(c)), 0o644); err != nil {
			return nil, err
		}
	}
	return findings, nil
}

var rank = map[string]int{"high": 0, "medium": 1, "low": 2}

func securityInto(cmd *cobra.Command, global bool, pages []chartOutput) (int, error) {
	total := 0
	for _, page := range pages {
		if err := call("go", navigateRequest{Target: page.Chart.URL}, nil); err != nil {
			return total, err
		}
		findings := auditViaCall(page.Chart)
		dir := securityOut
		if dir == "" {
			stored, err := storePath(global, page.Chart.URL, "security")
			if err != nil {
				return total, err
			}
			dir = stored
		}
		written, err := writeFindings(dir, page.Chart, findings)
		if err != nil {
			return total, err
		}
		total += len(written)
		highs := 0
		for _, f := range written {
			if f.Severity == "high" {
				highs++
			}
		}
		cmd.Println(filepath.Join(dir, routeSlug(page.Chart.Route)) + ": " + strconv.Itoa(len(written)) + " findings, " + strconv.Itoa(highs) + " high")
	}
	return total, nil
}

var (
	securityGlobal bool
	securityOut    string
	securityDepth  int
	securityMax    int
)

var securityCmd = &cobra.Command{
	Use:     "security",
	Short:   "Audit the frontend of your own app for exposed secrets, access-control risks, and missing headers, into <store>/<host>/security",
	GroupID: groupProject,
}

func runSecurity(cmd *cobra.Command, args []string, site bool) error {
	done, err := arrive(args)
	defer done()
	if err != nil {
		return err
	}
	defer instantFor(cmd)()
	chartDepth, chartMax = securityDepth, securityMax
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
	total, err := securityInto(cmd, securityGlobal, pages)
	if err != nil {
		return err
	}
	dir := securityOut
	if dir == "" {
		stored, err := currentStore(securityGlobal, "security")
		if err != nil {
			return err
		}
		dir = stored
	}
	cmd.Println(dir + "/index.md: " + strconv.Itoa(total) + " findings over " + strconv.Itoa(len(pages)) + " pages")
	return writeSecurityIndex(dir)
}

func writeSecurityIndex(dir string) error {
	rows, err := readStore(dir)
	if err != nil {
		return err
	}
	sort.Slice(rows, func(i, j int) bool {
		ri, rj := rank[frontmatter(rows[i].File)["severity"]], rank[frontmatter(rows[j].File)["severity"]]
		if ri != rj {
			return ri < rj
		}
		return rows[i].File < rows[j].File
	})
	var out strings.Builder
	out.WriteString("# Security findings\n\n")
	for index, row := range rows {
		head := frontmatter(row.File)
		rel, _ := filepath.Rel(dir, row.File)
		out.WriteString(strconv.Itoa(index+1) + ". [" + head["severity"] + "] " + head["finding"] + " `" + head["route"] + "` ([" + filepath.Base(row.File) + "](" + rel + "))\n")
	}
	return os.WriteFile(filepath.Join(dir, "index.md"), []byte(out.String()), 0o644)
}

var securityPageCmd = &cobra.Command{
	Use:   "page [route|url]",
	Short: "Audit one page",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runSecurity(cmd, args, false)
	},
}

var securitySiteCmd = &cobra.Command{
	Use:   "site [route|url]",
	Short: "Audit the page and every page its links and tab bars lead to",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runSecurity(cmd, args, true)
	},
}

var securityListCmd = &cobra.Command{
	Use:   "list [route|url]",
	Short: "Every finding on record, or those of one route, severity first",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		type row struct {
			Severity string `json:"severity"`
			Finding  string `json:"finding"`
			Area     string `json:"area"`
			Route    string `json:"route"`
			File     string `json:"file"`
		}
		var rows []row
		for _, dir := range storeKinds("security") {
			found, err := readStore(dir)
			if err != nil {
				return err
			}
			for _, entry := range found {
				head := frontmatter(entry.File)
				if matchRoute(wanted, head["route"], entry.File) {
					rows = append(rows, row{Severity: head["severity"], Finding: head["finding"], Area: head["area"], Route: head["route"], File: entry.File})
				}
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			if rank[rows[i].Severity] != rank[rows[j].Severity] {
				return rank[rows[i].Severity] < rank[rows[j].Severity]
			}
			return rows[i].File < rows[j].File
		})
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var securityShowCmd = &cobra.Command{
	Use:   "show <route|url>",
	Short: "The findings of one page in full",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		text, count, err := bundle(storeKinds("security"), args[0])
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no findings on record for "+args[0]+"; nimon security page "+args[0]+" writes them", "")
		}
		cmd.Print(text)
		return nil
	},
}

var securityExportCmd = &cobra.Command{
	Use:   "export [route|url]",
	Short: "Every finding, or those of one route, as one markdown document, to stdout or --out",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		text, count, err := bundle(storeKinds("security"), wanted)
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no findings on record", "")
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
		cmd.Println("wrote " + featuresOut + ", " + strconv.Itoa(count) + " findings")
		return nil
	},
}

func init() {
	ops["audit"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.audit()
	}
	securitySiteCmd.Flags().IntVar(&securityDepth, "depth", 0, "how many links deep the walk goes, 0 is as far as it goes")
	securitySiteCmd.Flags().IntVar(&securityMax, "max", 200, "the most pages the walk visits")
	for _, sub := range []*cobra.Command{securityPageCmd, securitySiteCmd} {
		sub.Flags().BoolVar(&securityGlobal, "global", false, "write under ~/"+projectDirName+"/<host> even inside a project")
		sub.Flags().StringVar(&securityOut, "out", "", "the folder for the finding files, default <store>/<host>/security")
	}
	securityExportCmd.Flags().StringVar(&featuresOut, "out", "", "write the document here instead of stdout")
	securityCmd.AddCommand(securityPageCmd, securitySiteCmd, securityListCmd, securityShowCmd, securityExportCmd)
	rootCmd.AddCommand(securityCmd)
}
