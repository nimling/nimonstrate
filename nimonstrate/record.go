package nimonstrate

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimling/nimbody/v2/cli"
)

type frameRef struct {
	File string  `json:"file"`
	T    float64 `json:"t"`
}

type stepEvent struct {
	T      float64 `json:"t"`
	Kind   string  `json:"kind"`
	Target string  `json:"target,omitempty"`
	Detail string  `json:"detail,omitempty"`
}

type cameraKey struct {
	T        float64 `json:"t"`
	Box      *box    `json:"box,omitempty"`
	Scale    float64 `json:"scale"`
	Duration float64 `json:"duration"`
}

type redactEvent struct {
	T     float64 `json:"t"`
	Boxes []box   `json:"boxes"`
}

type timeline struct {
	Name     string        `json:"name"`
	Started  time.Time     `json:"started"`
	Ended    time.Time     `json:"ended"`
	Width    int           `json:"width"`
	Height   int           `json:"height"`
	Scale    float64       `json:"scale"`
	Steps    []stepEvent   `json:"steps"`
	Camera   []cameraKey   `json:"camera"`
	Redact   []redactEvent `json:"redact"`
	Frames   int           `json:"frames"`
	Duration float64       `json:"duration"`
}

type recorder struct {
	name     string
	dir      string
	started  time.Time
	mu       sync.Mutex
	frames   []frameRef
	timeline timeline
	writes   sync.WaitGroup
	count    int
	last     []box
	mapping  sync.Mutex
	mapAt    time.Time
	mapFile  string
}

const frameMapEvery = 250 * time.Millisecond

var slugPattern = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(text string) string {
	slug := strings.Trim(slugPattern.ReplaceAllString(strings.ToLower(text), "-"), "-")
	if slug == "" {
		return "recording"
	}
	return slug
}

type recordStartRequest struct {
	Name string `json:"name,omitempty"`
}

type recordReply struct {
	Name     string  `json:"name"`
	Dir      string  `json:"dir"`
	Frames   int     `json:"frames"`
	Duration float64 `json:"duration"`
}

func recordingDir(root string, started time.Time, name string) string {
	dir := filepath.Join(root, started.Format("20060102-150405")+"-"+name)
	for again := 2; fileExists(dir); again++ {
		dir = filepath.Join(root, started.Format("20060102-150405")+"-"+name+"-"+strconv.Itoa(again))
	}
	return dir
}

func (s *Session) recordStart(name string) (recordReply, error) {
	if s.recorder != nil {
		return recordReply{}, cli.Refused("a recording named "+s.recorder.name+" is already running, stop it first", "")
	}
	if name == "" {
		_, title := s.pageInfo()
		name = title
	}
	s.mu.Lock()
	paced := s.human
	s.mu.Unlock()
	if !paced {
		s.applyPace(true)
		s.mu.Lock()
		s.recordPace = true
		s.mu.Unlock()
	}
	name = slugify(name)
	started := time.Now()
	root, err := s.store("recordings")
	if err != nil {
		return recordReply{}, err
	}
	dir := recordingDir(root, started, name)
	if err := os.MkdirAll(filepath.Join(dir, "frames"), 0o755); err != nil {
		return recordReply{}, err
	}
	markCache(filepath.Join(dir, "frames"))

	if err := s.raiseScale(); err != nil {
		return recordReply{}, err
	}
	rec := &recorder{name: name, dir: dir, started: started}
	rec.timeline = timeline{Name: name, Started: started, Width: s.width, Height: s.height, Scale: s.scale}
	s.mu.Lock()
	s.recorder = rec
	s.mu.Unlock()

	if err := s.driver.screencast(true); err != nil {
		s.mu.Lock()
		s.recorder = nil
		s.mu.Unlock()
		s.restoreScale()
		return recordReply{}, &cli.Error{Code: cli.ExitFailure, Message: "could not start the screencast", Cause: err}
	}
	rec.redact(s)
	return recordReply{Name: name, Dir: dir}, nil
}

func (s *Session) raiseScale() error {
	s.mu.Lock()
	width, height, held := s.width, s.height, s.scale
	raise := s.scaleDefault && s.emulated.DeviceScaleFactor == 0
	s.mu.Unlock()
	if !raise {
		return nil
	}
	scale, _ := strconv.ParseFloat(defaultScale, 64)
	if err := s.driver.metrics(width, height, scale); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not raise the device scale for the recording", Cause: err}
	}
	s.mu.Lock()
	s.scale, s.recordScale = scale, held
	s.mu.Unlock()
	return nil
}

func (s *Session) restoreScale() {
	s.mu.Lock()
	width, height, held := s.width, s.height, s.recordScale
	s.recordScale = 0
	restore := held != 0 && s.emulated.DeviceScaleFactor == 0
	s.mu.Unlock()
	if !restore || s.driver.metrics(width, height, held) != nil {
		return
	}
	s.mu.Lock()
	s.scale = held
	s.mu.Unlock()
}

func (s *Session) onFrame(data string, at time.Time, ack func()) {
	s.mu.Lock()
	rec := s.recorder
	s.mu.Unlock()
	if rec == nil {
		go ack()
		return
	}
	rec.mu.Lock()
	rec.count++
	index := rec.count
	t := at.Sub(rec.started).Seconds()
	if t < 0 {
		t = 0
	}
	file := fmt.Sprintf("%06d.jpg", index)
	rec.frames = append(rec.frames, frameRef{File: file, T: t})
	rec.mu.Unlock()

	rec.writes.Add(1)
	go func() {
		defer rec.writes.Done()
		raw, err := base64.StdEncoding.DecodeString(data)
		frame := filepath.Join(rec.dir, "frames", file)
		if err == nil {
			err = os.WriteFile(frame, raw, 0o644)
		}
		ack()
		if err == nil {
			rec.frameMap(s, frame, at)
		}
	}()
}

func (r *recorder) now() float64 {
	return time.Since(r.started).Seconds()
}

func (r *recorder) step(kind string, target string, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.timeline.Steps = append(r.timeline.Steps, stepEvent{T: r.now(), Kind: kind, Target: target, Detail: detail})
}

func (r *recorder) camera(target *box, scale float64, duration time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.timeline.Camera = append(r.timeline.Camera, cameraKey{T: r.now(), Box: target, Scale: scale, Duration: duration.Seconds()})
}

func (r *recorder) redact(s *Session) {
	selectors := strings.Split(Setting("NIMON_RECORD_REDACT"), ",")
	var list []string
	for _, selector := range selectors {
		if selector = strings.TrimSpace(selector); selector != "" {
			list = append(list, selector)
		}
	}
	list = append(list, "["+Setting("NIMON_TAG_PREFIX")+"-redact]")
	var boxes []box
	if err := s.overlayInto(&boxes, "rects", list); err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(boxes) == 0 && len(r.last) == 0 {
		return
	}
	r.last = boxes
	r.timeline.Redact = append(r.timeline.Redact, redactEvent{T: r.now(), Boxes: boxes})
}

func (s *Session) recordStop() error {
	s.mu.Lock()
	rec := s.recorder
	s.recorder = nil
	s.mu.Unlock()
	if rec == nil {
		return cli.Refused("no recording is running", "")
	}
	_ = s.driver.screencast(false)
	s.restoreScale()
	s.mu.Lock()
	restore := s.recordPace
	s.recordPace = false
	s.mu.Unlock()
	if restore {
		s.applyPace(false)
	}
	rec.writes.Wait()

	rec.mu.Lock()
	rec.timeline.Ended = time.Now()
	rec.timeline.Frames = len(rec.frames)
	rec.timeline.Duration = rec.now()
	frames := rec.frames
	tl := rec.timeline
	rec.mu.Unlock()

	s.mu.Lock()
	console := append([]logLine{}, s.console...)
	requests := append([]logLine{}, s.requests...)
	s.mu.Unlock()

	files := map[string]any{
		"frames.json":   frames,
		"timeline.json": tl,
		"steps.json":    tl.Steps,
		"console.json":  console,
		"network.json":  requests,
	}
	for name, value := range files {
		raw, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(rec.dir, name), raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) recordStatus() (any, error) {
	s.mu.Lock()
	rec := s.recorder
	s.mu.Unlock()
	if rec == nil {
		return map[string]any{"recording": false}, nil
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return recordReply{Name: rec.name, Dir: rec.dir, Frames: len(rec.frames), Duration: rec.now()}, nil
}

func ensureIgnored(root string, entries ...string) {
	path := filepath.Join(root, ".gitignore")
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return
	}
	raw, _ := os.ReadFile(path)
	content := string(raw)
	var missing []string
	for _, entry := range entries {
		present := false
		for _, line := range strings.Split(content, "\n") {
			if strings.TrimSpace(line) == entry {
				present = true
				break
			}
		}
		if !present {
			missing = append(missing, entry)
		}
	}
	if len(missing) == 0 {
		return
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += strings.Join(missing, "\n") + "\n"
	_ = os.WriteFile(path, []byte(content), 0o644)
}

func (r *recorder) frameMap(s *Session, frame string, at time.Time) {
	r.mapping.Lock()
	defer r.mapping.Unlock()
	target := mapFile(frame)
	if r.mapFile != "" && (!r.mapAt.Before(at) || time.Since(r.mapAt) < frameMapEvery) && os.Link(r.mapFile, target) == nil {
		return
	}
	s.writeMap(frame, nil)
	if fileExists(target) {
		r.mapFile, r.mapAt = target, time.Now()
	}
}
