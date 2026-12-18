package nimonstrate

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/v2/cli"
)

func TestRedaction(t *testing.T) {
	body := redactBody(`{"email":"a@b.no","password":"hunter2","nested":{"api_key":"k","keep":1},"list":[{"token":"t"}]}`, "application/json")
	if strings.Contains(body, "hunter2") || strings.Contains(body, `"k"`) || strings.Contains(body, `"t"`) || !strings.Contains(body, "a@b.no") || !strings.Contains(body, redacted) {
		t.Fatalf("the json body is not redacted: %s", body)
	}
	form := redactBody("user=ann&pass=hunter2", "application/x-www-form-urlencoded")
	if form != "pass="+redacted+"\nuser=ann" {
		t.Fatalf("the form body is not redacted: %q", form)
	}
	headers := headerMap(network.Headers{"Authorization": "Bearer x", "Cookie": "sid=1", "Content-Type": "application/json"})
	if headers["authorization"] != redacted || headers["cookie"] != redacted || headers["content-type"] != "application/json" {
		t.Fatalf("the headers are not redacted: %v", headers)
	}
}

func TestExchangeMarkdown(t *testing.T) {
	e := exchange{Type: "fetch", Method: "POST", URL: "https://shop.test/api/coupon?x=1", RequestHeaders: map[string]string{"content-type": "application/json", "user-agent": "quiet"}, RequestBody: `{"code":"SUMMER25"}`, Status: 422, StatusText: "Unprocessable Entity", ResponseBody: `{"error":"expired"}`, Millis: 84}
	text := e.markdown(1)
	for _, want := range []string{"### 1. POST /api/coupon?x=1 → 422 Unprocessable Entity, 84 ms", "**Sent**", "`content-type`: application/json", "SUMMER25", "**Received**", "expired"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the markdown lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "user-agent") {
		t.Fatal("a quiet header is shown")
	}
	if !e.bad() {
		t.Fatal("a 422 is not counted as failed")
	}
}

func TestPostRecord(t *testing.T) {
	pinHome(t)

	mark := postMark{on: true, url: "https://shop.test/checkout"}
	exchanges := []exchange{{Type: "fetch", Method: "POST", URL: "https://shop.test/api/coupon", Status: 200, StatusText: "OK", RequestBody: `{"code":"SUMMER25"}`}}
	answer := pageAnswer{URL: mark.url, Title: "Checkout", Messages: []string{"Discount applied"}}
	file, err := writePost(mark, "Apply", []string{`type label="Coupon" "SUMMER25"`, `click role=button[name="Apply"]`}, exchanges, answer)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"kind: post", "route: /checkout", "result: sent", "## Steps", "SUMMER25", "## Sent and received", "## Page response", "- url: unchanged", "- message: Discount applied"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the post record lacks %q:\n%s", want, text)
		}
	}
	again, err := writePost(mark, "Apply", nil, exchanges, answer)
	if err != nil || again == file || !strings.HasSuffix(again, "-2.md") {
		t.Fatalf("a second post overwrites the first: %s %v", again, err)
	}
	head := frontmatter(file)
	if head["network"] != "Post Apply on /checkout" || head["control"] != "Apply" {
		t.Fatalf("the record title is %q", head["network"])
	}
	code, out, _ := runCLI(t, "network", "list", "--json")
	if code != cli.ExitOK || !strings.Contains(out, `"kind": "post"`) {
		t.Fatalf("network list does not show the post: %d %s", code, out)
	}
	if code, _, errOut := runCLI(t, "mode", "fly"); code != cli.ExitRejected || !strings.Contains(errOut, "read, post and write") {
		t.Fatalf("an unknown mode is not rejected: %d %s", code, errOut)
	}
}

func TestNetworkTools(t *testing.T) {
	pinHome(t)

	tools := map[string]map[string]any{}
	readOnly := map[string]bool{}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		flags := tool.InputSchema["properties"].(map[string]any)["flags"].(map[string]any)["properties"].(map[string]any)
		tools[tool.Name] = flags
		readOnly[tool.Name] = tool.Annotations["readOnlyHint"] == true
	}
	want := map[string][]string{
		"network_log":    {"since", "match", "full"},
		"network_clear":  {},
		"network_page":   {"global", "out"},
		"network_list":   {},
		"network_show":   {},
		"network_export": {"out"},
		"review_page":    {"post", "write"},
		"review_site":    {"post", "write"},
		"review_read":    {"prompt", "depth", "max", "global", "out"},
		"auto":           {"post"},
		"mode":           {},
	}
	for name, flags := range want {
		got, ok := tools[name]
		if !ok {
			t.Fatalf("no tool %s", name)
		}
		for _, flag := range flags {
			if got[flag] == nil {
				t.Fatalf("the %s tool has no %s flag", name, flag)
			}
		}
	}
	for _, name := range []string{"network_log", "network_list", "network_show"} {
		if !readOnly[name] {
			t.Fatalf("%s is not read only", name)
		}
	}
	for _, name := range []string{"network_page", "network_clear", "mode"} {
		if readOnly[name] {
			t.Fatalf("%s is read only", name)
		}
	}
	if code, _, errOut := runCLI(t, "review", "page", "--post", "--write"); code != cli.ExitRejected || !strings.Contains(errOut, "pick one") {
		t.Fatalf("--post with --write is not refused: %d %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "network", "show", "/nowhere"); code != cli.ExitRefused || !strings.Contains(errOut, "nimon network page") {
		t.Fatalf("an empty network show does not name the fix: %d %s", code, errOut)
	}
}

func TestReviewDesignSource(t *testing.T) {
	root := t.TempDir()
	if got := designSource(root); !strings.Contains(got, "measured design in the chart") {
		t.Fatalf("no DESIGN.md: %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, "DESIGN.md"), []byte("# Design"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := designSource(root); !strings.Contains(got, filepath.Join(root, "DESIGN.md")) || strings.Contains(got, "PRODUCT.md") {
		t.Fatalf("DESIGN.md only: %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, "PRODUCT.md"), []byte("# Product"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := designSource(root); !strings.Contains(got, filepath.Join(root, "PRODUCT.md")) {
		t.Fatalf("PRODUCT.md: %q", got)
	}
	if n := strings.Count(reviewPrompt, "%s"); n != 7 {
		t.Fatalf("reviewPrompt placeholders %d, want 7", n)
	}
	if n := strings.Count(readPrompt, "%s"); n != 6 {
		t.Fatalf("readPrompt placeholders %d, want 6", n)
	}
	if n := strings.Count(readIndexPrompt, "%s"); n != 2 {
		t.Fatalf("readIndexPrompt placeholders %d, want 2", n)
	}
	for _, kind := range []string{"kind design", "kind content"} {
		if !strings.Contains(reviewPrompt+reviewDesignCheck, kind) {
			t.Fatalf("prompt misses %q", kind)
		}
	}
}

type bodyDriver struct {
	driver
	sent     string
	received string
}

func (d bodyDriver) requestBody(network.RequestID) (string, error)  { return d.sent, nil }
func (d bodyDriver) responseBody(network.RequestID) (string, error) { return d.received, nil }

func TestExchangeKeepsWholeBodies(t *testing.T) {
	big := `{"data":{"id":"one","token":"secret-value","text":"` + strings.Repeat("x", bodyCeiling+10) + `"}}`
	s := &Session{driver: bodyDriver{received: big}}
	sent := `{"name":"Door","password":"hunter2"}`
	s.onRequest(&network.EventRequestWillBeSent{RequestID: "1", Type: network.ResourceTypeFetch, Request: &network.Request{
		URL: "http://shop.test/api/code", Method: "POST", Headers: network.Headers{"content-type": "application/json"},
		PostDataEntries: []*network.PostDataEntry{{Bytes: base64.StdEncoding.EncodeToString([]byte(sent))}},
	}})
	s.onResponse(&network.EventResponseReceived{RequestID: "1", Response: &network.Response{Status: 201, StatusText: "Created", MimeType: "application/json"}})
	s.onFinished(&network.EventLoadingFinished{RequestID: "1"})
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.mu.Lock()
		pending := s.exchanges[0].Pending
		s.mu.Unlock()
		if !pending {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the exchange never finished")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stored := s.exchangesSince(0)[0]
	if strings.Contains(stored.RequestBody, "hunter2") || len(stored.ResponseBody) > bodyCeiling {
		t.Fatalf("the stored bodies are not redacted and cut: %q", stored.RequestBody)
	}
	row, err := s.networkWait(networkWaitRequest{URL: "/api/code", Timeout: "1s"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(row.RequestBody), "hunter2") || !json.Valid(row.ResponseBody) || len(row.ResponseBody) != len(big) || !strings.Contains(string(row.ResponseBody), "secret-value") {
		t.Fatalf("the returned bodies are redacted or cut: %d of %d", len(row.ResponseBody), len(big))
	}
}

func TestNetworkWaitReturnsBodies(t *testing.T) {
	s := &Session{exchangeSeq: 3, exchanges: []*exchange{
		{Seq: 1, Method: "POST", URL: "http://shop.test/api/code", Status: 201, StatusText: "Created", rawRequest: `{"name":"A"}`, rawResponse: `{"data":{"id":"one","items":[{"name":"Ann"}]}}`},
		{Seq: 2, Method: "POST", URL: "http://shop.test/api/code", Status: 201, StatusText: "Created", rawRequest: `{"name":"B"}`, rawResponse: `{"data":{"id":"two","items":[{"name":"Bo"}]}}`},
		{Seq: 3, Method: "GET", URL: "http://shop.test/api/page", Status: 200, StatusText: "OK", rawResponse: `<html>`},
	}}
	row, err := s.networkWait(networkWaitRequest{URL: "/api/code", Timeout: "1s"})
	if err != nil || row.Seq != 1 || string(row.RequestBody) != `{"name":"A"}` || !strings.Contains(string(row.ResponseBody), `"id":"one"`) {
		t.Fatalf("the first request is not returned with its bodies: %v %+v", err, row)
	}
	for wanted, seq := range map[string]int{"data.id=two": 2, "data.items.0.name=/^b/i": 2, "data.items.0.name=Ann": 1} {
		row, err := s.networkWait(networkWaitRequest{URL: "/api/code", Body: []string{wanted}, Timeout: "1s"})
		if err != nil || row.Seq != seq {
			t.Fatalf("--body %s picked %d: %v", wanted, row.Seq, err)
		}
	}
	row, err = s.networkWait(networkWaitRequest{URL: "/api/code", Body: []string{"data.id=two", "data.items.0.name=Bo"}, Timeout: "1s"})
	if err != nil || row.Seq != 2 {
		t.Fatalf("two predicates are not both held: %v %+v", err, row)
	}
	row, err = s.networkWait(networkWaitRequest{URL: "/api/page", Timeout: "1s"})
	var page string
	if err != nil || json.Unmarshal(row.ResponseBody, &page) != nil || page != "<html>" {
		t.Fatalf("a body that is not json is not returned as a json string: %v %s", err, row.ResponseBody)
	}
}

func TestNetworkWaitPredicateFailures(t *testing.T) {
	s := &Session{exchangeSeq: 1, exchanges: []*exchange{
		{Seq: 1, Method: "POST", URL: "http://shop.test/api/code", Status: 422, StatusText: "Unprocessable", rawResponse: `{"data":{"id":"one"}}`},
	}}
	if _, err := s.networkWait(networkWaitRequest{URL: "/api/code", Body: []string{"data.id=nine"}, Timeout: "200ms"}); err == nil || cli.ExitCode(err) != cli.ExitFailure || !strings.Contains(err.Error(), "data.id=nine") {
		t.Fatalf("a predicate nothing holds does not time out naming it: %v", err)
	}
	if _, err := s.networkWait(networkWaitRequest{URL: "/api/code", Body: []string{"data.id"}, Timeout: "200ms"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("a predicate without a value is not rejected: %v", err)
	}
	if _, err := s.networkWait(networkWaitRequest{URL: "/api/code", Body: []string{"data.id=/(/"}, Timeout: "200ms"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("an unreadable pattern is not rejected: %v", err)
	}
	if _, err := s.networkWait(networkWaitRequest{URL: "/api/code", Request: true, Body: []string{"data.id=one"}, Timeout: "200ms"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("--body with --request is not rejected: %v", err)
	}
	row, err := s.networkWait(networkWaitRequest{URL: "/api/code", Body: []string{"data.id=one"}, Status: 201, Timeout: "200ms"})
	if err == nil || !strings.Contains(err.Error(), "expected 201") || row.Seq != 1 {
		t.Fatalf("a matched request with the wrong status does not fail: %v", err)
	}
}

func TestWaitAndRequestFlags(t *testing.T) {
	pinHome(t)

	flags := map[string]map[string]any{}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		flags[tool.Name] = tool.InputSchema["properties"].(map[string]any)["flags"].(map[string]any)["properties"].(map[string]any)
	}
	for tool, wanted := range map[string][]string{"network_wait": {"body", "status", "method"}, "request_get": {"data", "header", "status"}, "request_post": {"data", "header", "status"}, "request_put": {"data"}, "request_patch": {"data"}, "request_delete": {"status"}} {
		for _, flag := range wanted {
			if flags[tool][flag] == nil {
				t.Fatalf("the %s tool has no %s flag", tool, flag)
			}
		}
	}
	if code, _, errOut := runCLI(t, "request", "get", "http://shop.test/x", "--as", "x"); code != cli.ExitRejected || !strings.Contains(errOut, "--as") {
		t.Fatalf("--as outside a test is not refused: %d %s", code, errOut)
	}
}

func TestRequestHistoryMasksSecrets(t *testing.T) {
	masked := maskSecrets([]string{"request", "post", "/api/login", "--data", `{"user":"ann","password":"hunter2"}`, "--header", "Authorization: Bearer abc", "--header=x-tenant:acme"}, false)
	line := strings.Join(masked, " ")
	if strings.Contains(line, "hunter2") || strings.Contains(line, "abc") || !strings.Contains(line, `"user":"ann"`) || !strings.Contains(line, "x-tenant:acme") {
		t.Fatalf("a request is written to the history with its secrets: %s", line)
	}
}
