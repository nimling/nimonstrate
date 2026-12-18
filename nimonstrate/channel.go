package nimonstrate

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
	"github.com/nimling/nimbody/v2/cli"
)

//go:embed overlay/dist/client.js
var clientSource []byte

const (
	specPath    = "/@nimonstrate/spec/"
	clientPath  = "/@nimonstrate/test"
	nodePath    = "/@nimonstrate/node"
	channelPath = "/channel"
	runnerGUID  = "runner"
	pageGUID    = "page"
)

var polled = map[string]bool{"network": true, "inspect": true, "status": true}

type channelMessage struct {
	ID     int             `json:"id,omitempty"`
	GUID   string          `json:"guid,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
	URL    string          `json:"url,omitempty"`
}

type specRun struct {
	mu       sync.Mutex
	steps    []traceStep
	attached []specAttach
	report   json.RawMessage
	done     chan struct{}
	closed   bool
}

type specRunner struct {
	tab    string
	send   func(channelMessage) error
	report json.RawMessage
	ready  chan json.RawMessage
	closed chan json.RawMessage
}

type specReady struct {
	File string `json:"file"`
}

type specTest struct {
	Test    int             `json:"test"`
	Project string          `json:"project,omitempty"`
	Use     json.RawMessage `json:"use,omitempty"`
	Timeout int             `json:"timeout,omitempty"`
	Expect  int             `json:"expect,omitempty"`
}

type specCall struct {
	Config json.RawMessage `json:"config,omitempty"`
}

type specAttach struct {
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Body        string `json:"body"`
}

type channel struct {
	session   *Session
	listener  net.Listener
	token     string
	mu        sync.Mutex
	run       *specRun
	runners   map[string]*specRunner
	sockets   map[int]func(channelMessage) error
	socketSeq int
}

type nodeRequest struct {
	Op        string `json:"op"`
	Path      string `json:"path,omitempty"`
	Data      string `json:"data,omitempty"`
	Recursive bool   `json:"recursive,omitempty"`
}

type nodeReply struct {
	Value any    `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
	Code  string `json:"code,omitempty"`
}

type fetchRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	Timeout string            `json:"timeout,omitempty"`
}

type fetchReply struct {
	URL        string            `json:"url"`
	Status     int               `json:"status"`
	StatusText string            `json:"status_text"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
}

type specStep struct {
	Title string `json:"title"`
	Ms    int64  `json:"ms"`
	Error string `json:"error,omitempty"`
}

type specRequest struct {
	File    string          `json:"file"`
	Origin  string          `json:"origin,omitempty"`
	Worker  int             `json:"worker"`
	Test    int             `json:"test"`
	List    bool            `json:"list,omitempty"`
	Close   bool            `json:"close,omitempty"`
	Call    bool            `json:"call,omitempty"`
	Run     specTest        `json:"run,omitempty"`
	Global  json.RawMessage `json:"global,omitempty"`
	Base    string          `json:"base,omitempty"`
	Timeout string          `json:"timeout,omitempty"`
	Limit   string          `json:"limit,omitempty"`
}

type specReply struct {
	Report   json.RawMessage `json:"report"`
	Steps    []traceStep     `json:"steps,omitempty"`
	Attached []specAttach    `json:"attached,omitempty"`
}

func (s *Session) channelOpen() (*channel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.channel != nil {
		return s.channel, nil
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not open the channel", Cause: err}
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	c := &channel{session: s, listener: listener, token: hex.EncodeToString(secret), runners: map[string]*specRunner{}, sockets: map[int]func(channelMessage) error{}}
	mux := http.NewServeMux()
	mux.HandleFunc(channelPath, c.socket)
	mux.HandleFunc(clientPath, c.client)
	mux.HandleFunc(specPath, c.spec)
	mux.HandleFunc(nodePath, c.node)
	go func() { _ = http.Serve(listener, mux) }()
	s.channel = c
	return c, nil
}

func (c *channel) origin() string {
	return "http://" + c.listener.Addr().String()
}

func (c *channel) client(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(clientSource)
}

func (c *channel) spec(w http.ResponseWriter, r *http.Request) {
	root := workDir()
	rel := strings.TrimPrefix(r.URL.Path, specPath)
	if inside, err := filepath.Rel(root, filepath.Join(root, rel)); err != nil || strings.HasPrefix(inside, "..") || !scriptName.MatchString(rel) {
		http.Error(w, "not a spec of this project", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><meta charset=utf-8><script type=\"module\">import { boot } from '" + clientPath + "'; boot(location.pathname + location.search)</script>"))
		return
	}
	bundle, err := bundleSpec(root, rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript")
	_, _ = w.Write(bundle)
}

func bundleSpec(root string, rel string) ([]byte, error) {
	result := api.Build(api.BuildOptions{
		Stdin:     &api.StdinOptions{Contents: "export * from " + strconv.Quote("./"+filepath.ToSlash(rel)) + ";\nimport * as spec from " + strconv.Quote("./"+filepath.ToSlash(rel)) + ";\nexport default spec.default;\n", ResolveDir: root, Sourcefile: "spec.ts", Loader: api.LoaderTS},
		LogLevel:  api.LogLevelSilent,
		Bundle:    true,
		Format:    api.FormatESModule,
		Platform:  api.PlatformBrowser,
		Target:    api.ES2022,
		Sourcemap: api.SourceMapInline,
		Plugins: []api.Plugin{{Name: "nimonstrate", Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^(@playwright/test|(node:)?(url|fs|path))$`}, func(api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{Path: clientPath, External: true}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `\.[cm]?[jt]sx?$`}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				return fileModule(args.Path)
			})
		}}},
	})
	if len(result.Errors) > 0 {
		var messages []string
		for _, message := range api.FormatMessages(result.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage}) {
			messages = append(messages, strings.TrimSpace(message))
		}
		return nil, &cli.Error{Code: cli.ExitFailure, Message: strings.Join(messages, "\n")}
	}
	return result.OutputFiles[0].Contents, nil
}

func (c *channel) socket(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("token") != c.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	conn, _, _, err := ws.UpgradeHTTP(r, w)
	if err != nil {
		return
	}
	defer conn.Close()
	var writing sync.Mutex
	write := func(message channelMessage) error {
		out, err := json.Marshal(message)
		if err != nil {
			return err
		}
		writing.Lock()
		defer writing.Unlock()
		return wsutil.WriteServerText(conn, out)
	}
	answer := func(message channelMessage, result any, err error) {
		reply := channelMessage{ID: message.ID}
		if message.GUID == pageGUID {
			reply.URL, _ = c.session.pageInfo()
		}
		if err == nil {
			reply.Result, err = json.Marshal(result)
		}
		if err != nil {
			reply.Error = err.Error()
		}
		_ = write(reply)
	}
	c.mu.Lock()
	c.socketSeq++
	socketID := c.socketSeq
	c.sockets[socketID] = write
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.sockets, socketID)
		c.mu.Unlock()
	}()
	var bound *specRunner
	for {
		raw, err := wsutil.ReadClientText(conn)
		if err != nil {
			return
		}
		var message channelMessage
		if json.Unmarshal(raw, &message) != nil {
			continue
		}
		if message.GUID == runnerGUID {
			answer(message, nil, c.runner(message, &bound, write))
			continue
		}
		if message.Method == "network.wait" {
			c.session.markAction("go")
		}
		go func() {
			result, err := c.dispatch(message)
			answer(message, result, err)
		}()
	}
}

func (c *channel) current() *specRun {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.run
}

func (c *channel) dispatch(message channelMessage) (any, error) {
	handler, found := ops[message.Method]
	if !found {
		return nil, cli.Rejected(message.Method+" is not supported by nimon", "")
	}
	started := time.Now()
	value, err := handler(c.session, message.Params)
	if run := c.current(); run != nil && !polled[message.Method] {
		output := ""
		if err != nil {
			output = err.Error()
		} else if raw, marshalErr := json.Marshal(value); marshalErr == nil {
			output = string(raw)
		}
		run.add(traceStep{Section: "test", Command: message.Method + " " + string(message.Params), OK: err == nil, Ms: time.Since(started).Milliseconds(), Output: clip(redactBody(output, ""))})
	}
	return value, err
}

func (r *specRun) add(step traceStep) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps = append(r.steps, step)
}

func (c *channel) runner(message channelMessage, bound **specRunner, write func(channelMessage) error) error {
	switch message.Method {
	case "ready":
		var ready specReady
		if err := json.Unmarshal(message.Params, &ready); err != nil {
			return err
		}
		c.mu.Lock()
		found := c.runners[ready.File]
		if found != nil {
			found.send = write
		}
		c.mu.Unlock()
		if found == nil {
			return cli.Refused("no runner is open for "+ready.File, "")
		}
		*bound = found
		select {
		case found.ready <- message.Params:
		default:
		}
	case "closed":
		if *bound == nil {
			return cli.Refused("this runner never said it was ready", "")
		}
		select {
		case (*bound).closed <- message.Params:
		default:
		}
	case "step", "done", "attach":
		run := c.current()
		if run == nil {
			return cli.Refused("no test is running", "")
		}
		if message.Method == "done" {
			run.finish(message.Params)
			return nil
		}
		if message.Method == "attach" {
			var attached specAttach
			if err := json.Unmarshal(message.Params, &attached); err != nil {
				return err
			}
			run.mu.Lock()
			run.attached = append(run.attached, attached)
			run.mu.Unlock()
			return nil
		}
		var step specStep
		if err := json.Unmarshal(message.Params, &step); err != nil {
			return err
		}
		run.add(traceStep{Section: "test", Command: "step " + step.Title, OK: step.Error == "", Ms: step.Ms, Output: clip(step.Error)})
	default:
		return cli.Rejected(message.Method+" is not a runner method", "")
	}
	return nil
}

func (r *specRun) finish(report json.RawMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed {
		r.closed = true
		r.report = report
		close(r.done)
	}
}

func (c *channel) begin() *specRun {
	run := &specRun{done: make(chan struct{})}
	c.mu.Lock()
	c.run = run
	c.mu.Unlock()
	return run
}

func (c *channel) end(run *specRun) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run == run {
		c.run = nil
	}
}

func (c *channel) open(rel string, request specRequest, limit time.Duration) (*specRunner, error) {
	c.mu.Lock()
	if found := c.runners[rel]; found != nil {
		c.mu.Unlock()
		return found, nil
	}
	runner := &specRunner{ready: make(chan json.RawMessage, 1), closed: make(chan json.RawMessage, 1)}
	c.runners[rel] = runner
	c.mu.Unlock()
	query := url.Values{"channel": {strconv.Itoa(c.listener.Addr().(*net.TCPAddr).Port)}, "token": {c.token}, "worker": {strconv.Itoa(request.Worker)}, "base": {request.Base}, "timeout": {request.Timeout}, "root": {workDir()}}
	tab, err := c.session.driver.openTab(orDefault(request.Origin, c.origin()) + specPath + filepath.ToSlash(rel) + "?" + query.Encode())
	if err != nil {
		c.drop(rel)
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not open the runner tab", Cause: err}
	}
	runner.tab = tab
	select {
	case runner.report = <-runner.ready:
		return runner, nil
	case <-time.After(limit):
		c.drop(rel)
		_ = c.session.driver.closeTab(tab)
		return nil, &cli.Error{Code: cli.ExitFailure, Message: rel + " did not load within " + limit.String()}
	}
}

func (c *channel) drop(rel string) *specRunner {
	c.mu.Lock()
	defer c.mu.Unlock()
	found := c.runners[rel]
	delete(c.runners, rel)
	return found
}

func (c *channel) shut(rel string, limit time.Duration) error {
	runner := c.drop(rel)
	if runner == nil {
		return nil
	}
	defer func() { _ = c.session.driver.closeTab(runner.tab) }()
	if err := runner.send(channelMessage{GUID: runnerGUID, Method: "close"}); err != nil {
		return err
	}
	select {
	case raw := <-runner.closed:
		var report specReport
		if err := json.Unmarshal(raw, &report); err != nil {
			return err
		}
		if report.Error != "" {
			return &cli.Error{Code: cli.ExitFailure, Message: rel + " after all: " + report.Error}
		}
		return nil
	case <-time.After(limit):
		return &cli.Error{Code: cli.ExitFailure, Message: rel + " did not close within " + limit.String()}
	}
}

func init() {
	ops["spec"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[specRequest](payload)
		if err != nil {
			return nil, err
		}
		limit, err := parseDuration(request.Limit, 2*time.Minute)
		if err != nil {
			return nil, err
		}
		if request.Close && request.File == "" {
			s.mu.Lock()
			c := s.channel
			s.mu.Unlock()
			if c == nil {
				return specReply{}, nil
			}
			c.mu.Lock()
			open := slices.Collect(maps.Keys(c.runners))
			c.mu.Unlock()
			var failures []error
			for _, rel := range open {
				failures = append(failures, c.shut(rel, limit))
			}
			return specReply{}, errors.Join(failures...)
		}
		rel, err := filepath.Rel(workDir(), request.File)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil, cli.Rejected(request.File+" is not inside the project "+workDir(), "")
		}
		rel = filepath.ToSlash(rel)
		c, err := s.channelOpen()
		if err != nil {
			return nil, err
		}
		if request.Close {
			return specReply{}, c.shut(rel, limit)
		}
		runner, err := c.open(rel, request, limit)
		if err != nil {
			return nil, err
		}
		var loaded specReport
		if err := json.Unmarshal(runner.report, &loaded); err != nil {
			return nil, err
		}
		if request.List || loaded.Error != "" {
			_ = c.shut(rel, limit)
			return specReply{Report: runner.report}, nil
		}
		run := c.begin()
		defer c.end(run)
		method, event := "run", any(request.Run)
		if request.Call {
			method, event = "call", specCall{Config: request.Global}
			defer func() { _ = c.shut(rel, limit) }()
		} else {
			request.Run.Test = request.Test
			event = request.Run
		}
		params, err := json.Marshal(event)
		if err != nil {
			return nil, err
		}
		if err := runner.send(channelMessage{GUID: runnerGUID, Method: method, Params: params}); err != nil {
			return nil, &cli.Error{Code: cli.ExitFailure, Message: "the runner of " + rel + " is gone", Cause: err}
		}
		select {
		case <-run.done:
			run.mu.Lock()
			defer run.mu.Unlock()
			return specReply{Report: run.report, Steps: run.steps, Attached: run.attached}, nil
		case <-time.After(limit):
			return nil, &cli.Error{Code: cli.ExitFailure, Message: rel + " did not finish within " + limit.String()}
		}
	}
}

func fileModule(path string) (api.OnLoadResult, error) {
	if strings.Contains(path, string(filepath.Separator)+"node_modules"+string(filepath.Separator)) {
		return api.OnLoadResult{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(raw, []byte("import.meta.url")) {
		return api.OnLoadResult{}, nil
	}
	contents := strings.ReplaceAll(string(raw), "import.meta.url", strconv.Quote((&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()))
	loader := map[string]api.Loader{".ts": api.LoaderTS, ".mts": api.LoaderTS, ".cts": api.LoaderTS, ".tsx": api.LoaderTSX, ".jsx": api.LoaderJSX}[filepath.Ext(path)]
	if loader == api.LoaderNone {
		loader = api.LoaderJS
	}
	return api.OnLoadResult{Contents: &contents, Loader: loader, ResolveDir: filepath.Dir(path)}, nil
}

func (c *channel) node(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Query().Get("token") != c.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var request nodeRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "unreadable node call", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(nodeCall(request))
}

func nodeCall(request nodeRequest) nodeReply {
	if request.Op == "env" {
		env := map[string]string{}
		for _, pair := range os.Environ() {
			key, value, _ := strings.Cut(pair, "=")
			env[key] = value
		}
		return nodeReply{Value: env}
	}
	root := workDir()
	path := filepath.Clean(request.Path)
	if inside, err := filepath.Rel(root, path); !filepath.IsAbs(path) || err != nil || strings.HasPrefix(inside, "..") {
		return nodeReply{Error: "EACCES: " + request.Path + " is outside the project " + root, Code: "EACCES"}
	}
	var value any
	var err error
	switch request.Op {
	case "read":
		var raw []byte
		raw, err = os.ReadFile(path)
		value = string(raw)
	case "write":
		err = os.WriteFile(path, []byte(request.Data), 0o644)
	case "append":
		var file *os.File
		if file, err = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, err = file.WriteString(request.Data)
			err = errors.Join(err, file.Close())
		}
	case "mkdir":
		if request.Recursive {
			err = os.MkdirAll(path, 0o755)
		} else {
			err = os.Mkdir(path, 0o755)
		}
	case "exists":
		_, statErr := os.Stat(path)
		value = statErr == nil
	case "readdir":
		var entries []os.DirEntry
		entries, err = os.ReadDir(path)
		names := []string{}
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		value = names
	case "rm":
		if request.Recursive {
			err = os.RemoveAll(path)
		} else {
			err = os.Remove(path)
		}
	default:
		return nodeReply{Error: "fs " + request.Op + " is not supported by nimon", Code: "ENOSYS"}
	}
	if err != nil {
		code := "EIO"
		switch {
		case errors.Is(err, fs.ErrNotExist):
			code = "ENOENT"
		case errors.Is(err, fs.ErrExist):
			code = "EEXIST"
		case errors.Is(err, fs.ErrPermission):
			code = "EACCES"
		}
		return nodeReply{Error: code + ": " + err.Error(), Code: code}
	}
	return nodeReply{Value: value}
}

func (s *Session) fetch(request fetchRequest) (fetchReply, error) {
	limit, err := patience(request.Timeout)
	if err != nil {
		return fetchReply{}, err
	}
	var body io.Reader
	if request.Body != "" {
		body = strings.NewReader(request.Body)
	}
	outgoing, err := http.NewRequest(orDefault(request.Method, http.MethodGet), request.URL, body)
	if err != nil {
		return fetchReply{}, cli.Rejected("fetch "+request.URL+": "+err.Error(), "")
	}
	for name, value := range request.Headers {
		outgoing.Header.Set(name, value)
	}
	response, err := (&http.Client{Timeout: limit}).Do(outgoing)
	if err != nil {
		return fetchReply{}, &cli.Error{Code: cli.ExitFailure, Message: "fetch " + request.URL + " failed", Cause: err}
	}
	defer response.Body.Close()
	received, err := io.ReadAll(response.Body)
	if err != nil {
		return fetchReply{}, &cli.Error{Code: cli.ExitFailure, Message: "fetch " + request.URL + " broke off while answering", Cause: err}
	}
	headers := map[string]string{}
	for name, values := range response.Header {
		headers[strings.ToLower(name)] = strings.Join(values, ", ")
	}
	return fetchReply{URL: response.Request.URL.String(), Status: response.StatusCode, StatusText: http.StatusText(response.StatusCode), Headers: headers, Body: string(received)}, nil
}

func init() {
	ops["fetch"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[fetchRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.fetch(request)
	}
}

func (c *channel) push(message channelMessage) bool {
	c.mu.Lock()
	writers := make([]func(channelMessage) error, 0, len(c.sockets))
	for _, write := range c.sockets {
		writers = append(writers, write)
	}
	c.mu.Unlock()
	for _, write := range writers {
		_ = write(message)
	}
	return len(writers) > 0
}
