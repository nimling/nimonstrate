package nimonstrate

import (
	"encoding/json"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type emulateRequest struct {
	ColorScheme  string `json:"color_scheme,omitempty"`
	Motion       string `json:"motion,omitempty"`
	ForcedColors string `json:"forced_colors,omitempty"`
	Clear        bool   `json:"clear,omitempty"`
}

var mediaChoices = map[string][]string{
	"prefers-color-scheme":   {"light", "dark"},
	"prefers-reduced-motion": {"reduce", "no-preference"},
	"forced-colors":          {"active", "none"},
}

func mediaFeatures(request emulateRequest) ([]*emulation.MediaFeature, error) {
	features := []*emulation.MediaFeature{}
	for name, value := range map[string]string{"prefers-color-scheme": request.ColorScheme, "prefers-reduced-motion": request.Motion, "forced-colors": request.ForcedColors} {
		if value == "" {
			continue
		}
		allowed := false
		for _, one := range mediaChoices[name] {
			allowed = allowed || one == value
		}
		if !allowed {
			return nil, cli.Refused(name+" is one of "+mediaChoices[name][0]+" or "+mediaChoices[name][1], "")
		}
		features = append(features, &emulation.MediaFeature{Name: name, Value: value})
	}
	return features, nil
}

var emulateFlags emulateRequest

var emulateCmd = &cobra.Command{
	Use:     "emulate [--color-scheme --motion --forced-colors | --clear]",
	Short:   "Emulate the media features a page styles by, so a dark mode, reduced motion or forced colors layout can be driven and shot; --clear goes back to the browser's own",
	Example: "  nimon emulate --color-scheme dark\n  nimon emulate --motion reduce --forced-colors active\n  nimon emulate --clear",
	GroupID: groupBrowser,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := mediaFeatures(emulateFlags); err != nil {
			return err
		}
		if !emulateFlags.Clear && emulateFlags.ColorScheme == "" && emulateFlags.Motion == "" && emulateFlags.ForcedColors == "" {
			return cli.Refused("name a feature to emulate, or --clear", "")
		}
		return remote("emulate", emulateFlags)(cmd, args)
	},
}

func init() {
	ops["emulate"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[emulateRequest](payload)
		if err != nil {
			return nil, err
		}
		features := []*emulation.MediaFeature{}
		if !request.Clear {
			if features, err = mediaFeatures(request); err != nil {
				return nil, err
			}
		}
		if err := chromedp.Run(s.ctx, emulation.SetEmulatedMedia().WithFeatures(features)); err != nil {
			return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not emulate the media features", Cause: err}
		}
		shown := map[string]string{}
		for _, one := range features {
			shown[one.Name] = one.Value
		}
		return map[string]any{"emulated": shown}, nil
	}
	emulateCmd.Flags().StringVar(&emulateFlags.ColorScheme, "color-scheme", "", "prefers-color-scheme: light or dark")
	emulateCmd.Flags().StringVar(&emulateFlags.Motion, "motion", "", "prefers-reduced-motion: reduce or no-preference")
	emulateCmd.Flags().StringVar(&emulateFlags.ForcedColors, "forced-colors", "", "forced-colors: active or none")
	emulateCmd.Flags().BoolVar(&emulateFlags.Clear, "clear", false, "stop emulating every media feature")
	rootCmd.AddCommand(emulateCmd)
}
