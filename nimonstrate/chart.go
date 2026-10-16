package nimonstrate

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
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
	Role string `json:"role"`
	Name string `json:"name"`
	Tag  string `json:"tag"`
	Href string `json:"href"`
}

type chartRegion struct {
	Role     string         `json:"role"`
	Name     string         `json:"name"`
	Headings []string       `json:"headings"`
	Controls []chartControl `json:"controls"`
	Forms    []chartForm    `json:"forms"`
	Words    int            `json:"words"`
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
	Design chartDesign    `json:"design"`
	Counts map[string]int `json:"counts"`
	Route  string         `json:"route"`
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
	chartCrawl    bool
	chartDepth    int
	chartMax      int
	chartOut      string
	chartDescribe bool
)

var chartCmd = &cobra.Command{
	Use:     "chart [route|url]",
	Short:   "Traverse a page and write its functionality, features and design as text; --crawl follows internal links",
	GroupID: groupProject,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		start := ""
		if len(args) == 1 {
			start = args[0]
		}
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			if _, err := runOwn("open"); err != nil {
				return err
			}
		}
		if start != "" {
			if err := call("go", navigateRequest{Target: start}, nil); err != nil {
				return err
			}
		}
		first, err := chartNow(cmd)
		if err != nil {
			return err
		}
		charts := []chartOutput{first}
		if chartCrawl {
			more, err := crawl(cmd, first)
			if err != nil {
				return err
			}
			charts = append(charts, more...)
		}
		if jsonFlag {
			return printValue(cmd.OutOrStdout(), charts)
		}
		if chartOut == "" && !chartCrawl {
			cmd.Print(charts[0].Markdown)
			return nil
		}
		dir := chartOut
		if dir == "" {
			dir = filepath.Join(workDir(), projectDirName, "chart")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		var index strings.Builder
		index.WriteString("# Site chart\n\n")
		for number, entry := range charts {
			name := slugify(entry.Chart.Route)
			if name == "recording" {
				name = "home"
			}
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

func chartNow(cmd *cobra.Command) (chartOutput, error) {
	var result chart
	if err := call("chart", nil, &result); err != nil {
		return chartOutput{}, err
	}
	markdown := result.markdown()
	if chartDescribe {
		prose, err := describeChart(cmd, result, markdown)
		if err != nil {
			return chartOutput{}, err
		}
		markdown += "\n" + prose
	}
	return chartOutput{Chart: result, Markdown: markdown}, nil
}

func crawl(cmd *cobra.Command, first chartOutput) ([]chartOutput, error) {
	type pending struct {
		route string
		depth int
	}
	seen := map[string]bool{first.Chart.Route: true}
	origin := ""
	if parsed, err := url.Parse(first.Chart.URL); err == nil {
		origin = parsed.Scheme + "://" + parsed.Host
	}
	var queue []pending
	enqueue := func(c chart, depth int) {
		for _, link := range c.Links {
			if !link.Internal || seen[link.Href] || strings.Contains(link.Href, "logout") {
				continue
			}
			seen[link.Href] = true
			queue = append(queue, pending{route: link.Href, depth: depth})
		}
	}
	enqueue(first.Chart, 1)
	var out []chartOutput
	for len(queue) > 0 && len(out)+1 < chartMax {
		next := queue[0]
		queue = queue[1:]
		if next.depth > chartDepth {
			continue
		}
		if err := call("go", navigateRequest{Target: origin + next.route}, nil); err != nil {
			cmd.PrintErrln(warn("skip " + next.route + ": " + err.Error()))
			continue
		}
		entry, err := chartNow(cmd)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
		enqueue(entry.Chart, next.depth+1)
	}
	return out, nil
}

const describeSystem = `You read a structural chart of one web page, produced by walking its DOM, plus a screenshot. Write two short sections in markdown for a product and design reader.

## Features
What a person can do on this page, as numbered points, each one a capability in plain words, from the regions, forms, controls and links. Name the controls as they are labelled. No speculation beyond what the chart and screenshot show.

## Design
How the page looks and is laid out, as numbered points: layout and hierarchy, typography, colour and theme, spacing and components, and anything inconsistent or unclear a designer would want to fix. Cite the measured values from the chart where they matter.

Be concrete and terse. No preamble.`

func describeChart(cmd *cobra.Command, c chart, markdown string) (string, error) {
	var reply map[string]string
	if err := call("shot", shotRequest{Clean: true}, &reply); err != nil {
		return "", err
	}
	raw, err := os.ReadFile(reply["path"])
	if err != nil {
		return "", err
	}
	client := anthropic.NewClient()
	response, err := client.Messages.New(cmd.Context(), anthropic.MessageNewParams{
		Model:        Setting("NIMONSTRATE_AI_MODEL"),
		MaxTokens:    4096,
		System:       []anthropic.TextBlockParam{{Text: describeSystem, CacheControl: anthropic.NewCacheControlEphemeralParam()}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortMedium},
		Messages: []anthropic.MessageParam{anthropic.NewUserMessage(
			anthropic.NewImageBlockBase64("image/png", base64.StdEncoding.EncodeToString(raw)),
			anthropic.NewTextBlock(markdown),
		)},
	})
	if err != nil {
		return "", &codedError{code: exitFailure, message: "the model call failed", cause: err}
	}
	if response.StopReason == anthropic.StopReasonRefusal {
		return "", refused("the model declined: " + response.StopDetails.Explanation)
	}
	var out strings.Builder
	for _, block := range response.Content {
		if text, ok := block.AsAny().(anthropic.TextBlock); ok {
			out.WriteString(text.Text)
		}
	}
	return strings.TrimSpace(out.String()) + "\n", nil
}

func init() {
	ops["chart"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.chart()
	}
	chartCmd.Flags().BoolVar(&chartCrawl, "crawl", false, "follow internal links from the page")
	chartCmd.Flags().IntVar(&chartDepth, "depth", 2, "how many links deep --crawl goes")
	chartCmd.Flags().IntVar(&chartMax, "max", 30, "the most pages --crawl visits")
	chartCmd.Flags().StringVar(&chartOut, "out", "", "write one markdown file per page here, default "+projectDirName+"/chart when crawling")
	chartCmd.Flags().BoolVar(&chartDescribe, "describe", false, "add Features and Design prose written by NIMONSTRATE_AI_MODEL from the chart and a screenshot")
	rootCmd.AddCommand(chartCmd)
}
