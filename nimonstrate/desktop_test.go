package nimonstrate

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
)

func desktopFixture(children ...desktopElement) desktopElement {
	return desktopElement{Role: "AXWindow", Title: "Fixture", Frame: box{X: 100, Y: 100, W: 400, H: 300}, Enabled: true, Children: children}
}

func desktopRender(window box, scale int, ground color.Color, paint map[box]color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, int(window.W)*scale, int(window.H)*scale))
	draw.Draw(img, img.Bounds(), image.NewUniform(ground), image.Point{}, draw.Src)
	for frame, colour := range paint {
		area := image.Rect(int(frame.X-window.X)*scale, int(frame.Y-window.Y)*scale, int(frame.X+frame.W-window.X)*scale, int(frame.Y+frame.H-window.Y)*scale)
		draw.Draw(img, area, image.NewUniform(colour), image.Point{}, draw.Src)
	}
	return img
}

func findingsOf(findings []desktopFinding, check string) []desktopFinding {
	var kept []desktopFinding
	for _, finding := range findings {
		if finding.Check == check {
			kept = append(kept, finding)
		}
	}
	return kept
}

func TestDesktopClippedTextIsMeasuredAgainstItsParent(t *testing.T) {
	label := desktopElement{Role: "AXStaticText", Value: "A long label", Frame: box{X: 120, Y: 120, W: 110, H: 16}}
	fits := desktopElement{Role: "AXStaticText", Value: "Fits", Frame: box{X: 120, Y: 160, W: 60, H: 16}}
	scrolled := desktopElement{Role: "AXScrollArea", Frame: box{X: 300, Y: 120, W: 100, H: 100}, Children: []desktopElement{
		{Role: "AXTextArea", Value: "scrolls", Frame: box{X: 300, Y: 120, W: 100, H: 900}},
	}}
	root := desktopFixture(
		desktopElement{Role: "AXGroup", Frame: box{X: 120, Y: 120, W: 100, H: 16}, Children: []desktopElement{label}},
		desktopElement{Role: "AXGroup", Frame: box{X: 120, Y: 160, W: 100, H: 16}, Children: []desktopElement{fits}},
		scrolled,
	)

	findings := desktopClipped(root)
	if len(findings) != 1 || findings[0].Number != 10 || findings[0].Element != `AXStaticText "A long label"` || findings[0].Frame != label.Frame {
		t.Fatalf("the label 10 pt past its parent is the one finding: %+v", findings)
	}
}

func TestDesktopOverlapSkipsSiblingsThatHoldEachOther(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXButton", Title: "One", Frame: box{X: 120, Y: 120, W: 80, H: 28}},
		desktopElement{Role: "AXButton", Title: "Two", Frame: box{X: 190, Y: 120, W: 80, H: 28}},
		desktopElement{Role: "AXImage", Frame: box{X: 120, Y: 200, W: 200, H: 80}},
		desktopElement{Role: "AXButton", Title: "Inside", Frame: box{X: 130, Y: 210, W: 80, H: 28}},
	)

	findings := desktopOverlaps(root)
	if len(findings) != 1 || findings[0].Number != 280 || findings[0].Element != `AXButton "Two"` {
		t.Fatalf("the two buttons sharing 10 x 28 pt are the one overlap: %+v", findings)
	}
}

func TestDesktopControlsUnder24PointsAreFlagged(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXButton", Title: "Small", Frame: box{X: 120, Y: 120, W: 60, H: 20}},
		desktopElement{Role: "AXButton", Title: "Fine", Frame: box{X: 120, Y: 160, W: 60, H: 24}},
		desktopElement{Role: "AXButton", Subrole: "AXCloseButton", Frame: box{X: 108, Y: 108, W: 14, H: 16}},
		desktopElement{Role: "AXStaticText", Value: "text", Frame: box{X: 120, Y: 200, W: 60, H: 14}},
		desktopElement{Role: "AXButton", Title: "Scrolled away", Frame: box{X: 120, Y: 900, W: 60, H: 10}},
	)

	findings := desktopSmall(root)
	if len(findings) != 1 || findings[0].Number != 20 || findings[0].Element != `AXButton "Small"` {
		t.Fatalf("the 20 pt button is the one finding: %+v", findings)
	}
}

func TestDesktopSpacingIsHeldToTheStepOrTheTokens(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXButton", Title: "A", Frame: box{X: 120, Y: 120, W: 60, H: 28}},
		desktopElement{Role: "AXButton", Title: "B", Frame: box{X: 188, Y: 120, W: 60, H: 28}},
		desktopElement{Role: "AXButton", Title: "C", Frame: box{X: 254, Y: 120, W: 60, H: 28}},
		desktopElement{Role: "AXButton", Title: "Far", Frame: box{X: 421, Y: 120, W: 60, H: 28}},
		desktopElement{Role: "AXButton", Title: "Under", Frame: box{X: 120, Y: 160, W: 60, H: 28}},
	)

	findings := desktopSpacing(root, 4, desktopTokens{})
	if len(findings) != 1 || findings[0].Number != 6 || findings[0].Element != `AXButton "C"` || findings[0].Check != "spacing step" {
		t.Fatalf("the 6 pt gap is off the 4 pt step, 8 and 12 are on it and 107 is no spacing: %+v", findings)
	}

	if findings := desktopSpacing(root, 3, desktopTokens{}); len(findings) != 1 || findings[0].Number != 8 {
		t.Fatalf("--step 3 holds 6 and 12 and flags 8: %+v", findings)
	}

	findings = desktopSpacing(root, 4, desktopTokens{Spacing: map[string]float64{"s": 6, "m": 12}})
	if len(findings) != 1 || findings[0].Number != 8 || findings[0].Check != "spacing token" || findings[0].Element != `AXButton "B"` {
		t.Fatalf("with tokens of 6 and 12 the 8 pt gap is the finding: %+v", findings)
	}
}

func TestDesktopAlignmentFlagsOneToThreePoints(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXButton", Title: "A", Frame: box{X: 120, Y: 120, W: 60, H: 28}},
		desktopElement{Role: "AXButton", Title: "Off", Frame: box{X: 188, Y: 122, W: 60, H: 28}},
		desktopElement{Role: "AXStaticText", Value: "Centred", Frame: box{X: 256, Y: 128, W: 60, H: 16}},
		desktopElement{Role: "AXButton", Title: "Stacked", Frame: box{X: 120, Y: 200, W: 90, H: 28}},
	)

	findings := desktopMisaligned(root)
	if len(findings) != 1 || findings[0].Number != 2 || findings[0].Element != `AXButton "Off"` {
		t.Fatalf("the button 2 pt down is the one finding, a centred label and a shared left edge are aligned: %+v", findings)
	}
}

func TestDesktopContrastIsSampledFromTheRender(t *testing.T) {
	faint := desktopElement{Role: "AXStaticText", Value: "Faint", Frame: box{X: 120, Y: 120, W: 100, H: 20}}
	strong := desktopElement{Role: "AXStaticText", Value: "Strong", Frame: box{X: 120, Y: 160, W: 100, H: 20}}
	blank := desktopElement{Role: "AXStaticText", Value: "Blank", Frame: box{X: 120, Y: 200, W: 100, H: 20}}
	root := desktopFixture(faint, strong, blank)
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	img := desktopRender(root.Frame, 2, white, map[box]color.Color{
		{X: 130, Y: 124, W: 40, H: 6}: color.RGBA{R: 170, G: 170, B: 170, A: 255},
		{X: 130, Y: 164, W: 40, H: 6}: color.RGBA{R: 17, G: 17, B: 17, A: 255},
	})

	findings, err := desktopColours(root, img, desktopTokens{})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Check != "contrast" || findings[0].Number != 2.32 || findings[0].Detail != "#aaaaaa on #ffffff is 2.32:1, under 4.50:1" {
		t.Fatalf("#aaaaaa on white is the one text under 4.5: %+v", findings)
	}

	findings, err = desktopColours(root, img, desktopTokens{Colors: map[string]string{"ink": "#111111", "paper": "#fcfcfc"}})
	if err != nil {
		t.Fatal(err)
	}
	off := findingsOf(findings, "colour token")
	if len(off) != 1 || off[0].Number != 82 || off[0].Element != `AXStaticText "Faint"` {
		t.Fatalf("#aaaaaa is 82 from the nearest token and white is within tolerance of paper: %+v", off)
	}

	if _, err := desktopColours(root, img, desktopTokens{Colors: map[string]string{"ink": "black"}}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("a colour token that is not #rrggbb exits %d, not 2", cli.ExitCode(err))
	}
}

func TestDesktopMotionIsTheShareOfPixelsThatChangedBetweenTwoCaptures(t *testing.T) {
	root := desktopFixture()
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	still := desktopRender(root.Frame, 2, white, nil)
	caret := desktopRender(root.Frame, 2, white, map[box]color.Color{
		{X: 120, Y: 120, W: 1, H: 16}: color.RGBA{R: 17, G: 17, B: 17, A: 255},
	})
	dimmed := desktopRender(root.Frame, 2, color.RGBA{R: 250, G: 250, B: 250, A: 255}, nil)
	spinner := desktopRender(root.Frame, 2, white, map[box]color.Color{
		{X: 200, Y: 200, W: 40, H: 30}: color.RGBA{R: 17, G: 17, B: 17, A: 255},
	})

	for name, later := range map[string]image.Image{"the same render": still, "a caret of 0.01%": caret, "a shift of 5 of 255": dimmed} {
		if findings := desktopMoved(root, still, later, desktopMotionInterval); len(findings) != 0 {
			t.Fatalf("%s is within the tolerance: %+v", name, findings)
		}
	}

	findings := desktopMoved(root, still, spinner, desktopMotionInterval)
	if len(findings) != 1 || findings[0].Check != "motion" || findings[0].Number != 1 || findings[0].Element != `AXWindow "Fixture"` || findings[0].Frame != root.Frame || findings[0].Detail != "1.00% of the render, 4800 px, changed in 500ms with reduce motion on" {
		t.Fatalf("a 40 x 30 pt region of a 400 x 300 pt window is 1%% of the render: %+v", findings)
	}

	resized := desktopRender(box{X: 100, Y: 100, W: 300, H: 300}, 2, white, nil)
	if findings := desktopMoved(root, still, resized, desktopMotionInterval); len(findings) != 1 || findings[0].Number != 100 {
		t.Fatalf("a render that changed size is one finding of 100%%: %+v", findings)
	}
}

func TestDesktopChecksReturnNoFindingOnACleanWindow(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXButton", Title: "Save", Frame: box{X: 120, Y: 120, W: 80, H: 28}},
		desktopElement{Role: "AXButton", Title: "Cancel", Frame: box{X: 208, Y: 120, W: 80, H: 28}},
	)
	img := desktopRender(root.Frame, 2, color.RGBA{R: 255, G: 255, B: 255, A: 255}, nil)

	findings, err := desktopChecks(root, img, desktopStepDefault, desktopTokens{})
	if err != nil || findings == nil || len(findings) != 0 {
		t.Fatalf("a clean window has an empty list of findings: %+v %v", findings, err)
	}
}

func TestDesktopFindResolvesARoleAndNameOrAText(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXStaticText", Value: "Save changes", Frame: box{X: 120, Y: 120, W: 80, H: 16}},
		desktopElement{Role: "AXGroup", Frame: box{X: 120, Y: 160, W: 200, H: 28}, Children: []desktopElement{
			{Role: "AXButton", Title: "Save all", Frame: box{X: 120, Y: 160, W: 80, H: 28}},
			{Role: "AXButton", Title: "Save", Frame: box{X: 208, Y: 160, W: 80, H: 28}},
		}},
	)

	for target, wanted := range map[string]string{"button:Save": "1.1", "AXButton:save a": "1.0", "Save changes": "0", "save": "1.1", "changes": "0", "Ratio 16:9": ""} {
		_, path, found := desktopFind(root, target)
		if found != (wanted != "") || path != wanted {
			t.Fatalf("%q resolves to %q, wanted %q", target, path, wanted)
		}
	}
}

func TestDesktopFindFallsBackToTheValueOfATitledElement(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXStaticText", Title: "Edit field", Value: "12", Frame: box{X: 120, Y: 120, W: 80, H: 16}},
	)

	for target, wanted := range map[string]bool{"statictext:12": true, "statictext:Edit field": true, "statictext:1": false, "button:12": false} {
		if _, _, found := desktopFind(root, target); found != wanted {
			t.Fatalf("%q is found %v, wanted %v", target, found, wanted)
		}
	}
}

func TestDesktopDesignRejectsUnreadableInputBeforeItReachesTheApp(t *testing.T) {
	home := pinHome(t)

	if code, _, errOut := runCLI(t, "desktop", "design", "Fixture", "--tokens", filepath.Join(home, "none.json")); code != cli.ExitRejected {
		t.Fatalf("a missing tokens file exits %d, not 2: %s", code, errOut)
	}
	broken := filepath.Join(home, "broken.json")
	if err := os.WriteFile(broken, []byte(`{"colors": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "desktop", "design", "Fixture", "--tokens", broken); code != cli.ExitRejected {
		t.Fatalf("a tokens file that is not json exits %d, not 2: %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "desktop", "design", "Fixture", "--step", "0"); code != cli.ExitRejected {
		t.Fatalf("--step 0 exits %d, not 2: %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "desktop", "design", "Fixture", "--interval", "0s"); code != cli.ExitRejected {
		t.Fatalf("--interval 0s exits %d, not 2: %s", code, errOut)
	}
	if code, _, _ := runCLI(t, "desktop", "expect", "Fixture"); code != cli.ExitRejected {
		t.Fatalf("expect without a target exits %d, not 2", code)
	}
}

func TestDesktopOutlinePrintsOneLinePerElement(t *testing.T) {
	root := desktopFixture(
		desktopElement{Role: "AXButton", Subrole: "AXCloseButton", Title: "Close", Frame: box{X: 108, Y: 108, W: 14, H: 16}, Enabled: true, Focused: true},
		desktopElement{Role: "AXTextField", Value: "draft", Frame: box{X: 120, Y: 160, W: 80, H: 24}},
	)

	var out strings.Builder
	desktopOutline(&out, root, 0)
	wanted := "AXWindow \"Fixture\" 100.00,100.00 400.00x300.00\n" +
		"  AXButton AXCloseButton \"Close\" 108.00,108.00 14.00x16.00 focused\n" +
		"  AXTextField = \"draft\" 120.00,160.00 80.00x24.00 disabled\n"
	if out.String() != wanted {
		t.Fatalf("the outline reads:\n%s", out.String())
	}
}
