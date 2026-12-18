package nimonstrate

import (
	_ "embed"
	"encoding/json"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/chromedp/cdproto/emulation"
	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

//go:embed devices.json
var devicesSource []byte

type size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type device struct {
	UserAgent          string  `json:"userAgent"`
	Screen             *size   `json:"screen,omitempty"`
	Viewport           size    `json:"viewport"`
	DeviceScaleFactor  float64 `json:"deviceScaleFactor"`
	IsMobile           bool    `json:"isMobile"`
	HasTouch           bool    `json:"hasTouch"`
	DefaultBrowserType string  `json:"defaultBrowserType"`
}

type geolocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Accuracy  float64 `json:"accuracy"`
}

type httpCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Origin   string `json:"origin,omitempty"`
}

type emulateRequest struct {
	ColorScheme       string            `json:"color_scheme,omitempty"`
	Motion            string            `json:"motion,omitempty"`
	ForcedColors      string            `json:"forced_colors,omitempty"`
	Clear             bool              `json:"clear,omitempty"`
	Device            string            `json:"device,omitempty"`
	Viewport          *size             `json:"viewport,omitempty"`
	Screen            *size             `json:"screen,omitempty"`
	UserAgent         string            `json:"userAgent,omitempty"`
	Locale            string            `json:"locale,omitempty"`
	TimezoneID        string            `json:"timezoneId,omitempty"`
	Geolocation       *geolocation      `json:"geolocation,omitempty"`
	Permissions       []string          `json:"permissions,omitempty"`
	Offline           *bool             `json:"offline,omitempty"`
	HTTPCredentials   *httpCredentials  `json:"httpCredentials,omitempty"`
	ExtraHTTPHeaders  map[string]string `json:"extraHTTPHeaders,omitempty"`
	JavaScriptEnabled *bool             `json:"javaScriptEnabled,omitempty"`
	IsMobile          *bool             `json:"isMobile,omitempty"`
	HasTouch          *bool             `json:"hasTouch,omitempty"`
	DeviceScaleFactor float64           `json:"deviceScaleFactor,omitempty"`
}

var mediaChoices = map[string][]string{
	"prefers-color-scheme":   {"light", "dark"},
	"prefers-reduced-motion": {"reduce", "no-preference"},
	"forced-colors":          {"active", "none"},
}

var webPermissions = map[string][]string{
	"geolocation":          {"geolocation"},
	"midi":                 {"midi"},
	"notifications":        {"notifications"},
	"camera":               {"videoCapture"},
	"microphone":           {"audioCapture"},
	"background-sync":      {"backgroundSync"},
	"ambient-light-sensor": {"sensors"},
	"accelerometer":        {"sensors"},
	"gyroscope":            {"sensors"},
	"magnetometer":         {"sensors"},
	"clipboard-read":       {"clipboardReadWrite"},
	"clipboard-write":      {"clipboardSanitizedWrite"},
	"payment-handler":      {"paymentHandler"},
	"midi-sysex":           {"midiSysex"},
	"storage-access":       {"storageAccess"},
	"local-fonts":          {"localFonts"},
	"local-network-access": {"localNetworkAccess", "localNetwork", "loopbackNetwork"},
	"screen-wake-lock":     {"wakeLockScreen"},
}

var deviceTable = sync.OnceValues(func() (map[string]device, error) {
	table := map[string]device{}
	return table, json.Unmarshal(devicesSource, &table)
})

func lookupDevice(name string) (device, error) {
	table, err := deviceTable()
	if err != nil {
		return device{}, err
	}
	if found, ok := table[name]; ok {
		return found, nil
	}
	var near []string
	for known := range table {
		if strings.Contains(strings.ToLower(known), strings.ToLower(name)) {
			near = append(near, known)
		}
	}
	sort.Strings(near)
	hint := "Run nimon emulate --device list for the names."
	if len(near) > 0 {
		hint = "Did you mean " + strings.Join(near, ", ") + "?"
	}
	return device{}, cli.Rejected("no device is called "+name, hint)
}

func deviceNames() ([]string, error) {
	table, err := deviceTable()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(table))
	for name := range table {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func verifyGeolocation(place *geolocation) error {
	if place == nil {
		return nil
	}
	if place.Longitude < -180 || place.Longitude > 180 {
		return cli.Rejected("geolocation.longitude: precondition -180 <= LONGITUDE <= 180 failed.", "")
	}
	if place.Latitude < -90 || place.Latitude > 90 {
		return cli.Rejected("geolocation.latitude: precondition -90 <= LATITUDE <= 90 failed.", "")
	}
	if place.Accuracy < 0 {
		return cli.Rejected("geolocation.accuracy: precondition 0 <= ACCURACY failed.", "")
	}
	return nil
}

func protocolPermissions(permissions []string) ([]string, error) {
	var out []string
	for _, permission := range permissions {
		mapped, found := webPermissions[permission]
		if !found {
			return nil, cli.Rejected("Unknown permission: "+permission, "")
		}
		out = append(out, mapped...)
	}
	return out, nil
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

func (r emulateRequest) media() bool {
	return r.ColorScheme != "" || r.Motion != "" || r.ForcedColors != ""
}

func (r emulateRequest) metrics() bool {
	return r.Viewport != nil || r.Screen != nil || r.IsMobile != nil || r.DeviceScaleFactor != 0
}

func (r emulateRequest) asked() bool {
	context := r
	context.ColorScheme, context.Motion, context.ForcedColors, context.Clear = "", "", "", false
	return r.media() || !reflect.DeepEqual(context, emulateRequest{})
}

func (r emulateRequest) resolved() (emulateRequest, error) {
	if r.Device != "" {
		found, err := lookupDevice(r.Device)
		if err != nil {
			return r, err
		}
		if r.UserAgent == "" {
			r.UserAgent = found.UserAgent
		}
		if r.Viewport == nil {
			viewport := found.Viewport
			r.Viewport = &viewport
		}
		if r.Screen == nil && found.Screen != nil {
			screen := *found.Screen
			r.Screen = &screen
		}
		if r.DeviceScaleFactor == 0 {
			r.DeviceScaleFactor = found.DeviceScaleFactor
		}
		if r.IsMobile == nil {
			r.IsMobile = &found.IsMobile
		}
		if r.HasTouch == nil {
			r.HasTouch = &found.HasTouch
		}
	}
	if _, err := mediaFeatures(r); err != nil {
		return r, err
	}
	if err := verifyGeolocation(r.Geolocation); err != nil {
		return r, err
	}
	if _, err := protocolPermissions(r.Permissions); err != nil {
		return r, err
	}
	return r, nil
}

func (r emulateRequest) over(previous emulateRequest) emulateRequest {
	next := previous
	if r.UserAgent != "" {
		next.UserAgent = r.UserAgent
	}
	if r.Locale != "" {
		next.Locale = r.Locale
	}
	if r.TimezoneID != "" {
		next.TimezoneID = r.TimezoneID
	}
	if r.Geolocation != nil {
		next.Geolocation = r.Geolocation
	}
	if r.Permissions != nil {
		next.Permissions = slices.Clone(r.Permissions)
	}
	if r.Offline != nil {
		next.Offline = r.Offline
	}
	if r.HTTPCredentials != nil {
		next.HTTPCredentials = r.HTTPCredentials
	}
	if r.ExtraHTTPHeaders != nil {
		next.ExtraHTTPHeaders = r.ExtraHTTPHeaders
	}
	if r.JavaScriptEnabled != nil {
		next.JavaScriptEnabled = r.JavaScriptEnabled
	}
	if r.IsMobile != nil {
		next.IsMobile = r.IsMobile
	}
	if r.HasTouch != nil {
		next.HasTouch = r.HasTouch
	}
	if r.Screen != nil {
		next.Screen = r.Screen
	}
	if r.Viewport != nil {
		next.Viewport = r.Viewport
	}
	if r.DeviceScaleFactor != 0 {
		next.DeviceScaleFactor = r.DeviceScaleFactor
	}
	return next
}

func flagOf(on *bool) bool {
	return on != nil && *on
}

func (s *Session) emulate(request emulateRequest) (map[string]any, error) {
	if request.Clear {
		s.mu.Lock()
		previous := s.emulated
		s.emulated, s.mobile, s.screen = emulateRequest{}, false, nil
		width, height, scale := s.width, s.height, s.scale
		s.mu.Unlock()
		if _, bidi := s.driver.(*gecko); !bidi {
			if err := s.driver.media([]*emulation.MediaFeature{}); err != nil {
				return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not emulate the media features", Cause: err}
			}
		}
		if err := s.driver.emulate(emulateRequest{}, previous); err != nil {
			return nil, err
		}
		if err := s.syncFetch(); err != nil {
			return nil, err
		}
		if previous.metrics() {
			if err := s.driver.metrics(width, height, scale); err != nil {
				return nil, err
			}
		}
		return map[string]any{"emulated": map[string]string{}}, nil
	}
	resolved, err := request.resolved()
	if err != nil {
		return nil, err
	}
	if resolved.media() {
		features, err := mediaFeatures(resolved)
		if err != nil {
			return nil, err
		}
		if err := s.driver.media(features); err != nil {
			return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not emulate the media features", Cause: err}
		}
	}
	s.mu.Lock()
	previous := s.emulated
	next := resolved.over(previous)
	s.mu.Unlock()
	if err := s.driver.emulate(next, previous); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.emulated = next
	if resolved.metrics() {
		s.mobile = flagOf(next.IsMobile)
		s.screen = next.Screen
		if next.Viewport != nil {
			s.width, s.height = next.Viewport.Width, next.Viewport.Height
		}
		if next.DeviceScaleFactor != 0 {
			s.scale = next.DeviceScaleFactor
		}
	}
	width, height, scale := s.width, s.height, s.scale
	s.mu.Unlock()
	if resolved.metrics() {
		if err := s.driver.metrics(width, height, scale); err != nil {
			return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not size the page", Cause: err}
		}
	}
	if err := s.syncFetch(); err != nil {
		return nil, err
	}
	return map[string]any{"emulated": emulatedShown(resolved, next)}, nil
}

func emulatedShown(asked emulateRequest, next emulateRequest) map[string]string {
	shown := map[string]string{}
	set := func(name string, value string) {
		if value != "" {
			shown[name] = value
		}
	}
	set("prefers-color-scheme", asked.ColorScheme)
	set("prefers-reduced-motion", asked.Motion)
	set("forced-colors", asked.ForcedColors)
	set("device", asked.Device)
	set("userAgent", next.UserAgent)
	set("locale", next.Locale)
	set("timezoneId", next.TimezoneID)
	if next.Geolocation != nil {
		shown["geolocation"] = strconv.FormatFloat(next.Geolocation.Latitude, 'f', -1, 64) + "," + strconv.FormatFloat(next.Geolocation.Longitude, 'f', -1, 64)
	}
	if len(next.Permissions) > 0 {
		shown["permissions"] = strings.Join(next.Permissions, ",")
	}
	for name, value := range map[string]*bool{"offline": next.Offline, "javaScriptEnabled": next.JavaScriptEnabled, "isMobile": next.IsMobile, "hasTouch": next.HasTouch} {
		if value != nil {
			shown[name] = strconv.FormatBool(*value)
		}
	}
	if next.HTTPCredentials != nil {
		shown["httpCredentials"] = next.HTTPCredentials.Username
	}
	if len(next.ExtraHTTPHeaders) > 0 {
		names := make([]string, 0, len(next.ExtraHTTPHeaders))
		for name := range next.ExtraHTTPHeaders {
			names = append(names, name)
		}
		sort.Strings(names)
		shown["extraHTTPHeaders"] = strings.Join(names, ",")
	}
	if next.Viewport != nil && asked.metrics() {
		shown["viewport"] = strconv.Itoa(next.Viewport.Width) + "x" + strconv.Itoa(next.Viewport.Height)
	}
	if next.DeviceScaleFactor != 0 && asked.metrics() {
		shown["deviceScaleFactor"] = strconv.FormatFloat(next.DeviceScaleFactor, 'f', -1, 64)
	}
	return shown
}

type emulateFlagSet struct {
	request     emulateRequest
	geolocation string
	credentials string
	headers     []string
}

func (f *emulateFlagSet) bind(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.request.Device, "device", "", "a device of Playwright's table, its viewport, screen, user agent, scale, mobile and touch, such as \"iPhone 13\"; --device list prints the names")
	flags.StringVar(&f.request.UserAgent, "user-agent", "", "userAgent: the user agent the page sees and sends")
	flags.StringVar(&f.request.Locale, "locale", "", "locale: the language and region, such as de-DE, for navigator.language, Accept-Language and Intl")
	flags.StringVar(&f.request.TimezoneID, "timezone-id", "", "timezoneId: the time zone, such as Europe/Oslo")
	flags.StringVar(&f.geolocation, "geolocation", "", "geolocation as latitude,longitude[,accuracy]; the page reads it once --permissions geolocation is granted")
	flags.StringSliceVar(&f.request.Permissions, "permissions", nil, "permissions to grant, comma separated, such as geolocation,notifications,clipboard-read")
	flags.Bool("offline", false, "offline: every request fails as with no network; --offline=false goes online")
	flags.StringVar(&f.credentials, "http-credentials", "", "httpCredentials as username:password, answering HTTP basic auth")
	flags.StringArrayVar(&f.headers, "extra-http-headers", nil, "extraHTTPHeaders: a header sent with every request, name:value, repeatable")
	flags.Bool("java-script-enabled", true, "javaScriptEnabled: --java-script-enabled=false turns the page's scripts off")
	flags.Bool("is-mobile", false, "isMobile: the meta viewport tag is honoured and the page lays out as on a phone")
	flags.Bool("has-touch", false, "hasTouch: touch events and the pointer: coarse media feature")
	flags.Float64Var(&f.request.DeviceScaleFactor, "device-scale-factor", 0, "deviceScaleFactor: the device pixel ratio")
}

func (f *emulateFlagSet) read(cmd *cobra.Command) (emulateRequest, error) {
	request := f.request
	flags := cmd.Flags()
	if f.geolocation != "" {
		var numbers []float64
		for _, part := range strings.Split(f.geolocation, ",") {
			number, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil {
				return request, cli.Rejected("--geolocation is latitude,longitude[,accuracy], got "+f.geolocation, "")
			}
			numbers = append(numbers, number)
		}
		if len(numbers) < 2 || len(numbers) > 3 {
			return request, cli.Rejected("--geolocation is latitude,longitude[,accuracy], got "+f.geolocation, "")
		}
		request.Geolocation = &geolocation{Latitude: numbers[0], Longitude: numbers[1]}
		if len(numbers) == 3 {
			request.Geolocation.Accuracy = numbers[2]
		}
	}
	if f.credentials != "" {
		username, password, found := strings.Cut(f.credentials, ":")
		if !found {
			return request, cli.Rejected("--http-credentials is username:password", "")
		}
		request.HTTPCredentials = &httpCredentials{Username: username, Password: password}
	}
	if len(f.headers) > 0 {
		request.ExtraHTTPHeaders = map[string]string{}
		for _, header := range f.headers {
			name, value, found := strings.Cut(header, ":")
			if !found {
				return request, cli.Rejected("--extra-http-headers is name:value, got "+header, "")
			}
			request.ExtraHTTPHeaders[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
	}
	for name, target := range map[string]**bool{"offline": &request.Offline, "java-script-enabled": &request.JavaScriptEnabled, "is-mobile": &request.IsMobile, "has-touch": &request.HasTouch} {
		if flags.Changed(name) {
			value, _ := flags.GetBool(name)
			*target = &value
		}
	}
	return request, nil
}

var emulateFlags emulateFlagSet

var emulateCmd = &cobra.Command{
	Use:     "emulate [--device <name>] [--color-scheme --motion --forced-colors] [context options] | --clear",
	Short:   "Emulate a device, the media features a page styles by and Playwright's context options: user agent, locale, time zone, geolocation, permissions, offline, http credentials, extra headers, scripts, mobile and touch; --clear goes back to the browser's own",
	Example: "  nimon emulate --device \"iPhone 13\"\n  nimon emulate --color-scheme dark --locale de-DE --timezone-id Europe/Berlin\n  nimon emulate --geolocation 59.91,10.75 --permissions geolocation\n  nimon emulate --device list\n  nimon emulate --clear",
	GroupID: groupBrowser,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if emulateFlags.request.Device == "list" {
			names, err := deviceNames()
			if err != nil {
				return err
			}
			return printValue(cmd.OutOrStdout(), names)
		}
		request, err := emulateFlags.read(cmd)
		if err != nil {
			return err
		}
		if _, err := request.resolved(); err != nil {
			return err
		}
		if !request.Clear && !request.asked() {
			return cli.Refused("name a device, a feature or an option to emulate, or --clear", "")
		}
		return remote("emulate", request)(cmd, args)
	},
}

func init() {
	ops["emulate"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[emulateRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.emulate(request)
	}
	emulateCmd.Flags().StringVar(&emulateFlags.request.ColorScheme, "color-scheme", "", "prefers-color-scheme: light or dark")
	emulateCmd.Flags().StringVar(&emulateFlags.request.Motion, "motion", "", "prefers-reduced-motion: reduce or no-preference")
	emulateCmd.Flags().StringVar(&emulateFlags.request.ForcedColors, "forced-colors", "", "forced-colors: active or none")
	emulateCmd.Flags().BoolVar(&emulateFlags.request.Clear, "clear", false, "stop emulating every media feature, device and context option")
	emulateFlags.bind(emulateCmd)
	rootCmd.AddCommand(emulateCmd)
}
