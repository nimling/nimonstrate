package nimonstrate

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const (
	harVersion  = "1.2"
	harProtocol = "HTTP/1.1"
)

var harRedirects = map[int]bool{301: true, 302: true, 303: true, 307: true, 308: true}

type harHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type harCookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Path     string `json:"path,omitempty"`
	Domain   string `json:"domain,omitempty"`
	Expires  string `json:"expires,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	SameSite string `json:"sameSite,omitempty"`
}

type harContent struct {
	Size     int    `json:"size"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text,omitempty"`
	Encoding string `json:"encoding,omitempty"`
	File     string `json:"_file,omitempty"`
}

type harPostData struct {
	MimeType string      `json:"mimeType"`
	Text     string      `json:"text"`
	Params   []harHeader `json:"params"`
	File     string      `json:"_file,omitempty"`
}

type harRequestPart struct {
	Method      string       `json:"method"`
	URL         string       `json:"url"`
	HTTPVersion string       `json:"httpVersion"`
	Cookies     []harCookie  `json:"cookies"`
	Headers     []harHeader  `json:"headers"`
	QueryString []harHeader  `json:"queryString"`
	PostData    *harPostData `json:"postData,omitempty"`
	HeadersSize int          `json:"headersSize"`
	BodySize    int          `json:"bodySize"`
}

type harResponsePart struct {
	Status       int         `json:"status"`
	StatusText   string      `json:"statusText"`
	HTTPVersion  string      `json:"httpVersion"`
	Cookies      []harCookie `json:"cookies"`
	Headers      []harHeader `json:"headers"`
	Content      harContent  `json:"content"`
	HeadersSize  int         `json:"headersSize"`
	BodySize     int         `json:"bodySize"`
	RedirectURL  string      `json:"redirectURL"`
	TransferSize int         `json:"_transferSize"`
	FailureText  string      `json:"_failureText,omitempty"`
}

type harTimings struct {
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
}

type harEntry struct {
	StartedDateTime string          `json:"startedDateTime"`
	Time            float64         `json:"time"`
	Request         harRequestPart  `json:"request"`
	Response        harResponsePart `json:"response"`
	Cache           struct{}        `json:"cache"`
	Timings         harTimings      `json:"timings"`
	ResourceType    string          `json:"_resourceType,omitempty"`
	started         time.Time
}

type harCreator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type harLog struct {
	Version string     `json:"version"`
	Creator harCreator `json:"creator"`
	Entries []harEntry `json:"entries"`
}

type harDocument struct {
	Log harLog `json:"log"`
}

type harFile struct {
	document harDocument
	read     func(name string) ([]byte, error)
}

type harRecorder struct {
	path    string
	content string
	minimal bool
	filter  *regexp.Regexp
	mu      sync.Mutex
	entries []*harEntry
	live    map[network.RequestID]*harEntry
	blobs   map[string][]byte
	waiting sync.WaitGroup
}

type harRequest struct {
	Path    string `json:"path,omitempty"`
	Content string `json:"content,omitempty"`
	Mode    string `json:"mode,omitempty"`
	URL     string `json:"url,omitempty"`
}

type harReply struct {
	Path    string `json:"path"`
	Entries int    `json:"entries"`
}

type harLookup struct {
	action   string
	status   int
	headers  []harHeader
	body     []byte
	redirect string
	message  string
}

func harHeaders(headers map[string]string) []harHeader {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	list := make([]harHeader, 0, len(names))
	for _, name := range names {
		for _, value := range strings.Split(headers[name], "\n") {
			list = append(list, harHeader{Name: name, Value: value})
		}
	}
	return list
}

func harRequestCookies(headers []harHeader) []harCookie {
	cookies := []harCookie{}
	for _, header := range headers {
		if !strings.EqualFold(header.Name, "cookie") {
			continue
		}
		for _, pair := range strings.Split(header.Value, ";") {
			name, value, _ := strings.Cut(strings.TrimSpace(pair), "=")
			cookies = append(cookies, harCookie{Name: name, Value: value})
		}
	}
	return cookies
}

func harResponseCookies(headers []harHeader) []harCookie {
	cookies := []harCookie{}
	for _, header := range headers {
		if !strings.EqualFold(header.Name, "set-cookie") {
			continue
		}
		parsed, err := http.ParseSetCookie(header.Value)
		if err != nil {
			continue
		}
		cookie := harCookie{Name: parsed.Name, Value: parsed.Value, Path: parsed.Path, Domain: parsed.Domain, HTTPOnly: parsed.HttpOnly, Secure: parsed.Secure}
		if !parsed.Expires.IsZero() {
			cookie.Expires = parsed.Expires.UTC().Format(time.RFC3339Nano)
		}
		switch parsed.SameSite {
		case http.SameSiteStrictMode:
			cookie.SameSite = "Strict"
		case http.SameSiteLaxMode:
			cookie.SameSite = "Lax"
		case http.SameSiteNoneMode:
			cookie.SameSite = "None"
		}
		cookies = append(cookies, cookie)
	}
	return cookies
}

func (r *harRecorder) store(buffer []byte, mimeType string) string {
	sum := sha1.Sum(buffer)
	extension := ".dat"
	if known, err := mime.ExtensionsByType(strings.SplitN(mimeType, ";", 2)[0]); err == nil && len(known) > 0 {
		extension = known[0]
	}
	name := hex.EncodeToString(sum[:]) + extension
	r.blobs[name] = buffer
	return name
}

func (r *harRecorder) postData(raw string, contentType string) *harPostData {
	if raw == "" {
		return nil
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	data := &harPostData{MimeType: contentType, Params: []harHeader{}}
	if r.content == "embed" && contentType != "application/octet-stream" {
		data.Text = raw
	}
	if r.content == "attach" {
		data.File = r.store([]byte(raw), contentType)
	}
	if contentType == "application/x-www-form-urlencoded" {
		if values, err := url.ParseQuery(raw); err == nil {
			names := make([]string, 0, len(values))
			for name := range values {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				for _, value := range values[name] {
					data.Params = append(data.Params, harHeader{Name: name, Value: value})
				}
			}
		}
	}
	return data
}

func (r *harRecorder) fillResponse(entry *harEntry, status int, text string, headers network.Headers, mimeType string, address string) {
	entry.Response.Status, entry.Response.StatusText = status, text
	entry.Response.Headers = harHeaders(plainHeaders(headers))
	if !r.minimal {
		entry.Response.Cookies = harResponseCookies(entry.Response.Headers)
	}
	entry.Response.Content.MimeType = mimeType
	for _, header := range entry.Response.Headers {
		if strings.EqualFold(header.Name, "location") && harRedirects[status] {
			if base, err := url.Parse(address); err == nil {
				if target, err := base.Parse(header.Value); err == nil {
					entry.Response.RedirectURL = target.String()
				}
			}
		}
	}
}

func (s *Session) harRequest(event *network.EventRequestWillBeSent) {
	s.mu.Lock()
	recorder := s.har
	s.mu.Unlock()
	if recorder == nil || event.Request == nil {
		return
	}
	if recorder.filter != nil && !recorder.filter.MatchString(event.Request.URL) {
		return
	}
	parsed, err := url.Parse(event.Request.URL)
	if err != nil || parsed.Scheme == "data" || parsed.Scheme == "blob" {
		return
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if event.RedirectResponse != nil {
		if previous := recorder.live[event.RequestID]; previous != nil {
			recorder.fillResponse(previous, int(event.RedirectResponse.Status), event.RedirectResponse.StatusText, event.RedirectResponse.Headers, event.RedirectResponse.MimeType, previous.Request.URL)
			previous.Response.RedirectURL = event.Request.URL
			previous.Time = float64(time.Since(previous.started).Milliseconds())
		}
	}
	headers := harHeaders(plainHeaders(event.Request.Headers))
	started := time.Now()
	if event.WallTime != 0 {
		started = epochTime(event.WallTime)
	}
	entry := &harEntry{
		StartedDateTime: started.UTC().Format(time.RFC3339Nano),
		Time:            -1,
		Request:         harRequestPart{Method: event.Request.Method, URL: event.Request.URL, HTTPVersion: harProtocol, Cookies: []harCookie{}, Headers: headers, QueryString: []harHeader{}, HeadersSize: -1, BodySize: -1},
		Response:        harResponsePart{Status: -1, HTTPVersion: harProtocol, Cookies: []harCookie{}, Headers: []harHeader{}, Content: harContent{Size: -1, MimeType: "x-unknown"}, HeadersSize: -1, BodySize: -1, TransferSize: -1},
		Timings:         harTimings{Send: -1, Wait: -1, Receive: -1},
		ResourceType:    strings.ToLower(string(event.Type)),
		started:         time.Now(),
	}
	for name, values := range parsed.Query() {
		for _, value := range values {
			entry.Request.QueryString = append(entry.Request.QueryString, harHeader{Name: name, Value: value})
		}
	}
	sort.Slice(entry.Request.QueryString, func(i int, j int) bool { return entry.Request.QueryString[i].Name < entry.Request.QueryString[j].Name })
	if !recorder.minimal {
		entry.Request.Cookies = harRequestCookies(headers)
	}
	entry.Request.PostData = recorder.postData(postEntries(event.Request.PostDataEntries), headerValue(event.Request.Headers, "content-type"))
	recorder.live[event.RequestID] = entry
	recorder.entries = append(recorder.entries, entry)
}

func (s *Session) harResponse(event *network.EventResponseReceived) {
	s.mu.Lock()
	recorder := s.har
	s.mu.Unlock()
	if recorder == nil || event.Response == nil {
		return
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if entry := recorder.live[event.RequestID]; entry != nil {
		recorder.fillResponse(entry, int(event.Response.Status), event.Response.StatusText, event.Response.Headers, event.Response.MimeType, entry.Request.URL)
		if !recorder.minimal {
			entry.Response.TransferSize = int(event.Response.EncodedDataLength)
		}
	}
}

func (s *Session) harFinished(event *network.EventLoadingFinished) {
	s.mu.Lock()
	recorder := s.har
	s.mu.Unlock()
	if recorder == nil {
		return
	}
	recorder.mu.Lock()
	entry := recorder.live[event.RequestID]
	recorder.mu.Unlock()
	if entry == nil {
		return
	}
	recorder.waiting.Add(1)
	go func() {
		defer recorder.waiting.Done()
		body, err := s.driver.responseBody(event.RequestID)
		var posted string
		if entry.Request.PostData == nil {
			posted, _ = s.driver.requestBody(event.RequestID)
		}
		recorder.mu.Lock()
		defer recorder.mu.Unlock()
		entry.Time = float64(time.Since(entry.started).Milliseconds())
		if posted != "" {
			entry.Request.PostData = recorder.postData(posted, headerOf(entry.Request.Headers, "content-type"))
		}
		if err != nil || recorder.content == "omit" {
			return
		}
		entry.Response.Content.Size = len(body)
		if !recorder.minimal {
			entry.Response.BodySize = len(body)
		}
		switch recorder.content {
		case "embed":
			if utf8.ValidString(body) && textualMime.MatchString(entry.Response.Content.MimeType) {
				entry.Response.Content.Text = body
			} else {
				entry.Response.Content.Text = base64.StdEncoding.EncodeToString([]byte(body))
				entry.Response.Content.Encoding = "base64"
			}
		case "attach":
			entry.Response.Content.File = recorder.store([]byte(body), entry.Response.Content.MimeType)
		}
	}()
}

func (s *Session) harFailed(event *network.EventLoadingFailed) {
	s.mu.Lock()
	recorder := s.har
	s.mu.Unlock()
	if recorder == nil {
		return
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if entry := recorder.live[event.RequestID]; entry != nil {
		entry.Response.FailureText = event.ErrorText
		entry.Time = float64(time.Since(entry.started).Milliseconds())
	}
}

func headerOf(headers []harHeader, name string) string {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return header.Value
		}
	}
	return ""
}

func (s *Session) harRecord(request harRequest) (harReply, error) {
	if request.Path == "" {
		return harReply{}, cli.Rejected("a HAR recording needs a file", "")
	}
	content := request.Content
	archive := strings.HasSuffix(strings.ToLower(request.Path), ".zip")
	if content == "" {
		content = "embed"
		if archive {
			content = "attach"
		}
	}
	if content != "embed" && content != "attach" && content != "omit" {
		return harReply{}, cli.Rejected("--content is embed, attach or omit", "")
	}
	if request.Mode != "" && request.Mode != "full" && request.Mode != "minimal" {
		return harReply{}, cli.Rejected("--mode is full or minimal", "")
	}
	recorder := &harRecorder{path: request.Path, content: content, minimal: request.Mode == "minimal", live: map[network.RequestID]*harEntry{}, blobs: map[string][]byte{}}
	if request.URL != "" {
		match, err := urlMatcher(request.URL)
		if err != nil {
			return harReply{}, cli.Rejected("unreadable url pattern "+request.URL+": "+err.Error(), "")
		}
		recorder.filter = match
	}
	s.mu.Lock()
	running := s.har != nil
	if !running {
		s.har = recorder
	}
	s.mu.Unlock()
	if running {
		return harReply{}, cli.Refused("a HAR is already being recorded", "nimon network har stop writes it")
	}
	return harReply{Path: request.Path}, nil
}

func (s *Session) harStop() (harReply, error) {
	s.mu.Lock()
	recorder := s.har
	s.har = nil
	s.mu.Unlock()
	if recorder == nil {
		return harReply{}, cli.Refused("no HAR is being recorded", "")
	}
	recorder.waiting.Wait()
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	document := harDocument{Log: harLog{Version: harVersion, Creator: harCreator{Name: "nimonstrate", Version: build}, Entries: make([]harEntry, 0, len(recorder.entries))}}
	for _, entry := range recorder.entries {
		document.Log.Entries = append(document.Log.Entries, *entry)
	}
	raw, err := json.Marshal(document)
	if err != nil {
		return harReply{}, err
	}
	if err := os.MkdirAll(filepath.Dir(recorder.path), 0o755); err != nil {
		return harReply{}, err
	}
	if strings.HasSuffix(strings.ToLower(recorder.path), ".zip") {
		var archive bytes.Buffer
		writer := zip.NewWriter(&archive)
		entries := map[string][]byte{"har.har": raw}
		for name, body := range recorder.blobs {
			entries[name] = body
		}
		names := make([]string, 0, len(entries))
		for name := range entries {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			part, err := writer.Create(name)
			if err != nil {
				return harReply{}, err
			}
			if _, err := part.Write(entries[name]); err != nil {
				return harReply{}, err
			}
		}
		if err := writer.Close(); err != nil {
			return harReply{}, err
		}
		raw = archive.Bytes()
	} else {
		for name, body := range recorder.blobs {
			if err := os.WriteFile(filepath.Join(filepath.Dir(recorder.path), name), body, 0o644); err != nil {
				return harReply{}, err
			}
		}
	}
	if err := os.WriteFile(recorder.path, raw, 0o644); err != nil {
		return harReply{}, err
	}
	return harReply{Path: recorder.path, Entries: len(document.Log.Entries)}, nil
}

func readHAR(path string) (*harFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, cli.Rejected("cannot read "+path+": "+err.Error(), "")
	}
	file := &harFile{}
	dir := filepath.Dir(path)
	file.read = func(name string) ([]byte, error) {
		resolved := filepath.Join(dir, name)
		if inside, err := filepath.Rel(dir, resolved); err != nil || strings.HasPrefix(inside, "..") {
			return nil, cli.Rejected("HAR entry _file escapes base directory: "+name, "")
		}
		return os.ReadFile(resolved)
	}
	if strings.HasSuffix(strings.ToLower(path), ".zip") {
		archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, cli.Rejected("cannot read "+path+": "+err.Error(), "")
		}
		file.read = func(name string) ([]byte, error) {
			for _, part := range archive.File {
				if part.Name == name {
					opened, err := part.Open()
					if err != nil {
						return nil, err
					}
					defer opened.Close()
					return io.ReadAll(opened)
				}
			}
			return nil, cli.Rejected("HAR archive has no "+name, "")
		}
		if raw, err = file.read("har.har"); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(raw, &file.document); err != nil {
		return nil, cli.Rejected("cannot read "+path+": "+err.Error(), "")
	}
	return file, nil
}

func (s *Session) loadHAR(path string) error {
	s.mu.Lock()
	_, loaded := s.hars[path]
	s.mu.Unlock()
	if loaded {
		return nil
	}
	file, err := readHAR(path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.hars == nil {
		s.hars = map[string]*harFile{}
	}
	s.hars[path] = file
	s.mu.Unlock()
	return nil
}

func (f *harFile) content(content harContent) ([]byte, error) {
	if content.File != "" {
		return f.read(content.File)
	}
	if content.Encoding == "base64" {
		return base64.StdEncoding.DecodeString(content.Text)
	}
	return []byte(content.Text), nil
}

func countMatchingHeaders(recorded []harHeader, sent []harHeader) int {
	seen := map[string]bool{}
	for _, header := range sent {
		seen[strings.ToLower(header.Name)+":"+header.Value] = true
	}
	matches := 0
	for _, header := range recorded {
		if seen[strings.ToLower(header.Name)+":"+header.Value] {
			matches++
		}
	}
	return matches
}

func multipartBoundary(headers []harHeader) string {
	value := headerOf(headers, "content-type")
	if !strings.Contains(value, "multipart/form-data") {
		return ""
	}
	if found := regexp.MustCompile(`boundary=(\S+)`).FindStringSubmatch(value); found != nil {
		return found[1]
	}
	return ""
}

func (f *harFile) find(address string, method string, headers []harHeader, postData []byte) (*harEntry, error) {
	visited := map[*harEntry]bool{}
	for {
		var matches []*harEntry
		for index := range f.document.Log.Entries {
			candidate := &f.document.Log.Entries[index]
			if candidate.Request.URL != address || candidate.Request.Method != method {
				continue
			}
			if method == http.MethodPost && len(postData) > 0 && candidate.Request.PostData != nil {
				recorded, err := f.content(harContent{Text: candidate.Request.PostData.Text, File: candidate.Request.PostData.File})
				if err != nil {
					return nil, err
				}
				if !bytes.Equal(recorded, postData) {
					boundary, candidateBoundary := multipartBoundary(headers), multipartBoundary(candidate.Request.Headers)
					if boundary == "" || candidateBoundary == "" || strings.ReplaceAll(string(postData), boundary, "") != strings.ReplaceAll(string(recorded), candidateBoundary, "") {
						continue
					}
				}
			}
			matches = append(matches, candidate)
		}
		if len(matches) == 0 {
			return nil, nil
		}
		entry := matches[0]
		if len(matches) > 1 {
			sort.SliceStable(matches, func(i int, j int) bool {
				return countMatchingHeaders(matches[i].Request.Headers, headers) > countMatchingHeaders(matches[j].Request.Headers, headers)
			})
			entry = matches[0]
		}
		if visited[entry] {
			return nil, cli.Refused("Found redirect cycle for "+address, "")
		}
		visited[entry] = true
		location := headerOf(entry.Response.Headers, "location")
		if harRedirects[entry.Response.Status] && location != "" {
			base, err := url.Parse(address)
			if err != nil {
				return nil, err
			}
			target, err := base.Parse(location)
			if err != nil {
				return nil, err
			}
			address = target.String()
			if ((entry.Response.Status == 301 || entry.Response.Status == 302) && method == http.MethodPost) || (entry.Response.Status == 303 && method != http.MethodGet && method != http.MethodHead) {
				method = http.MethodGet
			}
			continue
		}
		return entry, nil
	}
}

func (f *harFile) lookup(address string, method string, headers []harHeader, postData []byte, navigation bool) harLookup {
	entry, err := f.find(address, method, headers, postData)
	if err != nil {
		return harLookup{action: "error", message: "HAR error: " + err.Error()}
	}
	if entry == nil {
		return harLookup{action: "noentry"}
	}
	if entry.Request.URL != address && navigation {
		return harLookup{action: "redirect", redirect: entry.Request.URL}
	}
	body, err := f.content(entry.Response.Content)
	if err != nil {
		return harLookup{action: "error", message: err.Error()}
	}
	return harLookup{action: "fulfill", status: entry.Response.Status, headers: entry.Response.Headers, body: body}
}

func (s *Session) replayHAR(request pausedRequest, rule routeRule) error {
	s.mu.Lock()
	file := s.hars[rule.HAR]
	s.mu.Unlock()
	if file == nil {
		return cli.Refused("the HAR "+rule.HAR+" is not loaded", "")
	}
	var sent []harHeader
	for name, value := range request.headers() {
		sent = append(sent, harHeader{Name: name, Value: value})
	}
	found := file.lookup(request.url(), request.method(), sent, []byte(request.postData()), request.Type == "Document")
	switch found.action {
	case "fulfill":
		headers := map[string]string{}
		for _, header := range found.headers {
			name := strings.ToLower(header.Name)
			if name == "content-encoding" || name == "transfer-encoding" || name == "content-length" {
				continue
			}
			if name == "set-cookie" && headers[name] != "" {
				headers[name] += "\n" + header.Value
				continue
			}
			headers[name] = header.Value
		}
		return s.fulfillRoute(request, routeFulfill{ID: request.ID, Status: found.status, Headers: headers, Body: found.body})
	case "redirect":
		s.finishPaused(request.ID)
		s.driver.continueRequest(fetch.RequestID(request.ID), requestOverrides{URL: found.redirect})
	case "error":
		s.finishPaused(request.ID)
		s.driver.failRequest(fetch.RequestID(request.ID), network.ErrorReasonFailed)
		return cli.Refused(found.message, "")
	default:
		if rule.NotFound == "fallback" {
			return s.routeContinue(routeAnswer{ID: request.ID}, true)
		}
		s.finishPaused(request.ID)
		s.driver.failRequest(fetch.RequestID(request.ID), network.ErrorReasonFailed)
	}
	return nil
}

var harCmd = &cobra.Command{
	Use:   "har",
	Short: "Record the traffic of the session to a HAR file, after Playwright's recordHar, and answer requests from one with network route --har",
}

var (
	harContentMode string
	harMode        string
	harURL         string
)

var harRecordCmd = &cobra.Command{
	Use:     "record <file>",
	Short:   "Start recording every request of the session, with its headers, cookies, post data and response content, to a HAR file written by network har stop",
	Example: "  nimon network har record traffic.har --content attach\n  nimon network har record traffic.zip --url '**/api/**'",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := args[0]
		if !filepath.IsAbs(path) {
			path = filepath.Join(workDir(), path)
		}
		return remote("network.har.record", harRequest{Path: path, Content: harContentMode, Mode: harMode, URL: harURL})(cmd, args)
	},
}

var harStopCmd = &cobra.Command{
	Use:     "stop",
	Short:   "Stop the HAR recording and write the file, with the content files beside it for --content attach, or inside a .zip",
	Example: "  nimon network har stop",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("network.har.stop", nil)(cmd, args)
	},
}

func init() {
	ops["network.har.record"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[harRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.harRecord(request)
	}
	ops["network.har.stop"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.harStop()
	}
	harRecordCmd.Flags().StringVar(&harContentMode, "content", "", "embed the response bodies in the file, attach them as files, or omit them; embed, and attach for a .zip")
	harRecordCmd.Flags().StringVar(&harMode, "mode", "", "full keeps cookies, sizes and timings, minimal drops them")
	harRecordCmd.Flags().StringVar(&harURL, "url", "", "record only the requests whose url matches, a substring, a glob or a /regular expression/")
	harCmd.AddCommand(harRecordCmd, harStopCmd)
	networkCmd.AddCommand(harCmd)
}
