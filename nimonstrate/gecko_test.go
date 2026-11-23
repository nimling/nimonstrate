package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestGeckoJSON(t *testing.T) {
	raw := `{"type":"object","value":[["name",{"type":"string","value":"Go"}],["box",{"type":"object","value":[["x",{"type":"number","value":12.5}],["on",{"type":"boolean","value":true}]]}],["hits",{"type":"array","value":[{"type":"number","value":1},{"type":"null"},{"type":"undefined"}]}]]}`
	var value geckoValue
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatal(err)
	}
	plain, err := geckoJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Name string `json:"name"`
		Box  struct {
			X  float64 `json:"x"`
			On bool    `json:"on"`
		} `json:"box"`
		Hits []any `json:"hits"`
	}
	if err := json.Unmarshal(plain, &got); err != nil {
		t.Fatalf("the remote value is not plain json: %s", plain)
	}
	if got.Name != "Go" || got.Box.X != 12.5 || !got.Box.On || len(got.Hits) != 3 || got.Hits[0] != 1.0 || got.Hits[1] != nil {
		t.Fatalf("the remote value lost something: %s", plain)
	}
	if plain, err := geckoJSON(geckoValue{Type: "undefined"}); err != nil || len(plain) != 0 {
		t.Fatalf("undefined is no value, got %s", plain)
	}
}

func TestGeckoLocal(t *testing.T) {
	for _, value := range []any{"text", true, 3, 2.5, nil} {
		local, err := geckoLocal(value)
		if err != nil {
			t.Fatal(err)
		}
		back := geckoPlain(local)
		if number, ok := value.(int); ok {
			value = float64(number)
		}
		if back != value {
			t.Fatalf("%v came back as %v", value, back)
		}
	}
}

func TestGeckoResource(t *testing.T) {
	cases := map[network.ResourceType]geckoRequest{
		network.ResourceTypeDocument: {Destination: "document"},
		network.ResourceTypeFetch:    {InitiatorType: "fetch"},
		network.ResourceTypeXHR:      {InitiatorType: "xmlhttprequest"},
		network.ResourceTypePing:     {InitiatorType: "beacon"},
		network.ResourceTypeOther:    {Destination: "script", InitiatorType: "script"},
	}
	for want, request := range cases {
		if got := geckoResource(request); got != want {
			t.Fatalf("%+v is %s, want %s", request, got, want)
		}
	}
}

func TestBiDiKinds(t *testing.T) {
	for path, name := range map[string]string{
		"/Applications/Zen.app/Contents/MacOS/Zen":                           "Zen",
		"/Applications/Zen.app/Contents/MacOS/zen":                           "Zen",
		"/Applications/Firefox.app/Contents/MacOS/firefox":                   "Firefox",
		"/Applications/Firefox Developer Edition.app/Contents/MacOS/firefox": "Firefox Developer Edition",
		"/Applications/Firefox Nightly.app/Contents/MacOS/firefox":           "Firefox Nightly",
		"/Applications/LibreWolf.app/Contents/MacOS/librewolf":               "LibreWolf",
		"/Applications/Waterfox.app/Contents/MacOS/waterfox":                 "Waterfox",
		"/Applications/Floorp.app/Contents/MacOS/floorp":                     "Floorp",
		"/usr/bin/firefox":   "Firefox",
		"/usr/bin/librewolf": "LibreWolf",
	} {
		kind := kindOf(path)
		if kind == nil || kind.Name != name || !kind.BiDi {
			t.Fatalf("%s is not read as %s over bidi: %+v", path, name, kind)
		}
	}
	for path, name := range map[string]string{
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser":                 "Brave",
		"/Applications/Brave Browser Beta.app/Contents/MacOS/Brave Browser Beta":       "Brave Beta",
		"/Applications/Brave Browser Nightly.app/Contents/MacOS/Brave Browser Nightly": "Brave Nightly",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome":                 "Chrome",
		"/Applications/Google Chrome Beta.app/Contents/MacOS/Google Chrome Beta":       "Chrome Beta",
		"/Applications/Google Chrome Dev.app/Contents/MacOS/Google Chrome Dev":         "Chrome Dev",
		"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary":   "Chrome Canary",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge":               "Edge",
		"/Applications/Microsoft Edge Beta.app/Contents/MacOS/Microsoft Edge Beta":     "Edge Beta",
		"/Applications/Microsoft Edge Dev.app/Contents/MacOS/Microsoft Edge Dev":       "Edge Dev",
		"/Applications/Microsoft Edge Canary.app/Contents/MacOS/Microsoft Edge Canary": "Edge Canary",
		"/Applications/Chromium.app/Contents/MacOS/Chromium":                           "Chromium",
		"/Applications/Thorium.app/Contents/MacOS/Thorium":                             "Thorium",
		"/Applications/Arc.app/Contents/MacOS/Arc":                                     "Arc",
		"/Applications/Dia.app/Contents/MacOS/Dia":                                     "Dia",
		"/Applications/Vivaldi.app/Contents/MacOS/Vivaldi":                             "Vivaldi",
		"/Applications/Opera.app/Contents/MacOS/Opera":                                 "Opera",
		"/Applications/Opera GX.app/Contents/MacOS/Opera":                              "Opera GX",
		"/Applications/Comet.app/Contents/MacOS/Comet":                                 "Comet",
		"/Applications/Helium.app/Contents/MacOS/Helium":                               "Helium",
		"/Applications/Yandex.app/Contents/MacOS/Yandex":                               "Yandex",
		"/usr/bin/google-chrome-beta":                                                  "Chrome Beta",
		"/usr/bin/google-chrome-unstable":                                              "Chrome Dev",
		"/usr/bin/google-chrome-stable":                                                "Chrome",
		"/usr/bin/brave-browser-nightly":                                               "Brave Nightly",
		"/usr/bin/microsoft-edge-dev":                                                  "Edge Dev",
		"/usr/bin/opera":                                                               "Opera",
	} {
		kind := kindOf(path)
		if kind == nil || kind.Name != name || kind.BiDi {
			t.Fatalf("%s is not read as %s over the DevTools protocol: %+v", path, name, kind)
		}
	}
	if match := portPattern.FindStringSubmatch("zen --profile /tmp/p --remote-debugging-port 9333 about:blank"); match == nil || match[1] != "9333" {
		t.Fatalf("the port after a space is not read: %v", match)
	}
	if match := dataDirPattern.FindStringSubmatch("zen --profile /tmp/p --remote-debugging-port 0"); match == nil || match[1] != "/tmp/p" {
		t.Fatalf("the profile is not read: %v", match)
	}
}

func TestBiDiServerFile(t *testing.T) {
	dir := t.TempDir()
	if _, found := bidiServerIn(dir); found {
		t.Fatal("a profile without the file has no server")
	}
	if err := os.WriteFile(filepath.Join(dir, bidiPortFile), []byte(`{"ws_host":"127.0.0.1","ws_port":50714}`), 0o600); err != nil {
		t.Fatal(err)
	}
	server, found := bidiServerIn(dir)
	if !found || server.Port != 50714 || bidiURL(server.Port) != "ws://127.0.0.1:50714" {
		t.Fatalf("the server file is not read: %+v", server)
	}
}
