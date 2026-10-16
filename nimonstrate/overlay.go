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
	size, _ := strconv.Atoi(Setting("NIMONSTRATE_CURSOR_SIZE"))
	dim, _ := strconv.ParseFloat(Setting("NIMONSTRATE_FOCUS_DIM"), 64)
	pad, _ := strconv.Atoi(Setting("NIMONSTRATE_FOCUS_PAD"))
	radius, _ := strconv.Atoi(Setting("NIMONSTRATE_FOCUS_RADIUS"))
	return map[string]any{
		"cursorSize":      size,
		"cursorStyle":     Setting("NIMONSTRATE_CURSOR_STYLE"),
		"cursorColor":     Setting("NIMONSTRATE_CURSOR_COLOR"),
		"click":           Setting("NIMONSTRATE_CURSOR_CLICK"),
		"keysShow":        SettingBool("NIMONSTRATE_KEYS_SHOW"),
		"keysPosition":    Setting("NIMONSTRATE_KEYS_POSITION"),
		"captionPosition": Setting("NIMONSTRATE_CAPTION_POSITION"),
		"focusDim":        dim,
		"focusPad":        pad,
		"focusRadius":     radius,
		"tagPrefix":       Setting("NIMONSTRATE_TAG_PREFIX"),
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
