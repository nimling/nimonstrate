package nimonstrate

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
)

//go:embed overlay/dist/overlay.js
var overlaySource string

func overlayOptions() map[string]any {
	size, _ := strconv.Atoi(Setting("NIMON_CURSOR_SIZE"))
	dim, _ := strconv.ParseFloat(Setting("NIMON_SPOTLIGHT_DIM"), 64)
	pad, _ := strconv.Atoi(Setting("NIMON_SPOTLIGHT_PAD"))
	radius, _ := strconv.Atoi(Setting("NIMON_SPOTLIGHT_RADIUS"))
	return map[string]any{
		"cursorSize":      size,
		"cursorStyle":     Setting("NIMON_CURSOR_STYLE"),
		"cursorColor":     Setting("NIMON_CURSOR_COLOR"),
		"click":           Setting("NIMON_CURSOR_CLICK"),
		"burst":           Setting("NIMON_BURST"),
		"burstWhen":       Setting("NIMON_BURST_WHEN"),
		"burstEmoji":      Setting("NIMON_BURST_EMOJI"),
		"keysShow":        SettingBool("NIMON_KEYS_SHOW"),
		"keysPosition":    Setting("NIMON_KEYS_POSITION"),
		"captionPosition": Setting("NIMON_CAPTION_POSITION"),
		"spotlightDim":    dim,
		"spotlightPad":    pad,
		"spotlightRadius": radius,
		"tagPrefix":       Setting("NIMON_TAG_PREFIX"),
	}
}

func overlayBootstrap() string {
	options, _ := json.Marshal(overlayOptions())
	var out strings.Builder
	out.WriteString("globalThis.__nimonstrateVisible = true;\n")
	out.WriteString(overlaySource)
	out.WriteString("\n;__nimonstrate.configure(" + string(options) + ");\n")
	out.WriteString("__nimonstrate.show(true);\n")
	return out.String()
}
