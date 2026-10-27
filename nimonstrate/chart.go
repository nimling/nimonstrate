package nimonstrate

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type chartField struct {
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options"`
}

type chartForm struct {
	Name   string       `json:"name"`
	Fields []chartField `json:"fields"`
	Submit string       `json:"submit"`
}

type chartControl struct {
	Role     string   `json:"role"`
	Name     string   `json:"name"`
	Tag      string   `json:"tag"`
	Href     string   `json:"href"`
	Selector string   `json:"selector"`
	Classes  []string `json:"classes"`
}

type chartRegion struct {
	Role      string         `json:"role"`
	Name      string         `json:"name"`
	Headings  []string       `json:"headings"`
	Controls  []chartControl `json:"controls"`
	Forms     []chartForm    `json:"forms"`
	Words     int            `json:"words"`
	Signature string         `json:"signature"`
	Selector  string         `json:"selector"`
}

type chartLink struct {
	Text     string `json:"text"`
	Href     string `json:"href"`
	Internal bool   `json:"internal"`
}

type chartDesign struct {
	Theme       string   `json:"theme"`
	Fonts       []string `json:"fonts"`
	Sizes       []string `json:"sizes"`
	Text        []string `json:"text"`
	Backgrounds []string `json:"backgrounds"`
	Accents     []string `json:"accents"`
	Radii       []string `json:"radii"`
	Shadows     bool     `json:"shadows"`
	Viewport    struct {
		W int `json:"w"`
		H int `json:"h"`
	} `json:"viewport"`
	Page struct {
		W int `json:"w"`
		H int `json:"h"`
	} `json:"page"`
	Columns []string `json:"columns"`
}

type chart struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Lang        string `json:"lang"`
	Description string `json:"description"`
	Headings    []struct {
		Level int    `json:"level"`
		Text  string `json:"text"`
	} `json:"headings"`
	Regions []chartRegion `json:"regions"`
	Links   []chartLink   `json:"links"`
	Images  []struct {
		Alt   string `json:"alt"`
		Named bool   `json:"named"`
	} `json:"images"`
	Design      chartDesign               `json:"design"`
	Counts      map[string]int            `json:"counts"`
	Route       string                    `json:"route"`
	Fingerprint string                    `json:"fingerprint"`
	Census      map[string]map[string]int `json:"census"`
}

func (s *Session) chart() (chart, error) {
	var result chart
	if err := s.overlayInto(&result, "chart"); err != nil {
		return chart{}, err
	}
	if parsed, err := url.Parse(result.URL); err == nil {
		result.Route = parsed.Path
		if parsed.RawQuery != "" {
			result.Route += "?" + parsed.RawQuery
		}
	}
	return result, nil
}

func (c chart) markdown() string {
	var out strings.Builder
	out.WriteString("---\nkind: chart\nhost: " + yamlString(hostSlug(c.URL)) + "\npage: " + yamlString(c.Title) + "\nroute: " + yamlString(c.Route) + "\nurl: " + yamlString(c.URL) + "\n---\n\n")
	out.WriteString("# " + c.Title + "\n\n")
	out.WriteString("`" + c.Route + "`")
	if c.Lang != "" {
		out.WriteString(", lang " + c.Lang)
	}
	out.WriteString("\n")
	if c.Description != "" {
		out.WriteString("\n" + c.Description + "\n")
	}
	out.WriteString("\n## Functionality\n\n")
	for index, region := range c.Regions {
		title := region.Role
		if region.Name != "" {
			title += " " + strconv.Quote(region.Name)
		}
		out.WriteString(strconv.Itoa(index+1) + ". **" + title + "**")
		if len(region.Headings) > 0 {
			out.WriteString(": " + strings.Join(region.Headings, " / "))
		}
		out.WriteString("\n")
		for _, form := range region.Forms {
			line := "   Form"
			if form.Name != "" {
				line += " " + strconv.Quote(form.Name)
			}
			var fields []string
			for _, field := range form.Fields {
				text := field.Label
				if text == "" {
					text = "(unlabelled)"
				}
				text += " " + field.Type
				if field.Required {
					text += " required"
				}
				if len(field.Options) > 0 {
					text += " [" + strings.Join(field.Options, ", ") + "]"
				}
				fields = append(fields, text)
			}
			line += ": " + strings.Join(fields, "; ")
			if form.Submit != "" {
				line += " → " + form.Submit
			}
			out.WriteString(line + "\n")
		}
		var controls []string
		for _, control := range region.Controls {
			if control.Tag == "input" || control.Tag == "select" || control.Tag == "textarea" {
				continue
			}
			text := control.Role + " " + strconv.Quote(control.Name)
			if control.Href != "" {
				text += " → " + control.Href
			}
			controls = append(controls, text)
		}
		if len(controls) > 0 {
			out.WriteString("   Controls: " + strings.Join(controls, ", ") + "\n")
		}
		if region.Words > 0 {
			out.WriteString("   " + strconv.Itoa(region.Words) + " words of text\n")
		}
	}
	out.WriteString("\n## Outline\n\n")
	for _, heading := range c.Headings {
		out.WriteString(strings.Repeat("  ", heading.Level-1) + "- h" + strconv.Itoa(heading.Level) + " " + heading.Text + "\n")
	}
	var internal, external []string
	for _, link := range c.Links {
		if link.Internal {
			internal = append(internal, link.Href+" ("+link.Text+")")
		} else {
			external = append(external, link.Href+" ("+link.Text+")")
		}
	}
	out.WriteString("\n## Links\n\n")
	if len(internal) > 0 {
		out.WriteString("Internal: " + strings.Join(internal, ", ") + "\n")
	}
	if len(external) > 0 {
		out.WriteString("External: " + strings.Join(external, ", ") + "\n")
	}
	unnamed := 0
	for _, image := range c.Images {
		if !image.Named {
			unnamed++
		}
	}
	out.WriteString("\n## Design\n\n")
	d := c.Design
	out.WriteString("1. Theme " + d.Theme + ", viewport " + strconv.Itoa(d.Viewport.W) + "x" + strconv.Itoa(d.Viewport.H) + ", page " + strconv.Itoa(d.Page.W) + "x" + strconv.Itoa(d.Page.H) + "\n")
	out.WriteString("2. Fonts: " + strings.Join(d.Fonts, ", ") + "\n")
	out.WriteString("3. Type sizes and weights: " + strings.Join(d.Sizes, ", ") + "\n")
	out.WriteString("4. Text colours: " + strings.Join(d.Text, ", ") + "\n")
	out.WriteString("5. Backgrounds: " + strings.Join(d.Backgrounds, ", ") + "\n")
	out.WriteString("6. Accents on buttons and links: " + strings.Join(d.Accents, ", ") + "\n")
	out.WriteString("7. Radii: " + strings.Join(d.Radii, ", ") + "; shadows " + strconv.FormatBool(d.Shadows) + "\n")
	if len(d.Columns) > 0 {
		out.WriteString("8. Top level layout: " + strings.Join(d.Columns, "; ") + "\n")
	}
	out.WriteString("\n## Counts\n\n")
	keys := []string{"regions", "headings", "links", "buttons", "fields", "images"}
	var parts []string
	for _, key := range keys {
		parts = append(parts, key+" "+strconv.Itoa(c.Counts[key]))
	}
	out.WriteString(strings.Join(parts, ", "))
	if unnamed > 0 {
		out.WriteString(", " + strconv.Itoa(unnamed) + " images without alt text")
	}
	out.WriteString("\n")
	return out.String()
}

var (
	chartDepth int
	chartMax   int
	chartOut   string
)

var chartCmd = &cobra.Command{
	Use:     "chart",
	Short:   "A page or a site as text: regions, forms, controls, links and the measured design",
	GroupID: groupProject,
}

func arrive(args []string) (func(), error) {
	done := func() {}
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		open := []string{"open", "--owner", strconv.Itoa(os.Getpid())}
		if _, set := os.LookupEnv("NIMON_BROWSER_SCALE"); !set && SettingBool("NIMON_HEADLESS") && !reviewGif {
			open = append(open, "--scale", "1")
		}
		if _, err := runOwn(open...); err != nil {
			return done, err
		}
		done = func() { _, _ = runOwn("close") }
	}
	if len(args) == 1 {
		return done, call("go", navigateRequest{Target: args[0]}, nil)
	}
	return done, nil
}

func reopen(entry sessionEntry) error {
	if entry.Attached || entry.Profile == "" {
		return cli.Refused("the browser session "+entry.Session+" was lost and is not one nimon can relaunch; attach again", "")
	}
	args := []string{"open", "--session", entry.Session, "--profile", entry.Profile, "--viewport", strconv.Itoa(entry.Width) + "x" + strconv.Itoa(entry.Height), "--scale", strconv.FormatFloat(entry.Scale, 'f', -1, 64), "--headless=" + strconv.FormatBool(entry.Headless)}
	if entry.Idle != "" {
		args = append(args, "--idle", entry.Idle)
	}
	if entry.Owner != 0 && alive(entry.Owner) {
		args = append(args, "--owner", strconv.Itoa(entry.Owner))
	}
	if text, err := runOwn(args...); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "the browser session " + entry.Session + " was lost and could not be reopened: " + text}
	}
	return nil
}

func visit(cmd *cobra.Command, main sessionEntry, target string) (chartOutput, bool, error) {
	for attempt := 0; ; attempt++ {
		err := call("go", navigateRequest{Target: target}, nil)
		if err == nil {
			entry, chartErr := chartNow(cmd, false)
			if chartErr == nil {
				if err := signedOut(target, entry.Chart); err != nil {
					return chartOutput{}, false, err
				}
				return entry, true, nil
			}
			err = chartErr
		}
		if call("status", nil, nil) == nil {
			cmd.PrintErrln(style.Warn("skip " + target + ": " + err.Error()))
			return chartOutput{}, false, nil
		}
		if attempt > 0 || main.Session == "" {
			return chartOutput{}, false, &cli.Error{Code: cli.ExitFailure, Message: "the browser session was lost at " + target + ": " + err.Error()}
		}
		cmd.PrintErrln(style.Warn("the browser session was lost at " + target + ", reopening it on profile " + main.Profile))
		if err := reopen(main); err != nil {
			return chartOutput{}, false, err
		}
		_ = call("mode", modeRequest{Mode: modeRead}, nil)
		if !natural {
			_ = call("pace", paceRequest{Instant: "on"}, nil)
		}
	}
}

var chartPageCmd = &cobra.Command{
	Use:         "page [route|url]",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The open page, or the route given, as text",
	Args:        cobra.MaximumNArgs(1),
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
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), entry)
		}
		cmd.Print(entry.Markdown)
		return nil
	},
}

var chartDescribeCmd = &cobra.Command{
	Use:   "describe [route|url]",
	Short: "The page as text, then Features and Design prose written by the claude cli from the chart and a screenshot",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		done, err := arrive(args)
		defer done()
		if err != nil {
			return err
		}
		entry, err := chartNow(cmd, true)
		if err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), entry)
		}
		cmd.Print(entry.Markdown)
		return nil
	},
}

var chartSiteCmd = &cobra.Command{
	Use:   "site [route|url]",
	Short: "Follow internal links from the page and write one file per page plus index.md under " + projectDirName + "/chart",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		done, err := arrive(args)
		defer done()
		if err != nil {
			return err
		}
		defer instantFor(cmd)()
		first, err := chartNow(cmd, false)
		if err != nil {
			return err
		}
		more, err := crawl(cmd, first)
		if err != nil {
			return err
		}
		charts := append([]chartOutput{first}, more...)
		model, modelPath, err := loadSite(false, first.Chart.URL)
		if err != nil {
			return err
		}
		for _, entry := range charts {
			model.learn(entry.Chart)
		}
		if err := model.save(modelPath); err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), charts)
		}
		dir := chartOut
		if dir == "" {
			store, err := currentStore(false, "chart")
			if err != nil {
				return err
			}
			dir = store
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		var index strings.Builder
		index.WriteString("# Site chart\n\n")
		for number, entry := range charts {
			name := routeSlug(entry.Chart.Route)
			file := filepath.Join(dir, name+".md")
			if err := os.WriteFile(file, []byte(entry.Markdown), 0o644); err != nil {
				return err
			}
			index.WriteString(strconv.Itoa(number+1) + ". [" + entry.Chart.Title + "](" + filepath.Base(file) + ") `" + entry.Chart.Route + "`, " + strconv.Itoa(entry.Chart.Counts["buttons"]) + " buttons, " + strconv.Itoa(entry.Chart.Counts["fields"]) + " fields, " + strconv.Itoa(entry.Chart.Counts["links"]) + " links\n")
			cmd.Println(file)
		}
		indexPath := filepath.Join(dir, "index.md")
		if err := os.WriteFile(indexPath, []byte(index.String()), 0o644); err != nil {
			return err
		}
		cmd.Println(indexPath)
		return nil
	},
}

type chartOutput struct {
	Chart    chart  `json:"chart"`
	Markdown string `json:"markdown"`
}

func chartNow(cmd *cobra.Command, describe bool) (chartOutput, error) {
	var result chart
	if err := call("chart", nil, &result); err != nil {
		return chartOutput{}, err
	}
	markdown := result.markdown()
	if describe {
		prose, err := describeChart(cmd, result, markdown)
		if err != nil {
			return chartOutput{}, err
		}
		markdown += "\n" + prose
	}
	return chartOutput{Chart: result, Markdown: markdown}, nil
}

var skipLink = regexp.MustCompile(`(?i)(logout|log-out|signout|sign-out|/delete|/remove|/destroy|\.(pdf|zip|png|jpe?g|gif|svg|mp4|csv|xlsx?|docx?)(\?|$))`)

func crawl(cmd *cobra.Command, first chartOutput) ([]chartOutput, error) {
	main, _ := registered(sessionName())
	type pending struct {
		route string
		depth int
	}
	seen := map[string]bool{strings.TrimSuffix(first.Chart.Route, "/"): true, first.Chart.Route: true}
	origin := ""
	if parsed, err := url.Parse(first.Chart.URL); err == nil {
		origin = parsed.Scheme + "://" + parsed.Host
	}
	var queue []pending
	enqueue := func(c chart, depth int) {
		for _, link := range c.Links {
			href := strings.TrimSuffix(link.Href, "/")
			if href == "" {
				href = "/"
			}
			if !link.Internal || seen[href] || skipLink.MatchString(href) {
				continue
			}
			seen[href] = true
			link.Href = href
			queue = append(queue, pending{route: link.Href, depth: depth})
		}
	}
	enqueueButtons := func(depth int) {
		var found []routeFound
		if err := call("routes", nil, &found); err != nil {
			return
		}
		for _, route := range found {
			parsed, err := url.Parse(route.URL)
			if err != nil {
				continue
			}
			href := parsed.Path
			if parsed.RawQuery != "" {
				href += "?" + parsed.RawQuery
			}
			if seen[href] {
				continue
			}
			seen[href] = true
			queue = append(queue, pending{route: href, depth: depth})
			cmd.Println(style.Dim("found " + href + " behind the button " + strconv.Quote(route.Button)))
		}
	}
	enqueue(first.Chart, 1)
	enqueueButtons(1)
	var out []chartOutput
	for len(queue) > 0 && len(out)+1 < chartMax {
		next := queue[0]
		queue = queue[1:]
		if chartDepth > 0 && next.depth > chartDepth {
			continue
		}
		entry, ok, err := visit(cmd, main, origin+next.route)
		if err != nil {
			return out, err
		}
		if !ok {
			continue
		}
		out = append(out, entry)
		enqueue(entry.Chart, next.depth+1)
		enqueueButtons(next.depth + 1)
	}
	return out, nil
}

const describePrompt = `Read the screenshot at %s with the Read tool, then read the structural chart of the same page below, produced by walking its DOM. Write two short sections in markdown for a product and design reader, and nothing else.

## Features
What a person can do on this page, as numbered points, each one a capability in plain words, from the regions, forms, controls and links. Name the controls as they are labelled. No speculation beyond what the chart and screenshot show.

## Design
How the page looks and is laid out, as numbered points: layout and hierarchy, typography, colour and theme, spacing and components, and anything inconsistent or unclear a designer would want to fix. Cite the measured values from the chart where they matter.

Be concrete and terse. No preamble.

%s`

func describeChart(cmd *cobra.Command, c chart, markdown string) (string, error) {
	var reply map[string]string
	if err := call("shot", shotRequest{Clean: true}, &reply); err != nil {
		return "", err
	}
	prompt := strings.Replace(describePrompt, "%s", reply["path"], 1)
	prompt = strings.Replace(prompt, "%s", markdown, 1)
	text, err := runClaudePrint(cmd, prompt, []string{"Read"}, false)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(text) + "\n", nil
}

func init() {
	ops["chart"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.chart()
	}
	chartSiteCmd.Flags().IntVar(&chartDepth, "depth", 2, "how many links deep the walk goes")
	chartSiteCmd.Flags().IntVar(&chartMax, "max", 30, "the most pages the walk visits")
	chartSiteCmd.Flags().StringVar(&chartOut, "out", "", "the folder for the page files, default "+projectDirName+"/chart")
	chartCmd.AddCommand(chartPageCmd, chartSiteCmd, chartDescribeCmd)
	rootCmd.AddCommand(chartCmd)
}
