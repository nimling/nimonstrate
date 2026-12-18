package nimonstrate

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
)

func TestVideoEditCarriesItsFlagsAndIsAWriteTool(t *testing.T) {
	for name, value := range map[string]string{"audio": "", "follow-cursor": "false", "sample": "5", "view": "5cm", "zoom-out": "auto", "out": "", "cursor": ""} {
		flag := videoEditCmd.Flags().Lookup(name)
		if flag == nil || flag.DefValue != value {
			t.Fatalf("--%s is %+v", name, flag)
		}
	}
	if videoEditCmd.Annotations["mcp"] != "write" {
		t.Fatal("video edit writes a file and is a write tool")
	}
}

func TestAViewIsPixelsOrCentimetresAndNothingElse(t *testing.T) {
	if pixels, err := parseView("180px", 2560, 1440); err != nil || pixels != 180 {
		t.Fatalf("got %v, %v", pixels, err)
	}
	if pixels, _ := parseView("4000px", 2560, 1440); pixels != 1440 {
		t.Fatalf("a view taller than the video is the video, got %v", pixels)
	}
	for _, view := range []string{"5", "5in", "px", "-3px"} {
		_, err := parseView(view, 2560, 1440)
		var coded *cli.Error
		if !errors.As(err, &coded) || coded.Code != cli.ExitRejected {
			t.Fatalf("--view %s gave %v", view, err)
		}
	}
}

func TestTheDisplayMatchingTheVideoGivesThePixelsPerCentimetre(t *testing.T) {
	listing := "3456 2234 344.2 222.5\n2560 1440 697.3 392.2\n"
	perCM, attached := matchDisplay(listing, 2560, 1440)
	if perCM < 36.6 || perCM > 36.8 || len(attached) != 2 {
		t.Fatalf("got %v, %v", perCM, attached)
	}
	if perCM, _ := matchDisplay(listing, 1920, 1080); perCM != 0 {
		t.Fatal("no display matches a 1920x1080 video")
	}
}

func TestFindRectOutputBecomesCursorCentres(t *testing.T) {
	out := "frame:0    pts:0       pts_time:0\nlavfi.rect.w=12\nlavfi.rect.h=18\nlavfi.rect.x=1432\nlavfi.rect.y=404\nlavfi.rect.score=0.08\nframe:1    pts:1       pts_time:0.2\nlavfi.rect.w=12\nlavfi.rect.h=18\nlavfi.rect.x=1583\nlavfi.rect.y=249\nlavfi.rect.score=0.12\n"
	samples := parseRects(strings.NewReader(out))
	if len(samples) != 2 || samples[0].X != 1438 || samples[0].Y != 413 || samples[1].T != 0.2 {
		t.Fatalf("got %+v", samples)
	}
}

func TestTheFirstSceneChangeAboveTheThresholdIsTheZoomOut(t *testing.T) {
	out := "frame:62   pts:62   pts_time:6.2\nlavfi.scene_score=0.004\nframe:63   pts:63   pts_time:6.3\nlavfi.scene_score=0.0968\nframe:81   pts:81   pts_time:8.1\nlavfi.scene_score=0.0875\n"
	if at, found := firstSceneChange(strings.NewReader(out), videoSceneThreshold); !found || at != 6.3 {
		t.Fatalf("got %v, %v", at, found)
	}
	if _, found := firstSceneChange(strings.NewReader("frame:1 pts:1 pts_time:0.1\nlavfi.scene_score=0.01\n"), videoSceneThreshold); found {
		t.Fatal("a small change is not a scene change")
	}
}

func TestTheCameraFollowsTheCursorThenReturnsToTheFullFrame(t *testing.T) {
	samples := []cursorSample{{T: 0, X: 100, Y: 100}, {T: 0.2, X: 130, Y: 100}, {T: 0.4, X: 160, Y: 100}, {T: 0.6, X: 190, Y: 100}}
	smoothed := smoothSamples(samples)
	if smoothed[1].X != 130 || smoothed[0].X != 110 {
		t.Fatalf("got %+v", smoothed)
	}
	keys := cameraKeys(smoothed, 7.8, 5, 0.5, true)
	if len(keys) != 4 || keys[0].Duration != 0 || keys[1].Duration != 0.4 || keys[1].Scale != 7.8 {
		t.Fatalf("got %+v", keys)
	}
	if last := keys[3]; last.Box != nil || last.T != 0.5 || last.Duration != videoZoomOutSeconds {
		t.Fatalf("the last key returns to the full frame, got %+v", last)
	}
	if keys := cameraKeys(smoothed, 7.8, 5, 10, false); len(keys) != 4 || keys[3].Box == nil {
		t.Fatal("with no zoom out the camera follows to the end")
	}
}

func TestTheCursorTemplateIsTheEmbeddedArrowAtOneOrTwoTimes(t *testing.T) {
	for scale, header := range map[int]string{1: "P5\n12 18\n255\n", 2: "P5\n24 36\n255\n"} {
		raw := cursorTemplate(scale)
		if !bytes.HasPrefix(raw, []byte(header)) || len(raw) != len(header)+12*18*scale*scale {
			t.Fatalf("scale %d gave %q and %d bytes", scale, raw[:min(len(raw), 16)], len(raw))
		}
	}
}
