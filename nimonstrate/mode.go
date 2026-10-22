package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"github.com/nimling/nimbody/cli"

	"github.com/spf13/cobra"
)

const (
	modeRead  = "read"
	modePost  = "post"
	modeWrite = "write"
)

var (
	mutatingName    = regexp.MustCompile(`(?i)\b(save|create|add|new|delete|remove|update|edit|submit|send|publish|post|pay|buy|order|confirm|approve|reject|archive|restore|upload|import|export|sync|run|start|stop|reset|clear|apply|sign ?out|log ?out|logout|disconnect|revoke|invite|assign|move|rename|duplicate|copy|share|accept|decline|mark|complete|finish|register|subscribe|unsubscribe|enable|disable|activate|deactivate|generate|regenerate|deploy|release|merge|checkout|transfer|withdraw|deposit|book|cancel booking|lagre|opprett|slett|fjern|oppdater|send inn|publiser|bekreft|godkjenn|avvis|logg ut)\b`)
	safeName        = regexp.MustCompile(`(?i)^(open|close|menu|more|show|hide|expand|collapse|next|previous|prev|back|filter|search|sort|view|details|toggle|tab|cancel|dismiss|skip|refresh|reload|zoom|play|pause|info|help|options|settings|preview|select all|none|all|today|month|week|day|year|list|grid|table|lukk|åpne|vis|skjul|neste|forrige|tilbake|søk|filtrer|detaljer|avbryt)\b`)
	mutatingHref    = regexp.MustCompile(`(?i)(logout|log-out|signout|sign-out|/delete|/remove|/destroy)`)
	destructiveName = regexp.MustCompile(`(?i)\b(delete|remove|destroy|erase|purge|sign ?out|log ?out|logout|disconnect|revoke|pay|buy|purchase|place order|checkout|transfer|withdraw|deposit|deploy|release|merge|archive|unsubscribe|deactivate|disable|reset|cancel (booking|order|subscription)|slett|fjern|logg ut|betal|kjøp)\b`)
)

func (s *Session) currentMode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

func (s *Session) readOnly() bool {
	return s.currentMode() == modeRead
}

func (s *Session) posting() bool {
	return s.currentMode() == modePost
}

func (s *Session) guardClick(found hit) error {
	name := strings.TrimSpace(found.Name)
	switch s.currentMode() {
	case modeWrite:
		return nil
	case modePost:
		if destructiveName.MatchString(name) || (found.Role == "link" && mutatingHref.MatchString(found.Href)) {
			return cli.Refused("post mode: "+controlName(name)+" looks like it deletes, pays, signs out or ships something; nimon mode write lifts the guard", "")
		}
		return nil
	}
	if found.Role == "" && found.Tag == "" {
		return cli.Refused("read mode: a click at coordinates cannot be checked; name the control, or nimon mode write lifts the guard", "")
	}
	switch found.Role {
	case "link":
		if mutatingHref.MatchString(found.Href) || mutatingName.MatchString(name) {
			return cli.Refused("read mode: the link "+controlName(name)+" looks like it changes something; nimon mode write lifts the guard", "")
		}
		return nil
	case "button", "menuitem", "switch", "checkbox", "radio", "option", "menuitemcheckbox", "menuitemradio":
		if safeName.MatchString(name) && !mutatingName.MatchString(name) {
			return nil
		}
		if mutatingName.MatchString(name) || found.Tag == "button" || found.Tag == "input" {
			return cli.Refused("read mode: clicking "+controlName(name)+" may change something; nimon mode write lifts the guard", "")
		}
	}
	return nil
}

func controlName(name string) string {
	if name == "" {
		return "an unnamed control"
	}
	return "\"" + name + "\""
}

func (s *Session) guardInput(what string) error {
	if !s.readOnly() {
		return nil
	}
	return cli.Refused("read mode: "+what+" changes page state; nimon mode write lifts the guard", "")
}

type modeRequest struct {
	Mode string `json:"mode,omitempty"`
}

var modeCmd = &cobra.Command{
	Use:     "mode [read|post|write]",
	Short:   "Read mode refuses typing, selecting, uploading and clicks that look like they change something; post mode fills and submits forms, refuses what deletes, pays or signs out, and writes each submit with what was sent and received to <store>/<host>/network; write mode allows everything",
	Example: "  nimon mode post",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := modeRequest{}
		if len(args) == 1 {
			if args[0] != modeRead && args[0] != modePost && args[0] != modeWrite {
				return cli.Rejected("the modes are read, post and write", "")
			}
			request.Mode = args[0]
		}
		return remote("mode", request)(cmd, args)
	},
}

func init() {
	ops["mode"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[modeRequest](payload)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		if request.Mode != "" {
			s.mode = request.Mode
		}
		mode := s.mode
		s.mu.Unlock()
		return map[string]string{"mode": mode}, nil
	}
	rootCmd.AddCommand(modeCmd)
}

func (s *Session) guardKey(key string, modifiers []input.Modifier, label string) error {
	if !s.readOnly() {
		return nil
	}
	if len(modifiers) == 0 && (key == kb.Tab || key == kb.Escape || key == kb.ArrowUp || key == kb.ArrowDown || key == kb.ArrowLeft || key == kb.ArrowRight || key == kb.Home || key == kb.End || key == kb.PageUp || key == kb.PageDown) {
		return nil
	}
	return cli.Refused("read mode: pressing "+label+" may act on the page; Tab, Escape, the arrows, Home, End, PageUp and PageDown are allowed, nimon mode write lifts the guard", "")
}

const answerScript = `(() => {
	const shown = (e) => { const r = e.getBoundingClientRect(); const s = getComputedStyle(e); return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && s.display !== 'none'; };
	const text = (e) => (e.innerText || e.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 300);
	const messages = [...new Set(Array.from(document.querySelectorAll('[role=alert], [role=status], [aria-live]:not([aria-live=off]), [role=alertdialog], [role=dialog], dialog[open], [class*=toast i], [class*=snackbar i], [class*=notification i]')).filter(shown).map(text).filter(Boolean))].slice(0, 12);
	const label = (e) => (e.labels && e.labels[0] ? text(e.labels[0]) : '') || e.getAttribute('aria-label') || e.getAttribute('placeholder') || e.name || e.id || e.type;
	const invalid = Array.from(document.querySelectorAll('input, select, textarea')).filter((e) => shown(e) && ((e.willValidate && !e.checkValidity()) || e.getAttribute('aria-invalid') === 'true')).map((e) => ({ field: label(e), message: e.validationMessage || '' })).slice(0, 20);
	return { url: location.href, title: document.title, messages, invalid };
})()`

type invalidField struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type pageAnswer struct {
	URL      string         `json:"url"`
	Title    string         `json:"title"`
	Messages []string       `json:"messages"`
	Invalid  []invalidField `json:"invalid"`
}

type postMark struct {
	on  bool
	seq int
	url string
}

func (s *Session) markPost() postMark {
	if !s.posting() {
		return postMark{}
	}
	pageURL, _ := s.pageInfo()
	s.mu.Lock()
	defer s.mu.Unlock()
	return postMark{on: true, seq: s.exchangeSeq, url: pageURL}
}

func (s *Session) notePost(kind string, target string, detail string) {
	if !s.posting() {
		return
	}
	line := strings.TrimSpace(kind + " " + target)
	if detail != "" && kind != "click" {
		if sensitiveField.MatchString(target) {
			detail = redacted
		}
		line += " " + strconv.Quote(detail)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.postSteps = append(s.postSteps, line)
	if len(s.postSteps) > 50 {
		s.postSteps = s.postSteps[len(s.postSteps)-50:]
	}
}

func (s *Session) awaitExchanges(seq int) []exchange {
	s.mu.Lock()
	limit := s.settleBy * 3
	s.mu.Unlock()
	if limit < 10*time.Second {
		limit = 10 * time.Second
	}
	deadline := time.Now().Add(limit)
	quiet := time.Now()
	seen := -1
	for time.Now().Before(deadline) {
		current := s.exchangesSince(seq)
		pending := false
		for _, e := range current {
			pending = pending || e.Pending
		}
		if pending || len(current) != seen {
			quiet, seen = time.Now(), len(current)
		}
		if !pending && time.Since(quiet) >= 500*time.Millisecond {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.settleVisual(0)
	return s.exchangesSince(seq)
}

func (s *Session) afterPost(mark postMark, control string) string {
	if !mark.on {
		return ""
	}
	exchanges := s.awaitExchanges(mark.seq)
	var answer pageAnswer
	_ = chromedp.Run(s.ctx, chromedp.Evaluate(answerScript, &answer))
	sent := false
	for _, e := range exchanges {
		switch strings.ToUpper(e.Method) {
		case "GET", "HEAD", "OPTIONS":
		default:
			sent = true
		}
	}
	if !sent && len(answer.Invalid) == 0 {
		return ""
	}
	s.mu.Lock()
	steps := s.postSteps
	s.postSteps = nil
	s.mu.Unlock()
	file, err := writePost(mark, control, steps, exchanges, answer)
	if err != nil {
		return ""
	}
	return file
}

func writePost(mark postMark, control string, steps []string, exchanges []exchange, answer pageAnswer) (string, error) {
	if control == "" {
		control = "unnamed control"
	}
	dir, err := storePath(false, mark.url, "network")
	if err != nil {
		return "", err
	}
	route := routeOfURL(mark.url)
	pageDir := filepath.Join(dir, routeSlug(route))
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return "", err
	}
	result := "sent"
	for _, e := range exchanges {
		if e.bad() {
			result = "failed"
		}
	}
	if result == "sent" && len(answer.Invalid) > 0 {
		result = "invalid"
	}
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("network: " + yamlString("Post "+control+" on "+route) + "\n")
	out.WriteString("kind: post\n")
	out.WriteString("host: " + yamlString(hostSlug(mark.url)) + "\n")
	out.WriteString("page: " + yamlString(answer.Title) + "\n")
	out.WriteString("route: " + yamlString(route) + "\n")
	out.WriteString("url: " + yamlString(mark.url) + "\n")
	out.WriteString("control: " + yamlString(control) + "\n")
	out.WriteString("result: " + result + "\n")
	out.WriteString("requests: " + strconv.Itoa(len(exchanges)) + "\n")
	out.WriteString("at: " + time.Now().Format(time.RFC3339) + "\n")
	out.WriteString("---\n\n## Steps\n\n")
	for index, step := range steps {
		out.WriteString(strconv.Itoa(index+1) + ". `" + step + "`\n")
	}
	if len(steps) == 0 {
		out.WriteString("1. `submit " + control + "`\n")
	}
	out.WriteString("\n## Sent and received\n\n")
	out.WriteString(exchangesMarkdown(exchanges))
	out.WriteString("## Page response\n\n")
	if answer.URL == mark.url {
		out.WriteString("- url: unchanged\n")
	} else {
		out.WriteString("- url: " + answer.URL + "\n")
	}
	out.WriteString("- title: " + answer.Title + "\n")
	for _, message := range answer.Messages {
		out.WriteString("- message: " + message + "\n")
	}
	for _, field := range answer.Invalid {
		out.WriteString("- invalid: " + field.Field + ": " + field.Message + "\n")
	}
	base := "post-" + slugify(control)
	if len(base) > 60 {
		base = base[:60]
	}
	file := filepath.Join(pageDir, base+".md")
	for n := 2; ; n++ {
		if _, err := os.Stat(file); os.IsNotExist(err) {
			break
		}
		file = filepath.Join(pageDir, base+"-"+strconv.Itoa(n)+".md")
	}
	if err := os.WriteFile(file, []byte(out.String()), 0o644); err != nil {
		return "", err
	}
	return file, writeNetworkIndex(dir)
}
