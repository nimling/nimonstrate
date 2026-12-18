package nimonstrate

import (
	"context"
	"encoding/base64"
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
	mouse(kind input.MouseType, x float64, y float64, button input.MouseButton, count int64, modifiers input.Modifier) error
	wheel(x float64, y float64, dx float64, dy float64) error
	touch(x float64, y float64) error
	insertText(text string) error
	key(key string, modifiers []input.Modifier) error
	keyDown(key string, modifiers []input.Modifier) error
	keyUp(key string, modifiers []input.Modifier) error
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

type frameWorld struct {
	ctx   context.Context
	world runtime.ExecutionContextID
}

func (c *chromium) executor() context.Context {
	return cdp.WithExecutor(c.s.ctx, chromedp.FromContext(c.s.ctx).Target)
}

func (c *chromium) browserExecutor() context.Context {
	return cdp.WithExecutor(c.s.ctx, chromedp.FromContext(c.s.ctx).Browser)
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
	tree, err := page.GetFrameTree().Do(c.executor())
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.frame = tree.Frame.ID
	s.mu.Unlock()
	return tree.Frame.ID, nil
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
	id, err := page.CreateIsolatedWorld(frame).WithWorldName(worldName).WithGrantUniveralAccess(true).Do(c.executor())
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
	result, exception, err := runtime.Evaluate(expression).WithContextID(world).WithReturnByValue(true).WithAwaitPromise(true).Do(c.executor())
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
	result, exception, err := runtime.Evaluate(expression).WithReturnByValue(true).WithAwaitPromise(true).Do(c.executor())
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
		return frameWorld{ctx: c.executor(), world: world}, nil
	}
	c.mu.Lock()
	known, found := c.worlds[frame]
	c.mu.Unlock()
	if found {
		if _, _, err := runtime.Evaluate("__nimonstrate.version").WithContextID(known.world).Do(known.ctx); err == nil {
			return known, nil
		}
	}
	executor := c.executor()
	created := page.CreateIsolatedWorld(cdp.FrameID(frame)).WithWorldName(worldName).WithGrantUniveralAccess(true)
	world, err := created.Do(executor)
	if err != nil {
		child, _ := chromedp.NewContext(c.s.ctx, chromedp.WithTargetID(target.ID(frame)))
		if err := chromedp.Run(child); err != nil {
			return frameWorld{}, &cli.Error{Code: cli.ExitFailure, Message: "could not attach to the frame", Cause: err}
		}
		executor = cdp.WithExecutor(child, chromedp.FromContext(child).Target)
		if world, err = created.Do(executor); err != nil {
			return frameWorld{}, &cli.Error{Code: cli.ExitFailure, Message: "could not create the overlay world in the frame", Cause: err}
		}
	}
	_, exception, err := runtime.Evaluate(overlayBootstrap() + "__nimonstrate.show(false);").WithContextID(world).Do(executor)
	if err != nil || exception != nil {
		return frameWorld{}, &cli.Error{Code: cli.ExitFailure, Message: "could not inject the overlay into the frame", Cause: err}
	}
	known = frameWorld{ctx: executor, world: world}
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
	result, exception, err := runtime.Evaluate(expression).WithContextID(world.world).WithReturnByValue(true).WithAwaitPromise(true).Do(world.ctx)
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
	result, exception, err := runtime.Evaluate("__nimonstrate.element(" + string(raw) + ")").WithContextID(world.world).Do(world.ctx)
	if err != nil {
		return "", err
	}
	if exception != nil {
		return "", &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exceptionText(exception)}
	}
	if result == nil || result.ObjectID == "" {
		return "", cli.Refused("nothing on the page matches "+owner, "")
	}
	node, err := dom.DescribeNode().WithObjectID(result.ObjectID).Do(world.ctx)
	_ = runtime.ReleaseObject(result.ObjectID).Do(world.ctx)
	if err != nil {
		return "", err
	}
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
	executor := world.ctx
	result, exception, err := runtime.Evaluate("__nimonstrate.element(" + string(raw) + ")").WithContextID(world.world).Do(executor)
	if err != nil {
		return handle{}, false, err
	}
	if exception != nil {
		return handle{}, false, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exceptionText(exception)}
	}
	if result == nil || result.ObjectID == "" {
		return handle{}, false, nil
	}
	node, err := dom.DescribeNode().WithObjectID(result.ObjectID).Do(executor)
	_ = runtime.ReleaseObject(result.ObjectID).Do(executor)
	if err != nil {
		return handle{}, false, err
	}
	main, err := dom.ResolveNode().WithBackendNodeID(node.BackendNodeID).Do(executor)
	if err != nil {
		return handle{}, false, err
	}
	return handle{object: main.ObjectID, node: node.BackendNodeID, frame: frame}, true, nil
}

func (c *chromium) handleExecutor(target handle) context.Context {
	if target.frame == "" {
		return c.executor()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if known, found := c.worlds[target.frame]; found {
		return known.ctx
	}
	return c.executor()
}

func (c *chromium) callOn(target handle, function string, args ...any) (json.RawMessage, error) {
	params := runtime.CallFunctionOn(function).WithObjectID(target.object).WithReturnByValue(true).WithAwaitPromise(true)
	var arguments []*runtime.CallArgument
	for _, arg := range args {
		raw, err := json.Marshal(arg)
		if err != nil {
			return nil, err
		}
		arguments = append(arguments, &runtime.CallArgument{Value: raw})
	}
	result, exception, err := params.WithArguments(arguments).Do(c.handleExecutor(target))
	if err != nil {
		return nil, err
	}
	if exception != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "the function threw: " + exceptionText(exception)}
	}
	if result == nil || len(result.Value) == 0 {
		return json.RawMessage("null"), nil
	}
	return json.RawMessage(result.Value), nil
}

func (c *chromium) release(target handle) {
	_ = runtime.ReleaseObject(target.object).Do(c.handleExecutor(target))
}

func (c *chromium) setFiles(target handle, files []string) error {
	return dom.SetFileInputFiles(files).WithBackendNodeID(target.node).Do(c.handleExecutor(target))
}

func (c *chromium) mouse(kind input.MouseType, x float64, y float64, button input.MouseButton, count int64, modifiers input.Modifier) error {
	params := input.DispatchMouseEvent(kind, x, y).WithButton(button).WithModifiers(modifiers)
	if count > 0 {
		params = params.WithClickCount(count)
	}
	if kind == input.MouseMoved && button != input.None {
		params = params.WithButtons(1)
	}
	return params.Do(c.executor())
}

func (c *chromium) wheel(x float64, y float64, dx float64, dy float64) error {
	return input.DispatchMouseEvent(input.MouseWheel, x, y).WithDeltaX(dx).WithDeltaY(dy).Do(c.executor())
}

func (c *chromium) touch(x float64, y float64) error {
	if err := input.DispatchTouchEvent(input.TouchStart, []*input.TouchPoint{{X: x, Y: y}}).Do(c.executor()); err != nil {
		return err
	}
	return input.DispatchTouchEvent(input.TouchEnd, []*input.TouchPoint{}).Do(c.executor())
}

func (c *chromium) insertText(text string) error {
	return input.InsertText(text).Do(c.executor())
}

func (c *chromium) key(key string, modifiers []input.Modifier) error {
	return chromedp.Run(c.s.ctx, chromedp.KeyEvent(key, chromedp.KeyModifiers(modifiers...)))
}

func (c *chromium) keyPhase(key string, modifiers []input.Modifier, down bool) error {
	for _, r := range key {
		for _, event := range kb.Encode(r) {
			if (event.Type == input.KeyUp) == down {
				continue
			}
			for _, modifier := range modifiers {
				event.Modifiers |= modifier
			}
			if err := event.Do(c.executor()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *chromium) keyDown(key string, modifiers []input.Modifier) error {
	return c.keyPhase(key, modifiers, true)
}

func (c *chromium) keyUp(key string, modifiers []input.Modifier) error {
	return c.keyPhase(key, modifiers, false)
}

func (c *chromium) navigate(url string) error {
	return chromedp.Run(c.s.ctx, chromedp.Navigate(url))
}

func (c *chromium) history(step int64) error {
	return chromedp.Run(c.s.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		if step == 0 {
			return page.Reload().Do(ctx)
		}
		current, entries, err := page.GetNavigationHistory().Do(ctx)
		if err != nil {
			return err
		}
		next := current + step
		if next < 0 || next >= int64(len(entries)) {
			return errNoHistory
		}
		return page.NavigateToHistoryEntry(entries[next].ID).Do(ctx)
	}))
}

func (c *chromium) pageInfo() (string, string) {
	var url, title string
	_ = chromedp.Run(c.s.ctx, chromedp.Location(&url), chromedp.Title(&title))
	return url, title
}

func (c *chromium) capture(clip *box, beyond bool) ([]byte, error) {
	shot := page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatPng)
	if beyond {
		shot = shot.WithCaptureBeyondViewport(true)
	}
	if clip != nil {
		shot = shot.WithClip(&page.Viewport{X: clip.X, Y: clip.Y, Width: clip.W, Height: clip.H, Scale: 1})
	}
	return shot.Do(c.executor())
}

func (c *chromium) dialog(accept bool, text string) error {
	params := page.HandleJavaScriptDialog(accept)
	if text != "" {
		params = params.WithPromptText(text)
	}
	return params.Do(c.executor())
}

func (c *chromium) metrics(width int, height int, scale float64) error {
	if width == 0 {
		return chromedp.Run(c.s.ctx, emulation.ClearDeviceMetricsOverride())
	}
	c.s.mu.Lock()
	mobile, screen := c.s.mobile, c.s.screen
	c.s.mu.Unlock()
	params := emulation.SetDeviceMetricsOverride(int64(width), int64(height), scale, mobile)
	orientation := &emulation.ScreenOrientation{Type: emulation.OrientationTypeLandscapePrimary}
	if screen != nil {
		params = params.WithScreenWidth(int64(screen.Width)).WithScreenHeight(int64(screen.Height))
		if mobile && screen.Width <= screen.Height {
			orientation = &emulation.ScreenOrientation{Type: emulation.OrientationTypePortraitPrimary}
		}
		if mobile && screen.Width > screen.Height {
			orientation = &emulation.ScreenOrientation{Type: emulation.OrientationTypeLandscapePrimary, Angle: 90}
		}
	}
	return params.WithScreenOrientation(orientation).Do(c.executor())
}

func (c *chromium) media(features []*emulation.MediaFeature) error {
	return chromedp.Run(c.s.ctx, emulation.SetEmulatedMedia().WithFeatures(features))
}

func (c *chromium) emulate(next emulateRequest, previous emulateRequest) error {
	executor := c.executor()
	changed := func(pick func(emulateRequest) any) bool {
		return !reflect.DeepEqual(pick(next), pick(previous))
	}
	var steps []func() error
	if changed(func(r emulateRequest) any { return [2]string{r.UserAgent, r.Locale} }) {
		steps = append(steps, func() error {
			return emulation.SetUserAgentOverride(next.UserAgent).WithAcceptLanguage(next.Locale).Do(executor)
		})
	}
	if changed(func(r emulateRequest) any { return r.Locale }) {
		steps = append(steps, func() error {
			params := emulation.SetLocaleOverride()
			if next.Locale != "" {
				params = params.WithLocale(next.Locale)
			}
			return params.Do(executor)
		})
	}
	if changed(func(r emulateRequest) any { return r.TimezoneID }) {
		steps = append(steps, func() error { return emulation.SetTimezoneOverride(next.TimezoneID).Do(executor) })
	}
	if changed(func(r emulateRequest) any { return r.Geolocation }) {
		steps = append(steps, func() error {
			if next.Geolocation == nil {
				return emulation.ClearGeolocationOverride().Do(executor)
			}
			return emulation.SetGeolocationOverride().WithLatitude(next.Geolocation.Latitude).WithLongitude(next.Geolocation.Longitude).WithAccuracy(next.Geolocation.Accuracy).Do(executor)
		})
	}
	if changed(func(r emulateRequest) any { return r.Permissions }) {
		steps = append(steps, func() error {
			if err := browser.ResetPermissions().WithBrowserContextID(c.s.context).Do(c.browserExecutor()); err != nil {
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
			return browser.GrantPermissions(permissions).WithBrowserContextID(c.s.context).Do(c.browserExecutor())
		})
	}
	if changed(func(r emulateRequest) any { return flagOf(r.Offline) }) {
		steps = append(steps, func() error {
			return network.EmulateNetworkConditions(flagOf(next.Offline), 0, -1, -1).Do(executor)
		})
	}
	if changed(func(r emulateRequest) any { return r.ExtraHTTPHeaders }) {
		steps = append(steps, func() error {
			headers := network.Headers{}
			for name, value := range next.ExtraHTTPHeaders {
				headers[name] = value
			}
			return network.SetExtraHTTPHeaders(headers).Do(executor)
		})
	}
	if changed(func(r emulateRequest) any { return r.JavaScriptEnabled == nil || *r.JavaScriptEnabled }) {
		steps = append(steps, func() error {
			return emulation.SetScriptExecutionDisabled(next.JavaScriptEnabled != nil && !*next.JavaScriptEnabled).Do(executor)
		})
	}
	if changed(func(r emulateRequest) any { return flagOf(r.HasTouch) }) {
		steps = append(steps, func() error { return emulation.SetTouchEmulationEnabled(flagOf(next.HasTouch)).Do(executor) })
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
	infos, err := target.GetTargets().Do(c.browserExecutor())
	if err != nil {
		return nil, err
	}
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
	if err := chromedp.Run(next); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not attach to the tab", Cause: err}
	}
	s.mu.Lock()
	s.ctx = next
	s.world = 0
	s.frame = ""
	s.mu.Unlock()
	c.listen()
	if err := target.ActivateTarget(target.ID(id)).Do(c.browserExecutor()); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not bring the tab forward", Cause: err}
	}
	return c.prepare(false)
}

func (c *chromium) openTab(url string) (string, error) {
	create := target.CreateTarget(url).WithBackground(true)
	if c.s.context != "" {
		create = create.WithBrowserContextID(c.s.context)
	}
	id, err := create.Do(c.browserExecutor())
	return string(id), err
}

func (c *chromium) closeTab(id string) error {
	return target.CloseTarget(target.ID(id)).Do(c.browserExecutor())
}

func (c *chromium) requestBody(id network.RequestID) (string, error) {
	return network.GetRequestPostData(id).Do(c.executor())
}

func (c *chromium) responseBody(id network.RequestID) (string, error) {
	data, err := network.GetResponseBody(id).Do(c.executor())
	return string(data), err
}

func (c *chromium) intercept(on bool) error {
	if !on {
		return fetch.Disable().Do(c.executor())
	}
	c.s.mu.Lock()
	auth := c.s.emulated.HTTPCredentials != nil
	c.s.mu.Unlock()
	return fetch.Enable().WithHandleAuthRequests(auth).WithPatterns([]*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}).Do(c.executor())
}

func (c *chromium) continueRequest(id fetch.RequestID, override requestOverrides) {
	params := fetch.ContinueRequest(id)
	if override.URL != "" {
		params = params.WithURL(override.URL)
	}
	if override.Method != "" {
		params = params.WithMethod(override.Method)
	}
	if override.Headers != nil {
		params = params.WithHeaders(headerEntries(override.Headers))
	}
	if override.PostData != nil {
		params = params.WithPostData(base64.StdEncoding.EncodeToString([]byte(*override.PostData)))
	}
	_ = params.Do(c.executor())
}

func (c *chromium) failRequest(id fetch.RequestID, reason network.ErrorReason) {
	_ = fetch.FailRequest(id, reason).Do(c.executor())
}

func (c *chromium) fulfillRequest(id fetch.RequestID, status int, headers []*fetch.HeaderEntry, body []byte) {
	_ = fetch.FulfillRequest(id, int64(status)).WithResponseHeaders(headers).WithBody(base64.StdEncoding.EncodeToString(body)).Do(c.executor())
}

func (c *chromium) auth(id fetch.RequestID, answer string, username string, password string) {
	response := &fetch.AuthChallengeResponse{Response: fetch.AuthChallengeResponseResponse(answer)}
	if answer == authProvide {
		response.Username, response.Password = username, password
	}
	_ = fetch.ContinueWithAuth(id, response).Do(c.executor())
}

func (c *chromium) chooser(on bool) error {
	return page.SetInterceptFileChooserDialog(on).Do(c.executor())
}

func (c *chromium) expose() error {
	return runtime.AddBinding(exposeBinding).Do(c.executor())
}

func (c *chromium) visit(origin string, expression string) (json.RawMessage, error) {
	create := target.CreateTarget("about:blank").WithBackground(true)
	if c.s.context != "" {
		create = create.WithBrowserContextID(c.s.context)
	}
	id, err := create.Do(c.browserExecutor())
	if err != nil {
		return nil, err
	}
	defer func() { _ = target.CloseTarget(id).Do(c.browserExecutor()) }()
	helper, cancel := chromedp.NewContext(c.s.ctx, chromedp.WithTargetID(id))
	defer cancel()
	chromedp.ListenTarget(helper, func(ev any) {
		if paused, ok := ev.(*fetch.EventRequestPaused); ok {
			go func() {
				_ = fetch.FulfillRequest(paused.RequestID, 200).WithResponseHeaders([]*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}}).WithBody(base64.StdEncoding.EncodeToString([]byte("<html></html>"))).Do(cdp.WithExecutor(helper, chromedp.FromContext(helper).Target))
			}()
		}
	})
	var raw json.RawMessage
	err = chromedp.Run(helper,
		fetch.Enable().WithPatterns([]*fetch.RequestPattern{{URLPattern: "*", ResourceType: network.ResourceTypeDocument, RequestStage: fetch.RequestStageRequest}}),
		chromedp.Navigate(origin),
		chromedp.ActionFunc(func(ctx context.Context) error {
			result, exception, err := runtime.Evaluate(expression).WithReturnByValue(true).WithAwaitPromise(true).Do(ctx)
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
	return storage.GetCookies().WithBrowserContextID(c.s.context).Do(c.browserExecutor())
}

func (c *chromium) setCookies(params []*network.CookieParam) error {
	return storage.SetCookies(params).WithBrowserContextID(c.s.context).Do(c.browserExecutor())
}

func (c *chromium) clearCookies() error {
	return storage.ClearCookies().WithBrowserContextID(c.s.context).Do(c.browserExecutor())
}

func (c *chromium) clearOrigin(origin string) error {
	return storage.ClearDataForOrigin(origin, "all").Do(c.executor())
}

func (c *chromium) addScript(source string) (string, error) {
	id, err := page.AddScriptToEvaluateOnNewDocument(source).Do(c.executor())
	return string(id), err
}

func (c *chromium) removeScript(id string) error {
	return page.RemoveScriptToEvaluateOnNewDocument(page.ScriptIdentifier(id)).Do(c.executor())
}

func (c *chromium) screencast(on bool) error {
	s := c.s
	if !on {
		return page.StopScreencast().Do(c.executor())
	}
	return page.StartScreencast().
		WithFormat(page.ScreencastFormatJpeg).
		WithQuality(85).
		WithMaxWidth(int64(float64(s.width) * s.scale)).
		WithMaxHeight(int64(float64(s.height) * s.scale)).
		WithEveryNthFrame(1).
		Do(c.executor())
}

func (c *chromium) downloads(dir string) error {
	return browser.SetDownloadBehavior(browser.SetDownloadBehaviorBehaviorAllow).WithDownloadPath(dir).WithEventsEnabled(true).Do(c.browserExecutor())
}

func (c *chromium) binding(name string, on bool) error {
	if on {
		return runtime.AddBinding(name).WithExecutionContextName(worldName).Do(c.executor())
	}
	return runtime.RemoveBinding(name).Do(c.executor())
}

func (c *chromium) close(withBrowser bool) {
	s := c.s
	if !s.ownTab {
		return
	}
	if withBrowser {
		_ = browser.Close().Do(c.browserExecutor())
		return
	}
	switch {
	case s.context != "":
		_ = target.DisposeBrowserContext(s.context).Do(c.browserExecutor())
	case s.closeTab:
		_ = chromedp.Run(s.ctx, page.Close())
	default:
		_ = chromedp.Run(s.ctx, emulation.ClearDeviceMetricsOverride())
	}
}
