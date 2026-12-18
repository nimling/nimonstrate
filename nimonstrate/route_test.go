package nimonstrate

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/v2/cli"
)

type continued struct {
	id       fetch.RequestID
	override requestOverrides
}

type fulfilled struct {
	id      fetch.RequestID
	status  int
	headers map[string]string
	body    string
}

type tapeDriver struct {
	driver
	mu          sync.Mutex
	continues   []continued
	failures    []network.ErrorReason
	fulfills    []fulfilled
	intercepts  []bool
	scripts     []string
	removed     []string
	evaluated   []string
	jar         []*network.Cookie
	location    string
	visits      map[string]string
	visited     []string
	responses   map[network.RequestID]string
	cleared     int
	setJar      []*network.CookieParam
	dialogs     []bool
	filled      [][]string
	released    int
	accepted    string
	navigations []string
	evalReply   string
}

func (d *tapeDriver) continueRequest(id fetch.RequestID, override requestOverrides) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.continues = append(d.continues, continued{id, override})
}

func (d *tapeDriver) failRequest(id fetch.RequestID, reason network.ErrorReason) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.failures = append(d.failures, reason)
}

func (d *tapeDriver) fulfillRequest(id fetch.RequestID, status int, headers []*fetch.HeaderEntry, body []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	held := map[string]string{}
	for _, header := range headers {
		if held[header.Name] != "" {
			held[header.Name] += "\n"
		}
		held[header.Name] += header.Value
	}
	d.fulfills = append(d.fulfills, fulfilled{id, status, held, string(body)})
}

func (d *tapeDriver) intercept(on bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.intercepts = append(d.intercepts, on)
	return nil
}

func (d *tapeDriver) addScript(source string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.scripts = append(d.scripts, source)
	return "script" + string(rune('0'+len(d.scripts))), nil
}

func (d *tapeDriver) removeScript(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.removed = append(d.removed, id)
	return nil
}

func (d *tapeDriver) evaluate(expression string) (json.RawMessage, string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.evaluated = append(d.evaluated, expression)
	if d.evalReply != "" {
		return json.RawMessage(d.evalReply), "", nil
	}
	return json.RawMessage("null"), "", nil
}

func (d *tapeDriver) cookies() ([]*network.Cookie, error) {
	return d.jar, nil
}

func (d *tapeDriver) setCookies(params []*network.CookieParam) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.setJar = append(d.setJar, params...)
	return nil
}

func (d *tapeDriver) clearCookies() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cleared++
	return nil
}

func (d *tapeDriver) pageInfo() (string, string) {
	return d.location, ""
}

func (d *tapeDriver) visit(origin string, expression string) (json.RawMessage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.visited = append(d.visited, origin+" "+expression)
	if reply, found := d.visits[origin]; found {
		return json.RawMessage(reply), nil
	}
	return json.RawMessage("null"), nil
}

func (d *tapeDriver) responseBody(id network.RequestID) (string, error) {
	return d.responses[id], nil
}

func (d *tapeDriver) requestBody(id network.RequestID) (string, error) {
	return "", nil
}

func (d *tapeDriver) dialog(accept bool, text string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dialogs = append(d.dialogs, accept)
	d.accepted = text
	return nil
}

func (d *tapeDriver) setFiles(target handle, files []string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.filled = append(d.filled, files)
	return nil
}

func (d *tapeDriver) release(target handle) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.released++
}

func (d *tapeDriver) navigate(url string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.navigations = append(d.navigations, url)
	return nil
}

func (d *tapeDriver) clearOrigin(origin string) error {
	return nil
}

func said(err error) string {
	var found *cli.Error
	if errors.As(err, &found) {
		return found.Message
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

func routed(t *testing.T, rules ...routeRule) (*Session, *tapeDriver) {
	t.Helper()
	tape := &tapeDriver{}
	s := &Session{driver: tape, channel: &channel{sockets: map[int]func(channelMessage) error{1: func(channelMessage) error { return nil }}}}
	for _, rule := range rules {
		if _, err := s.route(rule); err != nil {
			t.Fatal(err)
		}
	}
	return s, tape
}

func pause(s *Session, id string, method string, address string, headers network.Headers) {
	s.onPaused(&fetch.EventRequestPaused{RequestID: fetch.RequestID(id), ResourceType: network.ResourceTypeXHR, Request: &network.Request{URL: address, Method: method, Headers: headers}})
}

func TestTheNewestMatchingRouteAnswersAndTheOlderOneStaysBehindIt(t *testing.T) {
	s, tape := routed(t, routeRule{URL: "**/api/**", Status: 201, Body: []byte("old")}, routeRule{URL: "**/api/pages", Status: 202, Body: []byte("new"), ContentType: "text/plain"})
	pause(s, "1", "GET", "http://app.test/api/pages", nil)
	pause(s, "2", "GET", "http://app.test/api/codes", nil)
	if len(tape.fulfills) != 2 || tape.fulfills[0].status != 202 || tape.fulfills[0].body != "new" || tape.fulfills[1].status != 201 || tape.fulfills[1].body != "old" {
		t.Fatalf("got %+v", tape.fulfills)
	}
	if tape.fulfills[0].headers["content-length"] != "3" || tape.fulfills[0].headers["content-type"] != "text/plain" {
		t.Fatalf("a fulfilled response states its length and type, got %v", tape.fulfills[0].headers)
	}
	pause(s, "3", "GET", "http://app.test/other", nil)
	if len(tape.continues) != 1 || string(tape.continues[0].id) != "3" {
		t.Fatalf("a request no route matches goes on, got %+v", tape.continues)
	}
}

func TestACrossOriginFulfilmentCarriesTheCorsHeadersPlaywrightAdds(t *testing.T) {
	s, tape := routed(t, routeRule{URL: "**", Body: []byte("{}"), ContentType: "application/json"})
	pause(s, "1", "GET", "http://api.test/x", network.Headers{"Origin": "http://app.test"})
	got := tape.fulfills[0].headers
	if got["access-control-allow-origin"] != "http://app.test" || got["access-control-allow-credentials"] != "true" || got["vary"] != "Origin" {
		t.Fatalf("got %v", got)
	}
	pause(s, "2", "GET", "http://api.test/y", network.Headers{"Origin": "http://api.test"})
	if _, added := tape.fulfills[1].headers["access-control-allow-origin"]; added {
		t.Fatal("a same origin request is given no cors headers")
	}
}

func TestAbortNamesItsErrorCodeAndRefusesAnUnknownOne(t *testing.T) {
	s, tape := routed(t, routeRule{URL: "**.png", Abort: true, ErrorCode: "ConnectionRefused"})
	pause(s, "1", "GET", "http://app.test/a.png", nil)
	if len(tape.failures) != 1 || tape.failures[0] != network.ErrorReasonConnectionRefused {
		t.Fatalf("got %v", tape.failures)
	}
	if _, err := s.route(routeRule{URL: "x", Abort: true, ErrorCode: "nonsense"}); err == nil || !strings.Contains(said(err), "Unknown error code") {
		t.Fatalf("got %v", err)
	}
}

func TestContinueSendsTheOverridesAndAFallbackCarriesThemToTheNextRoute(t *testing.T) {
	post := "{\"a\":1}"
	s, tape := routed(t,
		routeRule{URL: "**/api/**", Continue: true, Override: &requestOverrides{Headers: map[string]string{"x-tenant": "acme"}}},
		routeRule{URL: "**/api/**", Handler: "h1"},
	)
	pause(s, "1", "POST", "http://app.test/api/pages", network.Headers{"a": "b"})
	if len(tape.continues) != 0 {
		t.Fatal("a route owned by the client waits for its answer")
	}
	if err := s.routeContinue(routeAnswer{ID: "1", Overrides: requestOverrides{Method: "PUT", PostData: &post}}, true); err != nil {
		t.Fatal(err)
	}
	if len(tape.continues) != 1 {
		t.Fatalf("got %+v", tape.continues)
	}
	got := tape.continues[0].override
	if got.Method != "PUT" || got.PostData == nil || *got.PostData != post || got.Headers["x-tenant"] != "acme" {
		t.Fatalf("the fallback overrides and the older route's are one request, got %+v", got)
	}
	if err := s.routeAbort(routeAnswer{ID: "1"}); err == nil || !strings.Contains(said(err), "already handled") {
		t.Fatalf("a request answered twice is refused, got %v", err)
	}
}

func TestContinueRefusesAnotherProtocol(t *testing.T) {
	s, _ := routed(t, routeRule{URL: "**", Handler: "h"})
	pause(s, "1", "GET", "http://app.test/", nil)
	if err := s.routeContinue(routeAnswer{ID: "1", Overrides: requestOverrides{URL: "https://app.test/"}}, false); err == nil || !strings.Contains(said(err), "same protocol") {
		t.Fatalf("got %v", err)
	}
}

func TestTimesLetsTheRouteGoAfterThatManyRequests(t *testing.T) {
	s, tape := routed(t, routeRule{URL: "**", Status: 500, Times: 2})
	for _, id := range []string{"1", "2", "3"} {
		pause(s, id, "GET", "http://app.test/", nil)
	}
	if len(tape.fulfills) != 2 || len(tape.continues) != 1 {
		t.Fatalf("fulfills %d continues %d", len(tape.fulfills), len(tape.continues))
	}
}

func TestFetchSendsTheRequestOnAndMergesTheChangedResponse(t *testing.T) {
	var seen http.Header
	var posted string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		posted = r.Method + " " + string(raw)
		w.Header().Set("X-Origin", "real")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		_, _ = w.Write([]byte("real body"))
	}))
	defer server.Close()
	s, tape := routed(t, routeRule{URL: "**", Fetch: true, Status: 203, Headers: map[string]string{"x-seen": "1"}, Override: &requestOverrides{Method: "PUT", Headers: map[string]string{"x-in": "yes"}}})
	pause(s, "1", "POST", server.URL+"/api", network.Headers{"x-old": "gone"})
	if len(tape.fulfills) != 1 {
		t.Fatalf("got %+v", tape.fulfills)
	}
	got := tape.fulfills[0]
	if got.status != 203 || got.body != "real body" || got.headers["x-seen"] != "1" {
		t.Fatalf("got %+v", got)
	}
	if seen.Get("X-In") != "yes" || seen.Get("X-Old") != "" || posted != "PUT " {
		t.Fatalf("the override headers replace the request's, got %v and %q", seen, posted)
	}
}

func TestRouteFetchKeepsTheRealHeadersAndSetCookiesWhenFulfilledAsIs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Origin", "real")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("tea"))
	}))
	defer server.Close()
	s, tape := routed(t, routeRule{URL: "**", Handler: "h"})
	pause(s, "1", "GET", server.URL+"/", nil)
	reply, err := s.routeFetch(routeAnswer{ID: "1"})
	if err != nil || reply.Status != http.StatusTeapot || string(reply.Body) != "tea" || reply.Headers["x-origin"] != "real" {
		t.Fatalf("got %+v, %v", reply, err)
	}
	if err := s.routeFulfill(routeFulfill{ID: "1", Fetched: reply.ID, Headers: nil}); err != nil {
		t.Fatal(err)
	}
	got := tape.fulfills[0]
	if got.status != http.StatusTeapot || got.body != "tea" || got.headers["set-cookie"] != "a=1\nb=2" {
		t.Fatalf("got %+v", got)
	}
}

func TestFetchStopsAtMaxRedirectsZeroAndAnswersTheRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/end", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("end"))
	}))
	defer server.Close()
	s, _ := routed(t, routeRule{URL: "**", Handler: "h"})
	pause(s, "1", "GET", server.URL+"/start", nil)
	zero := 0
	reply, err := s.routeFetch(routeAnswer{ID: "1", Fetch: routeFetchOptions{MaxRedirects: &zero}})
	if err != nil || reply.Status != http.StatusFound {
		t.Fatalf("got %+v, %v", reply, err)
	}
	pause(s, "2", "GET", server.URL+"/start", nil)
	reply, err = s.routeFetch(routeAnswer{ID: "2"})
	if err != nil || reply.Status != http.StatusOK || string(reply.Body) != "end" || !strings.HasSuffix(reply.URL, "/end") {
		t.Fatalf("got %+v, %v", reply, err)
	}
}

func TestACredentialAnswersOneChallengePerRequestAndOnlyOnItsOrigin(t *testing.T) {
	s := &Session{driver: &tapeDriver{}, emulated: emulateRequest{HTTPCredentials: &httpCredentials{Username: "ann", Password: "pw", Origin: "http://app.test"}}}
	if answer, user, password := s.authAnswer("1", "http://app.test/x"); answer != authProvide || user != "ann" || password != "pw" {
		t.Fatalf("got %s %s %s", answer, user, password)
	}
	if answer, _, _ := s.authAnswer("1", "http://app.test/x"); answer != authCancel {
		t.Fatalf("a second challenge of one request is cancelled, got %s", answer)
	}
	if answer, _, _ := s.authAnswer("2", "http://other.test/x"); answer != authDefault {
		t.Fatalf("another origin is left to the browser, got %s", answer)
	}
}

func TestInterceptionFollowsTheRoutesAndTheCredentials(t *testing.T) {
	s, tape := routed(t)
	if _, err := s.route(routeRule{URL: "**"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.unroute("", ""); err != nil {
		t.Fatal(err)
	}
	s.emulated.HTTPCredentials = &httpCredentials{Username: "a"}
	if err := s.syncFetch(); err != nil {
		t.Fatal(err)
	}
	s.emulated.HTTPCredentials = nil
	if err := s.syncFetch(); err != nil {
		t.Fatal(err)
	}
	want := []bool{true, false, true, false}
	if len(tape.intercepts) != len(want) {
		t.Fatalf("got %v", tape.intercepts)
	}
	for index := range want {
		if tape.intercepts[index] != want[index] {
			t.Fatalf("got %v, want %v", tape.intercepts, want)
		}
	}
}

func TestUnrouteByHandlerLeavesTheOthers(t *testing.T) {
	s, _ := routed(t, routeRule{URL: "**/a", Handler: "h1"}, routeRule{URL: "**/a", Handler: "h2"}, routeRule{URL: "**/b"})
	rules, err := s.unroute("**/a", "h1")
	if err != nil || len(rules) != 2 || rules[0].Handler != "h2" {
		t.Fatalf("got %+v, %v", rules, err)
	}
}

func TestHeaderEntriesSplitSetCookieLines(t *testing.T) {
	entries := headerEntries(map[string]string{"set-cookie": "a=1\nb=2", "x": "y"})
	if len(entries) != 3 || entries[0].Name != "set-cookie" || entries[1].Value != "b=2" {
		t.Fatalf("got %+v", entries)
	}
}
