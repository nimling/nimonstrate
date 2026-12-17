package nimonstrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
)

func recordTraffic(t *testing.T, path string, request harRequest) (*Session, *tapeDriver) {
	t.Helper()
	tape := &tapeDriver{responses: map[network.RequestID]string{"1": `{"ok":true}`, "2": "\x89PNG\xff"}}
	s := &Session{driver: tape}
	request.Path = path
	if _, err := s.harRecord(request); err != nil {
		t.Fatal(err)
	}
	s.onRequest(&network.EventRequestWillBeSent{RequestID: "1", Type: network.ResourceTypeXHR, Request: &network.Request{URL: "http://app.test/api?x=1", Method: "GET", Headers: network.Headers{"Cookie": "a=b; c=d", "Accept": "*/*"}}})
	s.onResponse(&network.EventResponseReceived{RequestID: "1", Response: &network.Response{Status: 200, StatusText: "OK", MimeType: "application/json", Headers: network.Headers{"Content-Type": "application/json", "Set-Cookie": "sid=9; Path=/; HttpOnly"}}})
	s.onFinished(&network.EventLoadingFinished{RequestID: "1"})
	s.onRequest(&network.EventRequestWillBeSent{RequestID: "2", Type: network.ResourceTypeImage, Request: &network.Request{URL: "http://app.test/logo.png", Method: "GET", Headers: network.Headers{}}})
	s.onResponse(&network.EventResponseReceived{RequestID: "2", Response: &network.Response{Status: 200, StatusText: "OK", MimeType: "image/png", Headers: network.Headers{"Content-Type": "image/png"}}})
	s.onFinished(&network.EventLoadingFinished{RequestID: "2"})
	return s, tape
}

func TestEveryRequestOfTheSessionIsRecordedInTheHarShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.har")
	s, _ := recordTraffic(t, path, harRequest{})
	reply, err := s.harStop()
	if err != nil || reply.Entries != 2 {
		t.Fatalf("got %+v, %v", reply, err)
	}
	file, err := readHAR(path)
	if err != nil {
		t.Fatal(err)
	}
	log := file.document.Log
	if log.Version != "1.2" || log.Creator.Name != "nimonstrate" || len(log.Entries) != 2 {
		t.Fatalf("got %+v", log)
	}
	first, second := log.Entries[0], log.Entries[1]
	if first.Request.URL != "http://app.test/api?x=1" || len(first.Request.QueryString) != 1 || first.Request.QueryString[0].Name != "x" {
		t.Fatalf("got %+v", first.Request)
	}
	if len(first.Request.Cookies) != 2 || first.Request.Cookies[1].Name != "c" || len(first.Response.Cookies) != 1 || !first.Response.Cookies[0].HTTPOnly {
		t.Fatalf("cookies are read from the headers, got %+v and %+v", first.Request.Cookies, first.Response.Cookies)
	}
	if first.Response.Content.Text != `{"ok":true}` || first.Response.Content.Encoding != "" || first.ResourceType != "xhr" {
		t.Fatalf("got %+v", first.Response.Content)
	}
	if second.Response.Content.Encoding != "base64" || second.ResourceType != "image" {
		t.Fatalf("a binary body is base64, got %+v", second.Response.Content)
	}
}

func TestAHarRecordingFiltersByUrlAndOmitsContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.har")
	s, _ := recordTraffic(t, path, harRequest{URL: "**/api?x=1", Content: "omit"})
	if _, err := s.harStop(); err != nil {
		t.Fatal(err)
	}
	file, err := readHAR(path)
	if err != nil || len(file.document.Log.Entries) != 1 || file.document.Log.Entries[0].Response.Content.Text != "" {
		t.Fatalf("got %+v, %v", file.document.Log.Entries, err)
	}
}

func TestARouteAnswersFromARecordedHarAndAbortsWhatItLacks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.har")
	recorder, _ := recordTraffic(t, path, harRequest{})
	if _, err := recorder.harStop(); err != nil {
		t.Fatal(err)
	}
	s, tape := routed(t, routeRule{URL: "**", HAR: path})
	pause(s, "a", "GET", "http://app.test/api?x=1", network.Headers{"Accept": "*/*"})
	pause(s, "b", "GET", "http://app.test/missing", nil)
	if len(tape.fulfills) != 1 || tape.fulfills[0].status != 200 || tape.fulfills[0].body != `{"ok":true}` {
		t.Fatalf("got %+v", tape.fulfills)
	}
	if tape.fulfills[0].headers["content-type"] != "application/json" {
		t.Fatalf("got %v", tape.fulfills[0].headers)
	}
	if len(tape.failures) != 1 {
		t.Fatalf("a request the file lacks is aborted, got %v", tape.failures)
	}
}

func TestNotFoundFallbackPassesTheRequestToTheNextRoute(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.har")
	recorder, _ := recordTraffic(t, path, harRequest{})
	if _, err := recorder.harStop(); err != nil {
		t.Fatal(err)
	}
	s, tape := routed(t, routeRule{URL: "**", Status: 418, Body: []byte("below")}, routeRule{URL: "**", HAR: path, NotFound: "fallback"})
	pause(s, "a", "GET", "http://app.test/missing", nil)
	if len(tape.fulfills) != 1 || tape.fulfills[0].status != 418 {
		t.Fatalf("got %+v, failures %v", tape.fulfills, tape.failures)
	}
}

func TestAZipHarCarriesItsContentAsFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.zip")
	recorder, _ := recordTraffic(t, path, harRequest{})
	if _, err := recorder.harStop(); err != nil {
		t.Fatal(err)
	}
	file, err := readHAR(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := file.document.Log.Entries[0]
	if entry.Response.Content.File == "" || entry.Response.Content.Text != "" || !strings.HasSuffix(entry.Response.Content.File, ".json") {
		t.Fatalf("a zip attaches the content, got %+v", entry.Response.Content)
	}
	body, err := file.content(entry.Response.Content)
	if err != nil || string(body) != `{"ok":true}` {
		t.Fatalf("got %q, %v", body, err)
	}
}

func harOf(entries ...harEntry) *harFile {
	return &harFile{document: harDocument{Log: harLog{Entries: entries}}, read: func(string) ([]byte, error) { return nil, os.ErrNotExist }}
}

func harEntryOf(method string, address string, status int, headers []harHeader, text string) harEntry {
	return harEntry{Request: harRequestPart{Method: method, URL: address, Headers: headers}, Response: harResponsePart{Status: status, Headers: []harHeader{}, Content: harContent{Text: text}}}
}

func redirecting(from string, status int, to string) harEntry {
	entry := harEntryOf("GET", from, status, nil, "")
	entry.Response.Headers = []harHeader{{Name: "Location", Value: to}}
	return entry
}

func TestTheEntryWithTheMostMatchingHeadersAnswers(t *testing.T) {
	file := harOf(
		harEntryOf("GET", "http://app.test/a", 200, []harHeader{{Name: "x-user", Value: "ann"}}, "ann"),
		harEntryOf("GET", "http://app.test/a", 200, []harHeader{{Name: "x-user", Value: "bob"}}, "bob"),
	)
	found := file.lookup("http://app.test/a", "GET", []harHeader{{Name: "X-User", Value: "bob"}}, nil, false)
	if found.action != "fulfill" || string(found.body) != "bob" {
		t.Fatalf("got %+v", found)
	}
}

func TestARecordedRedirectIsFollowedAndANavigationIsSentToItsEnd(t *testing.T) {
	file := harOf(
		redirecting("http://app.test/old", 301, "/new"),
		harEntryOf("GET", "http://app.test/new", 200, nil, "arrived"),
	)
	if found := file.lookup("http://app.test/old", "GET", nil, nil, false); found.action != "fulfill" || string(found.body) != "arrived" {
		t.Fatalf("got %+v", found)
	}
	if found := file.lookup("http://app.test/old", "GET", nil, nil, true); found.action != "redirect" || found.redirect != "http://app.test/new" {
		t.Fatalf("got %+v", found)
	}
	loop := harOf(redirecting("http://app.test/a", 302, "/a"))
	if found := loop.lookup("http://app.test/a", "GET", nil, nil, false); found.action != "error" || !strings.Contains(found.message, "redirect cycle") {
		t.Fatalf("got %+v", found)
	}
}

func TestAPostMatchesByItsBodyAndAMultipartByItsBodyWithoutTheBoundary(t *testing.T) {
	recorded := harEntryOf("POST", "http://app.test/up", 201, []harHeader{{Name: "content-type", Value: "multipart/form-data; boundary=AAA"}}, "made")
	recorded.Request.PostData = &harPostData{MimeType: "multipart/form-data", Text: "--AAA\r\nfield\r\n--AAA--"}
	other := harEntryOf("POST", "http://app.test/up", 400, nil, "wrong")
	other.Request.PostData = &harPostData{MimeType: "text/plain", Text: "different"}
	file := harOf(other, recorded)
	sent := []harHeader{{Name: "content-type", Value: "multipart/form-data; boundary=BBB"}}
	if found := file.lookup("http://app.test/up", "POST", sent, []byte("--BBB\r\nfield\r\n--BBB--"), false); found.action != "fulfill" || found.status != 201 {
		t.Fatalf("got %+v", found)
	}
	if found := file.lookup("http://app.test/up", "POST", nil, []byte("nothing alike"), false); found.action != "noentry" {
		t.Fatalf("got %+v", found)
	}
}

func TestAHarWhoseContentFileEscapesItsFolderIsRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.har")
	body := `{"log":{"version":"1.2","entries":[{"request":{"method":"GET","url":"http://app.test/"},"response":{"status":200,"headers":[],"content":{"_file":"../secret"}}}]}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := readHAR(path)
	if err != nil {
		t.Fatal(err)
	}
	if found := file.lookup("http://app.test/", "GET", nil, nil, false); found.action != "error" || !strings.Contains(found.message, "escapes") {
		t.Fatalf("got %+v", found)
	}
}

func TestOnlyOneHarRecordsAtATimeAndStopNeedsOne(t *testing.T) {
	s := &Session{driver: &tapeDriver{}}
	if _, err := s.harStop(); err == nil {
		t.Fatal("stop with no recording was taken")
	}
	if _, err := s.harRecord(harRequest{Path: filepath.Join(t.TempDir(), "a.har")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.harRecord(harRequest{Path: filepath.Join(t.TempDir(), "b.har")}); err == nil {
		t.Fatal("a second recording was taken")
	}
	if _, err := s.harRecord(harRequest{Path: "x.har", Content: "everything"}); err == nil {
		t.Fatal("an unknown content mode was taken")
	}
	_ = fetch.RequestID("")
}
