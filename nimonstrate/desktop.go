package nimonstrate

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/chromedp/kb"
	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

//go:embed desktop/helper.swift
var desktopSource []byte

const (
	desktopStepDefault     = 4.0
	desktopNotDelivered    = "AXError -25204"
	desktopSpacingCeiling  = 16
	desktopControlFloor    = 24.0
	desktopContrastFloor   = 4.5
	desktopEdgeTolerance   = 0.5
	desktopColourTolerance = 8.0
	desktopSampleCeiling   = 40000
	desktopMotionFloor     = 0.1
	desktopMotionInterval  = 500 * time.Millisecond
	desktopColourProfile   = "/System/Library/ColorSync/Profiles/sRGB Profile.icc"
	desktopBurstDefault    = 200 * time.Millisecond
	desktopBurstCeiling    = 60
	desktopHoldCeiling     = 30 * time.Second
	desktopRepeatCeiling   = 100
)

type desktopWindow struct {
	ID    int    `json:"id"`
	PID   int    `json:"pid"`
	App   string `json:"app"`
	Title string `json:"title"`
	Layer int    `json:"layer"`
	Frame box    `json:"frame"`
}

type desktopElement struct {
	Role       string           `json:"role"`
	Subrole    string           `json:"subrole,omitempty"`
	Identifier string           `json:"identifier,omitempty"`
	Title      string           `json:"title,omitempty"`
	Value      string           `json:"value,omitempty"`
	Frame      box              `json:"frame"`
	Enabled    bool             `json:"enabled"`
	Focused    bool             `json:"focused"`
	Actions    []string         `json:"actions,omitempty"`
	Children   []desktopElement `json:"children,omitempty"`
}

type desktopAccess struct {
	Accessibility bool `json:"accessibility"`
	Screen        bool `json:"screen"`
}

type desktopActed struct {
	Via string  `json:"via"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
}

type desktopFailure struct {
	Error      string `json:"error"`
	Permission string `json:"permission"`
}

type desktopTokens struct {
	Colors  map[string]string  `json:"colors"`
	Radii   map[string]float64 `json:"radii"`
	Sizes   map[string]float64 `json:"sizes"`
	Spacing map[string]float64 `json:"spacing"`
}

type desktopFinding struct {
	Check   string  `json:"check"`
	Element string  `json:"element"`
	Frame   box     `json:"frame"`
	Number  float64 `json:"number"`
	Detail  string  `json:"detail"`
}

type desktopSkip struct {
	Check  string `json:"check"`
	Detail string `json:"detail"`
}

type desktopMotion struct {
	Reduce bool `json:"reduce"`
}

type desktopReport struct {
	App      string           `json:"app"`
	Window   desktopWindow    `json:"window"`
	Tree     string           `json:"tree"`
	Image    string           `json:"image"`
	File     string           `json:"file"`
	Findings []desktopFinding `json:"findings"`
	Skipped  []desktopSkip    `json:"skipped"`
}

type desktopColour struct {
	R float64
	G float64
	B float64
}

func desktopHelper() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", cli.Refused("nimon desktop runs on macOS only, this is "+runtime.GOOS, "")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(desktopSource)
	dir := filepath.Join(cache, "nimon")
	binary := filepath.Join(dir, "desktop-"+hex.EncodeToString(sum[:8]))
	if fileExists(binary) {
		return binary, nil
	}
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		return "", cli.Refused("swiftc is not on PATH, the desktop helper cannot be compiled", "xcode-select --install")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	source := binary + ".swift"
	if err := os.WriteFile(source, desktopSource, 0o644); err != nil {
		return "", err
	}
	building := binary + "." + strconv.Itoa(os.Getpid())
	trace("swiftc %s", source)
	if out, err := exec.Command(swiftc, "-O", "-o", building, source).CombinedOutput(); err != nil {
		return "", &cli.Error{Code: cli.ExitFailure, Message: "the desktop helper did not compile: " + strings.TrimSpace(string(out)), Cause: err}
	}
	if err := os.Rename(building, binary); err != nil {
		return "", err
	}
	return binary, nil
}

func desktopHost() string {
	pid := os.Getppid()
	for pid > 1 {
		out, err := exec.Command("ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			break
		}
		parent, command, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
		if bundle, _, found := strings.Cut(command, ".app/"); found {
			return strings.TrimSpace(bundle) + ".app"
		}
		pid, err = strconv.Atoi(parent)
		if err != nil {
			break
		}
	}
	self, _ := os.Executable()
	return self
}

func desktopDenied(permission string) error {
	host := desktopHost()
	if permission == "screen" {
		return cli.Refused("Screen Recording permission is missing for "+host, "System Settings > Privacy & Security > Screen & System Audio Recording, switch "+filepath.Base(host)+" on, then run the command again")
	}
	return cli.Refused("Accessibility permission is missing for "+host, "System Settings > Privacy & Security > Accessibility, switch "+filepath.Base(host)+" on, then run the command again")
}

func desktopCall(result any, args ...string) error {
	helper, err := desktopHelper()
	if err != nil {
		return err
	}
	trace("%s %s", filepath.Base(helper), strings.Join(args, " "))
	var stderr bytes.Buffer
	command := exec.Command(helper, args...)
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		var failure desktopFailure
		if json.Unmarshal(out, &failure) != nil || failure.Error == "" {
			return &cli.Error{Code: cli.ExitFailure, Message: "the desktop helper failed: " + strings.TrimSpace(stderr.String()), Cause: err}
		}
		if failure.Permission != "" {
			return desktopDenied(failure.Permission)
		}
		return cli.Refused(failure.Error, "")
	}
	return json.Unmarshal(out, result)
}

func desktopWindows(app string) ([]desktopWindow, error) {
	var all []desktopWindow
	if err := desktopCall(&all, "windows"); err != nil {
		return nil, err
	}
	if app == "" {
		return all, nil
	}
	listed := []desktopWindow{}
	for _, window := range all {
		if strings.EqualFold(window.App, app) {
			listed = append(listed, window)
		}
	}
	return listed, nil
}

func desktopWindowFor(app string, title string) (desktopWindow, error) {
	listed, err := desktopWindows(app)
	if err != nil {
		return desktopWindow{}, err
	}
	for _, window := range listed {
		if window.Layer == 0 && strings.Contains(strings.ToLower(window.Title), strings.ToLower(title)) {
			return window, nil
		}
	}
	wanted := "no on-screen window of " + app
	if title != "" {
		wanted += " titled " + strconv.Quote(title)
	}
	return desktopWindow{}, cli.Refused(wanted, "nimon desktop windows lists the windows on screen")
}

func desktopTree(window desktopWindow, depth int) (desktopElement, error) {
	var root desktopElement
	err := desktopCall(&root, "tree", strconv.Itoa(window.ID), strconv.Itoa(depth))
	return root, err
}

func desktopCapture(window desktopWindow, file string) error {
	if err := desktopGrab(file, "window "+strconv.Itoa(window.ID), "-l", strconv.Itoa(window.ID)); err != nil {
		return err
	}
	return desktopProfile(file)
}

func desktopGrab(file string, what string, source ...string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	out, err := exec.Command("screencapture", append(append([]string{"-x", "-o"}, source...), file)...).CombinedOutput()
	if err != nil || !fileExists(file) {
		var access desktopAccess
		if err := desktopCall(&access, "access"); err != nil {
			return err
		}
		if !access.Screen {
			return desktopDenied("screen")
		}
		return &cli.Error{Code: cli.ExitFailure, Message: "screencapture did not write " + what + ": " + strings.TrimSpace(string(out)), Cause: err}
	}
	return nil
}

func desktopProfile(file string) error {
	if out, err := exec.Command("sips", "-m", desktopColourProfile, file).CombinedOutput(); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "sips did not convert the capture to sRGB: " + strings.TrimSpace(string(out)), Cause: err}
	}
	return nil
}

func desktopStore(app string, kind string) (string, error) {
	return storePath("desktop://"+slugify(app), kind)
}

func (e desktopElement) name() string {
	if e.Title != "" {
		return e.Title
	}
	return e.Value
}

func (e desktopElement) label() string {
	if name := e.name(); name != "" {
		return e.Role + " " + strconv.Quote(clip(name))
	}
	return e.Role
}

func (e desktopElement) walk(path string, parent *desktopElement, visit func(element *desktopElement, parent *desktopElement, path string)) {
	visit(&e, parent, path)
	for index := range e.Children {
		below := strconv.Itoa(index)
		if path != "" {
			below = path + "." + below
		}
		e.Children[index].walk(below, &e, visit)
	}
}

func desktopFind(root desktopElement, target string) (desktopElement, string, bool) {
	role, name, typed := strings.Cut(target, ":")
	matchers := []func(element *desktopElement) bool{}
	if typed {
		role = strings.TrimPrefix(strings.ToLower(role), "ax")
		named := func(element *desktopElement) bool {
			return strings.TrimPrefix(strings.ToLower(element.Role), "ax") == role
		}
		matchers = append(matchers,
			func(element *desktopElement) bool { return named(element) && strings.EqualFold(element.name(), name) },
			func(element *desktopElement) bool {
				return named(element) && strings.Contains(strings.ToLower(element.name()), strings.ToLower(name))
			})
	}
	matchers = append(matchers,
		func(element *desktopElement) bool {
			return strings.EqualFold(element.Title, target) || strings.EqualFold(element.Value, target)
		},
		func(element *desktopElement) bool {
			wanted := strings.ToLower(target)
			return strings.Contains(strings.ToLower(element.Title), wanted) || strings.Contains(strings.ToLower(element.Value), wanted)
		})
	if typed {
		matchers = append(matchers, func(element *desktopElement) bool {
			return strings.TrimPrefix(strings.ToLower(element.Role), "ax") == role && strings.EqualFold(element.Value, name)
		})
	}
	for _, matches := range matchers {
		var found *desktopElement
		var at string
		root.walk("", nil, func(element *desktopElement, _ *desktopElement, path string) {
			if found == nil && matches(element) {
				hit := *element
				found, at = &hit, path
			}
		})
		if found != nil {
			return *found, at, true
		}
	}
	return desktopElement{}, "", false
}

func desktopResolve(app string, title string, target string) (desktopWindow, desktopElement, string, error) {
	window, err := desktopWindowFor(app, title)
	if err != nil {
		return window, desktopElement{}, "", err
	}
	root, err := desktopTree(window, 0)
	if err != nil {
		return window, desktopElement{}, "", err
	}
	element, path, found := desktopFind(root, target)
	if !found {
		return window, desktopElement{}, "", cli.Refused("nothing in the tree of "+app+" matches "+target, "nimon desktop tree "+app+" prints the roles and names")
	}
	return window, element, path, nil
}

func (b box) intersect(other box) box {
	left, top := math.Max(b.X, other.X), math.Max(b.Y, other.Y)
	right, bottom := math.Min(b.X+b.W, other.X+other.W), math.Min(b.Y+b.H, other.Y+other.H)
	if right <= left || bottom <= top {
		return box{}
	}
	return box{X: left, Y: top, W: right - left, H: bottom - top}
}

func (b box) holds(other box) bool {
	return other.X >= b.X-desktopEdgeTolerance && other.Y >= b.Y-desktopEdgeTolerance &&
		other.X+other.W <= b.X+b.W+desktopEdgeTolerance && other.Y+other.H <= b.Y+b.H+desktopEdgeTolerance
}

func desktopText(element *desktopElement) bool {
	switch element.Role {
	case "AXStaticText", "AXTextField", "AXTextArea", "AXHeading":
		return element.name() != ""
	}
	return false
}

func desktopControl(element *desktopElement) bool {
	switch element.Subrole {
	case "AXCloseButton", "AXMinimizeButton", "AXZoomButton", "AXFullScreenButton":
		return false
	}
	switch element.Role {
	case "AXButton", "AXCheckBox", "AXRadioButton", "AXPopUpButton", "AXMenuButton", "AXSlider", "AXTextField", "AXComboBox", "AXDisclosureTriangle", "AXIncrementor", "AXColorWell", "AXLink", "AXSwitch":
		return true
	}
	return false
}

func desktopShown(root desktopElement, visit func(element *desktopElement, parent *desktopElement, siblings []*desktopElement)) {
	root.walk("", nil, func(element *desktopElement, parent *desktopElement, _ string) {
		if element.Frame.W <= 0 || element.Frame.H <= 0 || root.Frame.intersect(element.Frame).W == 0 {
			return
		}
		var siblings []*desktopElement
		for index := range element.Children {
			child := &element.Children[index]
			if child.Frame.W > 0 && child.Frame.H > 0 && root.Frame.intersect(child.Frame).W > 0 {
				siblings = append(siblings, child)
			}
		}
		visit(element, parent, siblings)
	})
}

func desktopClipped(root desktopElement) []desktopFinding {
	var findings []desktopFinding
	desktopShown(root, func(element *desktopElement, parent *desktopElement, _ []*desktopElement) {
		if parent == nil || !desktopText(element) || parent.Role == "AXScrollArea" || parent.Frame.W <= 0 || parent.Frame.H <= 0 {
			return
		}
		inside, outer := element.Frame, parent.Frame
		over := math.Max(math.Max(outer.X-inside.X, outer.Y-inside.Y), math.Max(inside.X+inside.W-outer.X-outer.W, inside.Y+inside.H-outer.Y-outer.H))
		if over > desktopEdgeTolerance {
			findings = append(findings, desktopFinding{Check: "clipped text", Element: element.label(), Frame: inside, Number: round2(over), Detail: ftoa(round2(over)) + " pt outside its parent " + parent.label()})
		}
	})
	return findings
}

func desktopOverlaps(root desktopElement) []desktopFinding {
	var findings []desktopFinding
	desktopShown(root, func(_ *desktopElement, _ *desktopElement, siblings []*desktopElement) {
		for first := range siblings {
			for second := first + 1; second < len(siblings); second++ {
				a, b := siblings[first], siblings[second]
				shared := a.Frame.intersect(b.Frame)
				if shared.W < 1 || shared.H < 1 || a.Frame.holds(b.Frame) || b.Frame.holds(a.Frame) {
					continue
				}
				findings = append(findings, desktopFinding{Check: "overlap", Element: b.label(), Frame: b.Frame, Number: round2(shared.W * shared.H), Detail: ftoa(round2(shared.W)) + " x " + ftoa(round2(shared.H)) + " pt over its sibling " + a.label()})
			}
		}
	})
	return findings
}

func desktopSmall(root desktopElement) []desktopFinding {
	var findings []desktopFinding
	desktopShown(root, func(element *desktopElement, _ *desktopElement, _ []*desktopElement) {
		side := math.Min(element.Frame.W, element.Frame.H)
		if desktopControl(element) && side < desktopControlFloor {
			findings = append(findings, desktopFinding{Check: "control size", Element: element.label(), Frame: element.Frame, Number: round2(side), Detail: ftoa(round2(element.Frame.W)) + " x " + ftoa(round2(element.Frame.H)) + " pt, under " + ftoa(desktopControlFloor) + " pt on a side"})
		}
	})
	return findings
}

func desktopNeighbours(siblings []*desktopElement, visit func(a *desktopElement, b *desktopElement, row bool, gap float64)) {
	for _, a := range siblings {
		var right, below *desktopElement
		for _, b := range siblings {
			if a == b {
				continue
			}
			shared := box{X: math.Max(a.Frame.X, b.Frame.X), Y: math.Max(a.Frame.Y, b.Frame.Y)}
			shared.W = math.Min(a.Frame.X+a.Frame.W, b.Frame.X+b.Frame.W) - shared.X
			shared.H = math.Min(a.Frame.Y+a.Frame.H, b.Frame.Y+b.Frame.H) - shared.Y
			if shared.H > 0 && b.Frame.X >= a.Frame.X+a.Frame.W-desktopEdgeTolerance && (right == nil || b.Frame.X < right.Frame.X) {
				right = b
			}
			if shared.W > 0 && b.Frame.Y >= a.Frame.Y+a.Frame.H-desktopEdgeTolerance && (below == nil || b.Frame.Y < below.Frame.Y) {
				below = b
			}
		}
		if right != nil {
			visit(a, right, true, right.Frame.X-a.Frame.X-a.Frame.W)
		}
		if below != nil {
			visit(a, below, false, below.Frame.Y-a.Frame.Y-a.Frame.H)
		}
	}
}

func desktopSpacing(root desktopElement, step float64, tokens desktopTokens) []desktopFinding {
	var findings []desktopFinding
	desktopShown(root, func(_ *desktopElement, _ *desktopElement, siblings []*desktopElement) {
		desktopNeighbours(siblings, func(a *desktopElement, b *desktopElement, row bool, gap float64) {
			if gap <= desktopEdgeTolerance || gap > desktopSpacingCeiling*step {
				return
			}
			axis := "below"
			if row {
				axis = "right of"
			}
			if len(tokens.Spacing) > 0 {
				name, off := nearestToken(tokens.Spacing, gap)
				if off > desktopEdgeTolerance {
					findings = append(findings, desktopFinding{Check: "spacing token", Element: b.label(), Frame: b.Frame, Number: round2(gap), Detail: ftoa(round2(gap)) + " pt " + axis + " " + a.label() + ", nearest token " + name + " is " + ftoa(round2(off)) + " pt away"})
				}
				return
			}
			if off := math.Abs(gap - math.Round(gap/step)*step); off > desktopEdgeTolerance {
				findings = append(findings, desktopFinding{Check: "spacing step", Element: b.label(), Frame: b.Frame, Number: round2(gap), Detail: ftoa(round2(gap)) + " pt " + axis + " " + a.label() + ", off the " + ftoa(step) + " pt step"})
			}
		})
	})
	return findings
}

func desktopMisaligned(root desktopElement) []desktopFinding {
	var findings []desktopFinding
	desktopShown(root, func(_ *desktopElement, _ *desktopElement, siblings []*desktopElement) {
		desktopNeighbours(siblings, func(a *desktopElement, b *desktopElement, row bool, _ float64) {
			edges := []string{"left", "centre", "right"}
			offsets := []float64{math.Abs(a.Frame.X - b.Frame.X), math.Abs(a.Frame.X + a.Frame.W/2 - b.Frame.X - b.Frame.W/2), math.Abs(a.Frame.X + a.Frame.W - b.Frame.X - b.Frame.W)}
			if row {
				edges = []string{"top", "centre", "bottom"}
				offsets = []float64{math.Abs(a.Frame.Y - b.Frame.Y), math.Abs(a.Frame.Y + a.Frame.H/2 - b.Frame.Y - b.Frame.H/2), math.Abs(a.Frame.Y + a.Frame.H - b.Frame.Y - b.Frame.H)}
			}
			least := 0
			for index, offset := range offsets {
				if offset < offsets[least] {
					least = index
				}
			}
			if offsets[least] >= 1 && offsets[least] <= 3 {
				findings = append(findings, desktopFinding{Check: "alignment", Element: b.label(), Frame: b.Frame, Number: round2(offsets[least]), Detail: edges[least] + " " + ftoa(round2(offsets[least])) + " pt off its sibling " + a.label()})
			}
		})
	})
	return findings
}

func nearestToken(tokens map[string]float64, value float64) (string, float64) {
	names := make([]string, 0, len(tokens))
	for name := range tokens {
		names = append(names, name)
	}
	sort.Strings(names)
	nearest, off := "", math.Inf(1)
	for _, name := range names {
		if distance := math.Abs(tokens[name] - value); distance < off {
			nearest, off = name, distance
		}
	}
	return nearest, off
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func (c desktopColour) hex() string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(c.R)), int(math.Round(c.G)), int(math.Round(c.B)))
}

func (c desktopColour) luminance() float64 {
	linear := func(channel float64) float64 {
		channel /= 255
		if channel <= 0.03928 {
			return channel / 12.92
		}
		return math.Pow((channel+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func (c desktopColour) contrast(other desktopColour) float64 {
	light, dark := c.luminance(), other.luminance()
	if dark > light {
		light, dark = dark, light
	}
	return (light + 0.05) / (dark + 0.05)
}

func (c desktopColour) distance(other desktopColour) float64 {
	return math.Max(math.Abs(c.R-other.R), math.Max(math.Abs(c.G-other.G), math.Abs(c.B-other.B)))
}

func parseColour(text string) (desktopColour, error) {
	raw, err := hex.DecodeString(strings.TrimPrefix(text, "#"))
	if err != nil || len(raw) != 3 {
		return desktopColour{}, cli.Rejected("a colour token is #rrggbb, got "+text, "")
	}
	return desktopColour{R: float64(raw[0]), G: float64(raw[1]), B: float64(raw[2])}, nil
}

func desktopSample(img image.Image, window box, frame box) (desktopColour, desktopColour, bool) {
	bounds := img.Bounds()
	scale := float64(bounds.Dx()) / window.W
	shown := window.intersect(frame)
	area := image.Rect(
		bounds.Min.X+int(math.Ceil((shown.X-window.X)*scale)), bounds.Min.Y+int(math.Ceil((shown.Y-window.Y)*scale)),
		bounds.Min.X+int(math.Floor((shown.X+shown.W-window.X)*scale)), bounds.Min.Y+int(math.Floor((shown.Y+shown.H-window.Y)*scale))).Intersect(bounds)
	if area.Dx() < 2 || area.Dy() < 2 {
		return desktopColour{}, desktopColour{}, false
	}
	stride := int(math.Ceil(math.Sqrt(float64(area.Dx()*area.Dy()) / desktopSampleCeiling)))
	type bucket struct {
		count int
		sum   desktopColour
	}
	buckets := map[int]*bucket{}
	total := 0
	for y := area.Min.Y; y < area.Max.Y; y += stride {
		for x := area.Min.X; x < area.Max.X; x += stride {
			r, g, b, _ := img.At(x, y).RGBA()
			key := int(r>>12)<<8 | int(g>>12)<<4 | int(b>>12)
			found := buckets[key]
			if found == nil {
				found = &bucket{}
				buckets[key] = found
			}
			found.count++
			found.sum.R += float64(r >> 8)
			found.sum.G += float64(g >> 8)
			found.sum.B += float64(b >> 8)
			total++
		}
	}
	keys := make([]int, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	mean := func(key int) desktopColour {
		found := buckets[key]
		count := float64(found.count)
		return desktopColour{R: found.sum.R / count, G: found.sum.G / count, B: found.sum.B / count}
	}
	ground := keys[0]
	for _, key := range keys {
		if buckets[key].count > buckets[ground].count {
			ground = key
		}
	}
	background := mean(ground)
	floor := int(math.Max(2, float64(total)/200))
	text, ratio := background, 1.0
	for _, key := range keys {
		if key == ground || buckets[key].count < floor {
			continue
		}
		if candidate := mean(key); candidate.contrast(background) > ratio {
			text, ratio = candidate, candidate.contrast(background)
		}
	}
	return text, background, ratio > 1
}

func desktopColours(root desktopElement, img image.Image, tokens desktopTokens) ([]desktopFinding, error) {
	names := make([]string, 0, len(tokens.Colors))
	for name := range tokens.Colors {
		names = append(names, name)
	}
	sort.Strings(names)
	palette := make([]desktopColour, 0, len(names))
	for _, name := range names {
		colour, err := parseColour(tokens.Colors[name])
		if err != nil {
			return nil, err
		}
		palette = append(palette, colour)
	}
	var findings []desktopFinding
	seen := map[string]bool{}
	offToken := func(element *desktopElement, colour desktopColour, part string) {
		if len(palette) == 0 || seen[colour.hex()] {
			return
		}
		seen[colour.hex()] = true
		nearest, off := 0, math.Inf(1)
		for index, token := range palette {
			if distance := colour.distance(token); distance < off {
				nearest, off = index, distance
			}
		}
		if off > desktopColourTolerance {
			findings = append(findings, desktopFinding{Check: "colour token", Element: element.label(), Frame: element.Frame, Number: round2(off), Detail: part + " " + colour.hex() + ", nearest token " + names[nearest] + " " + palette[nearest].hex() + " is " + ftoa(round2(off)) + " of 255 away on a channel"})
		}
	}
	desktopShown(root, func(element *desktopElement, _ *desktopElement, _ []*desktopElement) {
		if !desktopText(element) {
			return
		}
		text, background, found := desktopSample(img, root.Frame, element.Frame)
		if !found {
			return
		}
		if ratio := text.contrast(background); ratio < desktopContrastFloor {
			findings = append(findings, desktopFinding{Check: "contrast", Element: element.label(), Frame: element.Frame, Number: round2(ratio), Detail: text.hex() + " on " + background.hex() + " is " + ftoa(round2(ratio)) + ":1, under " + ftoa(desktopContrastFloor) + ":1"})
		}
		offToken(element, text, "text")
		offToken(element, background, "background")
	})
	return findings, nil
}

func desktopMoved(root desktopElement, first image.Image, second image.Image, interval time.Duration) []desktopFinding {
	bounds := first.Bounds()
	if bounds != second.Bounds() {
		return []desktopFinding{{Check: "motion", Element: root.label(), Frame: root.Frame, Number: 100, Detail: "the render went from " + strconv.Itoa(bounds.Dx()) + "x" + strconv.Itoa(bounds.Dy()) + " to " + strconv.Itoa(second.Bounds().Dx()) + "x" + strconv.Itoa(second.Bounds().Dy()) + " px in " + interval.String() + " with reduce motion on"}}
	}
	changed := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := first.At(x, y).RGBA()
			r2, g2, b2, _ := second.At(x, y).RGBA()
			before := desktopColour{R: float64(r >> 8), G: float64(g >> 8), B: float64(b >> 8)}
			if before.distance(desktopColour{R: float64(r2 >> 8), G: float64(g2 >> 8), B: float64(b2 >> 8)}) > desktopColourTolerance {
				changed++
			}
		}
	}
	share := 100 * float64(changed) / float64(bounds.Dx()*bounds.Dy())
	if share <= desktopMotionFloor {
		return nil
	}
	return []desktopFinding{{Check: "motion", Element: root.label(), Frame: root.Frame, Number: round2(share), Detail: ftoa(round2(share)) + "% of the render, " + strconv.Itoa(changed) + " px, changed in " + interval.String() + " with reduce motion on"}}
}

func desktopChecks(root desktopElement, img image.Image, step float64, tokens desktopTokens) ([]desktopFinding, error) {
	findings := []desktopFinding{}
	findings = append(findings, desktopClipped(root)...)
	findings = append(findings, desktopOverlaps(root)...)
	findings = append(findings, desktopSmall(root)...)
	findings = append(findings, desktopSpacing(root, step, tokens)...)
	findings = append(findings, desktopMisaligned(root)...)
	colours, err := desktopColours(root, img, tokens)
	if err != nil {
		return nil, err
	}
	return append(findings, colours...), nil
}

func desktopOutline(out *strings.Builder, element desktopElement, depth int) {
	line := strings.Repeat("  ", depth) + element.Role
	if element.Subrole != "" {
		line += " " + element.Subrole
	}
	if element.Identifier != "" {
		line += " #" + element.Identifier
	}
	if element.Title != "" {
		line += " " + strconv.Quote(clip(element.Title))
	}
	if element.Value != "" {
		line += " = " + strconv.Quote(clip(element.Value))
	}
	line += " " + ftoa(element.Frame.X) + "," + ftoa(element.Frame.Y) + " " + ftoa(element.Frame.W) + "x" + ftoa(element.Frame.H)
	line += boolText(element.Enabled, "", " disabled") + boolText(element.Focused, " focused", "")
	out.WriteString(line + "\n")
	for _, child := range element.Children {
		desktopOutline(out, child, depth+1)
	}
}

func writeJSON(file string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0o644)
}

var (
	desktopWindowTitle string
	desktopOut         string
	desktopDepth       int
	desktopTokensFile  string
	desktopStep        float64
	desktopInterval    time.Duration
	desktopExpectText  string
	desktopVisible     bool
	desktopEnabled     bool

	desktopRegion        string
	desktopDisplay       int
	desktopMaxSide       int
	desktopBurst         int
	desktopBurstInterval time.Duration
	desktopStats         bool
	desktopAgainst       string
	desktopOCR           bool
	desktopDouble        bool
	desktopButton        string
	desktopHold          time.Duration
	desktopModifiers     []string
	desktopSteps         int
	desktopAt            string
	desktopRepeat        int
	desktopBackground    bool
	desktopSought        string
)

var desktopCmd = &cobra.Command{
	Use:     "desktop",
	Short:   "Verify and test a native macOS app: its windows, the end render, the accessibility tree it reports, actions on it and deterministic design checks",
	GroupID: groupProject,
}

var desktopWindowsCmd = &cobra.Command{
	Use:         "windows [app]",
	Short:       "List the windows on screen with id, app, title, layer and frame, of one app when it is named",
	Example:     "  nimon desktop windows Slyed",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		app := ""
		if len(args) == 1 {
			app = args[0]
		}
		listed, err := desktopWindows(app)
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), listed)
	},
}

var desktopShotCmd = &cobra.Command{
	Use:         "shot [app] [--window title | --display n] [--region x,y,w,h] [--max-side px] [--burst n] [--out file]",
	Short:       "A png of one window of a native app as it is rendered, captured by window id without bringing the app forward, or of a whole display; --burst writes numbered frames and a contact sheet, --stats and the fail flags measure the picture without a model",
	Example:     "  nimon desktop shot Slyed --out slyed.png\n  nimon desktop shot Slyed --region 0,28,800,600 --max-side 1200 --stats --fail-blank\n  nimon desktop shot Slyed --burst 9 --interval 150ms --fail-still\n  nimon desktop shot --display 1 --max-side 1600",
	Annotations: map[string]string{"mcp": "read", cli.AnnotationMCPImage: "path"},
	Args:        cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		app := ""
		if len(args) == 1 {
			app = args[0]
		}
		return desktopShoot(cmd, app)
	},
}

var desktopTreeCmd = &cobra.Command{
	Use:         "tree <app> [--window title] [--depth n]",
	Short:       "The accessibility tree a native app reports for one window: role, subrole, identifier, title or value, frame, enabled and focused per element",
	Example:     "  nimon desktop tree Slyed --depth 4",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		window, err := desktopWindowFor(args[0], desktopWindowTitle)
		if err != nil {
			return err
		}
		root, err := desktopTree(window, desktopDepth)
		if err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), root)
		}
		var out strings.Builder
		desktopOutline(&out, root, 0)
		cmd.Print(out.String())
		return nil
	},
}

var desktopClickCmd = &cobra.Command{
	Use:         "click <app> <target|@x,y> [--ocr] [--button --double --hold --modifiers]",
	Short:       "Click in a native app: a role:name or a text from its tree, by its accessibility press action or a mouse event at its centre; @x,y a point of the window in points; with --ocr a text read from the pixels",
	Example:     "  nimon desktop click Slyed button:Save\n  nimon desktop click Game @640,360 --button right\n  nimon desktop click Game \"New game\" --ocr",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		var clicked desktopClicked
		var err error
		_, _, point := parsePoint(args[1])
		if point || desktopOCR || desktopDouble || cmd.Flags().Changed("button") || cmd.Flags().Changed("hold") || cmd.Flags().Changed("modifiers") {
			clicked, err = desktopClickAt(args[0], args[1])
		} else {
			clicked, err = desktopClick(desktopRequest{App: args[0], Window: desktopWindowTitle, Target: args[1]})
		}
		if err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), clicked)
		}
		cmd.Println(clicked.Element + " clicked by " + clicked.Via)
		return nil
	},
}

var desktopTypeCmd = &cobra.Command{
	Use:     "type <app> <text>",
	Short:   "Type text into the focused element of a native app as key events sent to its process",
	Example: "  nimon desktop type Slyed \"hello\"",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return desktopType(desktopRequest{App: args[0], Window: desktopWindowTitle, Text: args[1]})
	},
}

var desktopMenuCmd = &cobra.Command{
	Use:     "menu <app> <menu> <item>",
	Short:   "Pick an item of a native app's menu bar by the menu title and the item title",
	Example: "  nimon desktop menu Slyed File \"Open…\"",
	Args:    cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		return desktopMenu(desktopRequest{App: args[0], Window: desktopWindowTitle, Menu: args[1], Item: args[2]})
	},
}

var desktopDesignCmd = &cobra.Command{
	Use:   "design <app> [--window title] [--tokens file] [--step pt] [--interval duration]",
	Short: "Check the design of a native app window without a model: clipped text, overlapping siblings, controls under 24 pt, spacing off the step, edges 1 to 3 pt misaligned, text contrast under 4.5 from the render and, with reduce motion on in the system, a render that still moves between two captures, and with --tokens every colour and spacing off a token; exits 1 on a finding",
	Long: `Check the design of one window of a native app from the accessibility tree it reports and from its end render, without a model.

  clipped text    a text element whose frame leaves its parent, a scroll area aside
  overlap         two siblings whose frames cross without one holding the other
  control size    a control under 24 pt on a side, the window buttons aside
  spacing step    a gap between neighbouring siblings off the --step, gaps over 16 steps aside
  alignment       neighbouring siblings in a row or a column whose nearest edges or centres are 1 to 3 pt apart
  contrast        the text and background colours sampled in each text frame, under 4.5:1
  motion          with reduce motion on in System Settings, more than 0.1% of the pixels differing by more than 8 of 255
                  on a channel between two captures --interval apart; skipped, and listed as skipped, with the setting off

--tokens is a json of colors (name: #rrggbb), radii, sizes and spacing (name: pt). With it a gap is held to the spacing
tokens instead of the step, and every sampled colour more than 8 of 255 from a colour token on a channel is a finding.

The tree, the png, the second capture as <window>.motion.png and the findings are written under <store>/<app>/design. Exits 1 when there is a finding.`,
	Example:     "  nimon desktop design Slyed --tokens tokens.json",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var tokens desktopTokens
		if desktopTokensFile != "" {
			raw, err := os.ReadFile(desktopTokensFile)
			if err != nil {
				return cli.Rejected("--tokens "+desktopTokensFile+" is not readable: "+err.Error(), "")
			}
			if err := json.Unmarshal(raw, &tokens); err != nil {
				return cli.Rejected("--tokens "+desktopTokensFile+" is not the json of colors, radii, sizes and spacing: "+err.Error(), "")
			}
		}
		if desktopStep <= 0 {
			return cli.Rejected("--step is a positive number of points, got "+ftoa(desktopStep), "")
		}
		if desktopInterval <= 0 {
			return cli.Rejected("--interval is a positive duration, got "+desktopInterval.String(), "")
		}
		window, err := desktopWindowFor(args[0], desktopWindowTitle)
		if err != nil {
			return err
		}
		root, err := desktopTree(window, 0)
		if err != nil {
			return err
		}
		var motion desktopMotion
		if err := desktopCall(&motion, "motion"); err != nil {
			return err
		}
		dir, err := desktopStore(args[0], "design")
		if err != nil {
			return err
		}
		name := slugify(orDefault(window.Title, "window"))
		report := desktopReport{App: args[0], Window: window, Tree: filepath.Join(dir, name+".tree.json"), Image: filepath.Join(dir, name+".png"), File: filepath.Join(dir, name+".findings.json"), Skipped: []desktopSkip{}}
		files := []string{report.Image}
		if motion.Reduce {
			files = append(files, filepath.Join(dir, name+".motion.png"))
		}
		var renders []image.Image
		for index, file := range files {
			if index > 0 {
				time.Sleep(desktopInterval)
			}
			if err := desktopCapture(window, file); err != nil {
				return err
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				return err
			}
			renders = append(renders, img)
		}
		report.Findings, err = desktopChecks(root, renders[0], desktopStep, tokens)
		if err != nil {
			return err
		}
		if motion.Reduce {
			report.Findings = append(report.Findings, desktopMoved(root, renders[0], renders[1], desktopInterval)...)
		} else {
			report.Skipped = append(report.Skipped, desktopSkip{Check: "motion", Detail: "reduce motion is off in System Settings > Accessibility > Motion"})
		}
		if err := writeJSON(report.Tree, root); err != nil {
			return err
		}
		if err := writeJSON(report.File, report); err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			if err := printValue(cmd.OutOrStdout(), report); err != nil {
				return err
			}
		} else {
			for _, finding := range report.Findings {
				cmd.Println(pad(finding.Check, 14) + " " + finding.Element + " at " + ftoa(finding.Frame.X) + "," + ftoa(finding.Frame.Y) + " " + ftoa(finding.Frame.W) + "x" + ftoa(finding.Frame.H) + ": " + finding.Detail)
			}
			for _, skip := range report.Skipped {
				cmd.Println(pad(skip.Check, 14) + " skipped: " + skip.Detail)
			}
			cmd.Println(report.File)
		}
		if len(report.Findings) > 0 {
			return &cli.Error{Code: cli.ExitFailure, Message: strconv.Itoa(len(report.Findings)) + " design findings in " + args[0]}
		}
		return nil
	},
}

var desktopExpectCmd = &cobra.Command{
	Use:         "expect <app> <target> [--text s] [--visible] [--enabled]",
	Short:       "Assert that an element is in the tree of a native app, and with the flags that it holds a text, is visible or is enabled; exits 1 when it does not hold",
	Example:     "  nimon desktop expect Slyed button:Save --enabled",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		held, err := desktopExpect(desktopRequest{App: args[0], Window: desktopWindowTitle, Target: args[1], Text: desktopExpectText, Visible: desktopVisible, Enabled: desktopEnabled})
		if err != nil {
			return err
		}
		if machine(cmd.OutOrStdout()) {
			return printValue(cmd.OutOrStdout(), held)
		}
		cmd.Println(held.Element + " holds")
		return nil
	},
}

type desktopShotReply struct {
	Box    string         `json:"box"`
	Path   string         `json:"path"`
	Scale  float64        `json:"scale,omitempty"`
	Frames []desktopFrame `json:"frames,omitempty"`
	Stats  *pictureStats  `json:"stats,omitempty"`
	Motion *pictureDiff   `json:"motion,omitempty"`
	Diff   *pictureDiff   `json:"diff,omitempty"`
}

type desktopFrame struct {
	Path         string  `json:"path"`
	AtMS         int64   `json:"at_ms"`
	ChangedShare float64 `json:"changed_share"`
	Blank        bool    `json:"blank"`
}

func desktopShotValid(app string) error {
	switch {
	case desktopDisplay < 0:
		return cli.Rejected("--display counts from 1, the main display", "")
	case desktopDisplay == 0 && app == "":
		return cli.Rejected("name the app, or take a whole display with --display 1", "")
	case desktopDisplay > 0 && (app != "" || desktopWindowTitle != ""):
		return cli.Rejected("--display captures a whole display and takes no app and no --window", "")
	case desktopBurst != 0 && (desktopBurst < 2 || desktopBurst > desktopBurstCeiling):
		return cli.Rejected("--burst is 2 to "+strconv.Itoa(desktopBurstCeiling)+" frames, got "+strconv.Itoa(desktopBurst), "")
	case desktopBurstInterval <= 0 || desktopBurstInterval > desktopHoldCeiling:
		return cli.Rejected("--interval is a positive duration up to "+desktopHoldCeiling.String()+", got "+desktopBurstInterval.String(), "")
	case desktopMaxSide < 0:
		return cli.Rejected("--max-side is a number of pixels, got "+strconv.Itoa(desktopMaxSide), "")
	case desktopBurst > 0 && desktopAgainst != "":
		return cli.Rejected("--against compares one capture with an earlier one and --burst compares its own frames, pass one", "")
	case pictureFailStill && desktopBurst == 0 && desktopAgainst == "":
		return cli.Rejected("--fail-still needs something to compare, pass --burst or --against", "")
	}
	if desktopRegion != "" {
		if _, err := parseRect(desktopRegion); err != nil {
			return err
		}
	}
	if desktopAgainst != "" && !fileExists(picturePath(desktopAgainst)) {
		return cli.Refused("no picture at "+picturePath(desktopAgainst), "")
	}
	return pictureLimit.valid()
}

func desktopDisplayFrame(number int) (box, error) {
	var access desktopAccess
	if err := desktopCall(&access, "access"); err != nil {
		return box{}, err
	}
	if !access.Screen {
		return box{}, desktopDenied("screen")
	}
	var frames []box
	if err := desktopCall(&frames, "displays"); err != nil {
		return box{}, err
	}
	if number > len(frames) {
		return box{}, cli.Refused("there is no display "+strconv.Itoa(number)+", the displays are 1 to "+strconv.Itoa(len(frames)), "")
	}
	return frames[number-1], nil
}

func desktopShoot(cmd *cobra.Command, app string) error {
	if err := desktopShotValid(app); err != nil {
		return err
	}
	var window desktopWindow
	var frame box
	var err error
	kind, what, source := app, "", []string{}
	if desktopDisplay > 0 {
		if frame, err = desktopDisplayFrame(desktopDisplay); err != nil {
			return err
		}
		kind, what, source = "display", "display "+strconv.Itoa(desktopDisplay), []string{"-D", strconv.Itoa(desktopDisplay)}
		window.Title = what
	} else {
		if window, err = desktopWindowFor(app, desktopWindowTitle); err != nil {
			return err
		}
		frame, what, source = window.Frame, "window "+strconv.Itoa(window.ID), []string{"-l", strconv.Itoa(window.ID)}
	}
	file := desktopOut
	if file == "" {
		dir, err := desktopStore(kind, "shots")
		if err != nil {
			return err
		}
		file = filepath.Join(dir, slugify(orDefault(window.Title, "window"))+"-"+time.Now().Format("150405")+".png")
	} else {
		file = picturePath(file)
	}
	files := []string{file}
	if desktopBurst > 0 {
		files = files[:0]
		for index := range desktopBurst {
			files = append(files, strings.TrimSuffix(file, filepath.Ext(file))+fmt.Sprintf("-%02d.png", index+1))
		}
	}
	var region box
	shown := box{W: frame.W, H: frame.H}
	if desktopRegion != "" {
		region, _ = parseRect(desktopRegion)
		if shown = shown.intersect(region); shown.W <= 0 || region.W <= 0 || region.H <= 0 {
			return cli.Refused("the region "+desktopRegion+" is outside the "+ftoa(frame.W)+" x "+ftoa(frame.H)+" points of "+what, "")
		}
	}
	var against []byte
	if desktopAgainst != "" {
		if against, err = os.ReadFile(picturePath(desktopAgainst)); err != nil {
			return err
		}
	}
	at := make([]int64, len(files))
	started := time.Now()
	for index, one := range files {
		time.Sleep(time.Until(started.Add(time.Duration(index) * desktopBurstInterval)))
		at[index] = time.Since(started).Milliseconds()
		if err := desktopGrab(one, what, source...); err != nil {
			return err
		}
	}
	reply := desktopShotReply{Box: ftoa(shown.W) + "x" + ftoa(shown.H), Path: file}
	measured := desktopStats || pictureFailBlank || pictureFailStill || desktopAgainst != "" || desktopBurst > 0
	processed := measured || desktopRegion != "" || desktopMaxSide > 0
	var renders []*image.RGBA
	var blank []string
	for _, one := range files {
		if err := desktopProfile(one); err != nil {
			return err
		}
		if !processed {
			continue
		}
		img, err := pictureRead(one)
		if err != nil {
			return err
		}
		scale := float64(img.Bounds().Dx()) / frame.W
		if desktopRegion != "" {
			if img, err = pictureCrop(img, region, scale); err != nil {
				return err
			}
		}
		if measured {
			stats := pictureMeasure(img, pictureLimit)
			stats.Path = one
			if stats.Blank {
				blank = append(blank, one)
			}
			reply.Stats = &stats
		}
		full := img.Bounds().Dx()
		img = pictureShrink(img, desktopMaxSide)
		reply.Scale = round2(scale * float64(img.Bounds().Dx()) / float64(full))
		if desktopRegion != "" || desktopMaxSide > 0 {
			if err := pictureWrite(one, img); err != nil {
				return err
			}
		}
		if reply.Stats != nil {
			reply.Stats.Width, reply.Stats.Height = img.Bounds().Dx(), img.Bounds().Dy()
		}
		renders = append(renders, img)
	}
	if desktopBurst > 0 {
		moved := pictureCompare(renders, pictureLimit)
		reply.Motion = &moved.pictureDiff
		for index, one := range files {
			entry := desktopFrame{Path: one, AtMS: at[index], Blank: slices.Contains(blank, one)}
			if index > 0 && index-1 < len(moved.Steps) {
				entry.ChangedShare = moved.Steps[index-1]
			}
			reply.Frames = append(reply.Frames, entry)
		}
		if err := pictureWrite(file, pictureSheet(renders, pictureSheetCell)); err != nil {
			return err
		}
	}
	if against != nil {
		before, _, err := image.Decode(bytes.NewReader(against))
		if err != nil {
			return cli.Rejected(desktopAgainst+" is not a readable picture: "+err.Error(), "")
		}
		compared := pictureCompare([]*image.RGBA{pictureRGBA(before), renders[0]}, pictureLimit)
		reply.Diff = &compared.pictureDiff
	}
	if desktopDisplay == 0 && desktopBurst == 0 {
		if root, err := desktopTree(window, 0); err == nil {
			list, _ := desktopTargets(root, window.Frame)
			if desktopRegion != "" {
				list = clipTargets(list, &shown)
			}
			_ = writeJSON(mapFile(file), list)
		}
	}
	if machine(cmd.OutOrStdout()) || measured {
		if err := printValue(cmd.OutOrStdout(), reply); err != nil {
			return err
		}
	} else {
		cmd.Println(file)
	}
	if pictureFailBlank && len(blank) > 0 {
		return &cli.Error{Code: cli.ExitFailure, Message: "a blank render: " + strings.Join(blank, ", ")}
	}
	if pictureFailStill && (reply.Motion != nil && !reply.Motion.Changed || reply.Diff != nil && !reply.Diff.Changed) {
		return &cli.Error{Code: cli.ExitFailure, Message: "nothing changed in " + what}
	}
	return nil
}

func desktopRead(window desktopWindow, regionText string, find string) ([]pictureLine, error) {
	temp, err := os.MkdirTemp("", "nimon-text-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	file := filepath.Join(temp, "window.png")
	if err := desktopCapture(window, file); err != nil {
		return nil, err
	}
	img, err := pictureRead(file)
	if err != nil {
		return nil, err
	}
	scale := float64(img.Bounds().Dx()) / window.Frame.W
	origin := box{}
	if regionText != "" {
		region, err := parseRect(regionText)
		if err != nil {
			return nil, err
		}
		if img, err = pictureCrop(img, region, scale); err != nil {
			return nil, err
		}
		origin = box{X: math.Max(0, region.X), Y: math.Max(0, region.Y)}
		if err := pictureWrite(file, img); err != nil {
			return nil, err
		}
	}
	lines, err := pictureLines(file, find)
	if err != nil {
		return nil, err
	}
	return pictureLinesPlaced(lines, scale, origin), nil
}

func desktopPick(lines []pictureLine, wanted string) (pictureLine, error) {
	exact := []pictureLine{}
	for _, line := range lines {
		if strings.EqualFold(strings.TrimSpace(line.Text), wanted) {
			exact = append(exact, line)
		}
	}
	if len(exact) > 0 {
		lines = exact
	}
	if len(lines) == 1 {
		return lines[0], nil
	}
	if len(lines) == 0 {
		return pictureLine{}, cli.Refused("no text in the window matches "+wanted, "nimon desktop text <app> prints what is read")
	}
	places := []string{}
	for _, line := range lines {
		places = append(places, strconv.Quote(line.Text)+" at @"+ftoa(line.CX)+","+ftoa(line.CY))
	}
	return pictureLine{}, cli.Refused(strconv.Itoa(len(lines))+" texts match "+wanted+": "+strings.Join(places, ", "), "click one of the points, or narrow the text")
}

type desktopPointer struct {
	Action string
	From   [2]float64
	To     [2]float64
	Button string
	Clicks int
	Hold   time.Duration
	Steps  int
	Flags  uint64
}

func (p desktopPointer) args(window desktopWindow) []string {
	number := func(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }
	return []string{"mouse", strconv.Itoa(window.ID), p.Action, number(p.From[0]), number(p.From[1]), number(p.To[0]), number(p.To[1]),
		orDefault(p.Button, "left"), strconv.Itoa(max(1, p.Clicks)), strconv.FormatInt(p.Hold.Milliseconds(), 10), strconv.Itoa(max(1, p.Steps)), strconv.FormatUint(p.Flags, 10)}
}

func desktopPoint(text string) ([2]float64, error) {
	x, y, ok := parsePoint("@" + strings.TrimPrefix(text, "@"))
	if !ok {
		return [2]float64{}, cli.Rejected("a point is x,y in points of the window, got "+text, "")
	}
	return [2]float64{x, y}, nil
}

func desktopInputFlags() (uint64, error) {
	if _, err := mouseButton(desktopButton); err != nil {
		return 0, err
	}
	if desktopHold < 0 || desktopHold > desktopHoldCeiling {
		return 0, cli.Rejected("--hold is a duration up to "+desktopHoldCeiling.String()+", got "+desktopHold.String(), "")
	}
	var flags uint64
	for _, name := range desktopModifiers {
		modifier, found := modifierKeys[strings.ToLower(strings.TrimSpace(name))]
		if !found {
			return 0, cli.Rejected("a modifier is Alt, Control, ControlOrMeta, Meta or Shift, got "+name, "")
		}
		flags |= macFlags[modifier]
	}
	return flags, nil
}

func desktopSend(app string, pointer desktopPointer) (desktopActed, error) {
	var acted desktopActed
	window, err := desktopWindowFor(app, desktopWindowTitle)
	if err != nil {
		return acted, err
	}
	return acted, desktopCall(&acted, pointer.args(window)...)
}

func desktopClickAt(app string, target string) (desktopClicked, error) {
	flags, err := desktopInputFlags()
	if err != nil {
		return desktopClicked{}, err
	}
	pointer := desktopPointer{Action: "click", Button: desktopButton, Clicks: 1, Hold: desktopHold, Flags: flags}
	if desktopDouble {
		pointer.Clicks = 2
	}
	label := target
	x, y, point := parsePoint(target)
	window, err := desktopWindowFor(app, desktopWindowTitle)
	if err != nil {
		return desktopClicked{}, err
	}
	switch {
	case point:
		pointer.From = [2]float64{x, y}
	case desktopOCR:
		lines, err := desktopRead(window, "", target)
		if err != nil {
			return desktopClicked{}, err
		}
		line, err := desktopPick(lines, target)
		if err != nil {
			return desktopClicked{}, err
		}
		pointer.From, label = [2]float64{line.CX, line.CY}, "text "+strconv.Quote(line.Text)
	default:
		_, element, _, err := desktopResolve(app, desktopWindowTitle, target)
		if err != nil {
			return desktopClicked{}, err
		}
		pointer.From = [2]float64{element.Frame.X + element.Frame.W/2 - window.Frame.X, element.Frame.Y + element.Frame.H/2 - window.Frame.Y}
		label = element.label()
	}
	var acted desktopActed
	if err := desktopCall(&acted, pointer.args(window)...); err != nil {
		return desktopClicked{}, err
	}
	return desktopClicked{Element: label, Via: acted.Via, X: acted.X, Y: acted.Y}, nil
}

type desktopStroke struct {
	Code  int
	Flags uint64
	Text  string
}

var macModifierCodes = map[keyModifier]int{keyModifierShift: 0x38, keyModifierCtrl: 0x3B, keyModifierAlt: 0x3A, keyModifierMeta: 0x37}

func desktopKeys(keys string) (desktopStroke, error) {
	if modifier, found := modifierKeys[strings.ToLower(strings.TrimSpace(keys))]; found {
		return desktopStroke{Code: macModifierCodes[modifier], Flags: macFlags[modifier]}, nil
	}
	key, modifiers, _, err := parseKeys(keys)
	if err != nil {
		return desktopStroke{}, err
	}
	code, known := macKeys[key]
	if !known {
		return desktopStroke{}, cli.Rejected("no key code for "+keys+" on macOS", "")
	}
	stroke := desktopStroke{Code: code}
	for _, modifier := range modifiers {
		stroke.Flags |= macFlags[modifier]
	}
	text, named := macText[key]
	if !named {
		text = key
	}
	if shifted, found := macShifted[key]; found && stroke.Flags&macFlags[keyModifierShift] != 0 {
		text = shifted
	} else if !named && stroke.Flags&macFlags[keyModifierShift] != 0 {
		text = strings.ToUpper(key)
	}
	stroke.Text = text
	return stroke, nil
}

var desktopPressCmd = &cobra.Command{
	Use:         "press <app> <keys> [--hold duration] [--repeat n] [--background]",
	Short:       "Press a key or a chord such as Enter, w, Shift+w or Meta+S in a native app, held for --hold; the window is brought forward first",
	Example:     "  nimon desktop press Game w --hold 2s\n  nimon desktop press Slyed Meta+S",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		stroke, err := desktopKeys(args[1])
		if err != nil {
			return err
		}
		if _, err := desktopInputFlags(); err != nil {
			return err
		}
		if desktopRepeat < 1 || desktopRepeat > desktopRepeatCeiling || desktopHold*time.Duration(desktopRepeat) > desktopHoldCeiling {
			return cli.Rejected("--repeat is 1 to "+strconv.Itoa(desktopRepeatCeiling)+" and --hold times --repeat up to "+desktopHoldCeiling.String(), "")
		}
		window, err := desktopWindowFor(args[0], desktopWindowTitle)
		if err != nil {
			return err
		}
		focus := "front"
		if desktopBackground {
			focus = "background"
		}
		var acted desktopActed
		if err := desktopCall(&acted, "keys", strconv.Itoa(window.ID), strconv.Itoa(window.PID), strconv.Itoa(stroke.Code), strconv.FormatUint(stroke.Flags, 10), stroke.Text, strconv.FormatInt(desktopHold.Milliseconds(), 10), strconv.Itoa(desktopRepeat), focus); err != nil {
			return err
		}
		return desktopDone(cmd, map[string]any{"pressed": args[1], "held_ms": desktopHold.Milliseconds(), "times": desktopRepeat}, "pressed "+args[1])
	},
}

func desktopDone(cmd *cobra.Command, reply any, line string) error {
	if machine(cmd.OutOrStdout()) {
		return printValue(cmd.OutOrStdout(), reply)
	}
	cmd.Println(line)
	return nil
}

var desktopFocusCmd = &cobra.Command{
	Use:         "focus <app>",
	Short:       "Bring a window of a native app to the front",
	Example:     "  nimon desktop focus Slyed",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		window, err := desktopWindowFor(args[0], desktopWindowTitle)
		if err != nil {
			return err
		}
		var acted desktopActed
		if err := desktopCall(&acted, "focus", strconv.Itoa(window.ID)); err != nil {
			return err
		}
		return desktopDone(cmd, map[string]any{"focused": args[0], "window": window.Title}, args[0]+" is in front")
	},
}

func desktopPointed(cmd *cobra.Command, app string, pointer desktopPointer, points ...string) error {
	flags, err := desktopInputFlags()
	if err != nil {
		return err
	}
	pointer.Flags = flags
	for index, text := range points {
		point, err := desktopPoint(text)
		if err != nil {
			return err
		}
		if index == 0 {
			pointer.From = point
		} else {
			pointer.To = point
		}
	}
	acted, err := desktopSend(app, pointer)
	if err != nil {
		return err
	}
	return desktopDone(cmd, acted, pointer.Action+" done")
}

var desktopMoveCmd = &cobra.Command{
	Use:         "move <app> <x,y> [--steps n]",
	Short:       "Move the mouse to a point of a native app window, in points from its top left corner; the window is brought forward first",
	Example:     "  nimon desktop move Game 640,360 --steps 20",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return desktopPointed(cmd, args[0], desktopPointer{Action: "move", Steps: desktopSteps}, args[1])
	},
}

var desktopDragCmd = &cobra.Command{
	Use:         "drag <app> <from x,y> <to x,y> [--button --hold --steps --modifiers]",
	Short:       "Drag with the mouse between two points of a native app window, in points from its top left corner; the window is brought forward first",
	Example:     "  nimon desktop drag Game 200,300 500,300 --button right",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		return desktopPointed(cmd, args[0], desktopPointer{Action: "drag", Button: desktopButton, Hold: desktopHold, Steps: desktopSteps}, args[1], args[2])
	},
}

var desktopScrollCmd = &cobra.Command{
	Use:         "scroll <app> <dx,dy> [--at x,y]",
	Short:       "Turn the mouse wheel over a native app window by dx,dy pixels, a positive dy scrolls down, at the window centre or --at; the window is brought forward first",
	Example:     "  nimon desktop scroll Slyed 0,400",
	Annotations: map[string]string{"mcp": "write"},
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		by, err := desktopPoint(args[1])
		if err != nil {
			return err
		}
		at := desktopAt
		if at == "" {
			window, err := desktopWindowFor(args[0], desktopWindowTitle)
			if err != nil {
				return err
			}
			at = ftoa(window.Frame.W/2) + "," + ftoa(window.Frame.H/2)
		}
		return desktopPointed(cmd, args[0], desktopPointer{Action: "scroll", To: by}, at)
	},
}

var desktopTextCmd = &cobra.Command{
	Use:         "text <app> [--find s|/re/] [--region x,y,w,h]",
	Short:       "Read the text of a native app window from its pixels through the macOS Vision framework, for apps with no accessibility tree: text, confidence, box and centre in points of the window; with --find only the matches, exit 1 when there is none",
	Example:     "  nimon desktop text Game\n  nimon desktop text Game --find \"New game\"",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		window, err := desktopWindowFor(args[0], desktopWindowTitle)
		if err != nil {
			return err
		}
		lines, err := desktopRead(window, desktopRegion, desktopSought)
		if err != nil {
			return err
		}
		if err := printValue(cmd.OutOrStdout(), lines); err != nil {
			return err
		}
		if desktopSought != "" && len(lines) == 0 {
			return &cli.Error{Code: cli.ExitFailure, Message: "no text in " + args[0] + " matches " + desktopSought}
		}
		return nil
	},
}

type desktopRequest struct {
	App     string `json:"app"`
	Window  string `json:"window,omitempty"`
	Target  string `json:"target,omitempty"`
	Text    string `json:"text,omitempty"`
	Menu    string `json:"menu,omitempty"`
	Item    string `json:"item,omitempty"`
	Visible bool   `json:"visible,omitempty"`
	Enabled bool   `json:"enabled,omitempty"`
	Not     bool   `json:"not,omitempty"`
	Exact   bool   `json:"exact,omitempty"`
	Keys    string `json:"keys,omitempty"`
	Timeout string `json:"timeout,omitempty"`
}

type desktopClicked struct {
	Element string  `json:"element"`
	Via     string  `json:"via"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

type desktopHeld struct {
	Element string `json:"element"`
	Frame   box    `json:"frame"`
	Enabled bool   `json:"enabled"`
	Focused bool   `json:"focused"`
}

func desktopClick(request desktopRequest) (desktopClicked, error) {
	limit, err := patience(request.Timeout)
	if err != nil {
		return desktopClicked{}, err
	}
	deadline := time.Now().Add(limit)
	for {
		window, element, path, err := desktopResolve(request.App, request.Window, request.Target)
		if err != nil {
			return desktopClicked{}, err
		}
		var acted desktopActed
		err = desktopCall(&acted, "click", strconv.Itoa(window.ID), path)
		if err == nil {
			return desktopClicked{Element: element.label(), Via: acted.Via, X: acted.X, Y: acted.Y}, nil
		}
		if !strings.Contains(err.Error(), desktopNotDelivered) {
			return desktopClicked{}, err
		}
		if time.Now().After(deadline) {
			return desktopClicked{}, &cli.Error{Code: cli.ExitCode(err), Message: err.Error() + ": " + request.App + " did not take the press within " + limit.String()}
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func desktopType(request desktopRequest) error {
	window, err := desktopWindowFor(request.App, request.Window)
	if err != nil {
		return err
	}
	var acted desktopActed
	return desktopCall(&acted, "type", strconv.Itoa(window.PID), request.Text)
}

var macKeys = map[string]int{
	"a": 0x00, "s": 0x01, "d": 0x02, "f": 0x03, "h": 0x04, "g": 0x05, "z": 0x06, "x": 0x07, "c": 0x08, "v": 0x09,
	"b": 0x0B, "q": 0x0C, "w": 0x0D, "e": 0x0E, "r": 0x0F, "y": 0x10, "t": 0x11, "1": 0x12, "2": 0x13, "3": 0x14,
	"4": 0x15, "6": 0x16, "5": 0x17, "=": 0x18, "9": 0x19, "7": 0x1A, "-": 0x1B, "8": 0x1C, "0": 0x1D, "]": 0x1E,
	"o": 0x1F, "u": 0x20, "[": 0x21, "i": 0x22, "p": 0x23, "l": 0x25, "j": 0x26, "'": 0x27, "k": 0x28, ";": 0x29,
	"\\": 0x2A, ",": 0x2B, "/": 0x2C, "n": 0x2D, "m": 0x2E, ".": 0x2F, "`": 0x32, " ": 0x31,
	kb.Enter: 0x24, kb.Tab: 0x30, kb.Backspace: 0x33, kb.Escape: 0x35, kb.Delete: 0x75,
	kb.Home: 0x73, kb.End: 0x77, kb.PageUp: 0x74, kb.PageDown: 0x79,
	kb.ArrowLeft: 0x7B, kb.ArrowRight: 0x7C, kb.ArrowDown: 0x7D, kb.ArrowUp: 0x7E,
	kb.F1: 0x7A, kb.F2: 0x78, kb.F3: 0x63, kb.F4: 0x76, kb.F5: 0x60, kb.F6: 0x61,
	kb.F7: 0x62, kb.F8: 0x64, kb.F9: 0x65, kb.F10: 0x6D, kb.F11: 0x67, kb.F12: 0x6F,
}

var macFlags = map[keyModifier]uint64{keyModifierShift: 0x20000, keyModifierCtrl: 0x40000, keyModifierAlt: 0x80000, keyModifierMeta: 0x100000}

var macText = map[string]string{
	kb.Enter: "\r", kb.Tab: "\t", kb.Backspace: "\x7f", kb.Escape: "\x1b", kb.Delete: "\uF728",
	kb.Home: "\uF729", kb.End: "\uF72B", kb.PageUp: "\uF72C", kb.PageDown: "\uF72D",
	kb.ArrowUp: "\uF700", kb.ArrowDown: "\uF701", kb.ArrowLeft: "\uF702", kb.ArrowRight: "\uF703",
	kb.F1: "\uF704", kb.F2: "\uF705", kb.F3: "\uF706", kb.F4: "\uF707", kb.F5: "\uF708", kb.F6: "\uF709",
	kb.F7: "\uF70A", kb.F8: "\uF70B", kb.F9: "\uF70C", kb.F10: "\uF70D", kb.F11: "\uF70E", kb.F12: "\uF70F",
}

var macShifted = map[string]string{
	"1": "!", "2": "@", "3": "#", "4": "$", "5": "%", "6": "^", "7": "&", "8": "*", "9": "(", "0": ")",
	"-": "_", "=": "+", "[": "{", "]": "}", "\\": "|", ";": ":", "'": "\"", ",": "<", ".": ">", "/": "?", "`": "~",
}

func desktopPress(request desktopRequest) error {
	key, modifiers, _, err := parseKeys(request.Keys)
	if err != nil {
		return err
	}
	window, err := desktopWindowFor(request.App, request.Window)
	if err != nil {
		return err
	}
	var flags uint64
	for _, modifier := range modifiers {
		flags |= macFlags[modifier]
	}
	text, named := macText[key]
	if !named {
		text = key
	}
	if shifted, found := macShifted[key]; found && flags&macFlags[keyModifierShift] != 0 {
		text = shifted
	} else if !named && flags&macFlags[keyModifierShift] != 0 {
		text = strings.ToUpper(key)
	}
	var acted desktopActed
	return desktopCall(&acted, "press", strconv.Itoa(window.PID), strconv.Itoa(macKeys[key]), strconv.FormatUint(flags, 10), text)
}

func desktopMenu(request desktopRequest) error {
	window, err := desktopWindowFor(request.App, request.Window)
	if err != nil {
		return err
	}
	var acted desktopActed
	return desktopCall(&acted, "menu", strconv.Itoa(window.PID), request.Menu, request.Item)
}

func desktopExpect(request desktopRequest) (desktopHeld, error) {
	window, err := desktopWindowFor(request.App, request.Window)
	if err != nil {
		return desktopHeld{}, err
	}
	root, err := desktopTree(window, 0)
	if err != nil {
		return desktopHeld{}, err
	}
	failed := func(actual string) error {
		return &cli.Error{Code: cli.ExitFailure, Message: "expect " + request.Target + " in " + request.App + " does not hold: " + actual}
	}
	element, _, found := desktopFind(root, request.Target)
	if !found {
		return desktopHeld{}, failed("not in the tree")
	}
	if request.Text != "" {
		holds, err := matchText(element.Title+"\n"+element.Value, request.Text, textMatch{substring: true})
		if request.Exact && err == nil {
			holds, err = matchText(element.Title, request.Text, textMatch{normalize: true})
			if value, valueErr := matchText(element.Value, request.Text, textMatch{normalize: true}); err == nil && !holds {
				holds, err = value, valueErr
			}
		}
		if err != nil {
			return desktopHeld{}, err
		}
		if !holds {
			return desktopHeld{}, failed("the text is " + strconv.Quote(element.name()))
		}
	}
	if shown := root.Frame.intersect(element.Frame); request.Visible && (shown.W <= 0 || shown.H <= 0) {
		return desktopHeld{}, failed("its frame " + ftoa(element.Frame.W) + "x" + ftoa(element.Frame.H) + " at " + ftoa(element.Frame.X) + "," + ftoa(element.Frame.Y) + " is not inside the window")
	}
	if request.Enabled && !element.Enabled {
		return desktopHeld{}, failed("it is disabled")
	}
	return desktopHeld{Element: element.label(), Frame: element.Frame, Enabled: element.Enabled, Focused: element.Focused}, nil
}

func desktopExpectRetried(request desktopRequest) (desktopHeld, error) {
	limit, err := patience(request.Timeout)
	if err != nil {
		return desktopHeld{}, err
	}
	deadline := time.Now().Add(limit)
	for {
		held, err := desktopExpect(request)
		var failure *cli.Error
		assertion := errors.As(err, &failure) && failure.Code == cli.ExitFailure
		if (err == nil && !request.Not) || (assertion && request.Not) {
			return held, nil
		}
		if time.Now().After(deadline) {
			if err == nil {
				return held, &cli.Error{Code: cli.ExitFailure, Message: "expect " + request.Target + " in " + request.App + " holds, and was expected not to"}
			}
			return held, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func init() {
	desktopCmd.PersistentFlags().StringVar(&desktopWindowTitle, "window", "", "the window whose title holds this, the frontmost window of the app by default")
	desktopShotCmd.Flags().StringVar(&desktopOut, "out", "", "write the png to this path instead of <store>/<app>/shots")
	desktopShotCmd.Flags().StringVar(&desktopRegion, "region", "", "only x,y,w,h of the window or display, in points from its top left corner")
	desktopShotCmd.Flags().IntVar(&desktopDisplay, "display", 0, "capture a whole display instead of a window, 1 is the main one; takes no app")
	desktopShotCmd.Flags().IntVar(&desktopMaxSide, "max-side", 0, "scale the png down so its longer side is at most this many pixels")
	desktopShotCmd.Flags().IntVar(&desktopBurst, "burst", 0, "capture this many frames, 2 to 60, as <file>-01.png onward, and <file>.png as their contact sheet; the json carries what changed between them")
	desktopShotCmd.Flags().DurationVar(&desktopBurstInterval, "interval", desktopBurstDefault, "how far apart the frames of --burst start, as fast as the capture allows when shorter than one capture")
	desktopShotCmd.Flags().BoolVar(&desktopStats, "stats", false, "add statistics of the picture to the json, as image stats prints them")
	desktopShotCmd.Flags().StringVar(&desktopAgainst, "against", "", "an earlier png taken with the same flags; the json carries what changed since")
	desktopShotCmd.Flags().BoolVar(&pictureFailBlank, "fail-blank", false, "exit 1 when a capture is blank or one solid colour")
	desktopShotCmd.Flags().BoolVar(&pictureFailStill, "fail-still", false, "exit 1 when nothing changed across --burst or since --against")
	pictureLimitFlags(desktopShotCmd, true, true)
	desktopClickCmd.Flags().BoolVar(&desktopOCR, "ocr", false, "find the target as text read from the pixels and click its centre, for an app with no accessibility tree")
	desktopClickCmd.Flags().BoolVar(&desktopDouble, "double", false, "double click, by a mouse event")
	for _, command := range []*cobra.Command{desktopClickCmd, desktopDragCmd} {
		command.Flags().StringVar(&desktopButton, "button", "left", "left, right or middle, by a mouse event")
		command.Flags().DurationVar(&desktopHold, "hold", 0, "how long the button is held down before it is released or dragged, by a mouse event")
		command.Flags().StringSliceVar(&desktopModifiers, "modifiers", nil, "keys held through the mouse event: Alt, Control, Meta, Shift")
	}
	desktopMoveCmd.Flags().IntVar(&desktopSteps, "steps", 1, "how many mouse move events the way is split into")
	desktopDragCmd.Flags().IntVar(&desktopSteps, "steps", 20, "how many mouse move events the way is split into")
	desktopScrollCmd.Flags().StringVar(&desktopAt, "at", "", "the point x,y of the window the wheel turns over, its centre by default")
	desktopPressCmd.Flags().DurationVar(&desktopHold, "hold", 0, "how long the key is held down, up to 30s")
	desktopPressCmd.Flags().IntVar(&desktopRepeat, "repeat", 1, "how many times the key is pressed")
	desktopPressCmd.Flags().BoolVar(&desktopBackground, "background", false, "send the key to the app process without bringing the window forward, which games ignore")
	desktopTextCmd.Flags().StringVar(&desktopRegion, "region", "", "read only x,y,w,h of the window, in points from its top left corner")
	desktopTextCmd.Flags().StringVar(&desktopSought, "find", "", "only the text holding this, ignoring case, with the box of the match, or lines matching /pattern/; exit 1 when nothing does")
	desktopTreeCmd.Flags().IntVar(&desktopDepth, "depth", 0, "how many levels of the tree to read, the whole tree by default")
	desktopDesignCmd.Flags().StringVar(&desktopTokensFile, "tokens", "", "a json of colors, radii, sizes and spacing; every sampled colour and measured gap off a token is a finding")
	desktopDesignCmd.Flags().Float64Var(&desktopStep, "step", desktopStepDefault, "the base step in points a gap between siblings is held to")
	desktopDesignCmd.Flags().DurationVar(&desktopInterval, "interval", desktopMotionInterval, "how long apart the two captures of the motion check are taken")
	desktopExpectCmd.Flags().StringVar(&desktopExpectText, "text", "", "the title or value of the element contains this, or matches /pattern/")
	desktopExpectCmd.Flags().BoolVar(&desktopVisible, "visible", false, "the element has a size and its frame is inside the window")
	desktopExpectCmd.Flags().BoolVar(&desktopEnabled, "enabled", false, "the element is enabled")
	ops["desktop.windows"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[desktopRequest](payload)
		if err != nil {
			return nil, err
		}
		return desktopWindows(request.App)
	}
	ops["desktop.tree"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[desktopRequest](payload)
		if err != nil {
			return nil, err
		}
		window, err := desktopWindowFor(request.App, request.Window)
		if err != nil {
			return nil, err
		}
		return desktopTree(window, 0)
	}
	ops["desktop.click"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[desktopRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("desktop click", request.App, request.Target)
		return desktopClick(request)
	}
	ops["desktop.type"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[desktopRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("desktop type", request.App, request.Text)
		return map[string]string{"typed": request.Text}, desktopType(request)
	}
	ops["desktop.press"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[desktopRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("desktop press", request.App, request.Keys)
		return map[string]string{"pressed": request.Keys}, desktopPress(request)
	}
	ops["desktop.menu"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[desktopRequest](payload)
		if err != nil {
			return nil, err
		}
		s.step("desktop menu", request.App, request.Menu+" "+request.Item)
		return map[string]string{"menu": request.Menu, "item": request.Item}, desktopMenu(request)
	}
	ops["desktop.expect"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[desktopRequest](payload)
		if err != nil {
			return nil, err
		}
		return desktopExpectRetried(request)
	}
	desktopCmd.AddCommand(desktopWindowsCmd, desktopShotCmd, desktopTreeCmd, desktopClickCmd, desktopTypeCmd, desktopMenuCmd, desktopDesignCmd, desktopExpectCmd, desktopTextCmd, desktopPressCmd, desktopFocusCmd, desktopMoveCmd, desktopDragCmd, desktopScrollCmd)
	rootCmd.AddCommand(desktopCmd)
}
