package nimonstrate

import (
	"strings"
	"testing"
)

func TestA11yContrastHoldsNormalTextTo4Point5AndLargeTextTo3(t *testing.T) {
	white := a11yColour{R: 255, G: 255, B: 255, A: 1}
	grey := a11yColour{R: 170, G: 170, B: 170, A: 1}
	mid := a11yColour{R: 136, G: 136, B: 136, A: 1}
	ink := a11yColour{R: 17, G: 17, B: 17, A: 1}
	frame := box{X: 8, Y: 16, W: 300, H: 18}
	texts := []a11yText{
		{Selector: "#faint", Box: frame, Text: "Faint", Colour: grey, Backgrounds: []a11yColour{white}, Size: 16},
		{Selector: "#strong", Box: frame, Text: "Strong", Colour: ink, Backgrounds: []a11yColour{white}, Size: 16},
		{Selector: "#mid", Box: frame, Text: "Mid", Colour: mid, Backgrounds: []a11yColour{white}, Size: 16},
		{Selector: "#large", Box: frame, Text: "Large", Colour: mid, Backgrounds: []a11yColour{white}, Size: 24},
		{Selector: "#bold", Box: frame, Text: "Bold", Colour: mid, Backgrounds: []a11yColour{white}, Size: 18.66, Bold: true},
		{Selector: "#bold-small", Box: frame, Text: "Bold small", Colour: mid, Backgrounds: []a11yColour{white}, Size: 18, Bold: true},
		{Selector: "#large-faint", Box: frame, Text: "Large faint", Colour: grey, Backgrounds: []a11yColour{white}, Size: 32},
		{Selector: "#canvas", Box: frame, Text: "Canvas", Colour: grey, Size: 16},
	}

	findings := a11yContrast(texts)
	found := map[string]a11yFinding{}
	for _, finding := range findings {
		found[finding.Selector] = finding
	}
	if len(findings) != 5 || found["#faint"].Number != 2.32 || found["#mid"].Number != 3.54 || found["#bold-small"].Number != 3.54 || found["#large-faint"].Number != 2.32 || found["#canvas"].Number != 2.32 {
		t.Fatalf("#aaa at any size, and #888 under 24 px or 18.66 px bold, are the findings: %+v", findings)
	}
	faint := found["#faint"]
	if faint.Rule != "text contrast" || faint.Box == nil || *faint.Box != frame || faint.Detail != `#aaaaaa on #ffffff is 2.32:1, needs 4.5:1 at 16 px for "Faint"` {
		t.Fatalf("a finding carries the rule, the box, the ratio and both colours: %+v", faint)
	}
	if detail := found["#large-faint"].Detail; !strings.Contains(detail, "needs 3:1 at 32 px") {
		t.Fatalf("large text is held to 3:1: %s", detail)
	}
}

func TestA11yContrastComposesTranslucentLayersIntoTheEffectiveBackground(t *testing.T) {
	texts := []a11yText{
		{Selector: "#veil", Text: "Veil", Colour: a11yColour{R: 119, G: 119, B: 119, A: 1}, Backgrounds: []a11yColour{{A: 0.5}, {R: 255, G: 255, B: 255, A: 1}}, Size: 16},
		{Selector: "#ghost", Text: "Ghost", Colour: a11yColour{A: 0.4}, Backgrounds: []a11yColour{{R: 255, G: 255, B: 255, A: 1}}, Size: 16},
		{Selector: "#dark", Text: "Dark", Colour: a11yColour{R: 255, G: 255, B: 255, A: 1}, Backgrounds: []a11yColour{{A: 0.5}, {R: 17, G: 17, B: 17, A: 1}}, Size: 16},
	}

	findings := a11yContrast(texts)
	if len(findings) != 2 || findings[0].Selector != "#veil" || findings[0].Detail != `#777777 on #808080 is 1.13:1, needs 4.5:1 at 16 px for "Veil"` || findings[1].Selector != "#ghost" || findings[1].Detail != `#999999 on #ffffff is 2.85:1, needs 4.5:1 at 16 px for "Ghost"` {
		t.Fatalf("half black over white is #808080 and 40%% black text on white is #999999: %+v", findings)
	}
}

func TestA11yControlsUnder24By24AreFlaggedAndInlineLinksAreNot(t *testing.T) {
	small := box{X: 8, Y: 40, W: 40, H: 18}
	controls := []a11yControl{
		{Selector: "#small", Box: small},
		{Selector: "#narrow", Box: box{X: 8, Y: 80, W: 20, H: 44}},
		{Selector: "#fine", Box: box{X: 8, Y: 140, W: 24, H: 24}},
		{Selector: "p > a", Box: box{X: 60, Y: 200, W: 30, H: 17}, Inline: true},
	}

	findings := a11yControls(controls)
	if len(findings) != 2 || findings[0].Selector != "#small" || findings[0].Number != 18 || findings[1].Selector != "#narrow" || findings[1].Number != 20 {
		t.Fatalf("the 40 x 18 and the 20 x 44 control are the findings: %+v", findings)
	}
	if findings[0].Rule != "control size" || findings[0].Box == nil || *findings[0].Box != small || findings[0].Detail != "40.00 x 18.00 css px, under 24 by 24" {
		t.Fatalf("a finding carries the rule, the box and the shorter side: %+v", findings[0])
	}
}
