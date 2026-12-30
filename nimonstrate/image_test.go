package nimonstrate

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
)

func pictureFixture(ground color.Color, paint map[box]color.Color) *image.RGBA {
	return pictureRGBA(desktopRender(box{W: 200, H: 100}, 1, ground, paint))
}

var (
	pictureBlack = color.RGBA{A: 255}
	pictureWhite = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

func TestPictureStatisticsTellABlankRenderFromADrawnOne(t *testing.T) {
	blank := pictureMeasure(pictureFixture(pictureBlack, nil), pictureDefaults())
	if !blank.Blank || blank.BlackShare != 100 || blank.WhiteShare != 0 || blank.TopColor != "#000000" || blank.TopShare != 100 || blank.EdgeDensity != 0 || blank.MeanLuminance != 0 {
		t.Fatalf("a black picture is blank: %+v", blank)
	}

	drawn := pictureMeasure(pictureFixture(pictureBlack, map[box]color.Color{{W: 50, H: 100}: pictureWhite}), pictureDefaults())
	if drawn.Blank || drawn.Width != 200 || drawn.Height != 100 || drawn.WhiteShare != 25 || drawn.BlackShare != 75 || drawn.MeanLuminance != 0.25 || drawn.EdgeDensity == 0 {
		t.Fatalf("a quarter white picture is not blank: %+v", drawn)
	}
	if len(drawn.Dominant) != 2 || drawn.Dominant[0].Color != "#000000" || drawn.Dominant[0].Share != 75 || drawn.Dominant[1].Color != "#ffffff" {
		t.Fatalf("the dominant colours are black then white: %+v", drawn.Dominant)
	}
}

func TestPictureComparisonBoxesTheRegionsThatChanged(t *testing.T) {
	still := pictureFixture(pictureWhite, nil)
	moved := pictureFixture(pictureWhite, map[box]color.Color{{X: 10, Y: 10, W: 20, H: 10}: pictureBlack, {X: 150, Y: 60, W: 10, H: 10}: pictureBlack})

	same := pictureCompare([]*image.RGBA{still, still}, pictureDefaults())
	if same.Changed || same.ChangedShare != 0 || same.Regions == nil || len(same.Regions) != 0 {
		t.Fatalf("a picture does not differ from itself: %+v", same)
	}

	compared := pictureCompare([]*image.RGBA{still, moved}, pictureDefaults())
	wanted := []box{{X: 10, Y: 10, W: 20, H: 10}, {X: 150, Y: 60, W: 10, H: 10}}
	if !compared.Changed || compared.ChangedPixels != 300 || compared.ChangedShare != 1.5 || len(compared.Regions) != 2 || compared.Regions[0] != wanted[0] || compared.Regions[1] != wanted[1] {
		t.Fatalf("the two painted boxes are the changed regions: %+v", compared)
	}

	series := pictureCompare([]*image.RGBA{still, moved, moved}, pictureDefaults())
	if !series.Changed || len(series.Steps) != 2 || series.Steps[0] != 1.5 || series.Steps[1] != 0 {
		t.Fatalf("a series reports each step: %+v", series)
	}

	resized := pictureCompare([]*image.RGBA{still, pictureShrink(still, 100)}, pictureDefaults())
	if !resized.Resized || !resized.Changed || resized.ChangedShare != 100 {
		t.Fatalf("a picture of another size changed entirely: %+v", resized)
	}
}

func TestPictureIsCroppedShrunkAndTiledIntoASheet(t *testing.T) {
	img := pictureFixture(pictureWhite, map[box]color.Color{{W: 100, H: 100}: pictureBlack})

	crop, err := pictureCrop(img, box{X: 50, Y: 0, W: 50, H: 25}, 2)
	if err != nil || crop.Bounds() != image.Rect(0, 0, 100, 50) || crop.RGBAAt(0, 0) != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("a region at scale 2 starts at pixel 100: %v %v", crop.Bounds(), err)
	}
	if _, err := pictureCrop(img, box{X: 500, Y: 500, W: 10, H: 10}, 1); cli.ExitCode(err) != cli.ExitRefused {
		t.Fatalf("a region outside the picture exits %d", cli.ExitCode(err))
	}

	small := pictureShrink(img, 50)
	if small.Bounds() != image.Rect(0, 0, 50, 25) || small.RGBAAt(0, 0) != (color.RGBA{A: 255}) || small.RGBAAt(49, 24) != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("the longer side is 50 px: %v", small.Bounds())
	}
	if pictureShrink(img, 0) != img || pictureShrink(img, 500) != img {
		t.Fatal("a picture is never scaled up")
	}

	sheet := pictureSheet([]*image.RGBA{img, img, img}, 100)
	if sheet.Bounds() != image.Rect(0, 0, 2*106+6, 2*84+6) || sheet.RGBAAt(6, 34) != img.RGBAAt(0, 0) {
		t.Fatalf("three frames make a sheet of two by two with each number above its frame: %v", sheet.Bounds())
	}
}

func TestPictureLinesAreReportedInPoints(t *testing.T) {
	lines := pictureLinesPlaced([]pictureLine{{Text: "Play", Confidence: 1, Box: box{X: 100, Y: 40, W: 80, H: 20}}}, 2, box{X: 10, Y: 20})
	if lines[0].Box != (box{X: 60, Y: 40, W: 40, H: 10}) || lines[0].CX != 80 || lines[0].CY != 45 {
		t.Fatalf("pixels of a crop at scale 2 are points of the window: %+v", lines[0])
	}

	picked, err := desktopPick([]pictureLine{{Text: "Play again"}, {Text: "PLAY", CX: 5}}, "play")
	if err != nil || picked.CX != 5 {
		t.Fatalf("the whole line wins over a part of one: %+v %v", picked, err)
	}
	for _, lines := range [][]pictureLine{nil, {{Text: "Play one"}, {Text: "Play two"}}} {
		if _, err := desktopPick(lines, "play"); cli.ExitCode(err) != cli.ExitRefused {
			t.Fatalf("no one text to click exits %d for %+v", cli.ExitCode(err), lines)
		}
	}
}

func TestDesktopInputArgumentsAreParsed(t *testing.T) {
	if point, err := desktopPoint("@12,34.5"); err != nil || point != [2]float64{12, 34.5} {
		t.Fatalf("@x,y is a point: %v %v", point, err)
	}
	if _, err := desktopPoint("button:Save"); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("a target is no point, exit %d", cli.ExitCode(err))
	}
	for keys, wanted := range map[string]desktopStroke{
		"w":       {Code: 0x0D, Text: "w"},
		"Shift+w": {Code: 0x0D, Flags: 0x20000, Text: "W"},
		"shift":   {Code: 0x38, Flags: 0x20000},
		"space":   {Code: 0x31, Text: " "},
	} {
		if stroke, err := desktopKeys(keys); err != nil || stroke != wanted {
			t.Fatalf("%s is %+v, wanted %+v: %v", keys, stroke, wanted, err)
		}
	}
	if _, err := desktopKeys("nope"); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("an unknown key exits %d", cli.ExitCode(err))
	}
	window := desktopWindow{ID: 7}
	got := desktopPointer{Action: "drag", From: [2]float64{1, 2}, To: [2]float64{3, 4}, Steps: 20}.args(window)
	wanted := []string{"mouse", "7", "drag", "1", "2", "3", "4", "left", "1", "0", "20", "0"}
	if len(got) != len(wanted) {
		t.Fatalf("the helper takes %v", got)
	}
	for index := range wanted {
		if got[index] != wanted[index] {
			t.Fatalf("the helper takes %v, wanted %v", got, wanted)
		}
	}
}

func TestDesktopCommandsRejectBadInputBeforeTheyReachTheApp(t *testing.T) {
	pinHome(t)

	for _, args := range [][]string{
		{"desktop", "shot"},
		{"desktop", "shot", "Fixture", "--display", "1"},
		{"desktop", "shot", "Fixture", "--burst", "1"},
		{"desktop", "shot", "Fixture", "--fail-still"},
		{"desktop", "shot", "Fixture", "--region", "1,2,3"},
		{"desktop", "shot", "Fixture", "--blank-share", "0"},
		{"desktop", "press", "Fixture", "nope"},
		{"desktop", "press", "Fixture", "w", "--hold", "1m"},
		{"desktop", "move", "Fixture", "here"},
		{"desktop", "click", "Fixture", "@1,2", "--button", "side"},
	} {
		if code, _, errOut := runCLI(t, args...); code != cli.ExitRejected {
			t.Errorf("%v exits %d, not 2: %s", args, code, errOut)
		}
	}
}

func TestImageCommandsMeasureAndCompareFiles(t *testing.T) {
	home := pinHome(t)
	black, drawn := filepath.Join(home, "black.png"), filepath.Join(home, "drawn.png")
	if err := pictureWrite(black, pictureFixture(pictureBlack, nil)); err != nil {
		t.Fatal(err)
	}
	if err := pictureWrite(drawn, pictureFixture(pictureBlack, map[box]color.Color{{W: 100, H: 100}: pictureWhite})); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runCLI(t, "image", "stats", black, "--fail-blank")
	var stats pictureStats
	if err := json.Unmarshal([]byte(out), &stats); err != nil || code != cli.ExitFailure || !stats.Blank || stats.Path != black {
		t.Fatalf("a black png exits 1 as blank: %d %s %s", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "image", "diff", black, drawn)
	var compared pictureComparison
	if err := json.Unmarshal([]byte(out), &compared); err != nil || code != cli.ExitOK || !compared.Changed || compared.ChangedShare != 50 || len(compared.Regions) != 1 {
		t.Fatalf("half of the picture changed: %d %s %s", code, out, errOut)
	}

	if code, _, errOut := runCLI(t, "image", "diff", black, black, "--fail-still"); code != cli.ExitFailure {
		t.Fatalf("an unchanged picture with --fail-still exits %d: %s", code, errOut)
	}

	tools := map[string]bool{}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		tools[tool.Name] = true
	}
	for _, want := range []string{"image_stats", "image_diff", "image_text", "desktop_shot", "desktop_text", "desktop_press", "desktop_focus", "desktop_move", "desktop_drag", "desktop_scroll", "desktop_click"} {
		if !tools[want] {
			t.Fatalf("no tool %s", want)
		}
	}
}

func scanServer(t *testing.T, answers []string, asked *[]map[string]any) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || r.URL.Path != "/api/generate" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request["model"] == "missing" {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "model 'missing' not found"})
			return
		}
		*asked = append(*asked, request)
		_ = json.NewEncoder(w).Encode(map[string]string{"response": answers[(len(*asked)-1)%len(answers)]})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestImageScanAsksTheModelPerTileAndMarksWhatIsFound(t *testing.T) {
	home := pinHome(t)
	picture, mark := filepath.Join(home, "drawn.png"), filepath.Join(home, "mark.png")
	if err := pictureWrite(picture, pictureFixture(pictureWhite, nil)); err != nil {
		t.Fatal(err)
	}
	asked := []map[string]any{}
	server := scanServer(t, []string{"Found: a band, left", "CLEAR.", "**absent** no water here", "maybe a band"}, &asked)
	t.Setenv("OLLAMA_HOST", strings.TrimPrefix(server.URL, "http://"))

	code, out, errOut := runCLI(t, "image", "scan", picture, "--for", "a band", "--subject", "water", "--grid", "2x2", "--mark", mark, "--fail-found")
	var report scanReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != cli.ExitFailure {
		t.Fatalf("a found tile with --fail-found exits 1: %d %s %s", code, out, errOut)
	}
	if report.Model != "qwen3.5:9b" || report.For != "a band" || report.Subject != "water" || report.Found != 1 || len(report.Pictures) != 1 {
		t.Fatalf("the report names what was asked: %+v", report)
	}
	scanned := report.Pictures[0]
	wanted := []scanTile{
		{N: 1, Box: box{W: 100, H: 50}, Verdict: scanFound, Note: "a band, left"},
		{N: 2, Box: box{X: 100, W: 100, H: 50}, Verdict: scanClear},
		{N: 3, Box: box{Y: 50, W: 100, H: 50}, Verdict: scanAbsent, Note: "no water here"},
		{N: 4, Box: box{X: 100, Y: 50, W: 100, H: 50}, Verdict: scanUnclear, Note: "maybe a band"},
	}
	if scanned.File != picture || scanned.Width != 200 || scanned.Height != 100 || scanned.Found != 1 || scanned.Marked != mark || !slices.Equal(scanned.Tiles, wanted) {
		t.Fatalf("tiles are numbered row by row: %+v", scanned)
	}
	marked, err := pictureRead(mark)
	if err != nil || marked.RGBAAt(99, 25) != (color.RGBA{R: 255, B: 255, A: 255}) || marked.RGBAAt(150, 25) != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("only the found tile is boxed: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(asked[0]["images"].([]any)[0].(string))
	if err != nil {
		t.Fatal(err)
	}
	sent, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || sent.Width != 200 || sent.Height != 100 || len(asked) != 4 || asked[0]["think"] != false || asked[0]["stream"] != false {
		t.Fatalf("each tile is sent once, enlarged twice: %+v %v", sent, err)
	}

	clean := []map[string]any{}
	quiet := scanServer(t, []string{"clear"}, &clean)
	unmarked := filepath.Join(home, "none.png")
	code, out, errOut = runCLI(t, "image", "scan", picture, picture, "--for", "a band", "--region", "100,50,100,50", "--host", quiet.URL, "--model", "tiny", "--mark", unmarked, "--fail-found")
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != cli.ExitOK || report.Found != 0 || report.Model != "tiny" || len(report.Pictures) != 2 {
		t.Fatalf("nothing found exits 0: %d %s %s", code, out, errOut)
	}
	if got := report.Pictures[1]; got.Marked != "" || got.Width != 200 || got.Tiles[0].Box != (box{X: 100, Y: 50, W: 100, H: 50}) || fileExists(unmarked) || fileExists(filepath.Join(home, "none-1.png")) {
		t.Fatalf("a region keeps the picture's pixels and nothing is marked: %+v", got)
	}

	if code, _, errOut := runCLI(t, "image", "scan", picture, "--for", "a band", "--model", "missing"); code != cli.ExitRefused || !strings.Contains(errOut, "ollama pull missing") {
		t.Fatalf("a model ollama does not have exits %d: %s", code, errOut)
	}
	server.Close()
	if code, _, errOut := runCLI(t, "image", "scan", picture, "--for", "a band"); code != cli.ExitRefused || !strings.Contains(errOut, server.URL) || !strings.Contains(errOut, "ollama must be running") {
		t.Fatalf("an unreachable ollama exits %d: %s", code, errOut)
	}
	for _, args := range [][]string{{}, {"--for", "x", "--grid", "3"}, {"--for", "x", "--grid", "300x1"}, {"--for", "x", "--zoom", "0"}} {
		if code, _, errOut := runCLI(t, append([]string{"image", "scan", picture}, args...)...); code != cli.ExitRejected {
			t.Errorf("%v exits %d, not 2: %s", args, code, errOut)
		}
	}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		if tool.Name == "image_scan" && tool.Image == "pictures.marked" {
			return
		}
	}
	t.Fatal("no image_scan tool handing back its marked pictures")
}
