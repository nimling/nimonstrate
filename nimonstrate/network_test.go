package nimonstrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/cli"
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
