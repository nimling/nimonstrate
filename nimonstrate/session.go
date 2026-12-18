package nimonstrate

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	chromeremote "github.com/chromedp/chromedp/remote"
	"github.com/nimling/nimbody/v2/cli"
)

const (
	worldName  = "nimonstrate"
	logCeiling = 200
)

type logLine struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Text    string    `json:"text"`
	URL     string    `json:"url,omitempty"`
	Status  int       `json:"status,omitempty"`
	Method  string    `json:"method,omitempty"`
	Pending bool      `json:"-"`
}

type Session struct {
	name         string
	browser      string
	mode         string
	speed        float64
	instant      bool
	typing       time.Duration
	settleBy     time.Duration
	hold         time.Duration
	launch       *launch
	ctx          context.Context
	cancel       context.CancelFunc
	width        int
	height       int
	scale        float64
	headless     bool
	ownTab       bool
	closeTab     bool
	human        bool
	recordPace   bool
	scaleDefault bool
	recordScale  float64
	context      cdp.BrowserContextID
	browserPID   int

	mu           sync.Mutex
	world        runtime.ExecutionContextID
	frame        cdp.FrameID
	cursorX      float64
	cursorY      float64
	held         keyModifier
	button       input.MouseButton
	console      []logLine
	requests     []logLine
	apis         []apiCall
	exchanges    []*exchange
	exchangeSeq  int
	postSteps    []string
	actionSeq    int
	routes       []routeRule
	fetching     bool
	origins      map[string]bool
	codegen      bool
	emulated     emulateRequest
	mobile       bool
	screen       *size
	paused       map[string]pausedRequest
	fetched      map[string]fetchedResponse
	fetchSeq     int
	attempted    map[string]bool
	dialogPlan   *dialogRequest
	choosers     map[string]handle
	scripts      []string
	clockScripts []string
	events       []sessionEvent
	eventSeq     int
	eventMark    int
	uploadPlan   *uploadRequest
	chooserLast  string
	har          *harRecorder
	hars         map[string]*harFile
	exposed      bool
	downloads    []downloadRecord
	owned        map[target.ID]bool
	beganDL      map[string]downloadRecord
	dialog       string
	recorder     *recorder
	channel      *channel
	refs         int
	lastSnap     string
	snapHits     []hit
	loaded       chan struct{}
	driver       driver
}

func newSession(parent context.Context, options serveOptions) (*Session, error) {
	var launched *launch
	wsURL := options.Attach
	if wsURL == "" {
		started, err := launchBrowser(parent, options.Profile, options.Headless, options.Width, options.Height)
		if err != nil {
			return nil, err
		}
		launched = started
		wsURL = started.wsURL
	}
	browserName, browserPID := options.Browser, options.BrowserPID
	if launched != nil {
		browserName, browserPID = launched.name, launched.cmd.Process.Pid
	}
	ownTab := options.Target == ""
	if kind := kindNamed(browserName); kind != nil && kind.BiDi {
		return newGeckoSession(parent, options, launched, wsURL, browserName, browserPID)
	}
	var browserContext cdp.BrowserContextID
	closeTab := false
	if ownTab {
		tab, created, fresh, err := newTab(parent, wsURL, options)
		if err != nil {
			return nil, err
		}
		options.Target, browserContext, closeTab = tab, created, fresh
	}
	ready := false
	defer func() {
		if !ready && closeTab {
			dropTab(wsURL, options.Target, browserContext)
		}
	}()
	allocCtx, allocCancel := chromeremote.NewAllocator(parent, wsURL)
	var contextOptions []chromedp.ContextOption
	if options.Target != "" {
		contextOptions = append(contextOptions, chromedp.WithTargetID(target.ID(options.Target)))
	}
	ctx, cancel := chromedp.NewContext(allocCtx, contextOptions...)
	stop := func() { allocCancel(); cancel() }
	session := startSession(options, launched, browserName, browserPID, ownTab)
	session.ctx, session.cancel, session.closeTab, session.context = ctx, stop, closeTab, browserContext
	if err := chromedp.Do(ctx); err != nil {
		session.cancel()
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not attach to the browser", Cause: err}
	}
	driven := &chromium{s: session}
	session.driver = driven
	driven.listen()
	if options.Focus {
		_ = perform(driven.browserExecutor(), target.ActivateTarget, target.ActivateTargetParams{TargetID: target.ID(options.Target)})
	}
	if launched == nil && !ownTab {
		if metrics, err := chromedp.Run(ctx, chromedp.Evaluate[[]float64]("[innerWidth, innerHeight, devicePixelRatio]")); err == nil && len(metrics) == 3 {
			session.width, session.height, session.scale = int(metrics[0]), int(metrics[1]), metrics[2]
			session.scaleDefault = false
		}
	}
	if err := session.prepare(launched != nil || ownTab); err != nil {
		session.cancel()
		return nil, err
	}
	ready = true
	return session, nil
}

func (c *chromium) listen() {
	s := c.s
	owner := s.ctx
	_ = chromedp.Listen(s.ctx, func(ev any) {
		s.mu.Lock()
		bound := s.ctx == owner
		s.mu.Unlock()
		if !bound {
			return
		}
		switch event := ev.(type) {
		case *runtime.EventExecutionContextCreated:
			s.onContext(event)
		case *runtime.EventExecutionContextsCleared:
			s.mu.Lock()
			s.world = 0
			s.mu.Unlock()
		case *page.EventFrameNavigated:
			if event.Frame.ParentID == "" {
				s.mu.Lock()
				s.frame = event.Frame.ID
				s.mu.Unlock()
			}
		case *page.EventLifecycleEvent:
			if event.Name == "load" || event.Name == "networkIdle" {
				select {
				case s.loaded <- struct{}{}:
				default:
				}
			}
		case *page.EventJavascriptDialogOpening:
			s.mu.Lock()
			s.dialog = event.Type.String() + ": " + event.Message
			s.mu.Unlock()
			go s.onDialog(dialogEvent{Type: event.Type.String(), Message: event.Message, DefaultValue: event.DefaultPrompt})
		case *page.EventFileChooserOpened:
			go func(node cdp.BackendNodeID, multiple bool) {
				resolved, err := relay(c.executor(), dom.ResolveNode, dom.ResolveNodeParams{BackendNodeID: node})
				if err == nil {
					s.onChooser(strconv.FormatInt(int64(node), 10), handle{object: resolved.Object.ObjectID, node: node}, multiple)
				}
			}(event.BackendNodeID, event.Mode == page.FileChooserOpenedModeSelectMultiple)
		case *fetch.EventAuthRequired:
			go func(id fetch.RequestID, address string) {
				answer, username, password := s.authAnswer(string(id), address)
				c.auth(id, answer, username, password)
			}(event.RequestID, event.Request.URL)
		case *network.EventWebSocketCreated:
			s.emit("websocket", socketEvent{ID: string(event.RequestID), URL: event.URL})
		case *network.EventWebSocketFrameSent:
			if event.Response != nil {
				s.emit("websocket.frame", socketEvent{ID: string(event.RequestID), Sent: true, Payload: socketPayload(event.Response), Opcode: int(event.Response.Opcode)})
			}
		case *network.EventWebSocketFrameReceived:
			if event.Response != nil {
				s.emit("websocket.frame", socketEvent{ID: string(event.RequestID), Payload: socketPayload(event.Response), Opcode: int(event.Response.Opcode)})
			}
		case *network.EventWebSocketClosed:
			s.emit("websocket.close", socketEvent{ID: string(event.RequestID)})
		case *target.EventAttachedToTarget:
			if event.TargetInfo != nil && event.TargetInfo.Type == "worker" {
				s.emit("worker", socketEvent{ID: string(event.SessionID), URL: event.TargetInfo.URL})
			}
		case *target.EventDetachedFromTarget:
			s.emit("worker.close", socketEvent{ID: string(event.SessionID)})
		case *target.EventTargetCreated:
			if event.TargetInfo != nil && event.TargetInfo.Type == "page" && event.TargetInfo.OpenerID == chromedp.FromContext(owner).Target.TargetID {
				s.emit("popup", socketEvent{ID: string(event.TargetInfo.TargetID), URL: event.TargetInfo.URL})
			}
		case *page.EventJavascriptDialogClosed:
			s.mu.Lock()
			s.dialog = ""
			s.mu.Unlock()
		case *runtime.EventConsoleAPICalled:
			var parts []string
			for _, arg := range event.Args {
				parts = append(parts, argText(arg))
			}
			s.remember(&s.console, logLine{At: time.Now(), Kind: string(event.Type), Text: strings.Join(parts, " ")})
		case *runtime.EventExceptionThrown:
			text := event.ExceptionDetails.Text
			if event.ExceptionDetails.Exception != nil && event.ExceptionDetails.Exception.Description != "" {
				text = event.ExceptionDetails.Exception.Description
			}
			s.remember(&s.console, logLine{At: time.Now(), Kind: "exception", Text: text, URL: event.ExceptionDetails.URL})
		case *network.EventRequestWillBeSent:
			s.onRequest(event)
		case *network.EventResponseReceived:
			s.onResponse(event)
			if event.Response.Status >= 400 {
				s.remember(&s.requests, logLine{At: time.Now(), Kind: "response", URL: event.Response.URL, Status: int(event.Response.Status), Text: event.Response.StatusText})
			}
			if event.Type == network.ResourceTypeXHR || event.Type == network.ResourceTypeFetch {
				s.rememberAPI(apiCall{URL: event.Response.URL, Status: int(event.Response.Status)})
			}
		case *network.EventLoadingFinished:
			s.onFinished(event)
		case *network.EventLoadingFailed:
			s.onFailed(event)
			if !event.Canceled {
				s.remember(&s.requests, logLine{At: time.Now(), Kind: "failed", Text: event.ErrorText})
			}
		case *browser.EventDownloadWillBegin:
			s.mu.Lock()
			if s.beganDL == nil {
				s.beganDL = map[string]downloadRecord{}
			}
			s.beganDL[event.GUID] = downloadRecord{URL: event.URL, Suggested: event.SuggestedFilename}
			s.mu.Unlock()
		case *browser.EventDownloadProgress:
			if event.State == browser.DownloadProgressStateCompleted {
				s.onDownload(event.GUID, event.FilePath)
			}
		case *page.EventScreencastFrame:
			at := time.Now()
			if event.Metadata != nil && event.Metadata.Timestamp != 0 {
				at = epochTime(event.Metadata.Timestamp)
			}
			s.onFrame(event.Data, at, func() {
				_ = perform(c.executor(), page.ScreencastFrameAck, page.ScreencastFrameAckParams{SessionID: event.SessionID})
			})
		case *fetch.EventRequestPaused:
			go s.onPaused(event)
		case *runtime.EventBindingCalled:
			if event.Name == codegenBinding {
				go s.onCodegen(event.Payload)
			}
			if event.Name == exposeBinding {
				go s.onExpose(event.Payload)
			}
		}
	})
}

func (s *Session) onContext(event *runtime.EventExecutionContextCreated) {
	if event.Context.Name != worldName {
		return
	}
	var aux struct {
		FrameID string `json:"frameId"`
	}
	_ = json.Unmarshal(event.Context.AuxData, &aux)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frame != "" && aux.FrameID != "" && aux.FrameID != string(s.frame) {
		return
	}
	s.world = event.Context.ID
	if s.codegen {
		go func() { _, _ = s.overlay("codegen", true) }()
	}
}

func argText(arg *runtime.RemoteObject) string {
	if arg == nil {
		return ""
	}
	if len(arg.Value) > 0 {
		var value any
		if err := json.Unmarshal(arg.Value, &value); err == nil {
			if text, ok := value.(string); ok {
				return text
			}
		}
		return string(arg.Value)
	}
	if arg.Description != "" {
		return arg.Description
	}
	return string(arg.Type)
}

func (s *Session) remember(list *[]logLine, line logLine) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*list = append(*list, line)
	if len(*list) > logCeiling {
		*list = (*list)[len(*list)-logCeiling:]
	}
}

func overlayCall(method string, args ...any) (string, error) {
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		raw, err := json.Marshal(arg)
		if err != nil {
			return "", err
		}
		parts = append(parts, string(raw))
	}
	return "__nimonstrate." + method + "(" + strings.Join(parts, ",") + ")", nil
}

func (s *Session) overlay(method string, args ...any) (json.RawMessage, error) {
	if err := s.ensureWorld(); err != nil {
		return nil, err
	}
	expression, err := overlayCall(method, args...)
	if err != nil {
		return nil, err
	}
	return s.eval(expression)
}

func (s *Session) overlayInto(result any, method string, args ...any) error {
	return s.frameInto(frameScope{}, result, method, args...)
}

func (s *Session) frameInto(frame frameScope, result any, method string, args ...any) error {
	var raw json.RawMessage
	var err error
	if frame.id == "" {
		raw, err = s.overlay(method, args...)
	} else {
		var expression string
		if expression, err = overlayCall(method, args...); err == nil {
			raw, err = s.driver.frameEval(frame.id, "(__nimonstrate.offset("+ftoa(frame.x)+", "+ftoa(frame.y)+"), "+expression+")")
		}
	}
	if err != nil {
		return err
	}
	if result == nil || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, result)
}

func browserConnection(ctx context.Context, wsURL string) (endpoint, context.CancelFunc, error) {
	ctx, cancel := context.WithCancel(ctx)
	failed := func(err error) (endpoint, context.CancelFunc, error) {
		cancel()
		return endpoint{}, nil, &cli.Error{Code: cli.ExitFailure, Message: "could not reach the browser", Cause: err}
	}
	conn, err := chromeremote.DialContext(ctx, wsURL)
	if err != nil {
		return failed(err)
	}
	connection, err := chromedp.NewBrowserTransport(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return failed(err)
	}
	return endpoint{ctx: ctx, session: connection}, cancel, nil
}

func newTab(ctx context.Context, wsURL string, options serveOptions) (string, cdp.BrowserContextID, bool, error) {
	at, cancel, err := browserConnection(ctx, wsURL)
	if err != nil {
		return "", "", false, err
	}
	defer cancel()
	listed, err := relay(at, target.GetTargets, target.GetTargetsParams{})
	if err != nil {
		return "", "", false, err
	}
	contexts, err := relay(at, target.GetBrowserContexts, cdp.Empty{})
	if err != nil {
		return "", "", false, err
	}
	private := contexts.BrowserContextIDs
	var pages []*target.Info
	for _, info := range listed.TargetInfos {
		if info.Type == "page" && !slices.Contains(private, info.BrowserContextID) {
			pages = append(pages, info)
		}
	}
	if options.Isolated {
		created, err := relay(at, target.CreateBrowserContext, target.CreateBrowserContextParams{})
		if err != nil {
			return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a private context in the browser", Cause: err}
		}
		tab, err := relay(at, target.CreateTarget, target.CreateTargetParams{URL: "about:blank", BrowserContextID: created.BrowserContextID, NewWindow: new(true), Background: new(true)})
		if err != nil {
			return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a tab in the private context", Cause: err}
		}
		return string(tab.TargetID), created.BrowserContextID, true, nil
	}
	if !options.NewTab {
		free := func(info *target.Info) bool {
			return !slices.Contains(options.Taken, string(info.TargetID)) && !slices.Contains(options.TakenURLs, info.URL)
		}
		for _, info := range pages {
			if string(info.TargetID) == options.Resume && free(info) {
				return string(info.TargetID), "", false, nil
			}
		}
		for _, info := range pages {
			if free(info) {
				return string(info.TargetID), "", false, nil
			}
		}
	}
	tab, err := relay(at, target.CreateTarget, target.CreateTargetParams{URL: "about:blank", Background: new(true), NewWindow: new(len(pages) == 0)})
	if err != nil {
		return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a tab in the browser", Cause: err}
	}
	return string(tab.TargetID), "", options.NewTab, nil
}

func dropTab(wsURL string, tab string, created cdp.BrowserContextID) {
	at, cancel, err := browserConnection(context.Background(), wsURL)
	if err != nil {
		return
	}
	defer cancel()
	if created != "" {
		_ = perform(at, target.DisposeBrowserContext, target.DisposeBrowserContextParams{BrowserContextID: created})
		return
	}
	_ = perform(at, target.CloseTarget, target.CloseTargetParams{TargetID: target.ID(tab)})
}

var errNoHistory = errors.New("no page that way")

func (s *Session) prepare(sized bool) error {
	if err := s.driver.prepare(sized); err != nil {
		return err
	}
	_ = s.driver.chooser(true)
	return nil
}

func (s *Session) ensureWorld() error {
	return s.driver.ensureWorld()
}

func (s *Session) eval(expression string) (json.RawMessage, error) {
	return s.driver.eval(expression)
}

func (s *Session) pageEval(expression string, result any) error {
	raw, exception, err := s.driver.evaluate(expression)
	if err != nil {
		return err
	}
	if exception != "" {
		return &cli.Error{Code: cli.ExitFailure, Message: "the expression threw: " + exception}
	}
	if result == nil || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, result)
}

func (s *Session) pageInfo() (string, string) {
	return s.driver.pageInfo()
}

func (s *Session) close(withBrowser bool) {
	if s.recorder != nil {
		_ = s.recordStop()
	}
	if s.har != nil {
		_, _ = s.harStop()
	}
	if !s.ownTab || (!withBrowser && s.context == "" && !s.closeTab) {
		_, _ = s.overlay("show", false)
	}
	s.driver.close(withBrowser)
	s.cancel()
	if !withBrowser || !s.ownTab {
		return
	}
	pid := s.browserPID
	if s.launch != nil && s.launch.cmd != nil && s.launch.cmd.Process != nil {
		pid = s.launch.cmd.Process.Pid
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && alive(pid) {
		time.Sleep(100 * time.Millisecond)
	}
	if alive(pid) {
		killTree(pid)
	}
}

func (s *Session) gone() bool {
	if s.driver.gone() {
		return true
	}
	if s.launch == nil {
		return s.browserPID != 0 && !alive(s.browserPID)
	}
	return s.launch.cmd == nil || s.launch.cmd.ProcessState != nil
}

func startSession(options serveOptions, launched *launch, browserName string, browserPID int, ownTab bool) *Session {
	session := &Session{
		name:         options.Session,
		browser:      browserName,
		browserPID:   browserPID,
		launch:       launched,
		width:        options.Width,
		height:       options.Height,
		scale:        options.Scale,
		scaleDefault: options.ScaleDefault,
		headless:     options.Headless,
		ownTab:       ownTab,
		mode:         modeWrite,
		speed:        settingFloat("NIMON_CURSOR_SPEED", 1),
		typing:       settingDuration("NIMON_TYPING_DELAY", 40*time.Millisecond),
		settleBy:     settingDuration("NIMON_SETTLE", 4*time.Second),
		hold:         settingDuration("NIMON_RECORD_HOLD", 400*time.Millisecond),
		loaded:       make(chan struct{}, 1),
	}
	session.applyPace(options.Pace == paceHuman)
	return session
}

func newGeckoSession(parent context.Context, options serveOptions, launched *launch, wsURL string, browserName string, browserPID int) (*Session, error) {
	ownTab := options.Target == "" && options.Wanted == ""
	session := startSession(options, launched, browserName, browserPID, ownTab)
	driven, err := newGecko(parent, session, wsURL, options)
	if err != nil {
		return nil, err
	}
	session.driver = driven
	session.cancel = driven.b.close
	session.context = cdp.BrowserContextID(driven.user)
	if launched == nil && !ownTab {
		var metrics []float64
		if err := session.pageEval("[innerWidth, innerHeight, devicePixelRatio]", &metrics); err == nil && len(metrics) == 3 {
			session.width, session.height, session.scale = int(metrics[0]), int(metrics[1]), metrics[2]
			session.scaleDefault = false
		}
	}
	if err := session.prepare(launched != nil || ownTab); err != nil {
		session.close(false)
		return nil, err
	}
	return session, nil
}

func (s *Session) shared() bool {
	if driven, ok := s.driver.(*gecko); ok {
		return driven.b.dependents() > 0
	}
	return false
}

func epochTime(stamp cdp.TimeSinceEpoch) time.Time {
	seconds := float64(stamp)
	return time.Unix(int64(seconds), int64((seconds-math.Floor(seconds))*1e9))
}

func epochOf(at time.Time) cdp.TimeSinceEpoch {
	return cdp.TimeSinceEpoch(float64(at.UnixNano()) / 1e9)
}

func socketPayload(frame *network.WebSocketFrame) string {
	if frame.Opcode == 1 {
		return string(frame.PayloadData)
	}
	return base64.StdEncoding.EncodeToString(frame.PayloadData)
}
