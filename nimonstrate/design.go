package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type designTokens struct {
	Found         bool              `json:"found"`
	Box           box               `json:"box"`
	Tag           string            `json:"tag"`
	Text          string            `json:"text"`
	Font          string            `json:"font"`
	Size          string            `json:"size"`
	Weight        string            `json:"weight"`
	LineHeight    string            `json:"lineHeight"`
	LetterSpacing string            `json:"letterSpacing"`
	Color         string            `json:"color"`
	Background    string            `json:"background"`
	BackgroundImg string            `json:"backgroundImage"`
	Border        string            `json:"border"`
	Radius        string            `json:"radius"`
	Shadow        string            `json:"shadow"`
	Padding       string            `json:"padding"`
	Margin        string            `json:"margin"`
	Gap           string            `json:"gap"`
	Display       string            `json:"display"`
	Flex          string            `json:"flex"`
	Width         string            `json:"width"`
	Height        string            `json:"height"`
	Opacity       string            `json:"opacity"`
	Cursor        string            `json:"cursor"`
	Transition    string            `json:"transition"`
	Tokens        map[string]string `json:"tokens"`
}

func (s *Session) styleAt(cx float64, cy float64) (designTokens, error) {
	var tokens designTokens
	if err := s.overlayInto(&tokens, "styleAt", cx, cy); err != nil {
		return designTokens{}, err
	}
	return tokens, nil
}

func (s *Session) shotClip(b box, file string) error {
	if b.W < 1 || b.H < 1 {
		return cli.Refused("the element has no size to capture", "")
	}
	clip := &page.Viewport{X: b.X, Y: b.Y, Width: b.W, Height: b.H, Scale: 1}
	raw, err := page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatPng).WithClip(clip).Do(s.executor())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0o644)
}

type elementDesign struct {
	Target string       `json:"target"`
	Tokens designTokens `json:"tokens"`
	Image  string       `json:"image,omitempty"`
}

func (t designTokens) markdown(target string) string {
	var out strings.Builder
	out.WriteString("Element `" + target + "`, a `" + t.Tag + "`")
	if t.Text != "" {
		out.WriteString(" reading " + strconv.Quote(t.Text))
	}
	out.WriteString(".\n\n")
	rows := [][2]string{
		{"font", t.Font}, {"size", t.Size}, {"weight", t.Weight}, {"line-height", t.LineHeight}, {"letter-spacing", t.LetterSpacing},
		{"color", t.Color}, {"background", t.Background}, {"background-image", t.BackgroundImg},
		{"border", t.Border}, {"radius", t.Radius}, {"shadow", t.Shadow},
		{"padding", t.Padding}, {"gap", t.Gap}, {"display", t.Display}, {"flex", t.Flex},
		{"size box", t.Width + " × " + t.Height}, {"opacity", t.Opacity}, {"cursor", t.Cursor}, {"transition", t.Transition},
	}
	out.WriteString("| property | value |\n|---|---|\n")
	for _, row := range rows {
		if strings.TrimSpace(row[1]) == "" || row[1] == " × " {
			continue
		}
		out.WriteString("| " + row[0] + " | " + cellEscape(row[1]) + " |\n")
	}
	if len(t.Tokens) > 0 {
		out.WriteString("\nResolved CSS variables:\n")
		keys := make([]string, 0, len(t.Tokens))
		for k := range t.Tokens {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out.WriteString("- " + k + ": " + t.Tokens[k] + "\n")
		}
	}
	return out.String()
}

func (s *Session) captureElement(target string, dir string, name string) (*elementDesign, error) {
	found, err := s.resolve(target)
	if err != nil {
		return nil, err
	}
	tokens, err := s.styleAt(found.CX, found.CY)
	if err != nil || !tokens.Found {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	image := filepath.Join(dir, name+".png")
	if err := s.shotClip(tokens.Box, image); err != nil {
		image = ""
	}
	sidecar := filepath.Join(dir, name+".design.md")
	if err := os.WriteFile(sidecar, []byte(tokens.markdown(target)+designImageLink(image)), 0o644); err != nil {
		return nil, err
	}
	return &elementDesign{Target: target, Tokens: tokens, Image: image}, nil
}

func designImageLink(image string) string {
	if image == "" {
		return ""
	}
	return "\n![element](" + filepath.Base(image) + ")\n"
}

func captureDesignFor(filePath string, target string) {
	if target == "" {
		return
	}
	var design elementDesign
	if err := call("design", map[string]string{"target": target}, &design); err != nil || !design.Tokens.Found {
		return
	}
	dir := filepath.Dir(filePath)
	name := strings.TrimSuffix(filepath.Base(filePath), ".md")
	image := filepath.Join(dir, name+".png")
	if design.Tokens.Box.W >= 1 && design.Tokens.Box.H >= 1 {
		_ = callShotClip(design.Tokens.Box, image)
	}
	sidecar := filepath.Join(dir, name+".design.md")
	link := ""
	if fileExists(image) {
		link = "\n![element](" + filepath.Base(image) + ")\n"
	}
	_ = os.WriteFile(sidecar, []byte(design.Tokens.markdown(target)+link), 0o644)
}

func callShotClip(b box, file string) error {
	return call("shotclip", map[string]any{"box": b, "file": file}, nil)
}

func (s *Session) shotTarget(request shotRequest) (map[string]string, error) {
	found, err := s.resolve(request.Target)
	if err != nil {
		return nil, err
	}
	b := found.Box
	if request.Pad > 0 {
		pad := float64(request.Pad)
		b = box{X: b.X - pad, Y: b.Y - pad, W: b.W + 2*pad, H: b.H + 2*pad}
		if b.X < 0 {
			b.X = 0
		}
		if b.Y < 0 {
			b.Y = 0
		}
	}
	file := request.File
	if file == "" {
		dir, err := s.store("shots")
		if err != nil {
			return nil, err
		}
		name := slugify(request.Target)
		if len(name) > 50 {
			name = name[:50]
		}
		file = filepath.Join(dir, name+"-"+time.Now().Format("150405")+".png")
	} else if !filepath.IsAbs(file) {
		file = filepath.Join(workDir(), file)
	}
	if request.Clean {
		_, _ = s.overlay("hide", true)
		defer func() { _, _ = s.overlay("hide", false) }()
	}
	if err := s.shotClip(b, file); err != nil {
		return nil, err
	}
	return map[string]string{"path": file, "box": ftoa(b.W) + "x" + ftoa(b.H)}, nil
}

var designCmd = &cobra.Command{
	Use:     "design [url]",
	Short:   "Read the live visual system of a host and write a DESIGN.md of its colours, type, shapes and components, so it can be recreated elsewhere",
	GroupID: groupProject,
}

var designElementCmd = &cobra.Command{
	Use:   "element <target>",
	Short: "Capture one element: a clipped image and its computed tokens, under " + projectDirName + "/<host>/design",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			return err
		}
		dir, err := storePath(false, status.URL, "design")
		if err != nil {
			return err
		}
		var design elementDesign
		if err := call("design", map[string]string{"target": args[0]}, &design); err != nil {
			return err
		}
		if !design.Tokens.Found {
			return cli.Refused("nothing resolved for "+args[0], "")
		}
		name := slugify(args[0])
		if len(name) > 50 {
			name = name[:50]
		}
		image := filepath.Join(dir, name+".png")
		_ = callShotClip(design.Tokens.Box, image)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		link := ""
		if fileExists(image) {
			link = "\n![element](" + filepath.Base(image) + ")\n"
		}
		sidecar := filepath.Join(dir, name+".design.md")
		if err := os.WriteFile(sidecar, []byte(design.Tokens.markdown(args[0])+link), 0o644); err != nil {
			return err
		}
		cmd.Println(sidecar)
		return printValue(cmd.OutOrStdout(), design.Tokens)
	},
}

var designSystemCmd = &cobra.Command{
	Use:   "system [url]",
	Short: "Write DESIGN.md for the host from its live styles, the token frontmatter and the sections impeccable reads",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		done, err := arrive(args)
		defer done()
		if err != nil {
			return err
		}
		c, err := chartNow(cmd, false)
		if err != nil {
			return err
		}
		root, err := storeRoot(false)
		if err != nil {
			return err
		}
		dir := filepath.Join(root, hostSlug(c.Chart.URL))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		doc := designSystem(c.Chart)
		path := filepath.Join(dir, "DESIGN.md")
		if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
			return err
		}
		cmd.Println(path)
		return nil
	},
}

func designSystem(c chart) string {
	d := c.Design
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("name: " + yamlString(c.Title) + "\n")
	out.WriteString("description: " + yamlString(hostSlug(c.URL)+", read from the live site") + "\n")
	out.WriteString("colors:\n")
	colorName := map[int]string{}
	for index, value := range d.Text {
		colorName[index] = "text-" + strconv.Itoa(index+1)
		out.WriteString("  " + colorName[index] + ": " + yamlString(stripCount(value)) + "\n")
	}
	for index, value := range d.Backgrounds {
		out.WriteString("  surface-" + strconv.Itoa(index+1) + ": " + yamlString(stripCount(value)) + "\n")
	}
	for index, value := range d.Accents {
		out.WriteString("  accent-" + strconv.Itoa(index+1) + ": " + yamlString(stripCount(value)) + "\n")
	}
	out.WriteString("typography:\n")
	if len(d.Sizes) > 0 {
		largest, smallest := extremeSizes(d.Sizes)
		out.WriteString("  display:\n    fontFamily: " + yamlString(firstFont(d.Fonts)) + "\n    fontSize: " + yamlString(sizeOnly(largest)) + "\n    fontWeight: " + yamlString(weightOnly(largest)) + "\n")
		out.WriteString("  body:\n    fontFamily: " + yamlString(firstFont(d.Fonts)) + "\n    fontSize: " + yamlString(sizeOnly(smallest)) + "\n")
	}
	if len(d.Radii) > 0 {
		out.WriteString("rounded:\n")
		for index, value := range d.Radii {
			out.WriteString("  r" + strconv.Itoa(index+1) + ": " + yamlString(stripCount(value)) + "\n")
		}
	}
	out.WriteString("---\n\n# " + c.Title + "\n\n")
	out.WriteString("## Overview\n\nThe visual system of " + hostSlug(c.URL) + ", read from the rendered page, theme " + d.Theme + ", viewport " + strconv.Itoa(d.Viewport.W) + "×" + strconv.Itoa(d.Viewport.H) + ". Recreate from the tokens above; the sections below say how they are used.\n")
	out.WriteString("\n## Colors\n\n")
	for _, value := range d.Text {
		out.WriteString("- text: " + value + "\n")
	}
	for _, value := range d.Backgrounds {
		out.WriteString("- surface: " + value + "\n")
	}
	for _, value := range d.Accents {
		out.WriteString("- accent: " + value + "\n")
	}
	out.WriteString("\n## Typography\n\nFonts: " + strings.Join(d.Fonts, ", ") + ". Sizes and weights seen: " + strings.Join(d.Sizes, ", ") + ".\n")
	out.WriteString("\n## Shapes\n\nCorner radii: " + orDefault(strings.Join(d.Radii, ", "), "none") + ". Shadows present: " + strconv.FormatBool(d.Shadows) + ".\n")
	if len(d.Columns) > 0 {
		out.WriteString("\n## Layout\n\nTop level: " + strings.Join(d.Columns, "; ") + ".\n")
	}
	out.WriteString("\n## Components\n\nButton classes: " + classList(c.Census["button"]) + ".\nField classes: " + classList(c.Census["field"]) + ".\nCapture a concrete element with `nimon design element <target>` to get its exact tokens and a clipped image.\n")
	return out.String()
}

func stripCount(value string) string {
	if at := strings.Index(value, " ×"); at > 0 {
		return value[:at]
	}
	return value
}

func firstFont(fonts []string) string {
	if len(fonts) == 0 {
		return "sans-serif"
	}
	return stripCount(fonts[0])
}

func extremeSizes(sizes []string) (string, string) {
	largest, smallest := sizes[0], sizes[0]
	maxPx, minPx := sizePx(sizes[0]), sizePx(sizes[0])
	for _, s := range sizes {
		px := sizePx(s)
		if px > maxPx {
			maxPx, largest = px, s
		}
		if px < minPx {
			minPx, smallest = px, s
		}
	}
	return largest, smallest
}

func sizePx(sizeWeight string) float64 {
	px, _ := strconv.ParseFloat(strings.TrimSuffix(sizeOnly(sizeWeight), "px"), 64)
	return px
}

func sizeOnly(sizeWeight string) string {
	return stripCount(strings.Fields(sizeWeight + " ")[0])
}

func weightOnly(sizeWeight string) string {
	fields := strings.Fields(stripCount(sizeWeight))
	if len(fields) > 1 {
		return fields[1]
	}
	return "400"
}

func classList(classes map[string]int) string {
	if len(classes) == 0 {
		return "none distinctive"
	}
	names := make([]string, 0, len(classes))
	for name := range classes {
		names = append(names, "."+name)
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

func init() {
	ops["design"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[map[string]string](payload)
		if err != nil {
			return nil, err
		}
		found, err := s.resolve(request["target"])
		if err != nil {
			return nil, err
		}
		tokens, err := s.styleAt(found.CX, found.CY)
		if err != nil {
			return nil, err
		}
		return elementDesign{Target: request["target"], Tokens: tokens}, nil
	}
	ops["shotclip"] = func(s *Session, payload json.RawMessage) (any, error) {
		var request struct {
			Box  box    `json:"box"`
			File string `json:"file"`
		}
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, err
		}
		return nil, s.shotClip(request.Box, request.File)
	}
	designCmd.AddCommand(designElementCmd, designSystemCmd)
	rootCmd.AddCommand(designCmd)
}
