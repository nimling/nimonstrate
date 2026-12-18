package nimonstrate

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/v2/cli"
)

type requestDriver struct {
	driver
	jar      []*network.Cookie
	location string
}

func (d *requestDriver) evaluate(string) (json.RawMessage, string, error) {
	return json.RawMessage(`"nimon-test-agent"`), "", nil
}

func (d *requestDriver) pageInfo() (string, string) { return d.location, "Portal" }

func (d *requestDriver) cookies() ([]*network.Cookie, error) { return d.jar, nil }

func (d *requestDriver) setCookies(params []*network.CookieParam) error {
	for _, param := range params {
		kept := d.jar[:0]
		for _, held := range d.jar {
			if held.Name != param.Name || held.Domain != param.Domain || held.Path != param.Path {
				kept = append(kept, held)
			}
		}
		d.jar = kept
		stored := &network.Cookie{Name: param.Name, Value: param.Value, Domain: param.Domain, Path: param.Path, Secure: param.Secure, Session: param.Expires == 0, Expires: -1}
		if param.Expires != 0 {
			stored.Expires = float64(epochTime(param.Expires).Unix())
		}
		if stored.Expires > 0 && stored.Expires*1000 < float64(time.Now().UnixMilli()) {
			continue
		}
		d.jar = append(d.jar, stored)
	}
	return nil
}

func apiServer(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", HttpOnly: true})
		reply(w, 201, `{"data":{"id":"u1"}}`)
	})
	mux.HandleFunc("/api/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "", MaxAge: -1, Path: "/api"})
		w.WriteHeader(204)
	})
	mux.HandleFunc("/api/seen", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		seen, _ := json.Marshal(map[string]string{"method": r.Method, "cookie": r.Header.Get("Cookie"), "agent": r.Header.Get("User-Agent"), "origin": r.Header.Get("Origin"), "type": r.Header.Get("Content-Type"), "authorization": r.Header.Get("Authorization"), "body": string(raw)})
		reply(w, 200, string(seen))
	})
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/api/seen", http.StatusFound)
	})
	mux.HandleFunc("/kept", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/api/seen", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	})
	mux.HandleFunc("/text", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "plain words")
	})
	mux.HandleFunc("/bad", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 422, `{"error":"name is taken","password":"hunter2"}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func seenBy(t *testing.T, reply requestReply) map[string]string {
	t.Helper()

	var seen map[string]string
	if err := json.Unmarshal(reply.ResponseBody, &seen); err != nil {
		t.Fatalf("the body is not what the server saw: %s", reply.ResponseBody)
	}
	return seen
}

func TestRequestSendsSessionCookiesAndOrigin(t *testing.T) {
	server := apiServer(t)
	expired := float64(time.Now().Add(-time.Hour).Unix())
	driven := &requestDriver{location: "http://localhost:4200/portal/codes", jar: []*network.Cookie{
		{Name: "theme", Value: "dark", Domain: "127.0.0.1", Path: "/", Expires: -1, Session: true},
		{Name: "scoped", Value: "1", Domain: "127.0.0.1", Path: "/other", Expires: -1, Session: true},
		{Name: "foreign", Value: "1", Domain: "example.com", Path: "/", Expires: -1, Session: true},
		{Name: "secure", Value: "1", Domain: "127.0.0.1", Path: "/", Secure: true, Expires: -1, Session: true},
		{Name: "old", Value: "1", Domain: "127.0.0.1", Path: "/", Expires: expired},
	}}
	s := &Session{driver: driven}
	reply, err := s.request(requestRequest{Method: "GET", URL: server.URL + "/api/seen", Timeout: "3s"})
	if err != nil || reply.Status != 200 || reply.StatusText != "OK" {
		t.Fatalf("the request failed: %v %+v", err, reply)
	}
	seen := seenBy(t, reply)
	if seen["cookie"] != "theme=dark" {
		t.Fatalf("the cookies sent are %q, not the one that matches", seen["cookie"])
	}
	if seen["agent"] != "nimon-test-agent" || seen["origin"] != "http://localhost:4200" || seen["method"] != "GET" {
		t.Fatalf("the page's user agent and origin are not sent: %v", seen)
	}
	given, err := s.request(requestRequest{Method: "GET", URL: server.URL + "/api/seen", Headers: map[string]string{"Cookie": "own=1", "Origin": "http://elsewhere"}, Timeout: "3s"})
	if err != nil {
		t.Fatal(err)
	}
	if seen := seenBy(t, given); seen["cookie"] != "own=1" || seen["origin"] != "http://elsewhere" {
		t.Fatalf("a header given does not win: %v", seen)
	}
}

func TestRequestKeepsCookiesTheAnswerSets(t *testing.T) {
	server := apiServer(t)
	driven := &requestDriver{}
	s := &Session{driver: driven}
	reply, err := s.request(requestRequest{Method: "POST", URL: server.URL + "/api/login", Data: `{"user":"ann"}`, Status: 201, Timeout: "3s"})
	if err != nil || string(reply.ResponseBody) != `{"data":{"id":"u1"}}` {
		t.Fatalf("login: %v %+v", err, reply)
	}
	if len(driven.jar) != 1 || driven.jar[0].Name != "sid" || driven.jar[0].Domain != "127.0.0.1" || driven.jar[0].Path != "/api" {
		t.Fatalf("the session did not keep the cookie under its default path: %+v", driven.jar)
	}
	next, err := s.request(requestRequest{Method: "GET", URL: server.URL + "/api/seen", Timeout: "3s"})
	if err != nil || seenBy(t, next)["cookie"] != "sid=abc" {
		t.Fatalf("the kept cookie is not sent: %v %v", err, seenBy(t, next))
	}
	if _, err := s.request(requestRequest{Method: "POST", URL: server.URL + "/api/logout", Timeout: "3s"}); err != nil {
		t.Fatal(err)
	}
	if len(driven.jar) != 0 {
		t.Fatalf("an expired cookie is kept: %+v", driven.jar)
	}
}

func TestRequestBodyAndHeaders(t *testing.T) {
	server := apiServer(t)
	s := &Session{driver: &requestDriver{}}
	reply, err := s.request(requestRequest{Method: "PATCH", URL: server.URL + "/api/seen", Data: `{"name":"Door"}`, Headers: map[string]string{"authorization": "Bearer t"}, Timeout: "3s"})
	if err != nil {
		t.Fatal(err)
	}
	if seen := seenBy(t, reply); seen["method"] != "PATCH" || seen["body"] != `{"name":"Door"}` || seen["type"] != "application/json" || seen["authorization"] != "Bearer t" {
		t.Fatalf("the body and headers are not sent: %v", seen)
	}
	reply, err = s.request(requestRequest{Method: "PUT", URL: server.URL + "/api/seen", Data: `[1]`, Headers: map[string]string{"content-type": "application/vnd.api+json"}, Timeout: "3s"})
	if err != nil || seenBy(t, reply)["type"] != "application/vnd.api+json" {
		t.Fatalf("a content type given is replaced: %v", err)
	}
	if _, err := s.request(requestRequest{Method: "POST", URL: server.URL + "/api/seen", Data: `{"name":`, Timeout: "3s"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("a body that is not json is not rejected: %v", err)
	}
	if _, err := s.request(requestRequest{Method: "GET", URL: "/api/seen", Timeout: "3s"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("a url that is not whole is not rejected: %v", err)
	}
	text, err := s.request(requestRequest{Method: "GET", URL: server.URL + "/text", Timeout: "3s"})
	var words string
	if err != nil || json.Unmarshal(text.ResponseBody, &words) != nil || words != "plain words" {
		t.Fatalf("a text body is not returned as a json string: %v %s", err, text.ResponseBody)
	}
}

func TestRequestFollowsRedirectsLikePlaywright(t *testing.T) {
	server := apiServer(t)
	s := &Session{driver: &requestDriver{jar: []*network.Cookie{{Name: "theme", Value: "dark", Domain: "127.0.0.1", Path: "/", Expires: -1, Session: true}}}}
	moved, err := s.request(requestRequest{Method: "POST", URL: server.URL + "/moved", Data: `{"a":1}`, Headers: map[string]string{"authorization": "Bearer t"}, Timeout: "3s"})
	if err != nil {
		t.Fatal(err)
	}
	if seen := seenBy(t, moved); seen["method"] != "GET" || seen["body"] != "" || seen["type"] != "" || seen["cookie"] != "theme=dark" || seen["authorization"] != "Bearer t" || moved.URL != server.URL+"/api/seen" {
		t.Fatalf("a 302 on a POST is not followed as a GET: %v %s", seen, moved.URL)
	}
	kept, err := s.request(requestRequest{Method: "POST", URL: server.URL + "/kept", Data: `{"a":1}`, Timeout: "3s"})
	if err != nil {
		t.Fatal(err)
	}
	if seen := seenBy(t, kept); seen["method"] != "POST" || seen["body"] != `{"a":1}` {
		t.Fatalf("a 307 does not keep the method and the body: %v", seen)
	}
	_, err = s.request(requestRequest{Method: "GET", URL: server.URL + "/loop", Timeout: "3s"})
	if err == nil || cli.ExitCode(err) != cli.ExitFailure || !strings.Contains(err.Error(), "20 redirects") {
		t.Fatalf("a redirect loop does not stop: %v", err)
	}
}

func TestRequestStatusAndFailures(t *testing.T) {
	server := apiServer(t)
	s := &Session{driver: &requestDriver{}}
	reply, err := s.request(requestRequest{Method: "POST", URL: server.URL + "/bad", Status: 422, Timeout: "3s"})
	if err != nil || reply.Status != 422 || reply.StatusText != "Unprocessable Entity" {
		t.Fatalf("a matching status fails: %v %+v", err, reply)
	}
	reply, err = s.request(requestRequest{Method: "POST", URL: server.URL + "/bad", Timeout: "3s"})
	if err != nil || reply.Status != 422 {
		t.Fatalf("a request with no --status fails on a 422: %v", err)
	}
	_, err = s.request(requestRequest{Method: "POST", URL: server.URL + "/bad", Status: 201, Timeout: "3s"})
	if err == nil || cli.ExitCode(err) != cli.ExitFailure || !strings.Contains(err.Error(), "answered 422 Unprocessable Entity, expected 201") || !strings.Contains(err.Error(), "name is taken") {
		t.Fatalf("a wrong status does not fail with what it was: %v", err)
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("the failure carries a secret: %v", err)
	}
	if _, err := s.request(requestRequest{Method: "GET", URL: server.URL + "/slow", Timeout: "200ms"}); err == nil || !strings.Contains(err.Error(), "did not answer within") {
		t.Fatalf("a slow answer does not time out: %v", err)
	}
	if _, err := s.request(requestRequest{Method: "GET", URL: "http://127.0.0.1:1/x", Timeout: "2s"}); cli.ExitCode(err) != cli.ExitFailure {
		t.Fatalf("a refused connection is not a failure: %v", err)
	}
}

func TestRequestReadMode(t *testing.T) {
	server := apiServer(t)
	s := &Session{mode: modeRead, driver: &requestDriver{}}
	if _, err := s.request(requestRequest{Method: "GET", URL: server.URL + "/api/seen", Timeout: "3s"}); err != nil {
		t.Fatalf("read mode refuses a GET: %v", err)
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if _, err := s.request(requestRequest{Method: method, URL: server.URL + "/api/seen", Timeout: "3s"}); cli.ExitCode(err) != cli.ExitRefused {
			t.Fatalf("read mode lets a %s through: %v", method, err)
		}
	}
}

func TestRequestCommand(t *testing.T) {
	pinHome(t)

	for _, verb := range []string{"get", "post", "put", "patch", "delete"} {
		found, _, err := rootCmd.Find([]string{"request", verb})
		if err != nil || found.Name() != verb {
			t.Fatalf("there is no request %s", verb)
		}
	}
	if code, _, errOut := runCLI(t, "request", "post", "http://127.0.0.1:1/x", "--header", "nocolon"); code != cli.ExitRejected || !strings.Contains(errOut, "name:value") {
		t.Fatalf("a header with no colon is not rejected: %d %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "request", "get", "/api/x"); code != cli.ExitRefused || !strings.Contains(errOut, "NIMON_BASE_URL") {
		t.Fatalf("a route with no base url is not refused: %d %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "request", "get", "http://127.0.0.1:1/x", "--session", "none-here"); code != cli.ExitRefused || !strings.Contains(errOut, "no browser session") {
		t.Fatalf("a request with no session is not refused: %d %s", code, errOut)
	}
}
