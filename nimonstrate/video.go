package nimonstrate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"image"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	_ "embed"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

//go:embed cursor/arrow.pgm
var arrowPGM []byte

const (
	videoSceneThreshold = 0.05
	videoZoomOutSeconds = 1.25
	videoFindThreshold  = 0.5
)

var (
	videoAudio   string
	videoFollow  bool
	videoSample  float64
	videoView    string
	videoZoomOut string
	videoOut     string
	videoCursor  string
)

type videoEditOptions struct {
	File    string
	Audio   string
	Follow  bool
	Sample  float64
	View    string
	ZoomOut string
	Out     string
	Cursor  string
}

type videoEditResult struct {
	Out      string  `json:"out"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
	Audio    string  `json:"audio,omitempty"`
	View     float64 `json:"view,omitempty"`
	Zoom     float64 `json:"zoom,omitempty"`
	ZoomOut  float64 `json:"zoom_out,omitempty"`
	Found    int     `json:"found,omitempty"`
	Missed   int     `json:"missed,omitempty"`
}

type videoStream struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type videoFormat struct {
	Duration string `json:"duration"`
}

type videoProbe struct {
	Streams []videoStream `json:"streams"`
	Format  videoFormat   `json:"format"`
}

type cursorSample struct {
	T     float64
	X     float64
	Y     float64
	Score float64
}

type videoFrames struct {
	reader  io.Reader
	step    float64
	read    int
	buffers [2]*image.RGBA
	current *image.RGBA
}

func (v *videoFrames) frameAt(t float64) (*image.RGBA, error) {
	want := int(math.Round(t / v.step))
	for v.read <= want {
		next := v.buffers[v.read%2]
		if _, err := io.ReadFull(v.reader, next.Pix); err != nil {
			if v.current == nil {
				return nil, &cli.Error{Code: cli.ExitFailure, Message: "ffmpeg decoded no frame from the video", Cause: err}
			}
			return v.current, nil
		}
		v.current = next
		v.read++
	}
	return v.current, nil
}

var videoCmd = &cobra.Command{
	Use:     "video",
	Short:   "Edit a video file from anywhere, a screen recording made outside nimon included",
	GroupID: groupRecord,
}

var videoEditCmd = &cobra.Command{
	Use:         "edit <file>",
	Short:       "Edit a video: --audio replaces its sound, looped; --follow-cursor finds the OS cursor every --sample and the camera follows it at --view, then --zoom-out returns to the full frame",
	Example:     "  nimon video edit rec.mov --audio song.m4a --follow-cursor --view 5cm\n  nimon video edit rec.mov --follow-cursor --view 180px --zoom-out 6.3 --out demo.mp4",
	Args:        cobra.ExactArgs(1),
	Annotations: map[string]string{"mcp": "write"},
	RunE: func(cmd *cobra.Command, args []string) error {
		result, err := editVideo(videoEditOptions{File: args[0], Audio: videoAudio, Follow: videoFollow, Sample: videoSample, View: videoView, ZoomOut: videoZoomOut, Out: videoOut, Cursor: videoCursor})
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), result)
	},
}

func editVideo(options videoEditOptions) (videoEditResult, error) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			return videoEditResult{}, cli.Refused(tool+" is not on the path", "nimon tools install ffmpeg")
		}
	}
	file, err := filepath.Abs(options.File)
	if err != nil {
		return videoEditResult{}, err
	}
	if _, err := os.Stat(file); err != nil {
		return videoEditResult{}, cli.Rejected("no video at "+file, "")
	}
	if options.Audio != "" {
		if _, err := os.Stat(options.Audio); err != nil {
			return videoEditResult{}, cli.Rejected("no audio at "+options.Audio, "")
		}
	}
	width, height, duration, err := probeVideo(file)
	if err != nil {
		return videoEditResult{}, err
	}
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	out := options.Out
	if out == "" {
		out = filepath.Join(filepath.Dir(file), name+" edited.mp4")
	}
	tl := timeline{Name: name, Width: width, Height: height, Duration: duration}
	result := videoEditResult{Out: out, Duration: duration, Audio: options.Audio}

	if options.Follow {
		if options.Sample <= 0 {
			return videoEditResult{}, cli.Rejected("--sample is how many frames a second are searched for the cursor, above 0", "")
		}
		view, err := parseView(options.View, width, height)
		if err != nil {
			return videoEditResult{}, err
		}
		zoomOut, err := zoomOutAt(file, options.ZoomOut, duration)
		if err != nil {
			return videoEditResult{}, err
		}
		samples, missed, err := followCursor(file, options.Cursor, zoomOut, options.Sample)
		if err != nil {
			return videoEditResult{}, err
		}
		zoom := float64(height) / view
		tl.Camera = cameraKeys(smoothSamples(samples), zoom, options.Sample, zoomOut, zoomOut < duration)
		result.View, result.Zoom, result.Found, result.Missed = math.Round(view), math.Round(zoom*100)/100, len(samples), missed
		if zoomOut < duration {
			result.ZoomOut = zoomOut
		}
	}

	fps, _ := strconv.Atoi(Setting("NIMON_RECORD_FPS"))
	if fps <= 0 {
		fps = 30
	}
	frames, err := encodeVideo(file, options.Audio, out, tl, fps, !options.Follow)
	if err != nil {
		return videoEditResult{}, err
	}
	result.Frames = frames
	return result, nil
}

func probeVideo(file string) (int, int, float64, error) {
	raw, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height:format=duration", "-of", "json", file).Output()
	if err != nil {
		return 0, 0, 0, cli.Rejected(file+" is not a video ffprobe can read", "")
	}
	var probe videoProbe
	if err := json.Unmarshal(raw, &probe); err != nil || len(probe.Streams) == 0 {
		return 0, 0, 0, cli.Rejected(file+" holds no video stream", "")
	}
	duration, _ := strconv.ParseFloat(probe.Format.Duration, 64)
	if duration <= 0 {
		return 0, 0, 0, cli.Rejected(file+" has no duration", "")
	}
	return probe.Streams[0].Width, probe.Streams[0].Height, duration, nil
}

func parseView(view string, width int, height int) (float64, error) {
	view = strings.TrimSpace(strings.ToLower(view))
	number := func(suffix string) (float64, bool) {
		value, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(view, suffix)), 64)
		return value, err == nil && value > 0
	}
	var pixels float64
	switch {
	case strings.HasSuffix(view, "px"):
		value, ok := number("px")
		if !ok {
			return 0, cli.Rejected("--view "+view+" is not a size, use 5cm or 180px", "")
		}
		pixels = value
	case strings.HasSuffix(view, "cm"):
		value, ok := number("cm")
		if !ok {
			return 0, cli.Rejected("--view "+view+" is not a size, use 5cm or 180px", "")
		}
		perCM, err := displayPixelsPerCM(width, height)
		if err != nil {
			return 0, err
		}
		pixels = value * perCM
	default:
		return 0, cli.Rejected("--view "+view+" names no unit, use 5cm or 180px", "")
	}
	return math.Min(pixels, float64(height)), nil
}

func displayPixelsPerCM(width int, height int) (float64, error) {
	if runtime.GOOS != "darwin" {
		return 0, cli.Refused("a --view in cm reads the display size, which nimon reads on macOS only", "give --view in px")
	}
	script := `ObjC.import("AppKit"); ObjC.import("CoreGraphics");
var screens = $.NSScreen.screens, lines = [];
for (var i = 0; i < screens.count; i++) {
  var screen = screens.objectAtIndex(i);
  var id = screen.deviceDescription.objectForKey("NSScreenNumber").unsignedIntValue;
  var size = $.CGDisplayScreenSize(id), scale = screen.backingScaleFactor;
  lines.push([Math.round($.CGDisplayPixelsWide(id) * scale), Math.round($.CGDisplayPixelsHigh(id) * scale), size.width, size.height].join(" "));
}
lines.join("\n")`
	raw, err := exec.Command("osascript", "-l", "JavaScript", "-e", script).Output()
	if err != nil {
		return 0, cli.Refused("the displays could not be read with osascript", "give --view in px")
	}
	perCM, attached := matchDisplay(string(raw), width, height)
	if perCM == 0 {
		return 0, cli.Refused("no attached display is "+strconv.Itoa(width)+"x"+strconv.Itoa(height)+", the screen the video was recorded on; attached: "+strings.Join(attached, ", "), "attach that display or give --view in px")
	}
	return perCM, nil
}

func matchDisplay(listing string, width int, height int) (float64, []string) {
	var attached []string
	for _, line := range strings.Split(strings.TrimSpace(listing), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 4 {
			continue
		}
		pixelsWide, _ := strconv.Atoi(fields[0])
		pixelsHigh, _ := strconv.Atoi(fields[1])
		millimetresWide, _ := strconv.ParseFloat(fields[2], 64)
		attached = append(attached, fields[0]+"x"+fields[1])
		if pixelsWide == width && pixelsHigh == height && millimetresWide > 0 {
			return float64(pixelsWide) / (millimetresWide / 10), attached
		}
	}
	return 0, attached
}

func zoomOutAt(file string, zoomOut string, duration float64) (float64, error) {
	switch strings.ToLower(strings.TrimSpace(zoomOut)) {
	case "none":
		return duration, nil
	case "", "auto":
		raw, err := exec.Command("ffmpeg", "-v", "error", "-i", file, "-vf", "fps=10,scale=640:-2,select='gte(scene,0)',metadata=print:key=lavfi.scene_score:file=-", "-f", "null", "-").Output()
		if err != nil {
			return 0, &cli.Error{Code: cli.ExitFailure, Message: "ffmpeg could not score the scene changes", Cause: err}
		}
		if at, found := firstSceneChange(bytes.NewReader(raw), videoSceneThreshold); found {
			return at, nil
		}
		return 0, cli.Refused("no scene change in the video to zoom out on", "give --zoom-out in seconds, or none")
	}
	at, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(zoomOut), "s"), 64)
	if err != nil || at < 0 {
		return 0, cli.Rejected("--zoom-out is auto, none or seconds, got "+zoomOut, "")
	}
	return math.Min(at, duration), nil
}

func firstSceneChange(r io.Reader, threshold float64) (float64, bool) {
	scanner := bufio.NewScanner(r)
	at := 0.0
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "frame:") {
			at = metadataTime(line)
			continue
		}
		if value, found := strings.CutPrefix(line, "lavfi.scene_score="); found {
			if score, err := strconv.ParseFloat(value, 64); err == nil && score >= threshold {
				return at, true
			}
		}
	}
	return 0, false
}

func metadataTime(line string) float64 {
	for _, field := range strings.Fields(line) {
		if value, found := strings.CutPrefix(field, "pts_time:"); found {
			at, _ := strconv.ParseFloat(value, 64)
			return at
		}
	}
	return 0
}

func followCursor(file string, cursor string, end float64, sample float64) ([]cursorSample, int, error) {
	dir, err := os.MkdirTemp("", "nimon-cursor-")
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(dir)
	var templates []string
	if cursor != "" {
		template := filepath.Join(dir, "cursor.pgm")
		if err := exec.Command("ffmpeg", "-v", "error", "-y", "-i", cursor, "-vf", "format=gray", template).Run(); err != nil {
			return nil, 0, cli.Rejected("--cursor "+cursor+" is not an image ffmpeg can read", "")
		}
		templates = append(templates, template)
	} else {
		for _, scale := range []int{1, 2} {
			template := filepath.Join(dir, "arrow"+strconv.Itoa(scale)+".pgm")
			if err := os.WriteFile(template, cursorTemplate(scale), 0o644); err != nil {
				return nil, 0, err
			}
			templates = append(templates, template)
		}
	}
	template := templates[0]
	if len(templates) > 1 {
		best := math.Inf(1)
		for _, candidate := range templates {
			samples, err := findCursor(file, candidate, math.Min(end, 2), sample)
			if err != nil {
				return nil, 0, err
			}
			if score := meanScore(samples); score < best {
				best, template = score, candidate
			}
		}
	}
	samples, err := findCursor(file, template, end, sample)
	if err != nil {
		return nil, 0, err
	}
	if len(samples) == 0 {
		return nil, 0, cli.Refused("the cursor was not found in the video", "give --cursor an image of the cursor cut from one frame")
	}
	expected := int(math.Floor(end*sample)) + 1
	return samples, max(0, expected-len(samples)), nil
}

func findCursor(file string, template string, end float64, sample float64) ([]cursorSample, error) {
	filter := "fps=" + strconv.FormatFloat(sample, 'f', -1, 64) + ",format=gray,find_rect=object='" + template + "':threshold=" + strconv.FormatFloat(videoFindThreshold, 'f', -1, 64) + ":mipmaps=1,metadata=print:file=-"
	raw, err := exec.Command("ffmpeg", "-v", "error", "-i", file, "-t", strconv.FormatFloat(end, 'f', 3, 64), "-vf", filter, "-f", "null", "-").Output()
	if err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "ffmpeg find_rect failed", Cause: err}
	}
	return parseRects(bytes.NewReader(raw)), nil
}

func parseRects(r io.Reader) []cursorSample {
	var samples []cursorSample
	var current cursorSample
	var w, h float64
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "frame:") {
			current = cursorSample{T: metadataTime(line)}
			continue
		}
		key, value, found := strings.Cut(strings.TrimPrefix(line, "lavfi.rect."), "=")
		if !found {
			continue
		}
		number, _ := strconv.ParseFloat(value, 64)
		switch key {
		case "w":
			w = number
		case "h":
			h = number
		case "x":
			current.X = number
		case "y":
			current.Y = number
		case "score":
			current.Score = number
			current.X += w / 2
			current.Y += h / 2
			samples = append(samples, current)
		}
	}
	return samples
}

func meanScore(samples []cursorSample) float64 {
	if len(samples) == 0 {
		return math.Inf(1)
	}
	total := 0.0
	for _, s := range samples {
		total += s.Score
	}
	return total / float64(len(samples))
}

func smoothSamples(samples []cursorSample) []cursorSample {
	smoothed := make([]cursorSample, len(samples))
	for i := range samples {
		a, b := max(i-1, 0), min(i+1, len(samples)-1)
		smoothed[i] = samples[i]
		smoothed[i].X = (samples[a].X + samples[i].X + samples[b].X) / 3
		smoothed[i].Y = (samples[a].Y + samples[i].Y + samples[b].Y) / 3
	}
	return smoothed
}

func cameraKeys(samples []cursorSample, zoom float64, sample float64, zoomOut float64, zoomsOut bool) []cameraKey {
	var keys []cameraKey
	for i, s := range samples {
		if zoomsOut && s.T >= zoomOut {
			break
		}
		duration := 2 / sample
		if i == 0 {
			duration = 0
		}
		keys = append(keys, cameraKey{T: s.T, Box: &box{X: s.X, Y: s.Y}, Scale: zoom, Duration: duration})
	}
	if zoomsOut {
		keys = append(keys, cameraKey{T: zoomOut, Scale: 1, Duration: videoZoomOutSeconds})
	}
	return keys
}

func cursorTemplate(scale int) []byte {
	fields := bytes.Fields(arrowPGM[:bytes.Index(arrowPGM, []byte("255\n"))])
	width, _ := strconv.Atoi(string(fields[1]))
	height, _ := strconv.Atoi(string(fields[2]))
	gray := arrowPGM[len(arrowPGM)-width*height:]
	header := "P5\n" + strconv.Itoa(width*scale) + " " + strconv.Itoa(height*scale) + "\n255\n"
	pixels := make([]byte, 0, len(header)+width*height*scale*scale)
	pixels = append(pixels, header...)
	for y := 0; y < height*scale; y++ {
		for x := 0; x < width*scale; x++ {
			pixels = append(pixels, gray[(y/scale)*width+x/scale])
		}
	}
	return pixels
}

func encodeVideo(file string, audio string, out string, tl timeline, fps int, noZoom bool) (int, error) {
	decoder := exec.Command("ffmpeg", "-v", "error", "-i", file, "-vf", "fps="+strconv.Itoa(fps), "-f", "rawvideo", "-pix_fmt", "rgba", "-")
	frames, err := decoder.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := decoder.Start(); err != nil {
		return 0, err
	}
	defer func() {
		_ = decoder.Process.Kill()
		_ = decoder.Wait()
	}()

	args := []string{"-y", "-loglevel", "error", "-f", "image2pipe", "-framerate", strconv.Itoa(fps), "-vcodec", "mjpeg", "-i", "-"}
	if audio != "" {
		args = append(args, "-stream_loop", "-1", "-i", audio, "-map", "0:v", "-map", "1:a")
	} else {
		args = append(args, "-i", file, "-map", "0:v", "-map", "1:a?")
	}
	args = append(args, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-crf", "20", "-preset", "veryfast", "-c:a", "aac", "-b:a", "192k", "-shortest", "-movflags", "+faststart", out)
	encoder := exec.Command("ffmpeg", args...)
	stdin, err := encoder.StdinPipe()
	if err != nil {
		return 0, err
	}
	var stderr bytes.Buffer
	encoder.Stderr = &stderr
	if err := encoder.Start(); err != nil {
		return 0, err
	}

	bounds := image.Rect(0, 0, tl.Width, tl.Height)
	source := &videoFrames{reader: bufio.NewReaderSize(frames, 1<<20), step: 1 / float64(fps), buffers: [2]*image.RGBA{image.NewRGBA(bounds), image.NewRGBA(bounds)}}
	if err := renderFrames(source, tl.Duration, tl, fps, tl.Width&^1, tl.Height&^1, noZoom, stdin); err != nil {
		_ = stdin.Close()
		_ = encoder.Wait()
		return 0, err
	}
	_ = stdin.Close()
	if err := encoder.Wait(); err != nil {
		return 0, &cli.Error{Code: cli.ExitFailure, Message: "ffmpeg failed: " + strings.TrimSpace(stderr.String())}
	}
	return int(math.Ceil(tl.Duration*float64(fps))) + 1, nil
}

func init() {
	videoEditCmd.Flags().StringVar(&videoAudio, "audio", "", "an audio file that replaces the sound, looped to the length of the video")
	videoEditCmd.Flags().BoolVar(&videoFollow, "follow-cursor", false, "find the OS cursor and let the camera follow it until --zoom-out")
	videoEditCmd.Flags().Float64Var(&videoSample, "sample", 5, "frames a second searched for the cursor; the camera moves smoothly between them")
	videoEditCmd.Flags().StringVar(&videoView, "view", "5cm", "the height of the screen the camera shows around the cursor, in cm on the display the video was recorded on or in px")
	videoEditCmd.Flags().StringVar(&videoZoomOut, "zoom-out", "auto", "when the camera returns to the full frame: auto at the first scene change, seconds, or none")
	videoEditCmd.Flags().StringVar(&videoOut, "out", "", "the mp4 to write, <name> edited.mp4 beside the video by default")
	videoEditCmd.Flags().StringVar(&videoCursor, "cursor", "", "an image of the cursor cut from one frame, when the built in macOS arrow is not found")
	videoCmd.AddCommand(videoEditCmd)
	rootCmd.AddCommand(videoCmd)
}
