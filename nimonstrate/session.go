package nimonstrate

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/nimling/nimbody/cli"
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
	name       string
	browser    string
	mode       string
	speed      float64
	instant    bool
	typing     time.Duration
	settleBy   time.Duration
	hold       time.Duration
	launch     *launch
	ctx        context.Context
	cancel     context.CancelFunc
	width      int
	height     int
	scale      float64
	headless   bool
	ownTab     bool
	closeTab   bool
	human      bool
	recordPace bool
	context    cdp.BrowserContextID
	browserPID int

	mu          sync.Mutex
	world       runtime.ExecutionContextID
	frame       cdp.FrameID
	cursorX     float64
	cursorY     float64
	console     []logLine
	requests    []logLine
	apis        []apiCall
	exchanges   []*exchange
	exchangeSeq int
	postSteps   []string
	actionSeq   int
	routes      []routeRule
	fetching    bool
	origins     map[string]bool
	codegen     bool
	injected    []page.ScriptIdentifier
	downloads   []downloadRecord
	owned       map[target.ID]bool
	beganDL     map[string]downloadRecord
	dialog      string
	recorder    *recorder
	refs        int
	lastSnap    string
	snapHits    []hit
	loaded      chan struct{}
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
	ownTab := options.Target == ""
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
	allocCtx, allocCancel := chromedp.NewRemoteAllocator(parent, wsURL, chromedp.NoModifyURL)
	var contextOptions []chromedp.ContextOption
	if options.Target != "" {
		contextOptions = append(contextOptions, chromedp.WithTargetID(target.ID(options.Target)))
	}
	ctx, cancel := chromedp.NewContext(allocCtx, contextOptions...)
	stop := func() { allocCancel(); cancel() }
	browserName, browserPID := options.Browser, options.BrowserPID
	if launched != nil {
		browserName, browserPID = launched.name, launched.cmd.Process.Pid
	}
	session := &Session{
		name:     options.Session,
		browser:  browserName,
		launch:   launched,
		ctx:      ctx,
		cancel:   stop,
		width:    options.Width,
		height:   options.Height,
		scale:    options.Scale,
		headless: options.Headless,
		ownTab:   ownTab,
		closeTab: closeTab,
		context:  browserContext,
		mode:     modeWrite,
		speed:    settingFloat("NIMON_CURSOR_SPEED", 1),
		typing:   settingDuration("NIMON_TYPING_DELAY", 40*time.Millisecond),
		settleBy: settingDuration("NIMON_SETTLE", 4*time.Second),
		hold:     settingDuration("NIMON_RECORD_HOLD", 400*time.Millisecond),
		loaded:   make(chan struct{}, 1),
	}
	session.browserPID = browserPID
	session.applyPace(options.Pace == paceHuman)
	if err := chromedp.Run(ctx); err != nil {
		session.cancel()
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not attach to the browser", Cause: err}
	}
	session.listen()
	if options.Focus {
		_ = target.ActivateTarget(target.ID(options.Target)).Do(session.browserExecutor())
	}
	if launched == nil && !ownTab {
		var metrics []float64
		if err := chromedp.Run(ctx, chromedp.Evaluate("[innerWidth, innerHeight, devicePixelRatio]", &metrics)); err == nil && len(metrics) == 3 {
			session.width, session.height, session.scale = int(metrics[0]), int(metrics[1]), metrics[2]
		}
	}
	if err := session.prepare(launched != nil || ownTab); err != nil {
		session.cancel()
		return nil, err
	}
	ready = true
	return session, nil
}

func (s *Session) prepare(sized bool) error {
	var steps []chromedp.Action
	if sized {
		steps = append(steps, emulation.SetDeviceMetricsOverride(int64(s.width), int64(s.height), s.scale, false))
		steps = append(steps, emulation.SetFocusEmulationEnabled(true))
	}
	if err := chromedp.Run(s.ctx, append(steps,
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(overlayBootstrap()).WithWorldName(worldName).Do(ctx)
			return err
		}),
		page.SetLifecycleEventsEnabled(true),
	)...); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not prepare the page", Cause: err}
	}
	return s.ensureWorld()
}

func (s *Session) listen() {
	owner := s.ctx
	chromedp.ListenTarget(s.ctx, func(ev any) {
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
			s.onFrame(event)
		case *fetch.EventRequestPaused:
			go s.onPaused(event)
		case *runtime.EventBindingCalled:
			if event.Name == codegenBinding {
				go s.onCodegen(event.Payload)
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

func (s *Session) mainFrame() (cdp.FrameID, error) {
	s.mu.Lock()
	frame := s.frame
	s.mu.Unlock()
	if frame != "" {
		return frame, nil
	}
	tree, err := page.GetFrameTree().Do(cdp.WithExecutor(s.ctx, chromedp.FromContext(s.ctx).Target))
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.frame = tree.Frame.ID
	s.mu.Unlock()
	return tree.Frame.ID, nil
}

func (s *Session) ensureWorld() error {
	s.mu.Lock()
	world := s.world
	s.mu.Unlock()
	if world != 0 {
		if _, err := s.eval("__nimonstrate.version"); err == nil {
			return nil
		}
	}
	frame, err := s.mainFrame()
	if err != nil {
		return err
	}
	executor := cdp.WithExecutor(s.ctx, chromedp.FromContext(s.ctx).Target)
	id, err := page.CreateIsolatedWorld(frame).WithWorldName(worldName).WithGrantUniveralAccess(true).Do(executor)
	if err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not create the overlay world", Cause: err}
	}
	s.mu.Lock()
	s.world = id
	s.mu.Unlock()
	if _, err := s.eval(overlayBootstrap()); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not inject the overlay", Cause: err}
	}
	return nil
}

func (s *Session) eval(expression string) (json.RawMessage, error) {
	s.mu.Lock()
	world := s.world
	s.mu.Unlock()
	if world == 0 {
		return nil, cli.Refused("the overlay world is not ready", "")
	}
	executor := cdp.WithExecutor(s.ctx, chromedp.FromContext(s.ctx).Target)
	result, exception, err := runtime.Evaluate(expression).WithContextID(world).WithReturnByValue(true).WithAwaitPromise(true).Do(executor)
	if err != nil {
		return nil, err
	}
	if exception != nil {
		text := exception.Text
		if exception.Exception != nil && exception.Exception.Description != "" {
			text = exception.Exception.Description
		}
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + text}
	}
	if result == nil {
		return nil, nil
	}
	return json.RawMessage(result.Value), nil
}

func (s *Session) overlay(method string, args ...any) (json.RawMessage, error) {
	if err := s.ensureWorld(); err != nil {
		return nil, err
	}
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		raw, err := json.Marshal(arg)
		if err != nil {
			return nil, err
		}
		parts = append(parts, string(raw))
	}
	return s.eval("__nimonstrate." + method + "(" + strings.Join(parts, ",") + ")")
}

func (s *Session) overlayInto(result any, method string, args ...any) error {
	raw, err := s.overlay(method, args...)
	if err != nil {
		return err
	}
	if result == nil || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, result)
}

func (s *Session) pageInfo() (string, string) {
	var url, title string
	_ = chromedp.Run(s.ctx, chromedp.Location(&url), chromedp.Title(&title))
	return url, title
}

func (s *Session) close(withBrowser bool) {
	if s.recorder != nil {
		_ = s.recordStop()
	}
	if !s.ownTab {
		_, _ = s.overlay("show", false)
		s.cancel()
		return
	}
	if !withBrowser {
		switch {
		case s.context != "":
			_ = target.DisposeBrowserContext(s.context).Do(s.browserExecutor())
		case s.closeTab:
			_ = chromedp.Run(s.ctx, page.Close())
		default:
			_ = chromedp.Run(s.ctx, emulation.ClearDeviceMetricsOverride())
			_, _ = s.overlay("show", false)
		}
		s.cancel()
		return
	}
	_ = browser.Close().Do(s.browserExecutor())
	s.cancel()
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
	select {
	case <-s.ctx.Done():
		return true
	default:
	}
	if s.launch == nil {
		return s.browserPID != 0 && !alive(s.browserPID)
	}
	return s.launch.cmd == nil || s.launch.cmd.ProcessState != nil
}

func browserConnection(ctx context.Context, wsURL string) (context.Context, context.CancelFunc, error) {
	ctx, cancel := context.WithCancel(ctx)
	connection, err := chromedp.NewBrowser(ctx, wsURL)
	if err != nil {
		cancel()
		return nil, nil, &cli.Error{Code: cli.ExitFailure, Message: "could not reach the browser", Cause: err}
	}
	return cdp.WithExecutor(ctx, connection), cancel, nil
}

func newTab(ctx context.Context, wsURL string, options serveOptions) (string, cdp.BrowserContextID, bool, error) {
	executor, cancel, err := browserConnection(ctx, wsURL)
	if err != nil {
		return "", "", false, err
	}
	defer cancel()
	targets, err := target.GetTargets().Do(executor)
	if err != nil {
		return "", "", false, err
	}
	private, err := target.GetBrowserContexts().Do(executor)
	if err != nil {
		return "", "", false, err
	}
	var pages []*target.Info
	for _, info := range targets {
		if info.Type == "page" && !slices.Contains(private, info.BrowserContextID) {
			pages = append(pages, info)
		}
	}
	if options.Isolated {
		created, err := target.CreateBrowserContext().Do(executor)
		if err != nil {
			return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a private context in the browser", Cause: err}
		}
		tab, err := target.CreateTarget("about:blank").WithBrowserContextID(created).WithNewWindow(true).WithBackground(true).Do(executor)
		if err != nil {
			return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a tab in the private context", Cause: err}
		}
		return string(tab), created, true, nil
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
	tab, err := target.CreateTarget("about:blank").WithBackground(true).WithNewWindow(len(pages) == 0).Do(executor)
	if err != nil {
		return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a tab in the browser", Cause: err}
	}
	return string(tab), "", options.NewTab, nil
}

func dropTab(wsURL string, tab string, created cdp.BrowserContextID) {
	executor, cancel, err := browserConnection(context.Background(), wsURL)
	if err != nil {
		return
	}
	defer cancel()
	if created != "" {
		_ = target.DisposeBrowserContext(created).Do(executor)
		return
	}
	_ = target.CloseTarget(target.ID(tab)).Do(executor)
}
