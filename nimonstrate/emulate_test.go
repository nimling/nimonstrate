package nimonstrate

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestOnlyTheMediaValuesBrowsersKnowAreEmulated(t *testing.T) {
	features, err := mediaFeatures(emulateRequest{ColorScheme: "dark", Motion: "reduce"})
	if err != nil || len(features) != 2 {
		t.Fatalf("got %v, %v", features, err)
	}
	seen := map[string]string{}
	for _, one := range features {
		seen[one.Name] = one.Value
	}
	if seen["prefers-color-scheme"] != "dark" || seen["prefers-reduced-motion"] != "reduce" {
		t.Fatalf("features are %v", seen)
	}
	if _, err := mediaFeatures(emulateRequest{ColorScheme: "sepia"}); err == nil {
		t.Fatal("an unknown colour scheme was taken")
	}
	if features, _ := mediaFeatures(emulateRequest{}); len(features) != 0 {
		t.Fatal("nothing asked emulates nothing")
	}
}

func TestFindKeepsTheElementsHoldingEveryWord(t *testing.T) {
	hits := []hit{{Ref: 1, Role: "button", Name: "Sign in"}, {Ref: 2, Role: "link", Name: "Make an account", Href: "/signup"}, {Ref: 3, Role: "button", Name: "Sign out"}}
	if got := findHits(hits, "button sign in"); len(got) != 1 || got[0].Ref != 1 {
		t.Fatalf("got %+v", got)
	}
	if got := findHits(hits, "SIGNUP"); len(got) != 1 || got[0].Ref != 2 {
		t.Fatalf("a link is found by its href, got %+v", got)
	}
	if got := findHits(hits, ""); len(got) != 3 {
		t.Fatal("an empty query keeps every element")
	}
}

func TestTheDeviceTableIsPlaywrightsAndAnUnknownNameIsHelped(t *testing.T) {
	names, err := deviceNames()
	if err != nil || len(names) != 207 {
		t.Fatalf("got %d devices, %v", len(names), err)
	}
	found, err := lookupDevice("iPhone 13")
	if err != nil || !found.IsMobile || !found.HasTouch || found.Viewport.Width != 390 || found.DeviceScaleFactor != 3 || found.DefaultBrowserType != "webkit" || found.UserAgent == "" {
		t.Fatalf("got %+v, %v", found, err)
	}
	if _, err := lookupDevice("iphone 1"); err == nil || !strings.Contains(err.Error(), "no device is called iphone 1") {
		t.Fatalf("got %v", err)
	}
}

func TestADeviceFillsWhatTheRequestLeavesOpenAndTheRequestWins(t *testing.T) {
	resolved, err := emulateRequest{Device: "iPhone 13", Locale: "de-DE", DeviceScaleFactor: 2}.resolved()
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Locale != "de-DE" || resolved.DeviceScaleFactor != 2 || resolved.Viewport == nil || resolved.Viewport.Width != 390 || !flagOf(resolved.IsMobile) || !flagOf(resolved.HasTouch) || resolved.UserAgent == "" || resolved.Screen == nil {
		t.Fatalf("got %+v", resolved)
	}
	desktop := false
	resolved, _ = emulateRequest{Device: "iPhone 13", IsMobile: &desktop}.resolved()
	if flagOf(resolved.IsMobile) {
		t.Fatal("an explicit isMobile beats the device's")
	}
}

func TestContextOptionsAreCheckedBeforeTheyReachTheBrowser(t *testing.T) {
	if _, err := (emulateRequest{Geolocation: &geolocation{Latitude: 91}}).resolved(); err == nil || !strings.Contains(err.Error(), "geolocation.latitude") {
		t.Fatalf("got %v", err)
	}
	if _, err := (emulateRequest{Geolocation: &geolocation{Longitude: -181}}).resolved(); err == nil {
		t.Fatal("a longitude out of range was taken")
	}
	if _, err := (emulateRequest{Permissions: []string{"teleport"}}).resolved(); err == nil || !strings.Contains(err.Error(), "Unknown permission: teleport") {
		t.Fatalf("got %v", err)
	}
	if mapped, err := protocolPermissions([]string{"camera", "clipboard-write"}); err != nil || strings.Join(mapped, ",") != "videoCapture,clipboardSanitizedWrite" {
		t.Fatalf("got %v, %v", mapped, err)
	}
}

func TestTheFlagsOfOpenAndEmulateBuildOneRequest(t *testing.T) {
	var set emulateFlagSet
	command := &cobra.Command{Use: "x"}
	set.bind(command)
	for flag, value := range map[string]string{"geolocation": "59.91,10.75,20", "http-credentials": "ann:pw:with:colons", "locale": "nb-NO", "offline": "true", "has-touch": "true", "device": "Pixel 7"} {
		if err := command.Flags().Set(flag, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := command.Flags().Set("extra-http-headers", "x-a: 1"); err != nil {
		t.Fatal(err)
	}
	request, err := set.read(command)
	if err != nil {
		t.Fatal(err)
	}
	if request.Geolocation == nil || request.Geolocation.Accuracy != 20 || request.HTTPCredentials.Password != "pw:with:colons" || request.ExtraHTTPHeaders["x-a"] != "1" || !flagOf(request.Offline) || !flagOf(request.HasTouch) || request.IsMobile != nil || request.Locale != "nb-NO" {
		t.Fatalf("got %+v", request)
	}
	if !request.asked() {
		t.Fatal("a context option counts as asking")
	}
	bad := &cobra.Command{Use: "y"}
	var other emulateFlagSet
	other.bind(bad)
	_ = bad.Flags().Set("geolocation", "north")
	if _, err := other.read(bad); err == nil {
		t.Fatal("a geolocation that is not numbers was taken")
	}
}

func TestEmulatingMergesOverWhatIsAlreadySet(t *testing.T) {
	next := emulateRequest{Locale: "de-DE"}.over(emulateRequest{Locale: "nb-NO", TimezoneID: "Europe/Oslo", Permissions: []string{"geolocation"}})
	if next.Locale != "de-DE" || next.TimezoneID != "Europe/Oslo" || len(next.Permissions) != 1 {
		t.Fatalf("got %+v", next)
	}
	cleared := emulateRequest{Permissions: []string{}}.over(next)
	if len(cleared.Permissions) != 0 {
		t.Fatal("an empty permission list clears the grants")
	}
}
