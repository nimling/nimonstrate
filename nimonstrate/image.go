package nimonstrate

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const (
	pictureBlankShare    = 99.5
	pictureBlackCeiling  = 16.0
	pictureWhiteFloor    = 239.0
	pictureEdgeStep      = 24.0
	pictureOpaque        = 128
	pictureDominantCount = 5
	pictureTile          = 16
	pictureRegionCeiling = 20
	pictureSheetCell     = 480
	pictureSheetGap      = 6
	pictureDigitScale    = 4
	pictureLabel         = 7 * pictureDigitScale
)

type pictureColour struct {
	Color string  `json:"color"`
	Share float64 `json:"share"`
}

type pictureStats struct {
	Path          string          `json:"path"`
	Width         int             `json:"width"`
	Height        int             `json:"height"`
	MeanLuminance float64         `json:"mean_luminance"`
	BlackShare    float64         `json:"black_share"`
	WhiteShare    float64         `json:"white_share"`
	TopColor      string          `json:"top_color"`
	TopShare      float64         `json:"top_share"`
	Dominant      []pictureColour `json:"dominant"`
	EdgeDensity   float64         `json:"edge_density"`
	Blank         bool            `json:"blank"`
}

type pictureDiff struct {
	Changed       bool    `json:"changed"`
	ChangedShare  float64 `json:"changed_share"`
	ChangedPixels int     `json:"changed_pixels"`
	Resized       bool    `json:"resized,omitempty"`
	Regions       []box   `json:"regions"`
}

type pictureComparison struct {
	pictureDiff
	Steps []float64 `json:"steps,omitempty"`
}

type pictureLimits struct {
	BlankShare float64
	Tolerance  float64
	MinShare   float64
}

func pictureDefaults() pictureLimits {
	return pictureLimits{BlankShare: pictureBlankShare, Tolerance: desktopColourTolerance, MinShare: desktopMotionFloor}
}

func (l pictureLimits) valid() error {
	if l.BlankShare <= 0 || l.BlankShare > 100 {
		return cli.Rejected("--blank-share is a percent above 0 and at most 100, got "+ftoa(l.BlankShare), "")
	}
	if l.Tolerance < 0 || l.Tolerance > 255 {
		return cli.Rejected("--tolerance is 0 to 255, got "+ftoa(l.Tolerance), "")
	}
	if l.MinShare < 0 || l.MinShare >= 100 {
		return cli.Rejected("--min-share is a percent from 0 and under 100, got "+ftoa(l.MinShare), "")
	}
	return nil
}

func picturePath(file string) string {
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(workDir(), file)
}

func pictureRead(file string) (*image.RGBA, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, cli.Refused("no picture at "+file, "")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, cli.Rejected(file+" is not a readable picture: "+err.Error(), "")
	}
	return pictureRGBA(img), nil
}

func pictureRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	rgba := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba
}

func pictureWrite(file string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return err
	}
	return os.WriteFile(file, buffer.Bytes(), 0o644)
}

func pictureCrop(img *image.RGBA, rect box, scale float64) (*image.RGBA, error) {
	area := image.Rect(int(math.Round(rect.X*scale)), int(math.Round(rect.Y*scale)), int(math.Round((rect.X+rect.W)*scale)), int(math.Round((rect.Y+rect.H)*scale))).Intersect(img.Bounds())
	if rect.W <= 0 || rect.H <= 0 || area.Empty() {
		return nil, cli.Refused("the region "+ftoa(rect.X)+","+ftoa(rect.Y)+","+ftoa(rect.W)+","+ftoa(rect.H)+" is outside the picture", "")
	}
	return pictureRGBA(img.SubImage(area)), nil
}

func pictureShrink(img *image.RGBA, side int) *image.RGBA {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	longest := max(width, height)
	if side <= 0 || longest <= side {
		return img
	}
	w, h := max(1, width*side/longest), max(1, height*side/longest)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		top, bottom := y*height/h, max((y+1)*height/h, y*height/h+1)
		for x := range w {
			left, right := x*width/w, max((x+1)*width/w, x*width/w+1)
			var sum [4]int
			for sy := top; sy < bottom; sy++ {
				row := img.Pix[img.PixOffset(img.Rect.Min.X+left, img.Rect.Min.Y+sy):]
				for sx := 0; sx < right-left; sx++ {
					for channel := range 4 {
						sum[channel] += int(row[sx*4+channel])
					}
				}
			}
			count := (bottom - top) * (right - left)
			at := out.PixOffset(x, y)
			for channel := range 4 {
				out.Pix[at+channel] = uint8((sum[channel] + count/2) / count)
			}
		}
	}
	return out
}

func luma(pixel []uint8) float64 {
	return 0.2126*float64(pixel[0]) + 0.7152*float64(pixel[1]) + 0.0722*float64(pixel[2])
}

func pictureMeasure(img *image.RGBA, limits pictureLimits) pictureStats {
	bounds := img.Bounds()
	stats := pictureStats{Width: bounds.Dx(), Height: bounds.Dy(), Dominant: []pictureColour{}}
	type bucket struct {
		count   int
		r, g, b int
	}
	buckets := map[int]*bucket{}
	exact := map[uint32]int{}
	var total, black, white, edges, compared int
	sum := 0.0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := img.Pix[img.PixOffset(x, y):]
			if pixel[3] < pictureOpaque {
				continue
			}
			total++
			light := luma(pixel)
			sum += light
			if light <= pictureBlackCeiling {
				black++
			}
			if light >= pictureWhiteFloor {
				white++
			}
			exact[uint32(pixel[0])<<16|uint32(pixel[1])<<8|uint32(pixel[2])]++
			key := int(pixel[0]>>4)<<8 | int(pixel[1]>>4)<<4 | int(pixel[2]>>4)
			found := buckets[key]
			if found == nil {
				found = &bucket{}
				buckets[key] = found
			}
			found.count++
			found.r += int(pixel[0])
			found.g += int(pixel[1])
			found.b += int(pixel[2])
			if x+1 < bounds.Max.X && y+1 < bounds.Max.Y {
				compared++
				right, below := img.Pix[img.PixOffset(x+1, y):], img.Pix[img.PixOffset(x, y+1):]
				if math.Abs(luma(right)-light) > pictureEdgeStep || math.Abs(luma(below)-light) > pictureEdgeStep {
					edges++
				}
			}
		}
	}
	if total == 0 {
		stats.Blank = true
		return stats
	}
	share := func(count int, of int) float64 {
		if of == 0 {
			return 0
		}
		return round2(100 * float64(count) / float64(of))
	}
	top, topCount := uint32(0), 0
	for colour, count := range exact {
		if count > topCount || count == topCount && colour < top {
			top, topCount = colour, count
		}
	}
	ground := desktopColour{R: float64(top >> 16), G: float64(top >> 8 & 0xff), B: float64(top & 0xff)}
	near := 0
	for colour, count := range exact {
		if ground.distance(desktopColour{R: float64(colour >> 16), G: float64(colour >> 8 & 0xff), B: float64(colour & 0xff)}) <= limits.Tolerance {
			near += count
		}
	}
	keys := make([]int, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if buckets[keys[i]].count != buckets[keys[j]].count {
			return buckets[keys[i]].count > buckets[keys[j]].count
		}
		return keys[i] < keys[j]
	})
	for _, key := range keys[:min(len(keys), pictureDominantCount)] {
		found := buckets[key]
		mean := desktopColour{R: float64(found.r) / float64(found.count), G: float64(found.g) / float64(found.count), B: float64(found.b) / float64(found.count)}
		stats.Dominant = append(stats.Dominant, pictureColour{Color: mean.hex(), Share: share(found.count, total)})
	}
	stats.MeanLuminance = math.Round(sum/float64(total)/255*10000) / 10000
	stats.BlackShare, stats.WhiteShare = share(black, total), share(white, total)
	stats.TopColor, stats.TopShare = ground.hex(), share(topCount, total)
	stats.EdgeDensity = share(edges, compared)
	stats.Blank = 100*float64(near)/float64(total) >= limits.BlankShare
	return stats
}

func pictureCompare(frames []*image.RGBA, limits pictureLimits) pictureComparison {
	compared := pictureComparison{pictureDiff: pictureDiff{Regions: []box{}}}
	if len(frames) < 2 {
		return compared
	}
	bounds := frames[0].Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	mask := make([]bool, width*height)
	for index := 1; index < len(frames); index++ {
		before, after := frames[index-1], frames[index]
		if after.Bounds().Dx() != width || after.Bounds().Dy() != height {
			compared.Resized, compared.Changed, compared.ChangedShare = true, true, 100
			compared.ChangedPixels = after.Bounds().Dx() * after.Bounds().Dy()
			compared.Steps = append(compared.Steps, 100)
			compared.Regions = []box{{W: float64(after.Bounds().Dx()), H: float64(after.Bounds().Dy())}}
			return compared
		}
		changed := 0
		for y := range height {
			first := before.Pix[before.PixOffset(before.Rect.Min.X, before.Rect.Min.Y+y):]
			second := after.Pix[after.PixOffset(after.Rect.Min.X, after.Rect.Min.Y+y):]
			for x := range width {
				at := x * 4
				for channel := range 4 {
					if math.Abs(float64(first[at+channel])-float64(second[at+channel])) > limits.Tolerance {
						changed++
						mask[y*width+x] = true
						break
					}
				}
			}
		}
		compared.Steps = append(compared.Steps, round2(100*float64(changed)/float64(width*height)))
		if 100*float64(changed)/float64(width*height) > limits.MinShare {
			compared.Changed = true
		}
	}
	for _, marked := range mask {
		if marked {
			compared.ChangedPixels++
		}
	}
	compared.ChangedShare = round2(100 * float64(compared.ChangedPixels) / float64(width*height))
	compared.Regions = pictureRegions(mask, width, height)
	return compared
}

func pictureRegions(mask []bool, width int, height int) []box {
	columns, rows := (width+pictureTile-1)/pictureTile, (height+pictureTile-1)/pictureTile
	type tile struct {
		count int
		area  image.Rectangle
	}
	tiles := make([]tile, columns*rows)
	for y := range height {
		for x := range width {
			if !mask[y*width+x] {
				continue
			}
			found := &tiles[y/pictureTile*columns+x/pictureTile]
			found.count++
			found.area = found.area.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	var groups []tile
	seen := make([]bool, len(tiles))
	for start := range tiles {
		if seen[start] || tiles[start].count == 0 {
			continue
		}
		group := tile{}
		seen[start] = true
		queue := []int{start}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			group.count += tiles[current].count
			group.area = group.area.Union(tiles[current].area)
			column, row := current%columns, current/columns
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					c, r := column+dx, row+dy
					if c < 0 || r < 0 || c >= columns || r >= rows || seen[r*columns+c] || tiles[r*columns+c].count == 0 {
						continue
					}
					seen[r*columns+c] = true
					queue = append(queue, r*columns+c)
				}
			}
		}
		groups = append(groups, group)
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].count > groups[j].count })
	regions := []box{}
	for _, group := range groups[:min(len(groups), pictureRegionCeiling)] {
		regions = append(regions, box{X: float64(group.area.Min.X), Y: float64(group.area.Min.Y), W: float64(group.area.Dx()), H: float64(group.area.Dy())})
	}
	return regions
}

var pictureDigits = [10]string{
	"111101101101111", "010110010010111", "111001111100111", "111001111001111", "101101111001001",
	"111100111001111", "111100111101111", "111001001001001", "111101111101111", "111101111001111",
}

func pictureNumber(img *image.RGBA, number int, at image.Point) {
	digits := []int{}
	for {
		digits = append([]int{number % 10}, digits...)
		if number /= 10; number == 0 {
			break
		}
	}
	plate := image.Rect(at.X, at.Y, at.X+(len(digits)*4+1)*pictureDigitScale, at.Y+7*pictureDigitScale)
	draw.Draw(img, plate, image.NewUniform(color.Black), image.Point{}, draw.Src)
	for index, digit := range digits {
		for cell, set := range pictureDigits[digit] {
			if set != '1' {
				continue
			}
			x, y := at.X+(index*4+1+cell%3)*pictureDigitScale, at.Y+(1+cell/3)*pictureDigitScale
			draw.Draw(img, image.Rect(x, y, x+pictureDigitScale, y+pictureDigitScale), image.NewUniform(color.RGBA{R: 255, G: 255, A: 255}), image.Point{}, draw.Src)
		}
	}
}

func pictureSheet(frames []*image.RGBA, side int) *image.RGBA {
	if side <= 0 {
		side = pictureSheetCell
	}
	cells := make([]*image.RGBA, len(frames))
	width, height := 0, 0
	for index, frame := range frames {
		cells[index] = pictureShrink(frame, side)
		width, height = max(width, cells[index].Bounds().Dx()), max(height, cells[index].Bounds().Dy())
	}
	columns := int(math.Ceil(math.Sqrt(float64(len(cells)))))
	rows := (len(cells) + columns - 1) / columns
	sheet := image.NewRGBA(image.Rect(0, 0, columns*(width+pictureSheetGap)+pictureSheetGap, rows*(height+pictureLabel+pictureSheetGap)+pictureSheetGap))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{R: 255, B: 255, A: 255}), image.Point{}, draw.Src)
	for index, cell := range cells {
		at := image.Pt(pictureSheetGap+index%columns*(width+pictureSheetGap), pictureSheetGap+index/columns*(height+pictureLabel+pictureSheetGap))
		below := at.Add(image.Pt(0, pictureLabel))
		draw.Draw(sheet, cell.Bounds().Add(below), cell, image.Point{}, draw.Src)
		pictureNumber(sheet, index+1, at)
	}
	return sheet
}

type pictureLine struct {
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
	Box        box     `json:"box"`
	CX         float64 `json:"cx"`
	CY         float64 `json:"cy"`
}

func pictureLines(file string, find string) ([]pictureLine, error) {
	needle := find
	if _, _, pattern := textPattern(find); pattern {
		needle = ""
	}
	var lines []pictureLine
	if err := desktopCall(&lines, "ocr", file, needle); err != nil {
		return nil, err
	}
	if find == "" || needle != "" {
		return lines, nil
	}
	matched := []pictureLine{}
	for _, line := range lines {
		holds, err := matchText(line.Text, find, textMatch{})
		if err != nil {
			return nil, err
		}
		if holds {
			matched = append(matched, line)
		}
	}
	return matched, nil
}

func pictureLinesPlaced(lines []pictureLine, scale float64, origin box) []pictureLine {
	placed := []pictureLine{}
	for _, line := range lines {
		line.Box = box{X: round2(origin.X + line.Box.X/scale), Y: round2(origin.Y + line.Box.Y/scale), W: round2(line.Box.W / scale), H: round2(line.Box.H / scale)}
		line.CX, line.CY = round2(line.Box.X+line.Box.W/2), round2(line.Box.Y+line.Box.H/2)
		line.Confidence = round2(line.Confidence)
		placed = append(placed, line)
	}
	return placed
}

func pictureSum(file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return string(sum[:])
}

var (
	pictureRegion    string
	pictureFind      string
	pictureOut       string
	pictureFailBlank bool
	pictureFailStill bool
	pictureLimit     = pictureDefaults()
)

var imageCmd = &cobra.Command{
	Use:     "image",
	Short:   "Measure a png without a model, of a desktop shot, a browser shot or any path: statistics, the difference between pictures and the text in it",
	GroupID: groupProject,
}

func pictureLoad(file string) (*image.RGBA, error) {
	img, err := pictureRead(picturePath(file))
	if err != nil || pictureRegion == "" {
		return img, err
	}
	region, err := parseRect(pictureRegion)
	if err != nil {
		return nil, err
	}
	return pictureCrop(img, region, 1)
}

var imageStatsCmd = &cobra.Command{
	Use:         "stats <png>",
	Short:       "Statistics of a picture as json: size, mean luminance 0 to 1, percent near black and near white, the most common colour and its percent, dominant colours, edge density and whether it is blank",
	Example:     "  nimon image stats shot.png --fail-blank\n  nimon image stats shot.png --region 0,0,400,300",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := pictureLimit.valid(); err != nil {
			return err
		}
		img, err := pictureLoad(args[0])
		if err != nil {
			return err
		}
		stats := pictureMeasure(img, pictureLimit)
		stats.Path = picturePath(args[0])
		if err := printValue(cmd.OutOrStdout(), stats); err != nil {
			return err
		}
		if pictureFailBlank && stats.Blank {
			return &cli.Error{Code: cli.ExitFailure, Message: args[0] + " is a blank render, " + stats.TopColor + " all over"}
		}
		return nil
	},
}

var imageDiffCmd = &cobra.Command{
	Use:         "diff <before> <after> [more...]",
	Short:       "What changed between two pictures, or across a series in order: percent of pixels changed, the boxes of the changed regions in pixels and the percent of each step",
	Example:     "  nimon image diff before.png after.png --fail-still",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := pictureLimit.valid(); err != nil {
			return err
		}
		frames := []*image.RGBA{}
		for _, file := range args {
			img, err := pictureLoad(file)
			if err != nil {
				return err
			}
			frames = append(frames, img)
		}
		compared := pictureCompare(frames, pictureLimit)
		if err := printValue(cmd.OutOrStdout(), compared); err != nil {
			return err
		}
		if pictureFailStill && !compared.Changed {
			return &cli.Error{Code: cli.ExitFailure, Message: "nothing changed across " + strings.Join(args, " ")}
		}
		return nil
	},
}

var imageTextCmd = &cobra.Command{
	Use:         "text <png> [--find s|/re/] [--region x,y,w,h]",
	Short:       "Read the text in a picture through the macOS Vision framework: text, confidence, box and centre in pixels of the picture; with --find only the matches, exit 1 when there is none; macOS only",
	Example:     "  nimon image text shot.png --find Play",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		file, origin := picturePath(args[0]), box{}
		if !fileExists(file) {
			return cli.Refused("no picture at "+file, "")
		}
		if pictureRegion != "" {
			img, err := pictureLoad(args[0])
			if err != nil {
				return err
			}
			origin, _ = parseRect(pictureRegion)
			origin.X, origin.Y = math.Max(0, origin.X), math.Max(0, origin.Y)
			temp, err := os.MkdirTemp("", "nimon-image-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(temp)
			file = filepath.Join(temp, "region.png")
			if err := pictureWrite(file, img); err != nil {
				return err
			}
		}
		lines, err := pictureLines(file, pictureFind)
		if err != nil {
			return err
		}
		if err := printValue(cmd.OutOrStdout(), pictureLinesPlaced(lines, 1, origin)); err != nil {
			return err
		}
		if pictureFind != "" && len(lines) == 0 {
			return &cli.Error{Code: cli.ExitFailure, Message: "no text in " + args[0] + " matches " + pictureFind}
		}
		return nil
	},
}

func pictureLimitFlags(cmd *cobra.Command, blank bool, still bool) {
	if blank {
		cmd.Flags().Float64Var(&pictureLimit.BlankShare, "blank-share", pictureBlankShare, "the percent of pixels within --tolerance of the most common colour from which a picture is blank")
	}
	if still {
		cmd.Flags().Float64Var(&pictureLimit.MinShare, "min-share", desktopMotionFloor, "the percent of pixels that must differ before two pictures count as changed")
	}
	cmd.Flags().Float64Var(&pictureLimit.Tolerance, "tolerance", desktopColourTolerance, "how far a channel, of 255, may differ and still count as the same colour")
}

func init() {
	imageStatsCmd.Flags().StringVar(&pictureRegion, "region", "", "measure only x,y,w,h of the picture, in pixels")
	imageStatsCmd.Flags().BoolVar(&pictureFailBlank, "fail-blank", false, "exit 1 when the picture is blank or one solid colour")
	pictureLimitFlags(imageStatsCmd, true, false)
	imageDiffCmd.Flags().StringVar(&pictureRegion, "region", "", "compare only x,y,w,h of the pictures, in pixels")
	imageDiffCmd.Flags().BoolVar(&pictureFailStill, "fail-still", false, "exit 1 when nothing changed")
	pictureLimitFlags(imageDiffCmd, false, true)
	imageTextCmd.Flags().StringVar(&pictureRegion, "region", "", "read only x,y,w,h of the picture, in pixels")
	imageTextCmd.Flags().StringVar(&pictureFind, "find", "", "only the text holding this, ignoring case, with the box of the match, or lines matching /pattern/; exit 1 when nothing does")
	imageCmd.AddCommand(imageStatsCmd, imageDiffCmd, imageTextCmd)
	rootCmd.AddCommand(imageCmd)
}
