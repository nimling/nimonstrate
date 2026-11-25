package nimonstrate

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/cli"
	"golang.org/x/image/draw"
)

type composeOptions struct {
	MP4    bool
	GIF    bool
	NoZoom bool
}

type composeResult struct {
	Dir      string  `json:"dir"`
	MP4      string  `json:"mp4,omitempty"`
	GIF      string  `json:"gif,omitempty"`
	Frames   int     `json:"frames"`
	Duration float64 `json:"duration"`
	Report   string  `json:"report"`
}

type cameraState struct {
	cx, cy, scale float64
}

func readRecording(dir string) ([]frameRef, timeline, error) {
	var frames []frameRef
	var tl timeline
	raw, err := os.ReadFile(filepath.Join(dir, "frames.json"))
	if err != nil {
		return nil, tl, cli.Refused(dir+" holds no frames.json, it is not a finished recording", "")
	}
	if err := json.Unmarshal(raw, &frames); err != nil {
		return nil, tl, err
	}
	raw, err = os.ReadFile(filepath.Join(dir, "timeline.json"))
	if err != nil {
		return nil, tl, err
	}
	if err := json.Unmarshal(raw, &tl); err != nil {
		return nil, tl, err
	}
	return frames, tl, nil
}

func compose(dir string, options composeOptions) (composeResult, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return composeResult{}, cli.Refused("ffmpeg is not on the path, the recording stays as frames under "+dir, "")
	}
	frames, tl, err := readRecording(dir)
	if err != nil {
		return composeResult{}, err
	}
	if len(frames) == 0 {
		return composeResult{}, cli.Refused("the recording holds no frames", "")
	}
	if _, err := os.Stat(filepath.Join(dir, "frames")); err != nil {
		return composeResult{}, cli.Refused(dir+" holds no frames folder, the frames are removed once a recording is composed", "")
	}
	fps, _ := strconv.Atoi(Setting("NIMON_RECORD_FPS"))
	if fps <= 0 {
		fps = 30
	}
	outW, outH := tl.Width&^1, tl.Height&^1
	mp4 := filepath.Join(dir, tl.Name+".mp4")

	args := []string{"-y", "-loglevel", "error", "-f", "image2pipe", "-framerate", strconv.Itoa(fps), "-vcodec", "mjpeg", "-i", "-",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-crf", "20", "-preset", "veryfast", "-movflags", "+faststart", mp4}
	ffmpeg := exec.Command("ffmpeg", args...)
	stdin, err := ffmpeg.StdinPipe()
	if err != nil {
		return composeResult{}, err
	}
	var stderr bytes.Buffer
	ffmpeg.Stderr = &stderr
	if err := ffmpeg.Start(); err != nil {
		return composeResult{}, err
	}

	sort.Slice(frames, func(i, j int) bool { return frames[i].T < frames[j].T })
	end := tl.Duration
	if last := frames[len(frames)-1].T; last > end {
		end = last
	}
	if err := renderFrames(&recordingFrames{dir: dir, frames: frames}, end, tl, fps, outW, outH, options.NoZoom, stdin); err != nil {
		_ = stdin.Close()
		_ = ffmpeg.Wait()
		return composeResult{}, err
	}
	_ = stdin.Close()
	if err := ffmpeg.Wait(); err != nil {
		return composeResult{}, &cli.Error{Code: cli.ExitFailure, Message: "ffmpeg failed: " + strings.TrimSpace(stderr.String())}
	}

	addChapters(mp4, tl)
	result := composeResult{Dir: dir, Frames: len(frames), Duration: tl.Duration, MP4: mp4}
	if options.GIF {
		gif, err := renderGIF(dir, tl.Name, mp4)
		if err != nil {
			return composeResult{}, err
		}
		result.GIF = gif
	}
	if !options.MP4 && options.GIF {
		_ = os.Remove(mp4)
		result.MP4 = ""
	}
	report, err := writeReport(dir, tl, result)
	if err != nil {
		return composeResult{}, err
	}
	result.Report = report
	_ = os.RemoveAll(filepath.Join(dir, "frames"))
	return result, nil
}

type frameSource interface {
	frameAt(t float64) (*image.RGBA, error)
}

type recordingFrames struct {
	dir     string
	frames  []frameRef
	index   int
	current *image.RGBA
}

func (r *recordingFrames) frameAt(t float64) (*image.RGBA, error) {
	if r.current == nil {
		first, err := loadFrame(filepath.Join(r.dir, "frames", r.frames[0].File))
		if err != nil {
			return nil, err
		}
		r.current = first
	}
	for r.index+1 < len(r.frames) && r.frames[r.index+1].T <= t {
		r.index++
		loaded, err := loadFrame(filepath.Join(r.dir, "frames", r.frames[r.index].File))
		if err == nil {
			r.current = loaded
		}
	}
	return r.current, nil
}

func renderFrames(source frameSource, end float64, tl timeline, fps int, outW int, outH int, noZoom bool, out io.Writer) error {
	first, err := source.frameAt(0)
	if err != nil {
		return err
	}
	bounds := first.Bounds()
	factorX := float64(bounds.Dx()) / float64(tl.Width)
	factorY := float64(bounds.Dy()) / float64(tl.Height)

	resting := cameraState{cx: float64(tl.Width) / 2, cy: float64(tl.Height) / 2, scale: 1}
	from, to := resting, resting
	moveStart, moveDuration := 0.0, 0.0
	cameraIndex := 0
	redactIndex := -1
	var redactBoxes []box

	canvas := image.NewRGBA(image.Rect(0, 0, outW, outH))
	scaler := draw.BiLinear
	step := 1 / float64(fps)
	total := int(math.Ceil(end/step)) + 1
	for n := 0; n < total; n++ {
		t := float64(n) * step
		current, err := source.frameAt(t)
		if err != nil {
			return err
		}
		for !noZoom && cameraIndex < len(tl.Camera) && tl.Camera[cameraIndex].T <= t {
			key := tl.Camera[cameraIndex]
			from = cameraAt(from, to, moveStart, moveDuration, t)
			if key.Box == nil {
				to = resting
			} else {
				to = cameraState{cx: key.Box.X + key.Box.W/2, cy: key.Box.Y + key.Box.H/2, scale: math.Max(1, key.Scale)}
			}
			moveStart, moveDuration = key.T, key.Duration
			cameraIndex++
		}
		for redactIndex+1 < len(tl.Redact) && tl.Redact[redactIndex+1].T <= t {
			redactIndex++
			redactBoxes = tl.Redact[redactIndex].Boxes
		}

		source := current
		if len(redactBoxes) > 0 {
			source = pixelated(current, redactBoxes, factorX, factorY)
		}
		cam := cameraAt(from, to, moveStart, moveDuration, t)
		crop := cropRect(cam, tl.Width, tl.Height, factorX, factorY, source.Bounds())
		scaler.Scale(canvas, canvas.Bounds(), source, crop, draw.Src, nil)
		if err := jpeg.Encode(out, canvas, &jpeg.Options{Quality: 92}); err != nil {
			return err
		}
	}
	return nil
}

func cameraAt(from cameraState, to cameraState, start float64, duration float64, t float64) cameraState {
	if duration <= 0 || t >= start+duration {
		return to
	}
	if t <= start {
		return from
	}
	p := ease((t - start) / duration)
	return cameraState{
		cx:    from.cx + (to.cx-from.cx)*p,
		cy:    from.cy + (to.cy-from.cy)*p,
		scale: from.scale + (to.scale-from.scale)*p,
	}
}

func cropRect(cam cameraState, width int, height int, factorX float64, factorY float64, bounds image.Rectangle) image.Rectangle {
	w := float64(width) / cam.scale
	h := float64(height) / cam.scale
	x := cam.cx - w/2
	y := cam.cy - h/2
	x = math.Max(0, math.Min(x, float64(width)-w))
	y = math.Max(0, math.Min(y, float64(height)-h))
	rect := image.Rect(int(x*factorX), int(y*factorY), int((x+w)*factorX), int((y+h)*factorY))
	return rect.Intersect(bounds)
}

func loadFrame(path string) (*image.RGBA, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoded, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if rgba, ok := decoded.(*image.RGBA); ok {
		return rgba, nil
	}
	rgba := image.NewRGBA(decoded.Bounds())
	draw.Draw(rgba, rgba.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return rgba, nil
}

func pixelated(source *image.RGBA, boxes []box, factorX float64, factorY float64) *image.RGBA {
	copied := image.NewRGBA(source.Bounds())
	copy(copied.Pix, source.Pix)
	const cell = 14
	for _, b := range boxes {
		rect := image.Rect(int(b.X*factorX), int(b.Y*factorY), int((b.X+b.W)*factorX), int((b.Y+b.H)*factorY)).Intersect(source.Bounds())
		for y := rect.Min.Y; y < rect.Max.Y; y += cell {
			for x := rect.Min.X; x < rect.Max.X; x += cell {
				block := image.Rect(x, y, x+cell, y+cell).Intersect(rect)
				var r, g, bl, count uint64
				for py := block.Min.Y; py < block.Max.Y; py++ {
					for px := block.Min.X; px < block.Max.X; px++ {
						offset := copied.PixOffset(px, py)
						r += uint64(copied.Pix[offset])
						g += uint64(copied.Pix[offset+1])
						bl += uint64(copied.Pix[offset+2])
						count++
					}
				}
				if count == 0 {
					continue
				}
				fill := color.RGBA{uint8(r / count), uint8(g / count), uint8(bl / count), 255}
				for py := block.Min.Y; py < block.Max.Y; py++ {
					for px := block.Min.X; px < block.Max.X; px++ {
						copied.SetRGBA(px, py, fill)
					}
				}
			}
		}
	}
	return copied
}

func renderGIF(dir string, name string, mp4 string) (string, error) {
	fps, _ := strconv.Atoi(Setting("NIMON_GIF_FPS"))
	if fps <= 0 {
		fps = 12
	}
	width, _ := strconv.Atoi(Setting("NIMON_GIF_WIDTH"))
	if width <= 0 {
		width = 960
	}
	gif := filepath.Join(dir, name+".gif")
	filter := "fps=" + strconv.Itoa(fps) + ",scale=" + strconv.Itoa(width) + ":-1:flags=lanczos,split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle"
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-i", mp4, "-filter_complex", filter, "-loop", "0", gif)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", &cli.Error{Code: cli.ExitFailure, Message: "ffmpeg gif failed: " + strings.TrimSpace(stderr.String())}
	}
	return gif, nil
}

func writeReport(dir string, tl timeline, result composeResult) (string, error) {
	var out strings.Builder
	out.WriteString("# " + tl.Name + "\n\n")
	out.WriteString("Recorded " + tl.Started.Format(time.RFC3339) + ", " + strconv.FormatFloat(tl.Duration, 'f', 1, 64) + "s, " + strconv.Itoa(tl.Frames) + " frames.\n\n")
	if result.MP4 != "" {
		out.WriteString("- mp4: `" + filepath.Base(result.MP4) + "`\n")
	}
	if result.GIF != "" {
		out.WriteString("- gif: `" + filepath.Base(result.GIF) + "`\n")
	}
	out.WriteString("\n## Steps\n\n")
	for index, step := range tl.Steps {
		line := strconv.Itoa(index+1) + ". `" + strconv.FormatFloat(step.T, 'f', 1, 64) + "s` " + step.Kind
		if step.Target != "" {
			line += " " + step.Target
		}
		if step.Detail != "" {
			line += " (" + step.Detail + ")"
		}
		out.WriteString(line + "\n")
	}
	for _, name := range []string{"console.json", "network.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var lines []logLine
		if json.Unmarshal(raw, &lines) != nil || len(lines) == 0 {
			continue
		}
		out.WriteString("\n## " + strings.TrimSuffix(name, ".json") + "\n\n")
		for _, line := range lines {
			text := line.Text
			if line.URL != "" {
				text = strconv.Itoa(line.Status) + " " + line.URL + " " + text
			}
			out.WriteString("- " + line.Kind + ": " + strings.TrimSpace(text) + "\n")
		}
	}
	path := filepath.Join(dir, "report.md")
	return path, os.WriteFile(path, []byte(out.String()), 0o644)
}

func addChapters(mp4 string, tl timeline) {
	var captions []stepEvent
	for _, step := range tl.Steps {
		if step.Kind == "caption" && strings.TrimSpace(step.Target) != "" {
			captions = append(captions, step)
		}
	}
	if len(captions) < 2 {
		return
	}
	var meta strings.Builder
	meta.WriteString(";FFMETADATA1\n")
	for index, step := range captions {
		start := int(step.T * 1000)
		end := int(tl.Duration * 1000)
		if index+1 < len(captions) {
			end = int(captions[index+1].T * 1000)
		}
		if end <= start {
			end = start + 1
		}
		meta.WriteString("[CHAPTER]\nTIMEBASE=1/1000\nSTART=" + strconv.Itoa(start) + "\nEND=" + strconv.Itoa(end) + "\ntitle=" + strings.ReplaceAll(step.Target, "\n", " ") + "\n")
	}
	metaPath := mp4 + ".meta"
	if err := os.WriteFile(metaPath, []byte(meta.String()), 0o644); err != nil {
		return
	}
	defer os.Remove(metaPath)
	out := mp4 + ".chapters.mp4"
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-i", mp4, "-i", metaPath, "-map_metadata", "1", "-codec", "copy", out)
	if err := cmd.Run(); err != nil {
		_ = os.Remove(out)
		return
	}
	_ = os.Rename(out, mp4)
}
