package nimonstrate

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

const (
	lcpRunner         = "http://localhost:4600"
	searchCeiling     = 20
	searchFileCeiling = 1 << 20
	picksCeiling      = 40
)

type noteSource struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type noteTarget struct {
	Selector  string            `json:"selector"`
	Label     string            `json:"label"`
	Rect      box               `json:"rect"`
	Text      string            `json:"text"`
	Source    *noteSource       `json:"source,omitempty"`
	Styles    map[string]string `json:"styles"`
	Attrs     map[string]string `json:"attrs"`
	Ancestors []string          `json:"ancestors"`
}

type noteViewport struct {
	W   float64 `json:"w"`
	H   float64 `json:"h"`
	DPR float64 `json:"dpr"`
}

type notePick struct {
	ID     int         `json:"id"`
	Kind   string      `json:"kind"`
	Label  string      `json:"label"`
	Target *noteTarget `json:"target,omitempty"`
	Rect   *box        `json:"rect,omitempty"`
}

type sourceMatch struct {
	File   string   `json:"file"`
	Line   int      `json:"line"`
	Score  int      `json:"score"`
	Agrees []string `json:"agrees"`
	Code   string   `json:"code"`
	marked bool
}

type note struct {
	ID       string        `json:"id"`
	At       time.Time     `json:"at"`
	Kind     string        `json:"kind"`
	Type     string        `json:"type"`
	Text     string        `json:"text"`
	URL      string        `json:"url"`
	Route    string        `json:"route"`
	Title    string        `json:"title"`
	Viewport *noteViewport `json:"viewport,omitempty"`
	Target   *noteTarget   `json:"target"`
	Rect     *box          `json:"rect"`
	Shot     string        `json:"shot,omitempty"`
	Images   []string      `json:"images"`
	Picks    []notePick    `json:"picks"`
	Logs     []logLine     `json:"logs"`
	Matches  []sourceMatch `json:"matches,omitempty"`
	Posted   string        `json:"posted,omitempty"`
	Unposted string        `json:"unposted,omitempty"`
}

type commentRequest struct {
	Target string `json:"target,omitempty"`
	Text   string `json:"text"`
	Type   string `json:"type,omitempty"`
	Image  string `json:"image,omitempty"`
	App    string `json:"app,omitempty"`
	Window string `json:"window,omitempty"`
	Runner string `json:"runner,omitempty"`
}

var (
	searchSkip       = map[string]bool{"node_modules": true, "dist": true, "build": true, "out": true, "vendor": true, "bin": true, "Pods": true, "DerivedData": true, "target": true, "coverage": true}
	searchExtensions = map[string]bool{".vue": true, ".svelte": true, ".html": true, ".htm": true, ".astro": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".swift": true, ".m": true, ".mm": true, ".kt": true, ".kts": true, ".java": true, ".xml": true, ".dart": true, ".qml": true, ".ui": true, ".glade": true, ".blp": true, ".c": true, ".cc": true, ".cpp": true, ".h": true, ".hpp": true, ".rs": true, ".go": true}
	searchMarkers    = []string{"id=", "aria-label", "aria-labelledby", "role=", "-name=", "accessibilityIdentifier", "accessibilityLabel", "AccessibilityIdentifier", "AccessibilityLabel", "NSAccessibility", "contentDescription", "testTag", "Key(", "objectName", "ObjectName", "set_name", "<property name=\"name\""}
)

func mapFile(picture string) string {
	return strings.TrimSuffix(picture, filepath.Ext(picture)) + ".json"
}

func clipTargets(list []noteTarget, clip *box) []noteTarget {
	if clip == nil {
		return list
	}
	out := []noteTarget{}
	for _, entry := range list {
		if entry.Rect.intersect(*clip).W == 0 {
			continue
		}
		entry.Rect.X -= clip.X
		entry.Rect.Y -= clip.Y
		out = append(out, entry)
	}
	return out
}

func (s *Session) writeMap(picture string, clip *box) {
	var list []noteTarget
	if err := s.overlayInto(&list, "targets"); err != nil {
		return
	}
	_ = writeJSON(mapFile(picture), clipTargets(list, clip))
}

func targetAt(list []noteTarget, x float64, y float64) *noteTarget {
	var found *noteTarget
	for index := range list {
		r := list[index].Rect
		if x < r.X || y < r.Y || x > r.X+r.W || y > r.Y+r.H {
			continue
		}
		if found == nil || r.W*r.H < found.Rect.W*found.Rect.H {
			found = &list[index]
		}
	}
	return found
}

func picksIn(list []noteTarget, region box) []notePick {
	picks := []notePick{{ID: 1, Kind: "region", Label: "region " + ftoa(region.W) + "x" + ftoa(region.H), Rect: &region}}
	for index := range list {
		if len(picks) > picksCeiling || !region.holds(list[index].Rect) {
			continue
		}
		entry := list[index]
		picks = append(picks, notePick{ID: len(picks) + 1, Kind: "selection", Label: entry.Label, Target: &entry, Rect: &entry.Rect})
	}
	return picks
}

func desktopTarget(element desktopElement, origin box, ancestors []string) noteTarget {
	attrs := map[string]string{}
	for key, value := range map[string]string{"role": element.Role, "subrole": element.Subrole, "identifier": element.Identifier, "title": element.Title, "value": element.Value} {
		if value != "" {
			attrs[key] = value
		}
	}
	selector := element.Role
	if name := element.name(); name != "" {
		selector += ":" + name
	}
	frame := element.Frame
	return noteTarget{
		Selector:  selector,
		Label:     element.label(),
		Rect:      box{X: frame.X - origin.X, Y: frame.Y - origin.Y, W: frame.W, H: frame.H},
		Text:      element.name(),
		Styles:    map[string]string{},
		Attrs:     attrs,
		Ancestors: ancestors,
	}
}

func desktopTargets(root desktopElement, origin box) ([]noteTarget, map[string]int) {
	list := []noteTarget{}
	at := map[string]int{}
	labels := map[string]string{}
	root.walk("", nil, func(element *desktopElement, _ *desktopElement, path string) {
		labels[path] = element.label()
		if element.Frame.W <= 0 || element.Frame.H <= 0 {
			return
		}
		var ancestors []string
		for above := path; above != "" && len(ancestors) < 4; {
			cut := strings.LastIndex(above, ".")
			if cut < 0 {
				above = ""
			} else {
				above = above[:cut]
			}
			ancestors = append([]string{labels[above]}, ancestors...)
		}
		at[path] = len(list)
		list = append(list, desktopTarget(*element, origin, ancestors))
	})
	return list, at
}

func matchValues(entry noteTarget) map[string]string {
	values := map[string]string{}
	taken := map[string]bool{}
	keys := []string{"id", Setting("NIMON_TAG_PREFIX") + "-name", "aria-label", "aria-labelledby", "identifier", "title", "value", "role"}
	for _, key := range keys {
		value := strings.TrimSpace(entry.Attrs[key])
		if key == "role" {
			value = strings.TrimPrefix(value, "AX")
		}
		if len(value) < 2 || len(value) > 80 || taken[value] {
			continue
		}
		values[key] = value
		taken[value] = true
	}
	if text := strings.TrimSpace(entry.Text); len(text) >= 2 && len(text) <= 80 && !taken[text] {
		values["text"] = text
	}
	return values
}

func wordChar(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func wordIn(line string, value string) bool {
	for from := 0; from < len(line); {
		at := strings.Index(line[from:], value)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(value)
		if (start == 0 || !wordChar(line[start-1])) && (end == len(line) || !wordChar(line[end])) {
			return true
		}
		from = start + 1
	}
	return false
}

func searchSource(root string, values map[string]string) []sourceMatch {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) == 0 || (len(keys) == 1 && keys[0] == "role") {
		return nil
	}
	out := []sourceMatch{}
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != root && (searchSkip[entry.Name()] || strings.HasPrefix(entry.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !searchExtensions[filepath.Ext(path)] {
			return nil
		}
		if info, err := entry.Info(); err != nil || info.Size() > searchFileCeiling {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		for index, line := range strings.Split(string(raw), "\n") {
			var agrees []string
			for _, key := range keys {
				if wordIn(line, values[key]) {
					agrees = append(agrees, key)
				}
			}
			if len(agrees) == 0 || (len(agrees) == 1 && agrees[0] == "role") {
				continue
			}
			marked := slices.ContainsFunc(searchMarkers, func(marker string) bool { return strings.Contains(line, marker) })
			out = append(out, sourceMatch{File: filepath.ToSlash(rel), Line: index + 1, Score: len(agrees), Agrees: agrees, Code: clip(strings.TrimSpace(line)), marked: marked})
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].marked != out[j].marked {
			return out[i].marked
		}
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	if len(out) > searchCeiling {
		out = out[:searchCeiling]
	}
	return out
}

func commentRegion(place string) bool {
	return strings.Count(place, ",") == 3 && !strings.HasPrefix(place, "@")
}

func commentDir(host string, route string) (string, error) {
	root, err := storeRoot(false)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, host, "comments", routeSlug(route))
	return dir, os.MkdirAll(dir, 0o755)
}

func pictureHost(file string) string {
	roots := []string{}
	if root, err := storeRoot(false); err == nil {
		roots = append(roots, root)
	}
	if home, err := settings.Home(); err == nil {
		roots = append(roots, home)
	}
	for _, root := range roots {
		if rel, err := filepath.Rel(root, file); err == nil && !strings.HasPrefix(rel, "..") && strings.Contains(rel, string(filepath.Separator)) {
			return strings.Split(rel, string(filepath.Separator))[0]
		}
	}
	return hostSlug("")
}

func cropImage(file string, rect box, scale float64, out string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	area := image.Rect(int(rect.X*scale), int(rect.Y*scale), int((rect.X+rect.W)*scale), int((rect.Y+rect.H)*scale)).Add(img.Bounds().Min).Intersect(img.Bounds())
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if area.Empty() || !ok {
		return cli.Refused("the region is outside the picture", "")
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, sub.SubImage(area)); err != nil {
		return err
	}
	return os.WriteFile(out, buffer.Bytes(), 0o644)
}

func (s *Session) commentPage(n *note, place string) (string, error) {
	n.URL, n.Title = s.pageInfo()
	n.Route = routeOfURL(n.URL)
	n.Viewport = &noteViewport{W: float64(s.width), H: float64(s.height), DPR: s.scale}
	s.mu.Lock()
	n.Logs = append(n.Logs, s.console...)
	s.mu.Unlock()
	dir, err := commentDir(hostSlug(n.URL), n.Route)
	if err != nil {
		return "", err
	}
	switch {
	case place == "":
	case commentRegion(place):
		region, err := parseRect(place)
		if err != nil {
			return "", err
		}
		var list []noteTarget
		if err := s.overlayInto(&list, "targets"); err != nil {
			return "", err
		}
		n.Kind, n.Rect, n.Picks = "region", &region, picksIn(list, region)
	default:
		if _, _, point := parsePoint(place); !point {
			if _, err := s.resolve(place); err != nil {
				return "", err
			}
		}
		var found *noteTarget
		if err := s.overlayInto(&found, "describe", place); err != nil {
			return "", err
		}
		if found == nil {
			return "", cli.Refused("nothing on the page is at "+place, "nimon look marks numbers what is there")
		}
		n.Kind, n.Target, n.Rect = "element", found, &found.Rect
		n.Picks = []notePick{{ID: 1, Kind: "selection", Label: found.Label, Target: found, Rect: &found.Rect}}
	}
	if n.Rect != nil && n.Rect.W >= 1 && n.Rect.H >= 1 {
		shot := filepath.Join(dir, n.ID+".png")
		if err := s.shotClip(*n.Rect, shot); err != nil {
			return "", err
		}
		n.Shot = shot
	}
	return dir, nil
}

func commentPlaced(n *note, list []noteTarget, place string, find func(string) (*noteTarget, error)) error {
	switch {
	case place == "":
	case commentRegion(place):
		region, err := parseRect(place)
		if err != nil {
			return err
		}
		n.Kind, n.Rect, n.Picks = "region", &region, picksIn(list, region)
	default:
		var found *noteTarget
		if x, y, point := parsePoint(place); point {
			if found = targetAt(list, x, y); found == nil {
				n.Kind, n.Rect = "region", &box{X: x, Y: y}
				return nil
			}
		} else {
			var err error
			if found, err = find(place); err != nil {
				return err
			}
		}
		n.Kind, n.Target, n.Rect = "element", found, &found.Rect
		n.Picks = []notePick{{ID: 1, Kind: "selection", Label: found.Label, Target: found, Rect: &found.Rect}}
	}
	return nil
}

func commentWindow(n *note, request commentRequest) (string, error) {
	window, err := desktopWindowFor(request.App, request.Window)
	if err != nil {
		return "", err
	}
	root, err := desktopTree(window, 0)
	if err != nil {
		return "", err
	}
	n.URL, n.Title, n.Route = "desktop://"+slugify(request.App), window.Title, window.Title
	dir, err := commentDir(hostSlug(n.URL), n.Route)
	if err != nil {
		return "", err
	}
	capture := filepath.Join(dir, n.ID+".window.png")
	if err := desktopCapture(window, capture); err != nil {
		return "", err
	}
	list, at := desktopTargets(root, window.Frame)
	if err := writeJSON(mapFile(capture), list); err != nil {
		return "", err
	}
	n.Images = []string{capture}
	scale := 1.0
	if config, err := imageConfig(capture); err == nil && window.Frame.W > 0 {
		scale = float64(config.Width) / window.Frame.W
	}
	n.Viewport = &noteViewport{W: window.Frame.W, H: window.Frame.H, DPR: scale}
	err = commentPlaced(n, list, strings.TrimSpace(request.Target), func(place string) (*noteTarget, error) {
		element, path, found := desktopFind(root, place)
		if !found {
			return nil, cli.Refused("nothing in the tree of "+request.App+" matches "+place, "nimon desktop tree "+request.App+" prints the roles and names")
		}
		if index, mapped := at[path]; mapped {
			return &list[index], nil
		}
		entry := desktopTarget(element, window.Frame, nil)
		return &entry, nil
	})
	if err != nil {
		return "", err
	}
	if n.Rect != nil && n.Rect.W >= 1 && n.Rect.H >= 1 {
		shot := filepath.Join(dir, n.ID+".png")
		if err := cropImage(capture, *n.Rect, scale, shot); err != nil {
			return "", err
		}
		n.Shot = shot
	}
	return dir, nil
}

func imageConfig(file string) (image.Config, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return image.Config{}, err
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(raw))
	return config, err
}

func commentPicture(n *note, request commentRequest) (string, error) {
	file := request.Image
	if !filepath.IsAbs(file) {
		file = filepath.Join(workDir(), file)
	}
	if !fileExists(file) {
		return "", cli.Refused("no picture at "+file, "")
	}
	list := []noteTarget{}
	if raw, err := os.ReadFile(mapFile(file)); err == nil {
		if err := json.Unmarshal(raw, &list); err != nil {
			return "", cli.Rejected("the map beside "+file+" is unreadable: "+err.Error(), "")
		}
	}
	n.URL, n.Title, n.Images = "file://"+filepath.ToSlash(file), filepath.Base(file), []string{file}
	dir, err := commentDir(pictureHost(file), "")
	if err != nil {
		return "", err
	}
	err = commentPlaced(n, list, strings.TrimSpace(request.Target), func(place string) (*noteTarget, error) {
		wanted := strings.ToLower(place)
		for index := range list {
			entry := list[index]
			if entry.Selector == place || entry.Label == place || strings.Contains(strings.ToLower(entry.Text), wanted) {
				return &list[index], nil
			}
		}
		return nil, cli.Refused("nothing in the map of "+file+" matches "+place, "a point @x,y or a region x,y,w,h in css pixels of the picture")
	})
	return dir, err
}

func commentCreate(s *Session, request commentRequest) (note, error) {
	text := strings.TrimSpace(request.Text)
	if text == "" {
		return note{}, cli.Rejected("a comment needs its text", "")
	}
	kind := orDefault(request.Type, "fix")
	if kind != "fix" && kind != "task" {
		return note{}, cli.Rejected("the type is fix or task, got "+kind, "")
	}
	at := time.Now()
	words := strings.Fields(text)
	n := note{ID: at.Format("20060102-150405") + "-" + slugify(strings.Join(words[:min(len(words), 5)], " ")), At: at, Kind: "page", Type: kind, Text: text, Images: []string{}, Picks: []notePick{}, Logs: []logLine{}}
	var dir string
	var err error
	switch {
	case request.Image != "":
		dir, err = commentPicture(&n, request)
	case request.App != "":
		dir, err = commentWindow(&n, request)
	case s == nil:
		err = cli.Refused("a comment on the live page needs an open session", "nimon open, or --image <file> or --app <app>")
	default:
		dir, err = s.commentPage(&n, strings.TrimSpace(request.Target))
	}
	if err != nil {
		return note{}, err
	}
	if n.Target != nil && n.Target.Source == nil {
		n.Matches = searchSource(workDir(), matchValues(*n.Target))
	}
	if n.Posted, err = postNote(orDefault(request.Runner, lcpRunner), n); err != nil {
		n.Unposted = err.Error()
	}
	return n, os.WriteFile(filepath.Join(dir, n.ID+".md"), []byte(n.markdown()), 0o644)
}

func dataURL(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	kind := mime.TypeByExtension(filepath.Ext(file))
	if kind == "" {
		kind = http.DetectContentType(raw)
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

func lcpPayload(n note) (map[string]any, error) {
	raw, err := json.Marshal(n)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	for _, key := range []string{"id", "at", "posted", "unposted"} {
		delete(payload, key)
	}
	if n.Shot != "" {
		if payload["shot"], err = dataURL(n.Shot); err != nil {
			return nil, err
		}
	}
	images := []string{}
	for _, file := range n.Images {
		data, err := dataURL(file)
		if err != nil {
			return nil, err
		}
		images = append(images, data)
	}
	payload["images"] = images
	return payload, nil
}

type lcpRepo struct {
	Name string   `json:"name"`
	Root string   `json:"root"`
	URL  string   `json:"url"`
	URLs []string `json:"urls"`
}

func lcpCall(client *http.Client, method string, address string, body any, result any) error {
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request, err := http.NewRequest(method, address, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		return cli.Unauthenticated("signed out of the lcp runner at "+address, "sign in on the runner")
	}
	if response.StatusCode/100 != 2 {
		return cli.Refused(response.Status+" from "+address, "")
	}
	return json.NewDecoder(response.Body).Decode(result)
}

func postNote(runner string, n note) (string, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	runner = strings.TrimRight(runner, "/")
	var repos []lcpRepo
	if err := lcpCall(client, http.MethodGet, runner+"/__lcp/repos", nil, &repos); err != nil {
		return "", err
	}
	root := workDir()
	origin := ""
	if parsed, err := url.Parse(n.URL); err == nil && parsed.Host != "" {
		origin = parsed.Scheme + "://" + parsed.Host
	}
	name := ""
	for _, repo := range repos {
		if repo.Root == root {
			name = repo.Name
			break
		}
	}
	for _, repo := range repos {
		if name == "" && origin != "" && (repo.URL == origin || slices.Contains(repo.URLs, origin)) {
			name = repo.Name
		}
	}
	if name == "" {
		return "", cli.Refused("the lcp runner at "+runner+" has no project at "+root+" or for "+orDefault(origin, n.URL), "")
	}
	payload, err := lcpPayload(n)
	if err != nil {
		return "", err
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := lcpCall(client, http.MethodPost, runner+"/r/"+url.PathEscape(name)+"/__lcp/notes", payload, &made); err != nil {
		return "", err
	}
	return made.ID, nil
}

func (n note) markdown() string {
	raw, _ := json.MarshalIndent(n, "", "  ")
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("comment: " + yamlString(clip(n.Text)) + "\n")
	out.WriteString("kind: " + n.Kind + "\n")
	out.WriteString("type: " + n.Type + "\n")
	out.WriteString("page: " + yamlString(n.Title) + "\n")
	out.WriteString("route: " + yamlString(n.Route) + "\n")
	out.WriteString("url: " + yamlString(n.URL) + "\n")
	if n.Target != nil {
		out.WriteString("target: " + yamlString(n.Target.Selector) + "\n")
		if n.Target.Source != nil {
			out.WriteString("source: " + yamlString(n.Target.Source.File+":"+itoa(n.Target.Source.Line)+":"+itoa(n.Target.Source.Column)) + "\n")
		}
	}
	if len(n.Matches) > 0 {
		out.WriteString("source: " + yamlString(n.Matches[0].File+":"+itoa(n.Matches[0].Line)) + "\n")
	}
	if n.Shot != "" {
		out.WriteString("shot: " + yamlString(filepath.Base(n.Shot)) + "\n")
	}
	if n.Posted != "" {
		out.WriteString("posted: " + yamlString(n.Posted) + "\n")
	}
	out.WriteString("---\n\n")
	out.WriteString(n.Text + "\n\n")
	if n.Shot != "" {
		out.WriteString("![shot](" + filepath.Base(n.Shot) + ")\n\n")
	}
	out.WriteString("```json\n" + string(raw) + "\n```\n")
	return out.String()
}

func readComment(file string) (note, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return note{}, err
	}
	text := string(raw)
	start := strings.Index(text, "```json\n")
	end := strings.LastIndex(text, "\n```")
	if start < 0 || end <= start {
		return note{}, cli.Rejected(file+" holds no note", "")
	}
	var n note
	if err := json.Unmarshal([]byte(text[start+len("```json\n"):end]), &n); err != nil {
		return note{}, cli.Rejected(file+" holds an unreadable note: "+err.Error(), "")
	}
	return n, nil
}

func commentFiles() []string {
	var files []string
	for _, dir := range storeKinds("comments") {
		_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".md") {
				files = append(files, path)
			}
			return nil
		})
	}
	sort.Strings(files)
	return files
}

func commentFile(id string) (string, error) {
	for _, file := range commentFiles() {
		if filepath.Base(file) == id+".md" {
			return file, nil
		}
	}
	return "", cli.Refused("no comment "+id+" on record", "nimon comment list shows them")
}

var (
	commentImage  string
	commentApp    string
	commentTitle  string
	commentType   string
	commentRunner string
)

var commentCmd = &cobra.Command{
	Use:     "comment",
	Short:   "Comments on a point, a region or an element of the live page, a native window or a stored picture, as lcp-inspect notes under <store>/<host>/comments, posted to the lcp runner",
	GroupID: groupProject,
}

var commentCreateCmd = &cobra.Command{
	Use:   "create [@x,y|x,y,w,h|target] <text> [--image <file> | --app <app> --window <title>] [--type fix|task --runner <url>]",
	Short: "Write a comment as an lcp-inspect note: the element with its source file and line, or the files whose id, aria or accessibility names match, a clipped shot, stored and posted to the lcp runner when it answers",
	Example: "  nimon comment create role=button[name=\"Save\"] \"the label should say Publish\"\n" +
		"  nimon comment create @412,230 \"this gap is too wide\" --image .nimon/localhost-5173/shots/20261216-101500.000.png\n" +
		"  nimon comment create button:Save \"disabled too early\" --app Slyed",
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := commentRequest{Text: args[len(args)-1], Type: commentType, Image: commentImage, App: commentApp, Window: commentTitle, Runner: commentRunner}
		if len(args) == 2 {
			request.Target = args[0]
		}
		var n note
		var err error
		if request.Image != "" || request.App != "" {
			n, err = commentCreate(nil, request)
		} else {
			err = call("comment", request, &n)
		}
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), n)
	},
}

var commentGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "One comment as its lcp-inspect note in json, for an agent to act on",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		file, err := commentFile(args[0])
		if err != nil {
			return err
		}
		n, err := readComment(file)
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), n)
	},
}

var commentListCmd = &cobra.Command{
	Use:   "list [route|url]",
	Short: "Every comment on record, or those of one route, as lcp-inspect notes in json",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		notes := []note{}
		for _, file := range commentFiles() {
			n, err := readComment(file)
			if err != nil {
				return err
			}
			if matchRoute(wanted, n.Route, file) {
				notes = append(notes, n)
			}
		}
		return printValue(cmd.OutOrStdout(), notes)
	},
}

var commentDeleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Remove a comment, its shot and its map from the store",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		file, err := commentFile(args[0])
		if err != nil {
			return err
		}
		files, err := filepath.Glob(filepath.Join(filepath.Dir(file), args[0]+".*"))
		if err != nil {
			return err
		}
		for _, path := range files {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		return printValue(cmd.OutOrStdout(), map[string]any{"deleted": args[0], "files": files})
	},
}

type describeRequest struct {
	Target string `json:"target"`
}

func init() {
	commentCreateCmd.Flags().StringVar(&commentImage, "image", "", "comment on this stored picture, read through the map beside it, instead of the live page")
	commentCreateCmd.Flags().StringVar(&commentApp, "app", "", "comment on a window of this native macOS app, read through its accessibility tree")
	commentCreateCmd.Flags().StringVar(&commentTitle, "window", "", "with --app, the window whose title holds this, the frontmost by default")
	commentCreateCmd.Flags().StringVar(&commentType, "type", "fix", "the lcp-inspect note type: fix or task")
	commentCreateCmd.Flags().StringVar(&commentRunner, "runner", lcpRunner, "the lcp runner the note is posted to; stored locally either way")
	ops["comment"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[commentRequest](payload)
		if err != nil {
			return nil, err
		}
		return commentCreate(s, request)
	}
	ops["describe"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[describeRequest](payload)
		if err != nil {
			return nil, err
		}
		var found *noteTarget
		err = s.overlayInto(&found, "describe", request.Target)
		return found, err
	}
	ops["sourceOf"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[describeRequest](payload)
		if err != nil {
			return nil, err
		}
		var found *noteSource
		err = s.overlayInto(&found, "sourceOf", request.Target)
		return found, err
	}
	commentCmd.AddCommand(commentCreateCmd, commentGetCmd, commentListCmd, commentDeleteCmd)
	rootCmd.AddCommand(commentCmd)
}
