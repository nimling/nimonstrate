package nimonstrate

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"github.com/nimling/nimbody/v2/cli"
)

type handle struct {
	object runtime.RemoteObjectID
	node   cdp.BackendNodeID
	shared string
	frame  string
}

type driver interface {
	tab() string
	gone() bool
	prepare(sized bool) error
	ensureWorld() error
	eval(expression string) (json.RawMessage, error)
	evaluate(expression string) (json.RawMessage, string, error)
	frameEval(frame string, expression string) (json.RawMessage, error)
	childFrame(frame string, owner string) (string, error)
	element(frame string, target string) (handle, bool, error)
	callOn(target handle, function string, args ...any) (json.RawMessage, error)
	release(target handle)
	setFiles(target handle, files []string) error
	mouse(kind mouseKind, x float64, y float64, button input.MouseButton, count int64, modifiers keyModifier) error
	wheel(x float64, y float64, dx float64, dy float64) error
	touch(x float64, y float64) error
	insertText(text string) error
	key(key string, modifiers []keyModifier) error
	keyDown(key string, modifiers []keyModifier) error
	keyUp(key string, modifiers []keyModifier) error
	navigate(url string) error
	history(step int64) error
	pageInfo() (string, string)
	capture(clip *box, beyond bool) ([]byte, error)
	dialog(accept bool, text string) error
	metrics(width int, height int, scale float64) error
	media(features []*emulation.MediaFeature) error
	emulate(next emulateRequest, previous emulateRequest) error
	tabs() ([]tab, error)
	useTab(id string) error
	openTab(url string) (string, error)
	closeTab(id string) error
	requestBody(id network.RequestID) (string, error)
	responseBody(id network.RequestID) (string, error)
	intercept(on bool) error
	continueRequest(id fetch.RequestID, override requestOverrides)
	failRequest(id fetch.RequestID, reason network.ErrorReason)
	fulfillRequest(id fetch.RequestID, status int, headers []*fetch.HeaderEntry, body []byte)
	chooser(on bool) error
	expose() error
	visit(origin string, expression string) (json.RawMessage, error)
	cookies() ([]*network.Cookie, error)
	setCookies(params []*network.CookieParam) error
	clearCookies() error
	clearOrigin(origin string) error
	addScript(source string) (string, error)
	removeScript(id string) error
	screencast(on bool) error
	downloads(dir string) error
	binding(name string, on bool) error
	close(withBrowser bool)
}
type chromium struct {
	s      *Session
	mu     sync.Mutex
	worlds map[string]frameWorld
}

type endpoint struct {
	ctx     context.Context
	session cdp.Session
}

type frameWorld struct {
	at    endpoint
	world runtime.ExecutionContextID
}

type grantPermissionsParams struct {
	Permissions      []browser.PermissionType `json:"permissions"`
	BrowserContextID cdp.BrowserContextID     `json:"browserContextId,omitempty,omitzero"`
}

type emulateNetworkConditionsParams struct {
	Offline            bool    `json:"offline"`
	Latency            float64 `json:"latency"`
	DownloadThroughput float64 `json:"downloadThroughput"`
	UploadThroughput   float64 `json:"uploadThroughput"`
}

var (
	grantPermissions         = cdp.Command[grantPermissionsParams, cdp.Empty]{Method: "Browser.grantPermissions"}
	emulateNetworkConditions = cdp.Command[emulateNetworkConditionsParams, cdp.Empty]{Method: "Network.emulateNetworkConditions"}
)

func relay[P, R any](at endpoint, command cdp.Command[P, R], params P) (R, error) {
	return cdp.Call(at.ctx, at.session, command, params)
}

func perform[P any](at endpoint, command cdp.Command[P, cdp.Empty], params P) error {
	_, err := cdp.Call(at.ctx, at.session, command, params)
	return err
}

func evaluateIn(at endpoint, params runtime.EvaluateParams) (*runtime.RemoteObject, *runtime.ExceptionDetails, error) {
	result, err := relay(at, runtime.Evaluate, params)
	return result.Result, result.ExceptionDetails, err
}

func (c *chromium) executor() endpoint {
	return endpoint{ctx: c.s.ctx, session: chromedp.FromContext(c.s.ctx).Target}
}

func (c *chromium) browserExecutor() endpoint {
	return endpoint{ctx: c.s.ctx, session: chromedp.FromContext(c.s.ctx).Browser}
}

func (c *chromium) tab() string {
	return string(chromedp.FromContext(c.s.ctx).Target.TargetID)
}

func (c *chromium) gone() bool {
	select {
	case <-c.s.ctx.Done():
		return true
	default:
		return false
	}
}

func (c *chromium) prepare(sized bool) error {
	s := c.s
	at := c.executor()
	err := func() error {
		if sized {
			if err := perform(at, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{Width: int64(s.width), Height: int64(s.height), DeviceScaleFactor: s.scale}); err != nil {
				return err
			}
			if err := perform(at, emulation.SetFocusEmulationEnabled, emulation.SetFocusEmulationEnabledParams{Enabled: true}); err != nil {
				return err
			}
		}
		if _, err := relay(at, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: overlayBootstrap(), WorldName: worldName}); err != nil {
			return err
		}
		return perform(at, page.SetLifecycleEventsEnabled, page.SetLifecycleEventsEnabledParams{Enabled: true})
	}()
	if err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not prepare the page", Cause: err}
	}
	return c.ensureWorld()
}

func (c *chromium) mainFrame() (cdp.FrameID, error) {
	s := c.s
	s.mu.Lock()
	frame := s.frame
	s.mu.Unlock()
	if frame != "" {
		return frame, nil
	}
	tree, err := relay(c.executor(), page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.frame = tree.FrameTree.Frame.ID
	s.mu.Unlock()
	return tree.FrameTree.Frame.ID, nil
}

func (c *chromium) isolatedWorld(at endpoint, frame cdp.FrameID) (runtime.ExecutionContextID, error) {
	created, err := relay(at, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{FrameID: frame, WorldName: worldName, GrantUniveralAccess: new(true)})
	return created.ExecutionContextID, err
}

func (c *chromium) ensureWorld() error {
	s := c.s
	s.mu.Lock()
	world := s.world
	s.mu.Unlock()
	if world != 0 {
		if _, err := c.eval("__nimonstrate.version"); err == nil {
			return nil
		}
	}
	frame, err := c.mainFrame()
	if err != nil {
		return err
	}
	id, err := c.isolatedWorld(c.executor(), frame)
	if err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not create the overlay world", Cause: err}
	}
	s.mu.Lock()
	s.world = id
	s.mu.Unlock()
	if _, err := c.eval(overlayBootstrap()); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not inject the overlay", Cause: err}
	}
	return nil
}

func (c *chromium) eval(expression string) (json.RawMessage, error) {
	s := c.s
	s.mu.Lock()
	world := s.world
	s.mu.Unlock()
	if world == 0 {
		return nil, cli.Refused("the overlay world is not ready", "")
	}
	result, exception, err := evaluateIn(c.executor(), runtime.EvaluateParams{Expression: expression, ContextID: world, ReturnByValue: new(true), AwaitPromise: new(true)})
	if err != nil {
		return nil, err
	}
	if exception != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exceptionText(exception)}
	}
	if result == nil {
		return nil, nil
	}
	return json.RawMessage(result.Value), nil
}

func (c *chromium) evaluate(expression string) (json.RawMessage, string, error) {
	result, exception, err := evaluateIn(c.executor(), runtime.EvaluateParams{Expression: expression, ReturnByValue: new(true), AwaitPromise: new(true)})
	if err != nil {
		return nil, "", err
	}
	if exception != nil {
		return nil, exceptionText(exception), nil
	}
	if result == nil {
		return nil, "", nil
	}
	return json.RawMessage(result.Value), "", nil
}

func (c *chromium) frameWorld(frame string) (frameWorld, error) {
	if frame == "" {
		if err := c.ensureWorld(); err != nil {
			return frameWorld{}, err
		}
		c.s.mu.Lock()
		world := c.s.world
		c.s.mu.Unlock()
		return frameWorld{at: c.executor(), world: world}, nil
	}
	c.mu.Lock()
	known, found := c.worlds[frame]
	c.mu.Unlock()
	if found {
		if _, _, err := evaluateIn(known.at, runtime.EvaluateParams{Expression: "__nimonstrate.version", ContextID: known.world}); err == nil {
			return known, nil
		}
	}
	at := c.executor()
	world, err := c.isolatedWorld(at, cdp.FrameID(frame))
	if err != nil {
		child, _ := chromedp.NewContext(c.s.ctx, chromedp.WithTargetID(target.ID(frame)))
		if err := chromedp.Do(child); err != nil {
			return frameWorld{}, &cli.Error{Code: cli.ExitFailure, Message: "could not attach to the frame", Cause: err}
		}
		at = endpoint{ctx: child, session: chromedp.FromContext(child).Target}
		if world, err = c.isolatedWorld(at, cdp.FrameID(frame)); err != nil {
			return frameWorld{}, &cli.Error{Code: cli.ExitFailure, Message: "could not create the overlay world in the frame", Cause: err}
		}
	}
	_, exception, err := evaluateIn(at, runtime.EvaluateParams{Expression: overlayBootstrap() + "__nimonstrate.show(false);", ContextID: world})
	if err != nil || exception != nil {
		return frameWorld{}, &cli.Error{Code: cli.ExitFailure, Message: "could not inject the overlay into the frame", Cause: err}
	}
	known = frameWorld{at: at, world: world}
	c.mu.Lock()
	if c.worlds == nil {
		c.worlds = map[string]frameWorld{}
	}
	c.worlds[frame] = known
	c.mu.Unlock()
	return known, nil
}

func (c *chromium) frameEval(frame string, expression string) (json.RawMessage, error) {
	if frame == "" {
		return c.eval(expression)
	}
	world, err := c.frameWorld(frame)
	if err != nil {
		return nil, err
	}
	result, exception, err := evaluateIn(world.at, runtime.EvaluateParams{Expression: expression, ContextID: world.world, ReturnByValue: new(true), AwaitPromise: new(true)})
	if err != nil {
		return nil, err
	}
	if exception != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exceptionText(exception)}
	}
	if result == nil {
		return nil, nil
	}
	return json.RawMessage(result.Value), nil
}

func (c *chromium) childFrame(frame string, owner string) (string, error) {
	world, err := c.frameWorld(frame)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(owner)
	if err != nil {
		return "", err
	}
	result, exception, err := evaluateIn(world.at, runtime.EvaluateParams{Expression: "__nimonstrate.element(" + string(raw) + ")", ContextID: world.world})
	if err != nil {
		return "", err
	}
	if exception != nil {
		return "", &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exceptionText(exception)}
	}
	if result == nil || result.ObjectID == "" {
		return "", cli.Refused("nothing on the page matches "+owner, "")
	}
	described, err := relay(world.at, dom.DescribeNode, dom.DescribeNodeParams{ObjectID: result.ObjectID})
	_ = perform(world.at, runtime.ReleaseObject, runtime.ReleaseObjectParams{ObjectID: result.ObjectID})
	if err != nil {
		return "", err
	}
	node := described.Node
	if node.FrameID == "" {
		return "", cli.Refused(owner+" resolved to <"+strings.ToLower(node.NodeName)+">, <iframe> was expected", "")
	}
	return string(node.FrameID), nil
}

func (c *chromium) element(frame string, target string) (handle, bool, error) {
	raw, err := json.Marshal(target)
	if err != nil {
		return handle{}, false, err
	}
	world, err := c.frameWorld(frame)
	if err != nil {
		return handle{}, false, err
	}
	at := world.at
	result, exception, err := evaluateIn(at, runtime.EvaluateParams{Expression: "__nimonstrate.element(" + string(raw) + ")", ContextID: world.world})
	if err != nil {
		return handle{}, false, err
	}
	if exception != nil {
		return handle{}, false, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exceptionText(exception)}
	}
	if result == nil || result.ObjectID == "" {
		return handle{}, false, nil
	}
	described, err := relay(at, dom.DescribeNode, dom.DescribeNodeParams{ObjectID: result.ObjectID})
	_ = perform(at, runtime.ReleaseObject, runtime.ReleaseObjectParams{ObjectID: result.ObjectID})
	if err != nil {
		return handle{}, false, err
	}
	main, err := relay(at, dom.ResolveNode, dom.ResolveNodeParams{BackendNodeID: described.Node.BackendNodeID})
	if err != nil {
		return handle{}, false, err
	}
	return handle{object: main.Object.ObjectID, node: described.Node.BackendNodeID, frame: frame}, true, nil
}

func (c *chromium) handleExecutor(target handle) endpoint {
	if target.frame == "" {
		return c.executor()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if known, found := c.worlds[target.frame]; found {
		return known.at
	}
	return c.executor()
}

func (c *chromium) callOn(target handle, function string, args ...any) (json.RawMessage, error) {
	params := runtime.CallFunctionOnParams{FunctionDeclaration: function, ObjectID: target.object, ReturnByValue: new(true), AwaitPromise: new(true)}
	for _, arg := range args {
		raw, err := json.Marshal(arg)
		if err != nil {
			return nil, err
		}
		params.Arguments = append(params.Arguments, &runtime.CallArgument{Value: raw})
	}
	called, err := relay(c.handleExecutor(target), runtime.CallFunctionOn, params)
	if err != nil {
		return nil, err
	}
	if called.ExceptionDetails != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "the function threw: " + exceptionText(called.ExceptionDetails)}
	}
	if called.Result == nil || len(called.Result.Value) == 0 {
		return json.RawMessage("null"), nil
	}
	return json.RawMessage(called.Result.Value), nil
}

func (c *chromium) release(target handle) {
	_ = perform(c.handleExecutor(target), runtime.ReleaseObject, runtime.ReleaseObjectParams{ObjectID: target.object})
}

func (c *chromium) setFiles(target handle, files []string) error {
	return perform(c.handleExecutor(target), dom.SetFileInputFiles, dom.SetFileInputFilesParams{Files: files, BackendNodeID: target.node})
}

func (c *chromium) mouse(kind mouseKind, x float64, y float64, button input.MouseButton, count int64, modifiers keyModifier) error {
	params := input.DispatchMouseEventParams{Type: kind, X: x, Y: y, Button: button, Modifiers: int64(modifiers)}
	if count > 0 {
		params.ClickCount = count
	}
	if kind == mouseMoved && button != input.MouseButtonNone {
		params.Buttons = 1
	}
	return perform(c.executor(), input.DispatchMouseEvent, params)
}

// wheelParams carries both deltas of a wheel event even when one is zero: the
// generated params leave a zero delta out, and the browser refuses a wheel
// event that lacks either.
type wheelParams struct {
	Type   input.DispatchMouseEventType `json:"type"`
	X      float64                      `json:"x"`
	Y      float64                      `json:"y"`
	DeltaX float64                      `json:"deltaX"`
	DeltaY float64                      `json:"deltaY"`
}

var dispatchWheel = cdp.Command[wheelParams, cdp.Empty]{Method: input.CommandDispatchMouseEvent}

func (c *chromium) wheel(x float64, y float64, dx float64, dy float64) error {
	return perform(c.executor(), dispatchWheel, wheelParams{Type: mouseWheel, X: x, Y: y, DeltaX: dx, DeltaY: dy})
}

func (c *chromium) touch(x float64, y float64) error {
	if err := perform(c.executor(), input.DispatchTouchEvent, input.DispatchTouchEventParams{Type: input.DispatchTouchEventTypeTouchStart, TouchPoints: []*input.TouchPoint{{X: x, Y: y}}}); err != nil {
		return err
	}
	return perform(c.executor(), input.DispatchTouchEvent, input.DispatchTouchEventParams{Type: input.DispatchTouchEventTypeTouchEnd, TouchPoints: []*input.TouchPoint{}})
}

func (c *chromium) insertText(text string) error {
	return perform(c.executor(), input.InsertText, input.InsertTextParams{Text: text})
}

func chromedpModifiers(modifiers []keyModifier) []chromedp.Modifier {
	out := make([]chromedp.Modifier, 0, len(modifiers))
	for _, modifier := range modifiers {
		out = append(out, chromedp.Modifier(modifier))
	}
	return out
}

func (c *chromium) key(key string, modifiers []keyModifier) error {
	return chromedp.Do(c.s.ctx, chromedp.KeyEvent(key, chromedp.KeyModifiers(chromedpModifiers(modifiers)...)))
}

func (c *chromium) keyPhase(key string, modifiers []keyModifier, down bool) error {
	for _, r := range key {
		for _, event := range kb.Encode(r) {
			if (event.Type == kb.KeyUp) == down {
				continue
			}
			for _, modifier := range modifiers {
				event.Modifiers |= int64(modifier)
			}
			if err := perform(c.executor(), input.DispatchKeyEvent, *event); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *chromium) keyDown(key string, modifiers []keyModifier) error {
	return c.keyPhase(key, modifiers, true)
}

func (c *chromium) keyUp(key string, modifiers []keyModifier) error {
	return c.keyPhase(key, modifiers, false)
}

func (c *chromium) navigate(url string) error {
	return chromedp.Do(c.s.ctx, chromedp.Navigate(url))
}

func (c *chromium) history(step int64) error {
	at := c.executor()
	if step == 0 {
		return perform(at, page.Reload, page.ReloadParams{})
	}
	history, err := relay(at, page.GetNavigationHistory, cdp.Empty{})
	if err != nil {
		return err
	}
	next := history.CurrentIndex + step
	if next < 0 || next >= int64(len(history.Entries)) {
		return errNoHistory
	}
	return perform(at, page.NavigateToHistoryEntry, page.NavigateToHistoryEntryParams{EntryID: history.Entries[next].ID})
}

func (c *chromium) pageInfo() (string, string) {
	url, err := chromedp.Run(c.s.ctx, chromedp.Location())
	if err != nil {
		return "", ""
	}
	title, _ := chromedp.Run(c.s.ctx, chromedp.Title())
	return url, title
}

func (c *chromium) capture(clip *box, beyond bool) ([]byte, error) {
	params := page.CaptureScreenshotParams{Format: page.CaptureScreenshotFormatPng}
	if beyond {
		params.CaptureBeyondViewport = new(true)
	}
	if clip != nil {
		params.Clip = &page.Viewport{X: clip.X, Y: clip.Y, Width: clip.W, Height: clip.H, Scale: 1}
	}
	shot, err := relay(c.executor(), page.CaptureScreenshot, params)
	return shot.Data, err
}

func (c *chromium) dialog(accept bool, text string) error {
	return perform(c.executor(), page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: accept, PromptText: text})
}

func (c *chromium) metrics(width int, height int, scale float64) error {
	if width == 0 {
		return perform(c.executor(), emulation.ClearDeviceMetricsOverride, cdp.Empty{})
	}
	c.s.mu.Lock()
	mobile, screen := c.s.mobile, c.s.screen
	c.s.mu.Unlock()
	params := emulation.SetDeviceMetricsOverrideParams{Width: int64(width), Height: int64(height), DeviceScaleFactor: scale, Mobile: mobile}
	orientation := &emulation.ScreenOrientation{Type: emulation.ScreenOrientationTypeLandscapePrimary}
	if screen != nil {
		params.ScreenWidth, params.ScreenHeight = int64(screen.Width), int64(screen.Height)
		if mobile && screen.Width <= screen.Height {
			orientation = &emulation.ScreenOrientation{Type: emulation.ScreenOrientationTypePortraitPrimary}
		}
		if mobile && screen.Width > screen.Height {
			orientation = &emulation.ScreenOrientation{Type: emulation.ScreenOrientationTypeLandscapePrimary, Angle: 90}
		}
	}
	params.ScreenOrientation = orientation
	return perform(c.executor(), emulation.SetDeviceMetricsOverride, params)
}

func (c *chromium) media(features []*emulation.MediaFeature) error {
	return perform(c.executor(), emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: features})
}

func (c *chromium) emulate(next emulateRequest, previous emulateRequest) error {
	executor := c.executor()
	changed := func(pick func(emulateRequest) any) bool {
		return !reflect.DeepEqual(pick(next), pick(previous))
	}
	var steps []func() error
	if changed(func(r emulateRequest) any { return [2]string{r.UserAgent, r.Locale} }) {
		steps = append(steps, func() error {
			return perform(executor, emulation.SetUserAgentOverride, emulation.SetUserAgentOverrideParams{UserAgent: next.UserAgent, AcceptLanguage: next.Locale})
		})
	}
	if changed(func(r emulateRequest) any { return r.Locale }) {
		steps = append(steps, func() error {
			return perform(executor, emulation.SetLocaleOverride, emulation.SetLocaleOverrideParams{Locale: next.Locale})
		})
	}
	if changed(func(r emulateRequest) any { return r.TimezoneID }) {
		steps = append(steps, func() error {
			return perform(executor, emulation.SetTimezoneOverride, emulation.SetTimezoneOverrideParams{TimezoneID: next.TimezoneID})
		})
	}
	if changed(func(r emulateRequest) any { return r.Geolocation }) {
		steps = append(steps, func() error {
			if next.Geolocation == nil {
				return perform(executor, emulation.ClearGeolocationOverride, cdp.Empty{})
			}
			return perform(executor, emulation.SetGeolocationOverride, emulation.SetGeolocationOverrideParams{Latitude: &next.Geolocation.Latitude, Longitude: &next.Geolocation.Longitude, Accuracy: &next.Geolocation.Accuracy})
		})
	}
	if changed(func(r emulateRequest) any { return r.Permissions }) {
		steps = append(steps, func() error {
			if err := perform(c.browserExecutor(), browser.ResetPermissions, browser.ResetPermissionsParams{BrowserContextID: c.s.context}); err != nil {
				return err
			}
			mapped, err := protocolPermissions(next.Permissions)
			if err != nil || len(mapped) == 0 {
				return err
			}
			permissions := make([]browser.PermissionType, 0, len(mapped))
			for _, one := range mapped {
				permissions = append(permissions, browser.PermissionType(one))
			}
			return perform(c.browserExecutor(), grantPermissions, grantPermissionsParams{Permissions: permissions, BrowserContextID: c.s.context})
		})
	}
	if changed(func(r emulateRequest) any { return flagOf(r.Offline) }) {
		steps = append(steps, func() error {
			return perform(executor, emulateNetworkConditions, emulateNetworkConditionsParams{Offline: flagOf(next.Offline), DownloadThroughput: -1, UploadThroughput: -1})
		})
	}
	if changed(func(r emulateRequest) any { return r.ExtraHTTPHeaders }) {
		steps = append(steps, func() error {
			headers := network.Headers{}
			for name, value := range next.ExtraHTTPHeaders {
				headers[name] = value
			}
			return perform(executor, network.SetExtraHTTPHeaders, network.SetExtraHTTPHeadersParams{Headers: headers})
		})
	}
	if changed(func(r emulateRequest) any { return r.JavaScriptEnabled == nil || *r.JavaScriptEnabled }) {
		steps = append(steps, func() error {
			return perform(executor, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: next.JavaScriptEnabled != nil && !*next.JavaScriptEnabled})
		})
	}
	if changed(func(r emulateRequest) any { return flagOf(r.HasTouch) }) {
		steps = append(steps, func() error {
			return perform(executor, emulation.SetTouchEmulationEnabled, emulation.SetTouchEmulationEnabledParams{Enabled: flagOf(next.HasTouch)})
		})
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return &cli.Error{Code: cli.ExitFailure, Message: "could not emulate the context options", Cause: err}
		}
	}
	return nil
}

func (c *chromium) tabs() ([]tab, error) {
	s := c.s
	listed, err := relay(c.browserExecutor(), target.GetTargets, target.GetTargetsParams{})
	if err != nil {
		return nil, err
	}
	infos := listed.TargetInfos
	current := chromedp.FromContext(s.ctx).Target.TargetID
	s.mu.Lock()
	if s.owned == nil {
		s.owned = map[target.ID]bool{}
	}
	s.owned[current] = true
	for grown := true; grown; {
		grown = false
		for _, info := range infos {
			if info.Type == "page" && !s.owned[info.TargetID] && s.owned[info.OpenerID] {
				s.owned[info.TargetID] = true
				grown = true
			}
		}
	}
	owned := s.owned
	s.mu.Unlock()
	out := []tab{}
	for _, info := range infos {
		if info.Type != "page" || !owned[info.TargetID] {
			continue
		}
		out = append(out, tab{Index: len(out) + 1, ID: string(info.TargetID), URL: info.URL, Title: info.Title, Current: info.TargetID == current})
	}
	return out, nil
}

func (c *chromium) useTab(id string) error {
	s := c.s
	next, _ := chromedp.NewContext(s.ctx, chromedp.WithTargetID(target.ID(id)))
	if err := chromedp.Do(next); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not attach to the tab", Cause: err}
	}
	s.mu.Lock()
	s.ctx = next
	s.world = 0
	s.frame = ""
	s.mu.Unlock()
	c.listen()
	if err := perform(c.browserExecutor(), target.ActivateTarget, target.ActivateTargetParams{TargetID: target.ID(id)}); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not bring the tab forward", Cause: err}
	}
	return c.prepare(false)
}

func (c *chromium) openTab(url string) (string, error) {
	created, err := relay(c.browserExecutor(), target.CreateTarget, target.CreateTargetParams{URL: url, Background: new(true), BrowserContextID: c.s.context})
	return string(created.TargetID), err
}

func (c *chromium) closeTab(id string) error {
	return perform(c.browserExecutor(), target.CloseTarget, target.CloseTargetParams{TargetID: target.ID(id)})
}

func (c *chromium) requestBody(id network.RequestID) (string, error) {
	data, err := relay(c.executor(), network.GetRequestPostData, network.GetRequestPostDataParams{RequestID: id})
	return string(data.PostData), err
}

func (c *chromium) responseBody(id network.RequestID) (string, error) {
	data, err := relay(c.executor(), network.GetResponseBody, network.GetResponseBodyParams{RequestID: id})
	return string(data.Body), err
}

func (c *chromium) intercept(on bool) error {
	if !on {
		return perform(c.executor(), fetch.Disable, cdp.Empty{})
	}
	c.s.mu.Lock()
	auth := c.s.emulated.HTTPCredentials != nil
	c.s.mu.Unlock()
	return perform(c.executor(), fetch.Enable, fetch.EnableParams{HandleAuthRequests: &auth, Patterns: []*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}})
}

func (c *chromium) continueRequest(id fetch.RequestID, override requestOverrides) {
	params := fetch.ContinueRequestParams{RequestID: id, URL: override.URL, Method: override.Method}
	if override.Headers != nil {
		params.Headers = headerEntries(override.Headers)
	}
	if override.PostData != nil {
		params.PostData = []byte(*override.PostData)
	}
	_ = perform(c.executor(), fetch.ContinueRequest, params)
}

func (c *chromium) failRequest(id fetch.RequestID, reason network.ErrorReason) {
	_ = perform(c.executor(), fetch.FailRequest, fetch.FailRequestParams{RequestID: id, ErrorReason: reason})
}

func (c *chromium) fulfillRequest(id fetch.RequestID, status int, headers []*fetch.HeaderEntry, body []byte) {
	_ = perform(c.executor(), fetch.FulfillRequest, fetch.FulfillRequestParams{RequestID: id, ResponseCode: int64(status), ResponseHeaders: headers, Body: body})
}

func (c *chromium) auth(id fetch.RequestID, answer string, username string, password string) {
	response := &fetch.AuthChallengeResponse{Response: fetch.AuthChallengeResponseResponse(answer)}
	if answer == authProvide {
		response.Username, response.Password = username, password
	}
	_ = perform(c.executor(), fetch.ContinueWithAuth, fetch.ContinueWithAuthParams{RequestID: id, AuthChallengeResponse: response})
}

func (c *chromium) chooser(on bool) error {
	return perform(c.executor(), page.SetInterceptFileChooserDialog, page.SetInterceptFileChooserDialogParams{Enabled: on})
}

func (c *chromium) expose() error {
	return perform(c.executor(), runtime.AddBinding, runtime.AddBindingParams{Name: exposeBinding})
}

func (c *chromium) visit(origin string, expression string) (json.RawMessage, error) {
	created, err := relay(c.browserExecutor(), target.CreateTarget, target.CreateTargetParams{URL: "about:blank", Background: new(true), BrowserContextID: c.s.context})
	if err != nil {
		return nil, err
	}
	id := created.TargetID
	defer func() { _ = perform(c.browserExecutor(), target.CloseTarget, target.CloseTargetParams{TargetID: id}) }()
	helper, cancel := chromedp.NewContext(c.s.ctx, chromedp.WithTargetID(id))
	defer cancel()
	if err := chromedp.Listen(helper, func(ev any) {
		if paused, ok := ev.(*fetch.EventRequestPaused); ok {
			go func() {
				_ = perform(endpoint{ctx: helper, session: chromedp.FromContext(helper).Target}, fetch.FulfillRequest, fetch.FulfillRequestParams{RequestID: paused.RequestID, ResponseCode: 200, ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}}, Body: []byte("<html></html>")})
			}()
		}
	}); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	err = chromedp.Do(helper,
		chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
			return perform(endpoint{ctx: ctx, session: t}, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*", ResourceType: network.ResourceTypeDocument, RequestStage: fetch.RequestStageRequest}}})
		}),
		chromedp.Navigate(origin),
		chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
			result, exception, err := evaluateIn(endpoint{ctx: ctx, session: t}, runtime.EvaluateParams{Expression: expression, ReturnByValue: new(true), AwaitPromise: new(true)})
			if err != nil {
				return err
			}
			if exception != nil {
				return &cli.Error{Code: cli.ExitFailure, Message: origin + ": " + exceptionText(exception)}
			}
			if result != nil {
				raw = json.RawMessage(result.Value)
			}
			return nil
		}),
	)
	return raw, err
}

func (c *chromium) cookies() ([]*network.Cookie, error) {
	got, err := relay(c.browserExecutor(), storage.GetCookies, storage.GetCookiesParams{BrowserContextID: c.s.context})
	return got.Cookies, err
}

func (c *chromium) setCookies(params []*network.CookieParam) error {
	return perform(c.browserExecutor(), storage.SetCookies, storage.SetCookiesParams{Cookies: params, BrowserContextID: c.s.context})
}

func (c *chromium) clearCookies() error {
	return perform(c.browserExecutor(), storage.ClearCookies, storage.ClearCookiesParams{BrowserContextID: c.s.context})
}

func (c *chromium) clearOrigin(origin string) error {
	return perform(c.executor(), storage.ClearDataForOrigin, storage.ClearDataForOriginParams{Origin: origin, StorageTypes: "all"})
}

func (c *chromium) addScript(source string) (string, error) {
	added, err := relay(c.executor(), page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: source})
	return string(added.Identifier), err
}

func (c *chromium) removeScript(id string) error {
	return perform(c.executor(), page.RemoveScriptToEvaluateOnNewDocument, page.RemoveScriptToEvaluateOnNewDocumentParams{Identifier: page.ScriptIdentifier(id)})
}

func (c *chromium) screencast(on bool) error {
	s := c.s
	if !on {
		return perform(c.executor(), page.StopScreencast, cdp.Empty{})
	}
	quality := int64(85)
	return perform(c.executor(), page.StartScreencast, page.StartScreencastParams{
		Format:        page.StartScreencastFormatJpeg,
		Quality:       &quality,
		MaxWidth:      int64(float64(s.width) * s.scale),
		MaxHeight:     int64(float64(s.height) * s.scale),
		EveryNthFrame: 1,
	})
}

func (c *chromium) downloads(dir string) error {
	return perform(c.browserExecutor(), browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow, DownloadPath: dir, EventsEnabled: new(true)})
}

func (c *chromium) binding(name string, on bool) error {
	if on {
		return perform(c.executor(), runtime.AddBinding, runtime.AddBindingParams{Name: name, ExecutionContextName: worldName})
	}
	return perform(c.executor(), runtime.RemoveBinding, runtime.RemoveBindingParams{Name: name})
}

func (c *chromium) close(withBrowser bool) {
	s := c.s
	if !s.ownTab {
		return
	}
	if withBrowser {
		_ = perform(c.browserExecutor(), browser.Close, cdp.Empty{})
		return
	}
	switch {
	case s.context != "":
		_ = perform(c.browserExecutor(), target.DisposeBrowserContext, target.DisposeBrowserContextParams{BrowserContextID: s.context})
	case s.closeTab:
		_ = perform(c.executor(), page.Close, cdp.Empty{})
	default:
		_ = perform(c.executor(), emulation.ClearDeviceMetricsOverride, cdp.Empty{})
	}
}
