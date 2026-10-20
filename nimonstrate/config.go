package nimonstrate

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	projectDirName    = ".nimon"
	configFileName    = "config.env"
	keyPrefix         = "NIMON_"
	defaultProfile    = "default"
	defaultViewport   = "1440x900"
	defaultScale      = "2"
	defaultCursorSize = "24"
	defaultFocusDim   = "0.6"
	defaultZoomScale  = "1.8"
	defaultRecordFPS  = "30"
	defaultGifFPS     = "12"
	defaultGifWidth   = "960"
	defaultTagPrefix  = "data-nim"
	defaultAIMode     = "marks"
	outputTable       = "table"
	outputJSON        = "json"
)

type setting struct {
	Key     string
	Flag    string
	Default string
	Usage   string
}

var settings = []setting{
	{Key: "NIMON_SESSION", Usage: "the session name, one browser per session, default one per repository"},
	{Key: "NIMON_BROWSER", Usage: "the browser to launch, a .app or an executable; empty is the machine's default browser, or the first Chromium one when that speaks no DevTools protocol"},
	{Key: "NIMON_PROFILE", Default: defaultProfile, Usage: "the browser profile under ~/.nimon/profiles"},
	{Key: "NIMON_HEADLESS", Default: "false", Usage: "run the browser without a window"},
	{Key: "NIMON_VIEWPORT", Default: defaultViewport, Usage: "the viewport as WxH"},
	{Key: "NIMON_BROWSER_SCALE", Default: defaultScale, Usage: "the device scale factor captured"},
	{Key: "NIMON_BROWSER_ARGS", Usage: "extra browser flags"},
	{Key: "NIMON_BASE_URL", Usage: "the url a route is resolved against"},
	{Key: "NIMON_ROUTES", Usage: "glob to route pairs the pr skill maps changed files with"},
	{Key: "NIMON_SERVICES", Usage: "the services list the service command reads"},
	{Key: "NIMON_CURSOR_SIZE", Default: defaultCursorSize, Usage: "the drawn cursor size in px"},
	{Key: "NIMON_CURSOR_STYLE", Default: "arrow", Usage: "arrow, dot or ring"},
	{Key: "NIMON_CURSOR_COLOR", Usage: "the drawn cursor colour"},
	{Key: "NIMON_CURSOR_SPEED", Default: "1", Usage: "a multiplier on cursor travel time"},
	{Key: "NIMON_CURSOR_CLICK", Default: "ripple", Usage: "ripple, pulse or none"},
	{Key: "NIMON_KEYS_SHOW", Default: "true", Usage: "draw keycaps for keys pressed"},
	{Key: "NIMON_KEYS_POSITION", Default: "bottom", Usage: "where keycaps sit"},
	{Key: "NIMON_TYPING_DELAY", Default: "40ms", Usage: "the delay between typed characters"},
	{Key: "NIMON_SETTLE", Default: "4s", Usage: "the longest an action waits for animations, transitions, spinners and busy regions to finish"},
	{Key: "NIMON_RECORD_HOLD", Default: "400ms", Usage: "how long a recording holds on the settled result of each action"},
	{Key: "NIMON_FOCUS_DIM", Default: defaultFocusDim, Usage: "the dim opacity around a focused target"},
	{Key: "NIMON_FOCUS_PAD", Default: "12", Usage: "the padding around a focused target in px"},
	{Key: "NIMON_FOCUS_RADIUS", Default: "8", Usage: "the corner radius of the focus hole in px"},
	{Key: "NIMON_ZOOM_SCALE", Default: defaultZoomScale, Usage: "the camera zoom scale"},
	{Key: "NIMON_ZOOM_DURATION", Default: "600ms", Usage: "the camera move duration"},
	{Key: "NIMON_ZOOM_EASE", Default: "ease-in-out", Usage: "the camera easing"},
	{Key: "NIMON_CAPTION_POSITION", Default: "bottom", Usage: "where captions sit"},
	{Key: "NIMON_RECORD_FPS", Default: defaultRecordFPS, Usage: "the mp4 frame rate"},
	{Key: "NIMON_RECORD_FORMAT", Default: "mp4,gif", Usage: "the formats record stop writes"},
	{Key: "NIMON_STORE", Usage: "the store root; default " + projectDirName + " in a project, ~/" + projectDirName + " outside one; every host gets a folder under it"},
	{Key: "NIMON_RECORD_REDACT", Usage: "css selectors blurred in every recording"},
	{Key: "NIMON_GIF_FPS", Default: defaultGifFPS, Usage: "the gif frame rate"},
	{Key: "NIMON_GIF_WIDTH", Default: defaultGifWidth, Usage: "the gif width in px"},
	{Key: "NIMON_TAG_PREFIX", Default: defaultTagPrefix, Usage: "the test tag attribute prefix"},
	{Key: "NIMON_AI_MODE", Default: defaultAIMode, Usage: "off, marks or coords"},
	{Key: "NIMON_OUTPUT", Flag: "json", Default: outputTable, Usage: "table or json"},
	{Key: "NIMON_NO_COLOR", Flag: "no-color", Default: "false", Usage: "never colour the output"},
	{Key: "NIMON_NO_BANNER", Flag: "no-banner", Default: "false", Usage: "never print the banner"},
	{Key: "NIMON_VERBOSE", Flag: "verbose", Default: "false", Usage: "print the call chain to stderr"},
}

type configRow struct {
	Setting string `json:"setting"`
	Value   string `json:"value"`
	Source  string `json:"source"`
}

type configFile struct {
	path   string
	values map[string]string
}

var (
	loadedConfigFiles []configFile
	rootFlags         *pflag.FlagSet
)

func SettingKeys() []string {
	keys := make([]string, 0, len(settings))
	for _, entry := range settings {
		keys = append(keys, entry.Key)
	}
	return keys
}

func settingFor(key string) (setting, bool) {
	for _, entry := range settings {
		if entry.Key == key {
			return entry, true
		}
	}
	return setting{}, false
}

func secretKey(key string) bool {
	for _, suffix := range []string{"_SECRET", "_TOKEN", "_KEY", "_PASSWORD"} {
		if strings.HasSuffix(key, suffix) {
			return true
		}
	}
	return false
}

func LoadFiles() error {
	loadedConfigFiles = nil

	if envFile != "" {
		if err := loadConfigFile(envFile, false); err != nil {
			return err
		}
	}
	if path := projectConfigPath(); path != "" {
		if err := loadConfigFile(path, true); err != nil {
			return err
		}
	}
	path, err := globalConfigPath()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(path); statErr == nil {
		if err := loadConfigFile(path, false); err != nil {
			return err
		}
	}
	return nil
}

func loadConfigFile(path string, project bool) error {
	values, err := godotenv.Read(path)
	if err != nil {
		return cli.Rejected("read "+path+": "+err.Error(), "")
	}
	if project {
		for key := range values {
			if secretKey(key) {
				return cli.Refused(key+" is in "+path+", and a secret never lives in a project file because that file is committed. Remove the line, then set it in the environment or with nimon config put "+key+"=...", "")
			}
		}
	}
	loadedConfigFiles = append(loadedConfigFiles, configFile{path: path, values: values})
	return nil
}

func ProjectRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, projectDirName, configFileName)); statErr == nil {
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

func projectConfigPath() string {
	root := ProjectRoot()
	if root == "" {
		return ""
	}
	path := filepath.Join(root, projectDirName, configFileName)
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

func homeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", cli.Refused("read the home directory: "+err.Error(), "")
	}
	return filepath.Join(home, projectDirName), nil
}

func globalConfigPath() (string, error) {
	dir, err := homeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configFileName), nil
}

func workingConfigPath() (string, error) {
	root := ProjectRoot()
	if root == "" {
		dir, err := os.Getwd()
		if err != nil {
			return "", cli.Rejected("read the working directory: "+err.Error(), "")
		}
		root = dir
	}
	return filepath.Join(root, projectDirName, configFileName), nil
}

func flagChanged(entry setting) bool {
	if entry.Flag == "" || rootFlags == nil {
		return false
	}
	flag := rootFlags.Lookup(entry.Flag)
	return flag != nil && flag.Changed
}

func flagValue(entry setting) string {
	flag := rootFlags.Lookup(entry.Flag)
	if entry.Key == "NIMON_OUTPUT" {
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
	for _, file := range loadedConfigFiles {
		if value, found := file.values[key]; found {
			return value
		}
	}
	return entry.Default
}

func SettingBool(key string) bool {
	return strings.EqualFold(Setting(key), "true")
}

func settingSource(key string) string {
	entry, _ := settingFor(key)
	if flagChanged(entry) {
		return "flag"
	}
	if _, present := os.LookupEnv(key); present {
		return "environment"
	}
	for _, file := range loadedConfigFiles {
		if _, found := file.values[key]; found {
			return file.path
		}
	}
	return "default"
}

func maskSecret(value string) string {
	if value == "" {
		return ""
	}
	if len(value) <= 4 {
		return strings.Repeat("x", len(value))
	}
	return strings.Repeat("x", len(value)-4) + value[len(value)-4:]
}

func traceConfig() {
	if !verboseFlag {
		return
	}
	for _, key := range SettingKeys() {
		value := Setting(key)
		if secretKey(key) {
			value = maskSecret(value)
		}
		if value == "" {
			value = "unset"
		}
		trace("config %s=%s from %s", key, value, settingSource(key))
	}
}

var configProject bool

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Every NIMON_ setting, layered from flags, the environment, " + projectDirName + "/" + configFileName + " and ~/" + projectDirName + "/" + configFileName,
}

var configGetCmd = &cobra.Command{
	Use:   verbGet + " [KEY|part]",
	Short: "Print every resolved setting and its layer, one bare value for a key, or the settings of one part such as cursor",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			key := strings.ToUpper(strings.TrimSpace(args[0]))
			if _, found := settingFor(key); found {
				cmd.Println(Setting(key))
				return nil
			}
			if _, found := settingFor(keyPrefix + key); found {
				cmd.Println(Setting(keyPrefix + key))
				return nil
			}
			rows := configRows(keyPrefix + key + "_")
			if len(rows) == 0 {
				return cli.Rejected("no setting or part is called "+args[0]+", the parts are "+strings.Join(settingParts(), ", "), "")
			}
			return printValue(cmd.OutOrStdout(), rows)
		}
		return printValue(cmd.OutOrStdout(), configRows(""))
	},
}

func configRows(prefix string) []configRow {
	var rows []configRow
	for _, key := range SettingKeys() {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		value := Setting(key)
		if secretKey(key) {
			value = maskSecret(value)
		}
		rows = append(rows, configRow{Setting: key, Value: value, Source: settingSource(key)})
	}
	return rows
}

func settingParts() []string {
	seen := map[string]bool{}
	var parts []string
	for _, key := range SettingKeys() {
		rest := strings.TrimPrefix(key, keyPrefix)
		part, _, found := strings.Cut(rest, "_")
		if !found || seen[part] {
			continue
		}
		seen[part] = true
		parts = append(parts, strings.ToLower(part))
	}
	sort.Strings(parts)
	return parts
}

var configPutCmd = &cobra.Command{
	Use:     verbPut + " <KEY=value> [KEY=value]",
	Aliases: []string{"set"},
	Short:   "Write settings into ~/" + projectDirName + "/" + configFileName + ", or into the project file with --project",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := targetConfigPath()
		if err != nil {
			return err
		}

		values := map[string]string{}
		if _, statErr := os.Stat(path); statErr == nil {
			values, err = godotenv.Read(path)
			if err != nil {
				return cli.Rejected("read "+path+": "+err.Error(), "")
			}
		}

		for _, entry := range args {
			key, value, found := strings.Cut(entry, "=")
			if !found || key == "" {
				return cli.Rejected("entries look like KEY=value, got "+entry, "")
			}
			key = strings.ToUpper(strings.TrimSpace(key))
			if !strings.HasPrefix(key, keyPrefix) {
				key = keyPrefix + key
			}
			if _, known := settingFor(key); !known {
				return cli.Rejected("unknown key "+key+", use one of "+strings.Join(SettingKeys(), ", "), "")
			}
			if configProject && secretKey(key) {
				return cli.Refused(key+" never goes in the project file, because that file is committed. Write it without --project or set it in the environment", "")
			}
			values[key] = value
		}

		if err := writeConfigFile(path, values); err != nil {
			return err
		}
		cmd.Println("wrote " + path)
		return nil
	},
}

var configPathCmd = &cobra.Command{
	Use:   "path",
	Short: "Print the installed config path, or the project one with --project",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := targetConfigPath()
		if err != nil {
			return err
		}
		cmd.Println(path)
		return nil
	},
}

func targetConfigPath() (string, error) {
	if configProject {
		return workingConfigPath()
	}
	return globalConfigPath()
}

func writeConfigFile(path string, values map[string]string) error {
	mode := os.FileMode(0o600)
	dirMode := os.FileMode(0o700)
	if configProject {
		mode = 0o644
		dirMode = 0o755
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var body strings.Builder
	for _, key := range keys {
		body.WriteString(key + "=" + values[key] + "\n")
	}
	if err := os.WriteFile(path, []byte(body.String()), mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

func init() {
	configPutCmd.Flags().BoolVar(&configProject, "project", false, "write the project file at the git root instead of the installed one")
	configPathCmd.Flags().BoolVar(&configProject, "project", false, "print the project file path instead of the installed one")
	configCmd.AddCommand(configGetCmd, configPutCmd, configPathCmd)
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
