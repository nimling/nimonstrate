package nimonstrate

import (
	"os"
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
