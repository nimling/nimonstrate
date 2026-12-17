package nimonstrate

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

const (
	exchangeCeiling = 400
	bodyCeiling     = 64 << 10
	bodyShown       = 4000
	redacted        = "<redacted>"
)

var (
	sensitiveHeader = regexp.MustCompile(`(?i)^(authorization|proxy-authorization|cookie|set-cookie|x-api-key|api-key|x-auth-token|x-csrf-token|x-xsrf-token)$`)
	sensitiveField  = regexp.MustCompile(`(?i)(pass(word|wd)?|secret|token|api[-_]?key|authorization|credential|cvc|cvv|card[-_]?number|ssn|^pin$)`)
	quietHeader     = regexp.MustCompile(`(?i)^(sec-.*|user-agent|accept-encoding|accept-language|connection|referer|origin|date|server|vary|keep-alive|transfer-encoding|content-length|priority|alt-svc|report-to|nel|cf-.*|x-powered-by|etag|last-modified|access-control-.*|strict-transport-security|x-frame-options|x-content-type-options|content-security-policy|referrer-policy|permissions-policy|cross-origin-.*|expires|pragma|age|via|x-cache.*)$`)
	textualMime     = regexp.MustCompile(`(?i)(json|text/|xml|x-www-form-urlencoded|graphql)`)
)

type exchange struct {
	Seq             int               `json:"seq"`
	At              time.Time         `json:"at"`
	Type            string            `json:"type"`
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	RequestHeaders  map[string]string `json:"request_headers,omitempty"`
	RequestBody     string            `json:"request_body,omitempty"`
	Status          int               `json:"status,omitempty"`
	StatusText      string            `json:"status_text,omitempty"`
	MimeType        string            `json:"mime_type,omitempty"`
	ResponseHeaders map[string]string `json:"response_headers,omitempty"`
	ResponseBody    string            `json:"response_body,omitempty"`
	Failed          string            `json:"failed,omitempty"`
	Millis          int64             `json:"ms,omitempty"`
	Pending         bool              `json:"pending,omitempty"`
	id              network.RequestID
	hasPost         bool
	rawRequest      string
	rawResponse     string
}

func captured(kind network.ResourceType) bool {
	return kind == network.ResourceTypeXHR || kind == network.ResourceTypeFetch || kind == network.ResourceTypeDocument || kind == network.ResourceTypePing
}

func (s *Session) onRequest(event *network.EventRequestWillBeSent) {
	s.harRequest(event)
	if !captured(event.Type) || event.Request == nil {
		return
	}
	if event.Type == network.ResourceTypeDocument {
		s.seeOrigin(event.Request.URL)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if event.RedirectResponse != nil {
		if previous := s.pendingExchange(event.RequestID); previous != nil {
			previous.Status, previous.StatusText = int(event.RedirectResponse.Status), event.RedirectResponse.StatusText
			previous.ResponseHeaders = headerMap(event.RedirectResponse.Headers)
			previous.Millis = time.Since(previous.At).Milliseconds()
			previous.Pending = false
		}
	}
	sent := postEntries(event.Request.PostDataEntries)
	s.exchangeSeq++
	s.exchanges = append(s.exchanges, &exchange{
		Seq:            s.exchangeSeq,
		At:             time.Now(),
		Type:           strings.ToLower(string(event.Type)),
		Method:         event.Request.Method,
		URL:            event.Request.URL,
		RequestHeaders: headerMap(event.Request.Headers),
		RequestBody:    redactBody(sent, headerValue(event.Request.Headers, "content-type")),
		Pending:        true,
		id:             event.RequestID,
		hasPost:        event.Request.HasPostData,
		rawRequest:     sent,
	})
	if len(s.exchanges) > exchangeCeiling {
		s.exchanges = s.exchanges[len(s.exchanges)-exchangeCeiling:]
	}
}

func (s *Session) pendingExchange(id network.RequestID) *exchange {
	for index := len(s.exchanges) - 1; index >= 0; index-- {
		if s.exchanges[index].id == id && s.exchanges[index].Pending {
			return s.exchanges[index]
		}
	}
	return nil
}

func (s *Session) onResponse(event *network.EventResponseReceived) {
	s.harResponse(event)
	if event.Response == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ex := s.pendingExchange(event.RequestID); ex != nil {
		ex.Status, ex.StatusText, ex.MimeType = int(event.Response.Status), event.Response.StatusText, event.Response.MimeType
		ex.ResponseHeaders = headerMap(event.Response.Headers)
	}
}

func (s *Session) onFinished(event *network.EventLoadingFinished) {
	s.harFinished(event)
	s.mu.Lock()
	ex := s.pendingExchange(event.RequestID)
	if ex == nil {
		s.mu.Unlock()
		return
	}
	needPost := ex.hasPost && ex.RequestBody == ""
	needBody := ex.Type != "document" && textualMime.MatchString(ex.MimeType)
	contentType := ex.RequestHeaders["content-type"]
	mime := ex.MimeType
	s.mu.Unlock()
	go func() {
		requestBody, responseBody := "", ""
		sent, received := "", ""
		if needPost {
			if data, err := s.driver.requestBody(event.RequestID); err == nil {
				sent = data
				requestBody = redactBody(data, contentType)
			}
		}
		if needBody {
			if data, err := s.driver.responseBody(event.RequestID); err == nil {
				received = data
				responseBody = redactBody(data, mime)
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if requestBody != "" {
			ex.RequestBody = requestBody
			ex.rawRequest = sent
		}
		ex.ResponseBody = responseBody
		ex.rawResponse = received
		ex.Millis = time.Since(ex.At).Milliseconds()
		ex.Pending = false
	}()
}

func (s *Session) onFailed(event *network.EventLoadingFailed) {
	s.harFailed(event)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ex := s.pendingExchange(event.RequestID); ex != nil {
		ex.Failed = event.ErrorText
		if event.Canceled {
			ex.Failed = "canceled"
		}
		ex.Millis = time.Since(ex.At).Milliseconds()
		ex.Pending = false
	}
}

func (s *Session) exchangesSince(seq int) []exchange {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []exchange
	for _, ex := range s.exchanges {
		if ex.Seq > seq {
			out = append(out, *ex)
		}
	}
	return out
}

func postEntries(entries []*network.PostDataEntry) string {
	var out strings.Builder
	for _, entry := range entries {
		if raw, err := base64.StdEncoding.DecodeString(entry.Bytes); err == nil {
			out.Write(raw)
		}
	}
	return out.String()
}

func headerValue(headers network.Headers, name string) string {
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return fmt.Sprint(value)
		}
	}
	return ""
}

func headerMap(headers network.Headers) map[string]string {
	out := map[string]string{}
	for key, value := range headers {
		name := strings.ToLower(key)
		if sensitiveHeader.MatchString(name) {
			out[name] = redacted
			continue
		}
		out[name] = fmt.Sprint(value)
	}
	return out
}

func redactValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, inner := range typed {
			if sensitiveField.MatchString(key) {
				typed[key] = redacted
				continue
			}
			typed[key] = redactValue(inner)
		}
		return typed
	case []any:
		for index, inner := range typed {
			typed[index] = redactValue(inner)
		}
		return typed
	}
	return value
}

func redactBody(body string, contentType string) string {
	if body == "" {
		return ""
	}
	if len(body) > bodyCeiling {
		body = body[:bodyCeiling]
	}
	var parsed any
	if err := json.Unmarshal([]byte(body), &parsed); err == nil {
		var pretty bytes.Buffer
		encoder := json.NewEncoder(&pretty)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(redactValue(parsed)); err == nil {
			return strings.TrimRight(pretty.String(), "\n")
		}
	}
	if strings.Contains(strings.ToLower(contentType), "x-www-form-urlencoded") {
		if values, err := url.ParseQuery(body); err == nil {
			keys := make([]string, 0, len(values))
			for key := range values {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			var out []string
			for _, key := range keys {
				for _, value := range values[key] {
					if sensitiveField.MatchString(key) {
						value = redacted
					}
					out = append(out, key+"="+value)
				}
			}
			return strings.Join(out, "\n")
		}
	}
	return body
}

func (e exchange) target() string {
	parsed, err := url.Parse(e.URL)
	if err != nil || parsed.Path == "" {
		return e.URL
	}
	if parsed.RawQuery != "" {
		return parsed.Path + "?" + parsed.RawQuery
	}
	return parsed.Path
}

func (e exchange) outcome() string {
	switch {
	case e.Failed != "":
		return "failed: " + e.Failed
	case e.Pending:
		return "no response yet"
	case e.Status == 0:
		return "no status"
	}
	return strings.TrimSpace(strconv.Itoa(e.Status) + " " + e.StatusText)
}

func (e exchange) bad() bool {
	return e.Failed != "" && e.Failed != "canceled" || e.Status >= 400
}

func fence(body string) string {
	lang := "text"
	if json.Valid([]byte(body)) {
		lang = "json"
	}
	if runes := []rune(body); len(runes) > bodyShown {
		body = string(runes[:bodyShown]) + "\n… clipped at " + strconv.Itoa(bodyShown) + " characters"
	}
	return "```" + lang + "\n" + body + "\n```\n"
}

func headerLines(headers map[string]string) string {
	keys := make([]string, 0, len(headers))
	for key := range headers {
		if !quietHeader.MatchString(key) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var out strings.Builder
	for _, key := range keys {
		out.WriteString("- `" + key + "`: " + headers[key] + "\n")
	}
	return out.String()
}

func (e exchange) markdown(number int) string {
	var out strings.Builder
	out.WriteString("### " + strconv.Itoa(number) + ". " + e.Method + " " + e.target() + " → " + e.outcome())
	if e.Millis > 0 {
		out.WriteString(", " + strconv.FormatInt(e.Millis, 10) + " ms")
	}
	out.WriteString("\n\n" + e.URL + ", " + e.Type + "\n\n**Sent**\n\n")
	out.WriteString(headerLines(e.RequestHeaders))
	if e.RequestBody != "" {
		out.WriteString("\n" + fence(e.RequestBody))
	}
	out.WriteString("\n**Received**\n\n")
	out.WriteString(headerLines(e.ResponseHeaders))
	if e.ResponseBody != "" {
		out.WriteString("\n" + fence(e.ResponseBody))
	}
	out.WriteString("\n")
	return out.String()
}

func exchangesMarkdown(exchanges []exchange) string {
	if len(exchanges) == 0 {
		return "No request.\n\n"
	}
	var out strings.Builder
	for index, e := range exchanges {
		out.WriteString(e.markdown(index + 1))
	}
	return out.String()
}

func networkPageMarkdown(status statusReply, exchanges []exchange) string {
	route := routeOfURL(status.URL)
	failed := 0
	for _, e := range exchanges {
		if e.bad() {
			failed++
		}
	}
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("network: " + yamlString("Traffic of "+route) + "\n")
	out.WriteString("kind: page\n")
	out.WriteString("host: " + yamlString(hostSlug(status.URL)) + "\n")
	out.WriteString("page: " + yamlString(status.Title) + "\n")
	out.WriteString("route: " + yamlString(route) + "\n")
	out.WriteString("url: " + yamlString(status.URL) + "\n")
	out.WriteString("requests: " + strconv.Itoa(len(exchanges)) + "\n")
	out.WriteString("failed: " + strconv.Itoa(failed) + "\n")
	out.WriteString("at: " + time.Now().Format(time.RFC3339) + "\n")
	out.WriteString("---\n\n## Sent and received\n\n")
	out.WriteString(exchangesMarkdown(exchanges))
	return out.String()
}

func writeNetworkIndex(dir string) error {
	rows, err := readStore(dir)
	if err != nil {
		return err
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].File < rows[j].File })
	var out strings.Builder
	out.WriteString("# Network\n\n")
	for index, row := range rows {
		head := frontmatter(row.File)
		rel, _ := filepath.Rel(dir, row.File)
		detail := head["requests"] + " requests"
		if head["result"] != "" {
			detail = head["result"] + ", " + detail
		}
		out.WriteString(strconv.Itoa(index+1) + ". [" + head["kind"] + "] " + head["network"] + " `" + head["route"] + "`, " + detail + " ([" + filepath.Base(row.File) + "](" + rel + "))\n")
	}
	return os.WriteFile(filepath.Join(dir, "index.md"), []byte(out.String()), 0o644)
}

type networkRequest struct {
	Since int  `json:"since,omitempty"`
	Clear bool `json:"clear,omitempty"`
	Raw   bool `json:"raw,omitempty"`
}

type networkRow struct {
	Seq          int             `json:"seq"`
	Method       string          `json:"method"`
	Status       string          `json:"status"`
	Ms           int64           `json:"ms"`
	Type         string          `json:"type"`
	URL          string          `json:"url"`
	RequestBody  json.RawMessage `json:"request_body,omitempty"`
	ResponseBody json.RawMessage `json:"response_body,omitempty"`
}

var (
	networkSince   int
	networkMatch   string
	networkFull    bool
	networkGlobal  bool
	networkOut     string
	networkPageOut string
)

var networkCmd = &cobra.Command{
	Use:     "network",
	Short:   "Network insight: every fetch, xhr, form post and document request the session saw, with what was sent and received, and the traffic of a page as markdown in <store>/<host>/network",
	GroupID: groupProject,
}

var networkLogCmd = &cobra.Command{
	Use:         "log",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The requests the open session saw: method, status, time and url, or in full as markdown with --full",
	Example:     "  nimon network log --match /api --full",
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var exchanges []exchange
		if err := call("network", networkRequest{Since: networkSince}, &exchanges); err != nil {
			return err
		}
		var kept []exchange
		for _, e := range exchanges {
			if networkMatch == "" || strings.Contains(e.URL, networkMatch) || strings.EqualFold(e.Method, networkMatch) {
				kept = append(kept, e)
			}
		}
		if networkFull {
			cmd.Print(exchangesMarkdown(kept))
			return nil
		}
		rows := make([]networkRow, 0, len(kept))
		for _, e := range kept {
			rows = append(rows, networkRow{Seq: e.Seq, Method: e.Method, Status: e.outcome(), Ms: e.Millis, Type: e.Type, URL: e.URL})
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var networkClearCmd = &cobra.Command{
	Use:     "clear",
	Short:   "Forget the requests the open session saw",
	Example: "  nimon network clear",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("network", networkRequest{Clear: true})(cmd, args)
	},
}

var networkPageCmd = &cobra.Command{
	Use:     "page [route|url]",
	Short:   "Load a page and write every request it makes, sent and received, to <store>/<host>/network/<route>/page.md",
	Example: "  nimon network page /checkout",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target, err := pageTarget(args)
		if err != nil {
			return err
		}
		if err := call("network", networkRequest{Clear: true}, nil); err != nil {
			return err
		}
		if err := call("go", navigateRequest{Target: target}, nil); err != nil {
			return err
		}
		if err := call("wait", waitRequest{Idle: true, Timeout: "10s"}, nil); err != nil {
			return err
		}
		_ = call("still", paceRequest{}, nil)
		var exchanges []exchange
		if err := call("network", networkRequest{}, &exchanges); err != nil {
			return err
		}
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			return err
		}
		dir := networkPageOut
		if dir == "" {
			stored, err := storePath(networkGlobal, status.URL, "network")
			if err != nil {
				return err
			}
			dir = stored
		}
		pageDir := filepath.Join(dir, routeSlug(routeOfURL(status.URL)))
		if err := os.MkdirAll(pageDir, 0o755); err != nil {
			return err
		}
		file := filepath.Join(pageDir, "page.md")
		if err := os.WriteFile(file, []byte(networkPageMarkdown(status, exchanges)), 0o644); err != nil {
			return err
		}
		if err := writeNetworkIndex(dir); err != nil {
			return err
		}
		failed := 0
		for _, e := range exchanges {
			if e.bad() {
				failed++
			}
		}
		cmd.Println(file + ": " + strconv.Itoa(len(exchanges)) + " requests, " + strconv.Itoa(failed) + " failed")
		return nil
	},
}

var networkListCmd = &cobra.Command{
	Use:     "list [route|url]",
	Short:   "Every network record, page traffic and post, or those of one route",
	Example: "  nimon network list /checkout",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		type row struct {
			Kind     string `json:"kind"`
			Result   string `json:"result"`
			Network  string `json:"network"`
			Requests string `json:"requests"`
			Route    string `json:"route"`
			File     string `json:"file"`
		}
		var rows []row
		for _, dir := range storeKinds("network") {
			found, err := readStore(dir)
			if err != nil {
				return err
			}
			for _, entry := range found {
				head := frontmatter(entry.File)
				if matchRoute(wanted, head["route"], entry.File) {
					rows = append(rows, row{Kind: head["kind"], Result: head["result"], Network: head["network"], Requests: head["requests"], Route: head["route"], File: entry.File})
				}
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].File < rows[j].File })
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var networkShowCmd = &cobra.Command{
	Use:     "show <route|url>",
	Short:   "The network records of one page in full",
	Example: "  nimon network show /checkout",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		text, count, err := bundle(storeKinds("network"), args[0])
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no network records for "+args[0]+"; nimon network page "+args[0]+" writes one", "")
		}
		cmd.Print(text)
		return nil
	},
}

var networkExportCmd = &cobra.Command{
	Use:     "export [route|url]",
	Short:   "Every network record, or those of one route, as one markdown document, to stdout or --out",
	Example: "  nimon network export --out network.md",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wanted := ""
		if len(args) == 1 {
			wanted = args[0]
		}
		text, count, err := bundle(storeKinds("network"), wanted)
		if err != nil {
			return err
		}
		if count == 0 {
			return cli.Refused("no network records", "")
		}
		if networkOut == "" {
			cmd.Print(text)
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(networkOut), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(networkOut, []byte(text), 0o644); err != nil {
			return err
		}
		cmd.Println("wrote " + networkOut + ", " + strconv.Itoa(count) + " records")
		return nil
	},
}

func init() {
	ops["network"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[networkRequest](payload)
		if err != nil {
			return nil, err
		}
		if request.Clear {
			s.mu.Lock()
			s.exchanges = nil
			s.mu.Unlock()
			return map[string]bool{"cleared": true}, nil
		}
		rows := s.exchangesSince(request.Since)
		if request.Raw {
			for index := range rows {
				rows[index].RequestBody, rows[index].ResponseBody = rows[index].rawRequest, rows[index].rawResponse
			}
		}
		return rows, nil
	}
	networkLogCmd.Flags().IntVar(&networkSince, "since", 0, "only the requests after this sequence number")
	networkLogCmd.Flags().StringVar(&networkMatch, "match", "", "only the requests whose url contains this, or whose method is this")
	networkLogCmd.Flags().BoolVar(&networkFull, "full", false, "every request as markdown: headers and bodies sent and received, credentials redacted")
	networkPageCmd.Flags().BoolVar(&networkGlobal, "global", false, "write under ~/"+projectDirName+"/<host> even inside a project")
	networkPageCmd.Flags().StringVar(&networkPageOut, "out", "", "the folder for the page traffic files, default <store>/<host>/network")
	networkExportCmd.Flags().StringVar(&networkOut, "out", "", "write the document here instead of stdout")
	networkCmd.AddCommand(networkLogCmd, networkClearCmd, networkPageCmd, networkListCmd, networkShowCmd, networkExportCmd, networkWaitCmd, networkRouteCmd, networkUnrouteCmd)
	rootCmd.AddCommand(networkCmd)
}

var acting = map[string]bool{"go": true, "click": true, "drag": true, "type": true, "fill": true, "check": true, "press": true, "select": true, "upload": true}

type networkWaitRequest struct {
	URL     string   `json:"url"`
	Method  string   `json:"method,omitempty"`
	Status  int      `json:"status,omitempty"`
	Request bool     `json:"request,omitempty"`
	Body    []string `json:"body,omitempty"`
	Timeout string   `json:"timeout,omitempty"`
}

type bodyPredicate struct {
	Path   string
	Wanted string
}

func bodyJSON(body string) json.RawMessage {
	if body == "" {
		return nil
	}
	if json.Valid([]byte(body)) {
		return json.RawMessage(body)
	}
	quoted, _ := json.Marshal(body)
	return quoted
}

func parsePredicates(wanted []string) ([]bodyPredicate, error) {
	predicates := make([]bodyPredicate, 0, len(wanted))
	for _, text := range wanted {
		path, value, found := strings.Cut(text, "=")
		if !found || path == "" {
			return nil, cli.Rejected("--body looks like data.id=abc, got "+text, "")
		}
		if _, err := matchText("", value, textMatch{normalize: true}); err != nil {
			return nil, err
		}
		predicates = append(predicates, bodyPredicate{Path: path, Wanted: value})
	}
	return predicates, nil
}

func holdsBody(body string, predicates []bodyPredicate) bool {
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.UseNumber()
	var parsed any
	if err := decoder.Decode(&parsed); err != nil {
		return false
	}
	for _, predicate := range predicates {
		found, ok := jsonAt(parsed, predicate.Path)
		if !ok {
			return false
		}
		if held, err := matchText(probeText(found), predicate.Wanted, textMatch{normalize: true}); err != nil || !held {
			return false
		}
	}
	return true
}

func (s *Session) markAction(kind string) {
	if !acting[kind] {
		return
	}
	s.mu.Lock()
	s.actionSeq = s.exchangeSeq
	s.eventMark = s.eventSeq
	s.mu.Unlock()
}

func (s *Session) networkWait(request networkWaitRequest) (networkRow, error) {
	match, err := urlMatcher(request.URL)
	if err != nil {
		return networkRow{}, cli.Rejected("unreadable url pattern "+request.URL+": "+err.Error(), "")
	}
	predicates, err := parsePredicates(request.Body)
	if err != nil {
		return networkRow{}, err
	}
	if request.Request && len(predicates) > 0 {
		return networkRow{}, cli.Rejected("--body reads the response, --request waits for the request alone", "")
	}
	limit, err := patience(request.Timeout)
	if err != nil {
		return networkRow{}, err
	}
	deadline := time.Now().Add(limit)
	judged := map[int]bool{}
	for {
		s.mu.Lock()
		var candidates []exchange
		for _, ex := range s.exchanges {
			if ex.Seq <= s.actionSeq || !match.MatchString(ex.URL) || (request.Method != "" && !strings.EqualFold(ex.Method, request.Method)) {
				continue
			}
			if request.Request || !ex.Pending {
				candidates = append(candidates, *ex)
			}
		}
		s.mu.Unlock()
		var found *exchange
		for index := range candidates {
			if len(predicates) > 0 {
				if judged[candidates[index].Seq] {
					continue
				}
				if !holdsBody(candidates[index].rawResponse, predicates) {
					judged[candidates[index].Seq] = true
					continue
				}
			}
			found = &candidates[index]
			break
		}
		if found != nil {
			row := networkRow{Seq: found.Seq, Method: found.Method, Status: found.outcome(), Ms: found.Millis, Type: found.Type, URL: found.URL, RequestBody: bodyJSON(found.rawRequest), ResponseBody: bodyJSON(found.rawResponse)}
			if request.Status != 0 && found.Status != request.Status {
				return row, &cli.Error{Code: cli.ExitFailure, Message: found.Method + " " + found.URL + " answered " + found.outcome() + ", expected " + strconv.Itoa(request.Status)}
			}
			return row, nil
		}
		if time.Now().After(deadline) {
			message := "no request to " + request.URL + " since the last action"
			if len(predicates) > 0 {
				message += " whose response body holds " + strings.Join(request.Body, " and ")
			}
			return networkRow{}, &cli.Error{Code: cli.ExitFailure, Message: message + " within " + limit.String(), Hint: "Run nimon network log to see what was sent."}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

var (
	networkWaitMethod     string
	networkWaitStatus     int
	networkWaitSent       bool
	networkWaitBody       []string
	routeMethod           string
	routeStatus           int
	routeBody             string
	routeFile             string
	routeType             string
	routeHeaders          []string
	routeAbort            bool
	routeErrorCode        string
	routeContinue         bool
	routeFetch            bool
	routeTimes            int
	routeHAR              string
	routeNotFound         string
	routeOverrideURL      string
	routeOverrideMethod   string
	routeOverrideHeaders  []string
	routeOverridePostData string
)

var networkWaitCmd = &cobra.Command{
	Use:         "wait <url-pattern>",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Wait for a request since the last action to answer, assert its status with --status, pick it by its response with --body, and return what was sent and received",
	Long: `Wait for a fetch, xhr or document request made since the last action, go, click, fill, press and the like, to answer.
The pattern is a substring, a glob with * and ** or a /regular expression/. --request waits only for it to be sent.
--body <path>=<value> keeps waiting past a request whose response body does not hold the value at the dotted path, data.id=7 or data.items.0.name=/^Ann/, repeatable, every one must hold.
The reply carries request_body and response_body as json, whole and unredacted; what is stored on disk stays redacted and cut.`,
	Example: "  nimon run 'click role=button[name=\"Save\"]' 'network wait /api/pages --method POST --status 201'\n  nimon network wait /api/codes --method POST --body data.name=Door --as code",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := networkWaitRequest{URL: args[0], Method: networkWaitMethod, Status: networkWaitStatus, Request: networkWaitSent, Body: networkWaitBody, Timeout: Setting("NIMON_TIMEOUT")}
		return remote("network.wait", request)(cmd, args)
	},
}

var networkRouteCmd = &cobra.Command{
	Use:   "route <url-pattern>",
	Short: "Answer every matching request with a mocked response, continue it with a changed url, method, headers or post data, fetch it and change the real response, replay it from a HAR, or fail it with --abort, until unrouted or the session ends",
	Long: `Answer every request whose url matches with --status, --body or --file, --content-type and --header name=value,
or fail it with --abort and an optional --error-code, or let it go on with --continue and --override-url, --override-method, --override-header name=value and --override-post-data,
or send it on with --fetch and change the real response by --status, --body, --file, --content-type and --header, or answer it from a recorded --har file with --not-found abort or fallback.
--times answers that many requests and then lets the route go. The newest matching route wins. The pattern is a substring, a glob with * and ** or a /regular expression/.`,
	Example: "  nimon network route '**/api/pages' --body '[{\"id\":1,\"title\":\"Ingest\"}]'\n  nimon network route '**/api/metrics*' --status 500\n  nimon network route '**/*.png' --abort\n  nimon network route '**/api/**' --continue --override-header x-tenant=acme\n  nimon network route '**/api/pages' --fetch --header x-seen=1\n  nimon network route '**' --har traffic.har",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		rule := routeRule{URL: args[0], Method: routeMethod, Status: routeStatus, Body: []byte(routeBody), ContentType: routeType, Abort: routeAbort, ErrorCode: routeErrorCode, Continue: routeContinue, Fetch: routeFetch, Times: routeTimes, HAR: routeHAR, NotFound: routeNotFound, Headers: map[string]string{}}
		modes := 0
		for _, on := range []bool{routeAbort, routeContinue, routeFetch, routeHAR != ""} {
			if on {
				modes++
			}
		}
		if modes > 1 {
			return cli.Rejected("--abort, --continue, --fetch and --har are one or the other", "")
		}
		if routeNotFound != "" && routeNotFound != "abort" && routeNotFound != "fallback" {
			return cli.Rejected("--not-found is abort or fallback", "")
		}
		if routeFile != "" {
			raw, err := os.ReadFile(routeFile)
			if err != nil {
				return cli.Rejected("cannot read "+routeFile+": "+err.Error(), "")
			}
			rule.Body = raw
		}
		if routeHAR != "" {
			rule.HAR = routeHAR
			if !filepath.IsAbs(rule.HAR) {
				rule.HAR = filepath.Join(workDir(), rule.HAR)
			}
		}
		if rule.ContentType == "" && !rule.Fetch && !rule.Continue && rule.HAR == "" {
			rule.ContentType = "text/plain"
			if json.Valid(rule.Body) && strings.TrimSpace(string(rule.Body)) != "" {
				rule.ContentType = "application/json"
			}
		}
		for _, header := range routeHeaders {
			name, value, found := strings.Cut(header, "=")
			if !found {
				return cli.Rejected("a header looks like name=value, got "+header, "")
			}
			rule.Headers[name] = value
		}
		if routeOverrideURL != "" || routeOverrideMethod != "" || len(routeOverrideHeaders) > 0 || cmd.Flags().Changed("override-post-data") {
			rule.Override = &requestOverrides{URL: routeOverrideURL, Method: strings.ToUpper(routeOverrideMethod)}
			if len(routeOverrideHeaders) > 0 {
				rule.Override.Headers = map[string]string{}
			}
			for _, header := range routeOverrideHeaders {
				name, value, found := strings.Cut(header, "=")
				if !found {
					return cli.Rejected("an override header looks like name=value, got "+header, "")
				}
				rule.Override.Headers[name] = value
			}
			if cmd.Flags().Changed("override-post-data") {
				rule.Override.PostData = &routeOverridePostData
			}
		}
		if rule.Override != nil && !rule.Continue && !rule.Fetch {
			return cli.Rejected("--override-url, --override-method, --override-header and --override-post-data go with --continue or --fetch", "")
		}
		return remote("network.route", rule)(cmd, args)
	},
}

var networkUnrouteCmd = &cobra.Command{
	Use:     "unroute [url-pattern]",
	Short:   "Remove the route with this pattern, or every route, and let requests through again",
	Example: "  nimon network unroute '**/api/pages'",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		pattern := ""
		if len(args) == 1 {
			pattern = args[0]
		}
		return remote("network.unroute", routeRule{URL: pattern})(cmd, args)
	},
}

func init() {
	ops["network.wait"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[networkWaitRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.networkWait(request)
	}
	ops["network.route"] = func(s *Session, payload json.RawMessage) (any, error) {
		rule, err := decode[routeRule](payload)
		if err != nil {
			return nil, err
		}
		return s.route(rule)
	}
	ops["network.unroute"] = func(s *Session, payload json.RawMessage) (any, error) {
		rule, err := decode[routeRule](payload)
		if err != nil {
			return nil, err
		}
		return s.unroute(rule.URL, rule.Handler)
	}
	networkWaitCmd.Flags().StringVar(&networkWaitMethod, "method", "", "only a request with this method")
	networkWaitCmd.Flags().IntVar(&networkWaitStatus, "status", 0, "fail unless the response has this status")
	networkWaitCmd.Flags().BoolVar(&networkWaitSent, "request", false, "wait for the request to be sent, not answered")
	networkWaitCmd.Flags().StringArrayVar(&networkWaitBody, "body", nil, "only a response whose json body holds <path>=<value>, a dotted path, /regex/ for the value, repeatable")
	networkRouteCmd.Flags().StringVar(&routeMethod, "method", "", "only requests with this method")
	networkRouteCmd.Flags().IntVar(&routeStatus, "status", 0, "the status of the mocked response, 200 unless --fetch keeps the real one")
	networkRouteCmd.Flags().StringVar(&routeBody, "body", "", "the body of the mocked response")
	networkRouteCmd.Flags().StringVar(&routeFile, "file", "", "read the body from this file")
	networkRouteCmd.Flags().StringVar(&routeType, "content-type", "", "the content type, application/json when the body is json, else text/plain")
	networkRouteCmd.Flags().StringArrayVar(&routeHeaders, "header", nil, "a response header as name=value, repeatable")
	networkRouteCmd.Flags().BoolVar(&routeAbort, "abort", false, "fail the request instead of answering it")
	networkRouteCmd.Flags().StringVar(&routeErrorCode, "error-code", "", "with --abort the reason the request fails with: failed, aborted, timedout, accessdenied, connectionrefused, connectionreset, internetdisconnected, namenotresolved and the other codes of Playwright")
	networkRouteCmd.Flags().BoolVar(&routeContinue, "continue", false, "let the request go on to the network, with the --override flags applied")
	networkRouteCmd.Flags().BoolVar(&routeFetch, "fetch", false, "send the request on from here and answer with the real response, changed by --status, --body, --file, --content-type and --header")
	networkRouteCmd.Flags().IntVar(&routeTimes, "times", 0, "answer this many requests, then drop the route; 0 answers every one")
	networkRouteCmd.Flags().StringVar(&routeHAR, "har", "", "answer from this HAR file, recorded by nimon network har record or by Playwright")
	networkRouteCmd.Flags().StringVar(&routeNotFound, "not-found", "", "with --har what a request the file lacks does: abort, the default, or fallback to the next route")
	networkRouteCmd.Flags().StringVar(&routeOverrideURL, "override-url", "", "with --continue or --fetch the url to send the request to, on the same protocol")
	networkRouteCmd.Flags().StringVar(&routeOverrideMethod, "override-method", "", "with --continue or --fetch the method to send")
	networkRouteCmd.Flags().StringArrayVar(&routeOverrideHeaders, "override-header", nil, "with --continue or --fetch a request header as name=value, repeatable; the headers sent are these alone")
	networkRouteCmd.Flags().StringVar(&routeOverridePostData, "override-post-data", "", "with --continue or --fetch the body to send")
}

type requestOverrides struct {
	URL      string            `json:"url,omitempty"`
	Method   string            `json:"method,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	PostData *string           `json:"postData,omitempty"`
}

type routeRule struct {
	URL         string            `json:"url"`
	Method      string            `json:"method,omitempty"`
	Status      int               `json:"status,omitempty"`
	Body        []byte            `json:"body,omitempty"`
	ContentType string            `json:"content_type,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Abort       bool              `json:"abort,omitempty"`
	ErrorCode   string            `json:"error_code,omitempty"`
	Continue    bool              `json:"continue,omitempty"`
	Override    *requestOverrides `json:"override,omitempty"`
	Fetch       bool              `json:"fetch,omitempty"`
	Handler     string            `json:"handler,omitempty"`
	Times       int               `json:"times,omitempty"`
	HAR         string            `json:"har,omitempty"`
	NotFound    string            `json:"not_found,omitempty"`
	Hits        int               `json:"hits"`
}

type pausedRequest struct {
	ID        string
	URL       string
	Method    string
	Type      string
	Headers   map[string]string
	PostData  string
	Next      int
	Overrides requestOverrides
}

type routeFulfill struct {
	ID          string            `json:"id"`
	Status      int               `json:"status,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        []byte            `json:"body,omitempty"`
	ContentType string            `json:"contentType,omitempty"`
	Fetched     string            `json:"response,omitempty"`
}

type routeAnswer struct {
	ID        string            `json:"id"`
	Overrides requestOverrides  `json:"overrides"`
	ErrorCode string            `json:"errorCode,omitempty"`
	Fetch     routeFetchOptions `json:"fetch"`
}

type routeFetchOptions struct {
	MaxRedirects *int   `json:"maxRedirects,omitempty"`
	Timeout      string `json:"timeout,omitempty"`
}

type fetchedResponse struct {
	URL        string
	Status     int
	StatusText string
	Headers    map[string]string
	Body       []byte
}

type fetchedReply struct {
	ID         string            `json:"id"`
	URL        string            `json:"url"`
	Status     int               `json:"status"`
	StatusText string            `json:"statusText"`
	Headers    map[string]string `json:"headers"`
	Body       []byte            `json:"body"`
}

var abortReasons = map[string]network.ErrorReason{
	"aborted":              network.ErrorReasonAborted,
	"accessdenied":         network.ErrorReasonAccessDenied,
	"addressunreachable":   network.ErrorReasonAddressUnreachable,
	"blockedbyclient":      network.ErrorReasonBlockedByClient,
	"blockedbyresponse":    network.ErrorReasonBlockedByResponse,
	"connectionaborted":    network.ErrorReasonConnectionAborted,
	"connectionclosed":     network.ErrorReasonConnectionClosed,
	"connectionfailed":     network.ErrorReasonConnectionFailed,
	"connectionrefused":    network.ErrorReasonConnectionRefused,
	"connectionreset":      network.ErrorReasonConnectionReset,
	"internetdisconnected": network.ErrorReasonInternetDisconnected,
	"namenotresolved":      network.ErrorReasonNameNotResolved,
	"timedout":             network.ErrorReasonTimedOut,
	"failed":               network.ErrorReasonFailed,
}

func abortReason(code string) (network.ErrorReason, error) {
	if code == "" {
		return network.ErrorReasonFailed, nil
	}
	reason, found := abortReasons[strings.ToLower(code)]
	if !found {
		return "", cli.Rejected("Unknown error code: "+code, "")
	}
	return reason, nil
}

func headerEntries(headers map[string]string) []*fetch.HeaderEntry {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	entries := make([]*fetch.HeaderEntry, 0, len(names))
	for _, name := range names {
		for _, value := range strings.Split(headers[name], "\n") {
			entries = append(entries, &fetch.HeaderEntry{Name: name, Value: value})
		}
	}
	return entries
}

func plainHeaders(headers network.Headers) map[string]string {
	out := make(map[string]string, len(headers))
	for name, value := range headers {
		out[name] = fmt.Sprint(value)
	}
	return out
}

func (o requestOverrides) over(next *requestOverrides) requestOverrides {
	if next == nil {
		return o
	}
	if next.URL != "" {
		o.URL = next.URL
	}
	if next.Method != "" {
		o.Method = next.Method
	}
	if next.Headers != nil {
		o.Headers = next.Headers
	}
	if next.PostData != nil {
		o.PostData = next.PostData
	}
	return o
}

func (r pausedRequest) url() string {
	if r.Overrides.URL != "" {
		return r.Overrides.URL
	}
	return r.URL
}

func (r pausedRequest) method() string {
	if r.Overrides.Method != "" {
		return r.Overrides.Method
	}
	return r.Method
}

func (r pausedRequest) headers() map[string]string {
	if r.Overrides.Headers != nil {
		return r.Overrides.Headers
	}
	return r.Headers
}

func (r pausedRequest) postData() string {
	if r.Overrides.PostData != nil {
		return *r.Overrides.PostData
	}
	return r.PostData
}

func (r pausedRequest) header(name string) string {
	for key, value := range r.headers() {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}

func urlMatcher(pattern string) (*regexp.Regexp, error) {
	if len(pattern) > 1 && strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") {
		return regexp.Compile(pattern[1 : len(pattern)-1])
	}
	if !strings.ContainsAny(pattern, "*?") {
		return regexp.Compile(regexp.QuoteMeta(pattern))
	}
	quoted := regexp.QuoteMeta(pattern)
	quoted = strings.ReplaceAll(quoted, `\*\*`, ".*")
	quoted = strings.ReplaceAll(quoted, `\*`, "[^/]*")
	quoted = strings.ReplaceAll(quoted, `\?`, ".")
	return regexp.Compile("^" + quoted + "$")
}
func (s *Session) route(rule routeRule) ([]routeRule, error) {
	if _, err := urlMatcher(rule.URL); err != nil {
		return nil, cli.Rejected("unreadable url pattern "+rule.URL+": "+err.Error(), "")
	}
	if _, err := abortReason(rule.ErrorCode); err != nil {
		return nil, err
	}
	if rule.HAR != "" {
		if err := s.loadHAR(rule.HAR); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	s.routes = append(s.routes, rule)
	rules := append([]routeRule{}, s.routes...)
	s.mu.Unlock()
	return rules, s.syncFetch()
}

func (s *Session) unroute(pattern string, handler string) ([]routeRule, error) {
	s.mu.Lock()
	var kept []routeRule
	for _, rule := range s.routes {
		if (pattern != "" && rule.URL != pattern) || (handler != "" && rule.Handler != handler) {
			kept = append(kept, rule)
		}
	}
	s.routes = kept
	rules := append([]routeRule{}, kept...)
	s.mu.Unlock()
	return rules, s.syncFetch()
}

func (s *Session) onPaused(event *fetch.EventRequestPaused) {
	request := pausedRequest{ID: string(event.RequestID), URL: event.Request.URL, Method: event.Request.Method, Type: string(event.ResourceType), Headers: plainHeaders(event.Request.Headers)}
	if len(event.Request.PostDataEntries) > 0 {
		request.PostData = postEntries(event.Request.PostDataEntries)
	}
	s.mu.Lock()
	if s.paused == nil {
		s.paused = map[string]pausedRequest{}
	}
	request.Next = len(s.routes)
	s.paused[request.ID] = request
	s.mu.Unlock()
	s.dispatchPaused(request.ID)
}

func (s *Session) finishPaused(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.paused, id)
	for key := range s.fetched {
		if strings.HasPrefix(key, id+"#") {
			delete(s.fetched, key)
		}
	}
}

func (s *Session) dispatchPaused(id string) {
	s.mu.Lock()
	request, found := s.paused[id]
	if !found {
		s.mu.Unlock()
		return
	}
	var rule *routeRule
	for index := request.Next - 1; index >= 0; index-- {
		candidate := &s.routes[index]
		match, err := urlMatcher(candidate.URL)
		if err != nil || !match.MatchString(request.url()) || (candidate.Method != "" && !strings.EqualFold(candidate.Method, request.method())) {
			continue
		}
		if candidate.Times > 0 && candidate.Hits >= candidate.Times {
			continue
		}
		candidate.Hits++
		copied := *candidate
		rule = &copied
		request.Next = index
		s.paused[id] = request
		break
	}
	s.mu.Unlock()
	if rule == nil {
		s.finishPaused(id)
		s.driver.continueRequest(fetch.RequestID(id), request.Overrides)
		return
	}
	if err := s.answerRoute(request, *rule); err != nil {
		s.finishPaused(id)
		s.driver.failRequest(fetch.RequestID(id), network.ErrorReasonFailed)
	}
}

func (s *Session) answerRoute(request pausedRequest, rule routeRule) error {
	switch {
	case rule.Handler != "":
		channel := s.channelOrNil()
		if channel == nil || !channel.push(channelMessage{GUID: pageGUID, Method: "route", Params: routeEvent(request, rule.Handler)}) {
			s.finishPaused(request.ID)
			s.driver.continueRequest(fetch.RequestID(request.ID), request.Overrides)
		}
		return nil
	case rule.HAR != "":
		return s.replayHAR(request, rule)
	case rule.Abort:
		reason, err := abortReason(rule.ErrorCode)
		if err != nil {
			return err
		}
		s.finishPaused(request.ID)
		s.driver.failRequest(fetch.RequestID(request.ID), reason)
	case rule.Continue:
		merged := request.Overrides.over(rule.Override)
		s.finishPaused(request.ID)
		s.driver.continueRequest(fetch.RequestID(request.ID), merged)
	case rule.Fetch:
		fetched, err := s.fetchRoute(request, requestOverrides{}.over(rule.Override), routeFetchOptions{})
		if err != nil {
			return err
		}
		return s.fulfillRoute(request, routeFulfill{ID: request.ID, Status: rule.Status, Headers: rule.Headers, Body: rule.Body, ContentType: rule.ContentType, Fetched: fetched.ID})
	default:
		status := rule.Status
		if status == 0 {
			status = http.StatusOK
		}
		return s.fulfillRoute(request, routeFulfill{ID: request.ID, Status: status, Headers: rule.Headers, Body: rule.Body, ContentType: rule.ContentType})
	}
	return nil
}

func (s *Session) channelOrNil() *channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.channel
}

type routeEventParams struct {
	Handler      string            `json:"handler"`
	ID           string            `json:"id"`
	URL          string            `json:"url"`
	Method       string            `json:"method"`
	Headers      map[string]string `json:"headers"`
	PostData     string            `json:"postData,omitempty"`
	ResourceType string            `json:"resourceType"`
}

func routeEvent(request pausedRequest, handler string) json.RawMessage {
	raw, _ := json.Marshal(routeEventParams{Handler: handler, ID: request.ID, URL: request.url(), Method: request.method(), Headers: request.headers(), PostData: request.postData(), ResourceType: strings.ToLower(request.Type)})
	return raw
}

func (s *Session) pausedOf(id string) (pausedRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	request, found := s.paused[id]
	if !found {
		return request, cli.Refused("Route is already handled!", "")
	}
	return request, nil
}

func (s *Session) routeContinue(answer routeAnswer, fallback bool) error {
	request, err := s.pausedOf(answer.ID)
	if err != nil {
		return err
	}
	if answer.Overrides.URL != "" {
		next, nextErr := url.Parse(answer.Overrides.URL)
		current, currentErr := url.Parse(request.url())
		if nextErr != nil || currentErr != nil || next.Scheme != current.Scheme {
			return cli.Rejected("New URL must have same protocol as overridden URL", "")
		}
	}
	merged := request.Overrides.over(&answer.Overrides)
	if fallback {
		request.Overrides = merged
		s.mu.Lock()
		s.paused[answer.ID] = request
		s.mu.Unlock()
		s.dispatchPaused(answer.ID)
		return nil
	}
	s.finishPaused(answer.ID)
	s.driver.continueRequest(fetch.RequestID(answer.ID), merged)
	return nil
}

func (s *Session) routeAbort(answer routeAnswer) error {
	if _, err := s.pausedOf(answer.ID); err != nil {
		return err
	}
	reason, err := abortReason(answer.ErrorCode)
	if err != nil {
		return err
	}
	s.finishPaused(answer.ID)
	s.driver.failRequest(fetch.RequestID(answer.ID), reason)
	return nil
}

func setHeader(headers map[string]string, name string, value string) {
	for key := range headers {
		if strings.EqualFold(key, name) {
			delete(headers, key)
		}
	}
	headers[name] = value
}

func (s *Session) fulfillRoute(request pausedRequest, answer routeFulfill) error {
	status, body, headers := answer.Status, answer.Body, map[string]string{}
	source := answer.Headers
	if answer.Fetched != "" {
		s.mu.Lock()
		fetched, found := s.fetched[answer.Fetched]
		s.mu.Unlock()
		if !found {
			return cli.Refused("Fetch response has been disposed", "")
		}
		if len(body) == 0 {
			body = fetched.Body
		}
		if status == 0 {
			status = fetched.Status
		}
		if source == nil {
			source = fetched.Headers
		}
	}
	if status == 0 {
		status = http.StatusOK
	}
	for name, value := range source {
		headers[name] = value
	}
	if answer.ContentType != "" {
		setHeader(headers, "content-type", answer.ContentType)
	}
	setHeader(headers, "content-length", strconv.Itoa(len(body)))
	if origin := strings.TrimSpace(request.header("origin")); origin != "" {
		if target, err := url.Parse(request.url()); err == nil && strings.HasPrefix(target.Scheme, "http") && originOf(request.url()) != origin {
			present := false
			for name := range headers {
				present = present || name == "access-control-allow-origin"
			}
			if !present {
				headers["access-control-allow-origin"] = origin
				headers["access-control-allow-credentials"] = "true"
				headers["vary"] = "Origin"
			}
		}
	}
	s.finishPaused(request.ID)
	s.driver.fulfillRequest(fetch.RequestID(request.ID), status, headerEntries(headers), body)
	return nil
}

func (s *Session) routeFulfill(answer routeFulfill) error {
	request, err := s.pausedOf(answer.ID)
	if err != nil {
		return err
	}
	return s.fulfillRoute(request, answer)
}

func (s *Session) fetchRoute(request pausedRequest, overrides requestOverrides, options routeFetchOptions) (fetchedReply, error) {
	merged := request.Overrides.over(&overrides)
	request.Overrides = merged
	target, err := url.Parse(request.url())
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return fetchedReply{}, cli.Rejected("a fetch needs a full http or https url, got "+request.url(), "")
	}
	limit, err := patience(options.Timeout)
	if err != nil {
		return fetchedReply{}, err
	}
	redirects := redirectCeiling
	if options.MaxRedirects != nil {
		redirects = *options.MaxRedirects
	}
	headers := http.Header{}
	for name, value := range request.headers() {
		if strings.HasPrefix(name, ":") || strings.EqualFold(name, "content-length") || strings.EqualFold(name, "host") {
			continue
		}
		headers.Set(name, value)
	}
	var body []byte
	if data := request.postData(); data != "" {
		body = []byte(data)
	}
	done, err := s.transfer(request.method(), target, headers, body, limit, redirects)
	if err != nil {
		return fetchedReply{}, err
	}
	s.mu.Lock()
	if s.fetched == nil {
		s.fetched = map[string]fetchedResponse{}
	}
	s.fetchSeq++
	key := request.ID + "#" + strconv.Itoa(s.fetchSeq)
	flat := flattenHeaders(done.Header)
	s.fetched[key] = fetchedResponse{URL: done.URL.String(), Status: done.Status, StatusText: done.StatusText, Headers: flat, Body: done.Body}
	s.mu.Unlock()
	return fetchedReply{ID: key, URL: done.URL.String(), Status: done.Status, StatusText: done.StatusText, Headers: flat, Body: done.Body}, nil
}

func flattenHeaders(header http.Header) map[string]string {
	out := make(map[string]string, len(header))
	for name, values := range header {
		lower := strings.ToLower(name)
		if lower == "set-cookie" {
			out[lower] = strings.Join(values, "\n")
			continue
		}
		out[lower] = strings.Join(values, ", ")
	}
	return out
}

func (s *Session) routeFetch(answer routeAnswer) (fetchedReply, error) {
	request, err := s.pausedOf(answer.ID)
	if err != nil {
		return fetchedReply{}, err
	}
	return s.fetchRoute(request, answer.Overrides, answer.Fetch)
}

func init() {
	ops["route.continue"] = func(s *Session, payload json.RawMessage) (any, error) {
		answer, err := decode[routeAnswer](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"continued": true}, s.routeContinue(answer, false)
	}
	ops["route.fallback"] = func(s *Session, payload json.RawMessage) (any, error) {
		answer, err := decode[routeAnswer](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"fallback": true}, s.routeContinue(answer, true)
	}
	ops["route.abort"] = func(s *Session, payload json.RawMessage) (any, error) {
		answer, err := decode[routeAnswer](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"aborted": true}, s.routeAbort(answer)
	}
	ops["route.fulfill"] = func(s *Session, payload json.RawMessage) (any, error) {
		answer, err := decode[routeFulfill](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"fulfilled": true}, s.routeFulfill(answer)
	}
	ops["route.fetch"] = func(s *Session, payload json.RawMessage) (any, error) {
		answer, err := decode[routeAnswer](payload)
		if err != nil {
			return nil, err
		}
		return s.routeFetch(answer)
	}
}
