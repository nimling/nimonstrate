package nimonstrate

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/pflag"
)

const (
	projectDirName      = ".nimon"
	storeDirName        = ".nimonstrate"
	keyPrefix           = "NIMON_"
	defaultProfile      = "default"
	defaultViewport     = "1440x900"
	defaultScale        = "2"
	headlessScale       = "1"
	defaultCursorSize   = "24"
	defaultSpotlightDim = "0.6"
	defaultZoomScale    = "1.8"
	defaultRecordFPS    = "30"
	defaultGifFPS       = "12"
	defaultGifWidth     = "960"
	defaultTagPrefix    = "data-nim"
	defaultAIMode       = "marks"
	outputTable         = "table"
	outputJSON          = "json"
)

var settings = &cli.Settings{Name: "nimon", Prefix: keyPrefix, Output: output, Keys: []cli.Setting{
	{Key: "session", Env: "NIMON_SESSION"},
	{Key: "browser", Env: "NIMON_BROWSER"},
	{Key: "profile", Env: "NIMON_PROFILE"},
	{Key: "new_browser", Env: "NIMON_NEW_BROWSER", Flag: "new-browser"},
	{Key: "new_tab", Env: "NIMON_NEW_TAB", Flag: "new-tab"},
	{Key: "headless", Env: "NIMON_HEADLESS"},
	{Key: "viewport", Env: "NIMON_VIEWPORT"},
	{Key: "browser_scale", Env: "NIMON_BROWSER_SCALE"},
	{Key: "browser_args", Env: "NIMON_BROWSER_ARGS"},
	{Key: "idle", Env: "NIMON_IDLE"},
	{Key: "base_url", Env: "NIMON_BASE_URL", Flag: "base-url"},
	{Key: "timeout", Env: "NIMON_TIMEOUT", Flag: "timeout"},
	{Key: "update_snapshots", Env: "NIMON_UPDATE_SNAPSHOTS"},
	{Key: "routes", Env: "NIMON_ROUTES"},
	{Key: "services", Env: "NIMON_SERVICES"},
	{Key: "cursor_size", Env: "NIMON_CURSOR_SIZE"},
	{Key: "cursor_style", Env: "NIMON_CURSOR_STYLE"},
	{Key: "cursor_color", Env: "NIMON_CURSOR_COLOR"},
	{Key: "cursor_speed", Env: "NIMON_CURSOR_SPEED"},
	{Key: "cursor_click", Env: "NIMON_CURSOR_CLICK"},
	{Key: "burst", Env: "NIMON_BURST"},
	{Key: "burst_when", Env: "NIMON_BURST_WHEN"},
	{Key: "burst_emoji", Env: "NIMON_BURST_EMOJI"},
	{Key: "keys_show", Env: "NIMON_KEYS_SHOW"},
	{Key: "keys_position", Env: "NIMON_KEYS_POSITION"},
	{Key: "pace", Env: "NIMON_PACE", Flag: "pace"},
	{Key: "history_days", Env: "NIMON_HISTORY_DAYS"},
	{Key: "eval_max", Env: "NIMON_EVAL_MAX"},
	{Key: "typing_delay", Env: "NIMON_TYPING_DELAY"},
	{Key: "settle", Env: "NIMON_SETTLE"},
	{Key: "record_hold", Env: "NIMON_RECORD_HOLD"},
	{Key: "spotlight_dim", Env: "NIMON_SPOTLIGHT_DIM"},
	{Key: "spotlight_pad", Env: "NIMON_SPOTLIGHT_PAD"},
	{Key: "spotlight_radius", Env: "NIMON_SPOTLIGHT_RADIUS"},
	{Key: "zoom_scale", Env: "NIMON_ZOOM_SCALE"},
	{Key: "zoom_duration", Env: "NIMON_ZOOM_DURATION"},
	{Key: "zoom_ease", Env: "NIMON_ZOOM_EASE"},
	{Key: "caption_position", Env: "NIMON_CAPTION_POSITION"},
	{Key: "record_fps", Env: "NIMON_RECORD_FPS"},
	{Key: "record_format", Env: "NIMON_RECORD_FORMAT"},
	{Key: "store", Env: "NIMON_STORE"},
	{Key: "record_redact", Env: "NIMON_RECORD_REDACT"},
	{Key: "gif_fps", Env: "NIMON_GIF_FPS"},
	{Key: "gif_width", Env: "NIMON_GIF_WIDTH"},
	{Key: "tag_prefix", Env: "NIMON_TAG_PREFIX"},
	{Key: "ai_mode", Env: "NIMON_AI_MODE"},
	{Key: "output", Env: "NIMON_OUTPUT", Flag: "json"},
	{Key: "no_color", Env: "NIMON_NO_COLOR", Flag: "no-color"},
	{Key: "no_banner", Env: "NIMON_NO_BANNER", Flag: "no-banner"},
	{Key: "verbose", Env: "NIMON_VERBOSE", Flag: "verbose"},
}}

var defaults = map[string]string{
	"NIMON_BROWSER":          defaultBrowserName,
	"NIMON_PROFILE":          defaultProfile,
	"NIMON_NEW_BROWSER":      "false",
	"NIMON_NEW_TAB":          "false",
	"NIMON_HEADLESS":         "false",
	"NIMON_VIEWPORT":         defaultViewport,
	"NIMON_BROWSER_SCALE":    defaultScale,
	"NIMON_IDLE":             "30m",
	"NIMON_CURSOR_SIZE":      defaultCursorSize,
	"NIMON_CURSOR_STYLE":     "arrow",
	"NIMON_CURSOR_SPEED":     "1",
	"NIMON_CURSOR_CLICK":     "ripple",
	"NIMON_BURST":            "none",
	"NIMON_BURST_WHEN":       "click",
	"NIMON_BURST_EMOJI":      "🎉✨⭐💥🚀",
	"NIMON_KEYS_SHOW":        "true",
	"NIMON_KEYS_POSITION":    "bottom",
	"NIMON_PACE":             paceFast,
	"NIMON_HISTORY_DAYS":     "30",
	"NIMON_STORE":            storeDirName,
	"NIMON_EVAL_MAX":         "4000",
	"NIMON_TYPING_DELAY":     "40ms",
	"NIMON_SETTLE":           "4s",
	"NIMON_TIMEOUT":          defaultTimeout,
	"NIMON_UPDATE_SNAPSHOTS": "false",
	"NIMON_RECORD_HOLD":      "400ms",
	"NIMON_SPOTLIGHT_DIM":    defaultSpotlightDim,
	"NIMON_SPOTLIGHT_PAD":    "12",
	"NIMON_SPOTLIGHT_RADIUS": "8",
	"NIMON_ZOOM_SCALE":       defaultZoomScale,
	"NIMON_ZOOM_DURATION":    "600ms",
	"NIMON_ZOOM_EASE":        "ease-in-out",
	"NIMON_CAPTION_POSITION": "bottom",
	"NIMON_RECORD_FPS":       defaultRecordFPS,
	"NIMON_RECORD_FORMAT":    "mp4,gif",
	"NIMON_GIF_FPS":          defaultGifFPS,
	"NIMON_GIF_WIDTH":        defaultGifWidth,
	"NIMON_TAG_PREFIX":       defaultTagPrefix,
	"NIMON_AI_MODE":          defaultAIMode,
	"NIMON_OUTPUT":           outputTable,
	"NIMON_NO_COLOR":         "false",
	"NIMON_NO_BANNER":        "false",
	"NIMON_VERBOSE":          "false",
}

var configCmd = settings.ConfigCommand()

var rootFlags *pflag.FlagSet

func SettingKeys() []string {
	keys := make([]string, 0, len(settings.Keys))
	for _, entry := range settings.Keys {
		keys = append(keys, entry.Env)
	}
	return keys
}

func settingFor(key string) (cli.Setting, bool) {
	for _, entry := range settings.Keys {
		if entry.Env == key {
			return entry, true
		}
	}
	return cli.Setting{}, false
}

func ProjectRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, projectDirName, cli.ConfigFile)); statErr == nil {
			return dir
		}
		if _, statErr := os.Stat(filepath.Join(dir, ".git")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func flagChanged(entry cli.Setting) bool {
	if entry.Flag == "" || rootFlags == nil {
		return false
	}
	flag := rootFlags.Lookup(entry.Flag)
	return flag != nil && flag.Changed
}

func flagValue(entry cli.Setting) string {
	flag := rootFlags.Lookup(entry.Flag)
	if entry.Env == "NIMON_OUTPUT" {
		if flag.Value.String() == "true" {
			return outputJSON
		}
		return outputTable
	}
	return flag.Value.String()
}

func Setting(key string) string {
	entry, found := settingFor(key)
	if !found {
		return ""
	}
	if flagChanged(entry) {
		return flagValue(entry)
	}
	if value, present := os.LookupEnv(key); present {
		return value
	}
	return defaults[key]
}

func SettingBool(key string) bool {
	return strings.EqualFold(Setting(key), "true")
}

func traceConfig() {
	if !verboseFlag {
		return
	}
	for _, source := range settings.Loaded.Values {
		value := Setting(source.Env)
		if value == "" {
			value = "unset"
		}
		layer := source.Layer
		if layer == "" {
			layer = "default"
		}
		trace("config %s=%s from %s", source.Key, value, layer)
	}
}

func settingFloat(key string, fallback float64) float64 {
	value, err := strconv.ParseFloat(Setting(key), 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func settingDuration(key string, fallback time.Duration) time.Duration {
	value, err := parseDuration(Setting(key), fallback)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

func sessionScale(given string, headless bool) (float64, bool, error) {
	text, defaulted := given, false
	if text == "" {
		text = os.Getenv("NIMON_BROWSER_SCALE")
	}
	if text == "" {
		text, defaulted = defaultScale, headless
	}
	if defaulted {
		text = headlessScale
	}
	scale, err := strconv.ParseFloat(text, 64)
	if err != nil || scale <= 0 {
		return 0, false, cli.Rejected("NIMON_BROWSER_SCALE is "+text+", which is not a number above zero", "")
	}
	return scale, defaulted, nil
}
