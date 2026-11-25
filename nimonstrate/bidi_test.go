package nimonstrate

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

type fakeBiDi struct {
	mu     sync.Mutex
	active bool
	news   int
	ends   int
	server *httptest.Server
	port   int
}

func newFakeBiDi(t *testing.T) *fakeBiDi {
	t.Helper()
	fake := &fakeBiDi{}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "httpd.js")
		if r.Header.Get("Upgrade") == "" {
			return
		}
		conn, _, _, err := ws.UpgradeHTTP(r, w)
		if err != nil {
			return
		}
		defer conn.Close()
		current := 0
		for {
			raw, err := wsutil.ReadClientText(conn)
			if err != nil {
				return
			}
			var command bidiCommand
			if json.Unmarshal(raw, &command) != nil {
				return
			}
			reply := map[string]any{"type": "success", "id": command.ID, "result": map[string]any{}}
			fake.mu.Lock()
			switch command.Method {
			case "session.new":
				fake.news++
				current = fake.news
				if fake.active {
					reply = map[string]any{"type": "error", "id": command.ID, "error": "session not created", "message": "Session already started"}
				}
				fake.active = true
			case "session.end":
				fake.ends++
				fake.active = false
			case "browsingContext.getTree":
				reply["result"] = map[string]any{"contexts": []map[string]any{{"context": "c" + strconv.Itoa(current), "url": "https://time.nim.as/"}}}
			}
			fake.mu.Unlock()
			answer, _ := json.Marshal(reply)
			if wsutil.WriteServerText(conn, answer) != nil {
				return
			}
		}
	}))
	t.Cleanup(fake.server.Close)
	_, portText, _ := net.SplitHostPort(strings.TrimPrefix(fake.server.URL, "http://"))
	fake.port, _ = strconv.Atoi(portText)
	return fake
}

func (f *fakeBiDi) counts() (int, int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.news, f.ends, f.active
}

func TestBidiTabsEndsItsSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := newFakeBiDi(t)
	for round := 0; round < 2; round++ {
		tabs, _, err := bidiTabs(fake.port)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if len(tabs) != 1 || tabs[0].URL != "https://time.nim.as/" {
			t.Fatalf("tabs are %v", tabs)
		}
	}
	news, ends, active := fake.counts()
	if news != 2 || ends != 2 || active {
		t.Fatalf("session.new %d, session.end %d, session left open %v", news, ends, active)
	}
}

func TestBidiCloseEndsTheSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := newFakeBiDi(t)
	connection, err := dialBidi(t.Context(), bidiURL(fake.port))
	if err != nil {
		t.Fatal(err)
	}
	connection.close()
	if _, ends, active := fake.counts(); ends != 1 || active {
		t.Fatalf("session.end %d, session left open %v", ends, active)
	}
}

func TestTabInNamesTheHeldSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := newFakeBiDi(t)
	fake.mu.Lock()
	fake.active = true
	fake.mu.Unlock()
	found, held := tabIn([]browserProcess{{Name: "Zen", PID: 1, Port: fake.port}}, "https://time.nim.as/")
	if found != nil {
		t.Fatal("a tab is found in a browser that refused the session")
	}
	if held == nil || !strings.Contains(held.Error(), "already serves an automation session") {
		t.Fatalf("held error is %v", held)
	}
	if _, ends, _ := fake.counts(); ends != 0 {
		t.Fatalf("session.end sent %d times to a session nimon never started", ends)
	}
}

func TestBidiPortReadsAProfileFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := newFakeBiDi(t)
	data := t.TempDir()
	profile := filepath.Join(data, "Profiles", "one.default")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	file := `{"ws_host": "127.0.0.1", "ws_port": ` + strconv.Itoa(fake.port) + `}`
	if err := os.WriteFile(filepath.Join(profile, bidiPortFile), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	if port := bidiPort(browserProcess{Name: "Zen", DataDir: data}, false); port != fake.port {
		t.Fatalf("port from the profile file is %d, want %d", port, fake.port)
	}
	if port := bidiPort(browserProcess{Name: "Zen", DataDir: profile}, true); port != fake.port {
		t.Fatalf("port from its own profile is %d, want %d", port, fake.port)
	}
	if !profilePattern.MatchString("/Applications/Zen.app/Contents/MacOS/zen -profile /x") {
		t.Fatal("a single dash profile argument is not read")
	}
}

func TestPickTabResolvesTheTabInItsOwnSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := newFakeBiDi(t)
	tabs, _, err := bidiTabs(fake.port)
	if err != nil || len(tabs) != 1 {
		t.Fatalf("tabs %v, error %v", tabs, err)
	}
	connection, err := dialBidi(t.Context(), bidiURL(fake.port))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.close()
	driven := &gecko{b: connection, frames: map[string]bool{}, owned: map[string]bool{}}
	chosen, _, _, err := driven.pickTab(serveOptions{Wanted: "https://time.nim.as/"})
	if err != nil {
		t.Fatal(err)
	}
	if chosen == tabs[0].ID || chosen != "c2" {
		t.Fatalf("the tab is %q, the id from the listing session was %q and does not outlive it", chosen, tabs[0].ID)
	}
}

func TestChoosePage(t *testing.T) {
	pages := []browserTab{
		{ID: "a", URL: "https://time.nim.as/", Title: "Week"},
		{ID: "b", URL: "https://time.nim.as/", Title: "Month"},
		{ID: "c", URL: "https://time.nim.as/other", Title: "Other"},
	}
	cases := []struct {
		id, title string
		index     int
		want      string
	}{
		{"", "", 1, "a"},
		{"", "", 2, "b"},
		{"", "month", 1, "b"},
		{"", "", 3, ""},
		{"c", "", 1, "c"},
		{"missing", "", 1, ""},
	}
	for _, one := range cases {
		got, score := choosePage(pages, "https://time.nim.as/", one.id, one.title, one.index)
		if (one.want == "") != (score == 0) || got.ID != one.want {
			t.Fatalf("%+v gave %q score %d", one, got.ID, score)
		}
	}
}

func TestAttachNamesTheBrowserDirectly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := newFakeBiDi(t)
	attachPort, attachPID = fake.port, 0
	t.Cleanup(func() { attachPort = 0 })
	process, err := directProcess()
	if err != nil {
		t.Fatal(err)
	}
	if process.Name != "Firefox" || process.Port != fake.port {
		t.Fatalf("process is %+v", process)
	}
	if news, _, _ := fake.counts(); news != 0 {
		t.Fatalf("naming the browser opened %d sessions", news)
	}
	attachPort = 1
	if _, err := directProcess(); err == nil {
		t.Fatal("a port nothing answers on was accepted")
	}
}

func TestAttachNamesAChromiumTabByItsID(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json/list":
			_, _ = w.Write([]byte(`[{"id":"t1","type":"page","title":"One","url":"https://x.test/"},{"id":"t2","type":"page","title":"Two","url":"https://x.test/"}]`))
		case "/json/version":
			_, _ = w.Write([]byte(`{"webSocketDebuggerUrl":"ws://127.0.0.1/devtools/browser/b"}`))
		}
	}))
	t.Cleanup(server.Close)
	_, portText, _ := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	port, _ := strconv.Atoi(portText)
	attachTab = "t2"
	t.Cleanup(func() { attachTab = "" })
	found, _ := tabIn([]browserProcess{{Name: "Chrome", PID: 1, Port: port}}, "")
	if found == nil || found.Tab.ID != "t2" {
		t.Fatalf("found %+v", found)
	}
}

func TestPickTabTakesTheNthTabInItsOwnSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := newFakeBiDi(t)
	connection, err := dialBidi(t.Context(), bidiURL(fake.port))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.close()
	driven := &gecko{b: connection, frames: map[string]bool{}, owned: map[string]bool{}}
	if _, _, _, err := driven.pickTab(serveOptions{Wanted: "https://time.nim.as/", Index: 2}); err == nil {
		t.Fatal("a second tab was found where one shows the url")
	}
}
