package nimonstrate

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/spf13/cobra"
)

var namedViewports = map[string]string{
	"mobile":  "390x844",
	"tablet":  "820x1180",
	"desktop": "1440x900",
	"wide":    "1920x1080",
}

func resolveViewport(name string) (int, int, error) {
	if sized, ok := namedViewports[strings.ToLower(name)]; ok {
		name = sized
	}
	return parseViewport(name)
}

type resizeRequest struct {
	Viewport string `json:"viewport"`
}

func (s *Session) resize(width int, height int) error {
	if err := emulation.SetDeviceMetricsOverride(int64(width), int64(height), s.scale, false).Do(s.executor()); err != nil {
		return err
	}
	s.mu.Lock()
	s.width, s.height = width, height
	s.mu.Unlock()
	s.settleVisual(2 * time.Second)
	return nil
}

var resizeCmd = &cobra.Command{
	Use:     "resize <WxH|mobile|tablet|desktop|wide>",
	Short:   "Set the viewport, by size or by name, so the page relayouts; the drawn cursor and the recording follow",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		width, height, err := resolveViewport(args[0])
		if err != nil {
			return err
		}
		return remote("resize", resizeRequest{Viewport: strconv.Itoa(width) + "x" + strconv.Itoa(height)})(cmd, args)
	},
}

func init() {
	ops["resize"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[resizeRequest](payload)
		if err != nil {
			return nil, err
		}
		width, height, err := parseViewport(request.Viewport)
		if err != nil {
			return nil, err
		}
		if err := s.resize(width, height); err != nil {
			return nil, err
		}
		return map[string]string{"viewport": request.Viewport}, nil
	}
	rootCmd.AddCommand(resizeCmd)
}
