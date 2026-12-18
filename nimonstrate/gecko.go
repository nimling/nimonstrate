package nimonstrate

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp/kb"
	"github.com/nimling/nimbody/v2/cli"
)

const (
	geckoChannel       = "nimonstrate"
	geckoExposeChannel = "nimonstrate-expose"
	geckoFrames        = 12
)

var geckoEvents = []string{
	"log.entryAdded",
	"browsingContext.load",
	"browsingContext.contextCreated",
	"browsingContext.contextDestroyed",
	"browsingContext.userPromptOpened",
	"browsingContext.userPromptClosed",
	"browsingContext.downloadWillBegin",
	"browsingContext.downloadEnd",
	"network.beforeRequestSent",
	"network.responseCompleted",
	"network.fetchError",
	"script.message",
}

var geckoOptionalEvents = []string{"network.authRequired", "input.fileDialogOpened", "script.realmCreated", "script.realmDestroyed"}

var geckoKeys = map[string]string{
	"Enter":      "\ue007",
	"Shift":      "\ue008",
	"Control":    "\ue009",
	"Alt":        "\ue00a",
	"Meta":       "\ue03d",
	"Tab":        "\ue004",
	"Escape":     "\ue00c",
	"Backspace":  "\ue003",
	"Delete":     "\ue017",
	"ArrowUp":    "\ue013",
	"ArrowDown":  "\ue015",
	"ArrowLeft":  "\ue012",
	"ArrowRight": "\ue014",
	"Home":       "\ue011",
	"End":        "\ue010",
	"PageUp":     "\ue00e",
	"PageDown":   "\ue00f",
	"F1":         "\ue031",
	"F2":         "\ue032",
	"F3":         "\ue033",
	"F4":         "\ue034",
	"F5":         "\ue035",
	"F6":         "\ue036",
	"F7":         "\ue037",
	"F8":         "\ue038",
	"F9":         "\ue039",
	"F10":        "\ue03a",
	"F11":        "\ue03b",
	"F12":        "\ue03c",
}

var geckoModifiers = map[keyModifier]string{
	keyModifierShift: "\ue008",
	keyModifierCtrl:  "\ue009",
	keyModifierAlt:   "\ue00a",
	keyModifierMeta:  "\ue03d",
}

type gecko struct {
	s  *Session
	b  *bidi
	mu sync.Mutex

	context   string
	user      string
	frames    map[string]bool
	owned     map[string]bool
	overlay   string
	bound     string
	blocking  string
	collector string
	casting   chan struct{}
	exposed   string
	granted   map[string]bool
	helpers   map[string]bool
}

type geckoTarget struct {
	Context string `json:"context"`
	Sandbox string `json:"sandbox,omitempty"`
}

type geckoValue struct {
	Type     string          `json:"type"`
	Value    json.RawMessage `json:"value,omitempty"`
	SharedID string          `json:"sharedId,omitempty"`
}

type geckoException struct {
	Text string `json:"text"`
}

type geckoResult struct {
	Type      string         `json:"type"`
	Result    geckoValue     `json:"result"`
	Exception geckoException `json:"exceptionDetails"`
}

type geckoEvaluate struct {
	Expression      string      `json:"expression"`
	Target          geckoTarget `json:"target"`
	AwaitPromise    bool        `json:"awaitPromise"`
	ResultOwnership string      `json:"resultOwnership"`
}

type geckoShared struct {
	SharedID string `json:"sharedId"`
}

type geckoCall struct {
	FunctionDeclaration string       `json:"functionDeclaration"`
	Target              geckoTarget  `json:"target"`
	This                *geckoShared `json:"this,omitempty"`
	Arguments           []geckoValue `json:"arguments"`
	AwaitPromise        bool         `json:"awaitPromise"`
	ResultOwnership     string       `json:"resultOwnership"`
}

type geckoContext struct {
	Context        string         `json:"context"`
	URL            string         `json:"url"`
	Parent         string         `json:"parent"`
	OriginalOpener string         `json:"originalOpener"`
	UserContext    string         `json:"userContext"`
	Children       []geckoContext `json:"children"`
}

type geckoTree struct {
	Contexts []geckoContext `json:"contexts"`
}

type geckoTreeParams struct {
	Root     string `json:"root,omitempty"`
	MaxDepth *int   `json:"maxDepth,omitempty"`
}

type geckoContextParams struct {
	Context string `json:"context"`
}

type geckoCreate struct {
	Type        string `json:"type"`
	Background  bool   `json:"background"`
	UserContext string `json:"userContext,omitempty"`
}

type geckoUser struct {
	UserContext string `json:"userContext"`
}

type geckoSubscribe struct {
	Events []string `json:"events"`
}

type geckoPreload struct {
	FunctionDeclaration string       `json:"functionDeclaration"`
	Arguments           []geckoValue `json:"arguments,omitempty"`
	Contexts            []string     `json:"contexts,omitempty"`
	Sandbox             string       `json:"sandbox,omitempty"`
}

type geckoScript struct {
	Script string `json:"script"`
}

type geckoSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type geckoViewport struct {
	Context          string     `json:"context"`
	Viewport         *geckoSize `json:"viewport"`
	DevicePixelRatio *float64   `json:"devicePixelRatio"`
}

type geckoNavigate struct {
	Context string `json:"context"`
	URL     string `json:"url"`
	Wait    string `json:"wait"`
}

type geckoReload struct {
	Context string `json:"context"`
	Wait    string `json:"wait"`
}

type geckoTraverse struct {
	Context string `json:"context"`
	Delta   int64  `json:"delta"`
}

type geckoClip struct {
	Type   string  `json:"type"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type geckoFormat struct {
	Type    string  `json:"type"`
	Quality float64 `json:"quality,omitempty"`
}

type geckoShot struct {
	Context string      `json:"context"`
	Origin  string      `json:"origin"`
	Format  geckoFormat `json:"format"`
	Clip    *geckoClip  `json:"clip,omitempty"`
}

type geckoData struct {
	Data string `json:"data"`
}

type geckoPrompt struct {
	Context  string `json:"context"`
	Accept   bool   `json:"accept"`
	UserText string `json:"userText,omitempty"`
}

type geckoAction struct {
	Type     string  `json:"type"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Button   int     `json:"button"`
	Value    string  `json:"value,omitempty"`
	DeltaX   int     `json:"deltaX"`
	DeltaY   int     `json:"deltaY"`
	Duration int     `json:"duration"`
}

type geckoPointer struct {
	PointerType string `json:"pointerType"`
}

type geckoSource struct {
	Type       string        `json:"type"`
	ID         string        `json:"id"`
	Parameters *geckoPointer `json:"parameters,omitempty"`
	Actions    []geckoAction `json:"actions"`
}

type geckoActions struct {
	Context string        `json:"context"`
	Actions []geckoSource `json:"actions"`
}

type geckoFiles struct {
	Context string      `json:"context"`
	Element geckoShared `json:"element"`
	Files   []string    `json:"files"`
}

type geckoText struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type geckoHeader struct {
	Name  string    `json:"name"`
	Value geckoText `json:"value"`
}

type geckoRequest struct {
	Request       string        `json:"request"`
	URL           string        `json:"url"`
	Method        string        `json:"method"`
	Headers       []geckoHeader `json:"headers"`
	Destination   string        `json:"destination"`
	InitiatorType string        `json:"initiatorType"`
}

type geckoResponse struct {
	URL        string        `json:"url"`
	Status     int64         `json:"status"`
	StatusText string        `json:"statusText"`
	MimeType   string        `json:"mimeType"`
	Headers    []geckoHeader `json:"headers"`
}

type geckoNetwork struct {
	Context   string        `json:"context"`
	IsBlocked bool          `json:"isBlocked"`
	Request   geckoRequest  `json:"request"`
	Response  geckoResponse `json:"response"`
	ErrorText string        `json:"errorText"`
}

type geckoIntercept struct {
	Phases   []string `json:"phases"`
	Contexts []string `json:"contexts"`
}

type geckoIntercepted struct {
	Intercept string `json:"intercept"`
}

type geckoCollect struct {
	DataTypes          []string `json:"dataTypes"`
	MaxEncodedDataSize int      `json:"maxEncodedDataSize"`
	Contexts           []string `json:"contexts"`
}

type geckoCollector struct {
	Collector string `json:"collector"`
}

type geckoGetData struct {
	DataType  string `json:"dataType"`
	Request   string `json:"request"`
	Collector string `json:"collector,omitempty"`
}

type geckoBytes struct {
	Bytes geckoText `json:"bytes"`
}

type geckoRequestParams struct {
	Request string `json:"request"`
}

type geckoProvide struct {
	Request      string        `json:"request"`
	StatusCode   int           `json:"statusCode"`
	ReasonPhrase string        `json:"reasonPhrase"`
	Headers      []geckoHeader `json:"headers"`
	Body         geckoText     `json:"body"`
}

type geckoPartition struct {
	Type    string `json:"type"`
	Context string `json:"context"`
}

type geckoCookie struct {
	Name     string    `json:"name"`
	Value    geckoText `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path,omitempty"`
	Secure   bool      `json:"secure"`
	HTTPOnly bool      `json:"httpOnly"`
	SameSite string    `json:"sameSite,omitempty"`
	Expiry   int64     `json:"expiry,omitempty"`
}

type geckoCookies struct {
	Cookies []geckoCookie `json:"cookies"`
}

type geckoStorage struct {
	Partition geckoPartition `json:"partition"`
}

type geckoSetCookie struct {
	Cookie    geckoCookie    `json:"cookie"`
	Partition geckoPartition `json:"partition"`
}

type geckoDownloadBehavior struct {
	Type              string `json:"type"`
	DestinationFolder string `json:"destinationFolder"`
}

type geckoDownloads struct {
	DownloadBehavior geckoDownloadBehavior `json:"downloadBehavior"`
}

type geckoDownload struct {
	Context           string `json:"context"`
	Navigation        string `json:"navigation"`
	URL               string `json:"url"`
	SuggestedFilename string `json:"suggestedFilename"`
	Status            string `json:"status"`
	Filepath          string `json:"filepath"`
}

type geckoLog struct {
	Type   string `json:"type"`
	Level  string `json:"level"`
	Method string `json:"method"`
	Text   string `json:"text"`
	Source struct {
		Context string `json:"context"`
	} `json:"source"`
}

type geckoPromptEvent struct {
	Context      string `json:"context"`
	Type         string `json:"type"`
	Message      string `json:"message"`
	DefaultValue string `json:"defaultValue"`
}

type geckoMessage struct {
	Channel string     `json:"channel"`
	Data    geckoValue `json:"data"`
}

type geckoChannelValue struct {
	Channel string `json:"channel"`
}

type geckoContinue struct {
	Request string        `json:"request"`
	URL     string        `json:"url,omitempty"`
	Method  string        `json:"method,omitempty"`
	Headers []geckoHeader `json:"headers,omitempty"`
	Body    *geckoText    `json:"body,omitempty"`
}

type geckoAuthEvent struct {
	Context string       `json:"context"`
	Request geckoRequest `json:"request"`
}

type geckoCredentials struct {
	Type     string `json:"type"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type geckoAuth struct {
	Request     string            `json:"request"`
	Action      string            `json:"action"`
	Credentials *geckoCredentials `json:"credentials,omitempty"`
}

type geckoFileDialog struct {
	Context  string       `json:"context"`
	Element  *geckoShared `json:"element"`
	Multiple bool         `json:"multiple"`
}

type geckoRealm struct {
	Realm  string `json:"realm"`
	Type   string `json:"type"`
	Origin string `json:"origin"`
}

type geckoLoaded struct {
	Context string `json:"context"`
	URL     string `json:"url"`
}

type geckoUserAgentOverride struct {
	UserAgent *string  `json:"userAgent"`
	Contexts  []string `json:"contexts"`
}

type geckoLocaleOverride struct {
	Locale   *string  `json:"locale"`
	Contexts []string `json:"contexts"`
}

type geckoTimezoneOverride struct {
	Timezone *string  `json:"timezone"`
	Contexts []string `json:"contexts"`
}

type geckoGeolocationOverride struct {
	Coordinates *geolocation `json:"coordinates"`
	Contexts    []string     `json:"contexts"`
}

type geckoNetworkType struct {
	Type string `json:"type"`
}

type geckoNetworkConditions struct {
	NetworkConditions *geckoNetworkType `json:"networkConditions"`
	Contexts          []string          `json:"contexts"`
}

type geckoExtraHeaders struct {
	Headers  []geckoHeader `json:"headers"`
	Contexts []string      `json:"contexts"`
}

type geckoScripting struct {
	Enabled  *bool    `json:"enabled"`
	Contexts []string `json:"contexts"`
}

type geckoTouch struct {
	MaxTouchPoints *int     `json:"maxTouchPoints"`
	Contexts       []string `json:"contexts"`
}

type geckoDescriptor struct {
	Name string `json:"name"`
}

type geckoPermission struct {
	Descriptor  geckoDescriptor `json:"descriptor"`
	State       string          `json:"state"`
	Origin      string          `json:"origin"`
	UserContext string          `json:"userContext,omitempty"`
}

func geckoPlain(value geckoValue) any {
	switch value.Type {
	case "undefined", "null":
		return nil
	case "string":
		var text string
		_ = json.Unmarshal(value.Value, &text)
		return text
	case "boolean":
		var flag bool
		_ = json.Unmarshal(value.Value, &flag)
		return flag
	case "number":
		var number float64
		if json.Unmarshal(value.Value, &number) == nil {
			return number
		}
		return nil
	case "bigint", "date", "regexp":
		var text any
		_ = json.Unmarshal(value.Value, &text)
		return text
	case "array", "set", "nodelist", "htmlcollection":
		var items []geckoValue
		_ = json.Unmarshal(value.Value, &items)
		out := make([]any, 0, len(items))
		for _, item := range items {
			out = append(out, geckoPlain(item))
		}
		return out
	case "object", "map":
		var pairs [][2]json.RawMessage
		_ = json.Unmarshal(value.Value, &pairs)
		out := map[string]any{}
		for _, pair := range pairs {
			var key string
			if json.Unmarshal(pair[0], &key) != nil {
				var typed geckoValue
				if json.Unmarshal(pair[0], &typed) != nil {
					continue
				}
				key, _ = geckoPlain(typed).(string)
			}
			var inner geckoValue
			if json.Unmarshal(pair[1], &inner) == nil {
				out[key] = geckoPlain(inner)
			}
		}
		return out
	}
	return nil
}

func geckoJSON(value geckoValue) (json.RawMessage, error) {
	if value.Type == "undefined" || value.Type == "" {
		return nil, nil
	}
	return json.Marshal(geckoPlain(value))
}

func geckoLocal(value any) (geckoValue, error) {
	switch typed := value.(type) {
	case nil:
		return geckoValue{Type: "null"}, nil
	case string:
		raw, err := json.Marshal(typed)
		return geckoValue{Type: "string", Value: raw}, err
	case bool:
		raw, err := json.Marshal(typed)
		return geckoValue{Type: "boolean", Value: raw}, err
	case int:
		return geckoValue{Type: "number", Value: json.RawMessage(strconv.Itoa(typed))}, nil
	case float64:
		raw, err := json.Marshal(typed)
		return geckoValue{Type: "number", Value: raw}, err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return geckoValue{}, err
	}
	text, err := json.Marshal(string(raw))
	return geckoValue{Type: "string", Value: text}, err
}

func newGecko(parent context.Context, s *Session, wsURL string, options serveOptions) (*gecko, error) {
	connection, err := dialBidi(parent, wsURL)
	if err != nil {
		return nil, err
	}
	if connection.relays != nil {
		if err := connection.share(wsURL); err != nil {
			connection.close()
			return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not share the browser with other sessions", Cause: err}
		}
	}
	driven := &gecko{s: s, b: connection, frames: map[string]bool{}, owned: map[string]bool{}}
	chosen, user, fresh, err := driven.pickTab(options)
	if err != nil {
		connection.close()
		return nil, err
	}
	driven.context, driven.user = chosen, user
	s.closeTab = fresh
	connection.listen(driven.onEvent)
	if err := connection.send("session.subscribe", geckoSubscribe{Events: geckoEvents}, nil); err != nil {
		connection.close()
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not listen to the browser", Cause: err}
	}
	for _, event := range geckoOptionalEvents {
		_ = connection.send("session.subscribe", geckoSubscribe{Events: []string{event}}, nil)
	}
	if options.Focus {
		_ = connection.send("browsingContext.activate", geckoContextParams{Context: chosen}, nil)
	}
	return driven, nil
}

func (g *gecko) tree(root string, depth int) ([]geckoContext, error) {
	var tree geckoTree
	params := geckoTreeParams{Root: root}
	if depth >= 0 {
		params.MaxDepth = &depth
	}
	if err := g.b.send("browsingContext.getTree", params, &tree); err != nil {
		return nil, err
	}
	return tree.Contexts, nil
}

func (g *gecko) pickTab(options serveOptions) (string, string, bool, error) {
	if options.Target != "" || options.Wanted != "" {
		if options.Target != "" && options.Wanted == "" {
			return options.Target, "", false, nil
		}
		pages, err := g.tree("", 0)
		if err != nil {
			return "", "", false, err
		}
		listed := make([]browserTab, 0, len(pages))
		for _, page := range pages {
			title := ""
			if options.Title != "" {
				var result geckoResult
				if err := g.b.send("script.evaluate", geckoEvaluate{Expression: "document.title", Target: geckoTarget{Context: page.Context}, ResultOwnership: "none"}, &result); err == nil {
					title, _ = geckoPlain(result.Result).(string)
				}
			}
			listed = append(listed, browserTab{ID: page.Context, Type: "page", Title: title, URL: page.URL})
		}
		chosen, score := choosePage(listed, options.Wanted, "", options.Title, max(options.Index, 1))
		if score == 0 {
			return "", "", false, cli.Refused("no tab in the browser matches "+options.Wanted+" any more", "")
		}
		return chosen.ID, "", false, nil
	}
	if options.Isolated {
		var user geckoUser
		if err := g.b.send("browser.createUserContext", nil, &user); err != nil {
			return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a private context in the browser", Cause: err}
		}
		var created geckoContextParams
		if err := g.b.send("browsingContext.create", geckoCreate{Type: "tab", Background: true, UserContext: user.UserContext}, &created); err != nil {
			return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a tab in the private context", Cause: err}
		}
		return created.Context, user.UserContext, true, nil
	}
	pages, err := g.tree("", 0)
	if err != nil {
		return "", "", false, err
	}
	if !options.NewTab {
		free := func(page geckoContext) bool {
			for _, taken := range options.Taken {
				if taken == page.Context {
					return false
				}
			}
			for _, taken := range options.TakenURLs {
				if taken == page.URL {
					return false
				}
			}
			return page.UserContext == "default"
		}
		for _, page := range pages {
			if page.Context == options.Resume && free(page) {
				return page.Context, "", false, nil
			}
		}
		for _, page := range pages {
			if free(page) {
				return page.Context, "", false, nil
			}
		}
	}
	var created geckoContextParams
	if err := g.b.send("browsingContext.create", geckoCreate{Type: "tab", Background: true}, &created); err != nil {
		return "", "", false, &cli.Error{Code: cli.ExitFailure, Message: "could not open a tab in the browser", Cause: err}
	}
	return created.Context, "", options.NewTab, nil
}

func (g *gecko) current() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.context
}

func (g *gecko) inTab(context string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return context == g.context || g.frames[context]
}

func (g *gecko) onEvent(method string, params json.RawMessage) {
	s := g.s
	switch method {
	case "browsingContext.contextCreated":
		var created geckoContext
		if json.Unmarshal(params, &created) == nil && created.Parent == "" && created.OriginalOpener != "" && created.OriginalOpener == g.current() {
			s.emit("popup", socketEvent{ID: created.Context, URL: created.URL})
		}
		if created.Parent != "" {
			g.mu.Lock()
			if created.Parent == g.context || g.frames[created.Parent] {
				g.frames[created.Context] = true
			}
			g.mu.Unlock()
		}
	case "browsingContext.contextDestroyed":
		var gone geckoContext
		if json.Unmarshal(params, &gone) == nil {
			g.mu.Lock()
			delete(g.frames, gone.Context)
			g.mu.Unlock()
		}
	case "browsingContext.load":
		var loaded geckoLoaded
		if json.Unmarshal(params, &loaded) == nil && loaded.Context == g.current() {
			select {
			case s.loaded <- struct{}{}:
			default:
			}
			go g.grant(originOf(loaded.URL))
		}
	case "browsingContext.userPromptOpened":
		var prompt geckoPromptEvent
		if json.Unmarshal(params, &prompt) == nil && g.inTab(prompt.Context) {
			s.mu.Lock()
			s.dialog = prompt.Type + ": " + prompt.Message
			s.mu.Unlock()
			go s.onDialog(dialogEvent{Type: prompt.Type, Message: prompt.Message, DefaultValue: prompt.DefaultValue})
		}
	case "browsingContext.userPromptClosed":
		var prompt geckoPromptEvent
		if json.Unmarshal(params, &prompt) == nil && g.inTab(prompt.Context) {
			s.mu.Lock()
			s.dialog = ""
			s.mu.Unlock()
		}
	case "log.entryAdded":
		var entry geckoLog
		if json.Unmarshal(params, &entry) != nil || !g.inTab(entry.Source.Context) {
			return
		}
		kind := entry.Method
		if entry.Type == "javascript" {
			kind = "exception"
		}
		if kind == "" {
			kind = entry.Level
		}
		s.remember(&s.console, logLine{At: time.Now(), Kind: kind, Text: entry.Text})
	case "browsingContext.downloadWillBegin":
		var began geckoDownload
		if json.Unmarshal(params, &began) == nil && g.inTab(began.Context) {
			s.mu.Lock()
			if s.beganDL == nil {
				s.beganDL = map[string]downloadRecord{}
			}
			s.beganDL[began.Navigation] = downloadRecord{URL: began.URL, Suggested: began.SuggestedFilename}
			s.mu.Unlock()
		}
	case "browsingContext.downloadEnd":
		var ended geckoDownload
		if json.Unmarshal(params, &ended) == nil && g.inTab(ended.Context) && ended.Status == "complete" {
			go s.onDownload(ended.Navigation, ended.Filepath)
		}
	case "network.beforeRequestSent":
		var event geckoNetwork
		if json.Unmarshal(params, &event) != nil {
			return
		}
		if event.IsBlocked && g.helper(event.Context) {
			go g.fulfillRequest(fetch.RequestID(event.Request.Request), 200, []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}}, []byte("<html></html>"))
			return
		}
		if !g.inTab(event.Context) {
			return
		}
		if event.IsBlocked {
			go s.onPaused(&fetch.EventRequestPaused{RequestID: fetch.RequestID(event.Request.Request), ResourceType: geckoResource(event.Request), Request: &network.Request{URL: event.Request.URL, Method: event.Request.Method, Headers: geckoHeaders(event.Request.Headers)}})
			return
		}
		s.onRequest(&network.EventRequestWillBeSent{
			RequestID: network.RequestID(event.Request.Request),
			Type:      geckoResource(event.Request),
			Request:   &network.Request{URL: event.Request.URL, Method: event.Request.Method, Headers: geckoHeaders(event.Request.Headers), HasPostData: event.Request.Method != "GET" && event.Request.Method != "HEAD"},
		})
	case "network.responseCompleted":
		var event geckoNetwork
		if json.Unmarshal(params, &event) != nil || !g.inTab(event.Context) {
			return
		}
		id, kind := network.RequestID(event.Request.Request), geckoResource(event.Request)
		s.onResponse(&network.EventResponseReceived{RequestID: id, Type: kind, Response: &network.Response{URL: event.Response.URL, Status: event.Response.Status, StatusText: event.Response.StatusText, MimeType: event.Response.MimeType, Headers: geckoHeaders(event.Response.Headers)}})
		if event.Response.Status >= 400 {
			s.remember(&s.requests, logLine{At: time.Now(), Kind: "response", URL: event.Response.URL, Status: int(event.Response.Status), Text: event.Response.StatusText})
		}
		if kind == network.ResourceTypeXHR || kind == network.ResourceTypeFetch {
			s.rememberAPI(apiCall{URL: event.Response.URL, Status: int(event.Response.Status)})
		}
		s.onFinished(&network.EventLoadingFinished{RequestID: id})
	case "network.fetchError":
		var event geckoNetwork
		if json.Unmarshal(params, &event) != nil || !g.inTab(event.Context) {
			return
		}
		s.onFailed(&network.EventLoadingFailed{RequestID: network.RequestID(event.Request.Request), ErrorText: event.ErrorText})
		s.remember(&s.requests, logLine{At: time.Now(), Kind: "failed", Text: event.ErrorText})
	case "script.message":
		var message geckoMessage
		if json.Unmarshal(params, &message) != nil {
			return
		}
		if payload, ok := geckoPlain(message.Data).(string); ok && message.Channel == geckoChannel {
			go s.onCodegen(payload)
		}
		if payload, ok := geckoPlain(message.Data).(string); ok && message.Channel == geckoExposeChannel {
			go s.onExpose(payload)
		}
	case "network.authRequired":
		var event geckoAuthEvent
		if json.Unmarshal(params, &event) == nil && g.inTab(event.Context) {
			go g.auth(event.Request.Request, event.Request.URL)
		}
	case "input.fileDialogOpened":
		var opened geckoFileDialog
		if json.Unmarshal(params, &opened) == nil && opened.Element != nil && g.inTab(opened.Context) {
			go s.onChooser(opened.Element.SharedID, handle{shared: opened.Element.SharedID}, opened.Multiple)
		}
	case "script.realmCreated":
		var realm geckoRealm
		if json.Unmarshal(params, &realm) == nil && realm.Type == "dedicated-worker" {
			s.emit("worker", socketEvent{ID: realm.Realm, URL: realm.Origin})
		}
	case "script.realmDestroyed":
		var realm geckoRealm
		if json.Unmarshal(params, &realm) == nil {
			s.emit("worker.close", socketEvent{ID: realm.Realm})
		}
	}
}

func geckoResource(request geckoRequest) network.ResourceType {
	switch {
	case request.Destination == "document" || request.Destination == "iframe":
		return network.ResourceTypeDocument
	case request.InitiatorType == "fetch":
		return network.ResourceTypeFetch
	case request.InitiatorType == "xmlhttprequest":
		return network.ResourceTypeXHR
	case request.InitiatorType == "beacon" || request.InitiatorType == "ping":
		return network.ResourceTypePing
	}
	return network.ResourceTypeOther
}

func geckoHeaders(headers []geckoHeader) network.Headers {
	out := network.Headers{}
	for _, header := range headers {
		out[header.Name] = header.Value.Value
	}
	return out
}

func (g *gecko) tab() string {
	return g.current()
}

func (g *gecko) gone() bool {
	select {
	case <-g.b.closed:
		return true
	default:
		return false
	}
}

func (g *gecko) prepare(sized bool) error {
	s := g.s
	if sized {
		if err := g.metrics(s.width, s.height, s.scale); err != nil {
			return &cli.Error{Code: cli.ExitFailure, Message: "could not size the page", Cause: err}
		}
	}
	g.mu.Lock()
	previous := g.overlay
	g.mu.Unlock()
	if previous != "" {
		_ = g.b.send("script.removePreloadScript", geckoScript{Script: previous}, nil)
	}
	var added geckoScript
	if err := g.b.send("script.addPreloadScript", geckoPreload{FunctionDeclaration: "() => {" + overlayBootstrap() + "}", Contexts: []string{g.current()}, Sandbox: worldName}, &added); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not prepare the page", Cause: err}
	}
	g.mu.Lock()
	g.overlay = added.Script
	g.frames = map[string]bool{}
	g.mu.Unlock()
	if tree, err := g.tree(g.current(), -1); err == nil {
		g.mu.Lock()
		var walk func(list []geckoContext)
		walk = func(list []geckoContext) {
			for _, one := range list {
				g.frames[one.Context] = true
				walk(one.Children)
			}
		}
		for _, top := range tree {
			walk(top.Children)
		}
		g.mu.Unlock()
	}
	g.collect()
	return g.ensureWorld()
}

func (g *gecko) run(expression string, sandbox string) (geckoValue, string, error) {
	return g.runIn("", expression, sandbox)
}

func (g *gecko) within(frame string) string {
	if frame == "" {
		return g.current()
	}
	return frame
}

func (g *gecko) runIn(frame string, expression string, sandbox string) (geckoValue, string, error) {
	var result geckoResult
	err := g.b.send("script.evaluate", geckoEvaluate{Expression: expression, Target: geckoTarget{Context: g.within(frame), Sandbox: sandbox}, AwaitPromise: true, ResultOwnership: "none"}, &result)
	if err != nil {
		return geckoValue{}, "", err
	}
	if result.Type == "exception" {
		return geckoValue{}, result.Exception.Text, nil
	}
	return result.Result, "", nil
}

func (g *gecko) ensureWorld() error {
	if raw, err := g.eval("typeof __nimonstrate === 'object' && __nimonstrate.version"); err == nil && len(raw) > 0 && string(raw) != "false" {
		return nil
	}
	if _, err := g.eval(overlayBootstrap()); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not inject the overlay", Cause: err}
	}
	return nil
}

func (g *gecko) eval(expression string) (json.RawMessage, error) {
	value, exception, err := g.run(expression, worldName)
	if err != nil {
		return nil, err
	}
	if exception != "" {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exception}
	}
	return geckoJSON(value)
}

func (g *gecko) evaluate(expression string) (json.RawMessage, string, error) {
	value, exception, err := g.run(expression, "")
	if err != nil || exception != "" {
		return nil, exception, err
	}
	raw, err := geckoJSON(value)
	return raw, "", err
}

func (g *gecko) frameEval(frame string, expression string) (json.RawMessage, error) {
	if frame == "" {
		return g.eval(expression)
	}
	if ready, _, err := g.runIn(frame, "typeof __nimonstrate === 'object'", worldName); err != nil || string(ready.Value) != "true" {
		if _, exception, err := g.runIn(frame, overlayBootstrap()+"__nimonstrate.show(false);", worldName); err != nil || exception != "" {
			return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not inject the overlay into the frame " + exception, Cause: err}
		}
	}
	value, exception, err := g.runIn(frame, expression, worldName)
	if err != nil {
		return nil, err
	}
	if exception != "" {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exception}
	}
	return geckoJSON(value)
}

type geckoWindow struct {
	Context string `json:"context"`
}

func (g *gecko) childFrame(frame string, owner string) (string, error) {
	raw, err := json.Marshal(owner)
	if err != nil {
		return "", err
	}
	if _, err := g.frameEval(frame, "0"); err != nil {
		return "", err
	}
	value, exception, err := g.runIn(frame, "(() => { const e = __nimonstrate.element("+string(raw)+"); return e && e.contentWindow })()", worldName)
	if err != nil {
		return "", err
	}
	if exception != "" {
		return "", &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exception}
	}
	var window geckoWindow
	if value.Type != "window" || json.Unmarshal(value.Value, &window) != nil || window.Context == "" {
		return "", cli.Refused(owner+" is not a frame on the page", "")
	}
	return window.Context, nil
}

func (g *gecko) element(frame string, target string) (handle, bool, error) {
	raw, err := json.Marshal(target)
	if err != nil {
		return handle{}, false, err
	}
	if _, err := g.frameEval(frame, "0"); err != nil {
		return handle{}, false, err
	}
	value, exception, err := g.runIn(frame, "__nimonstrate.element("+string(raw)+")", worldName)
	if err != nil {
		return handle{}, false, err
	}
	if exception != "" {
		return handle{}, false, &cli.Error{Code: cli.ExitFailure, Message: "overlay: " + exception}
	}
	if value.Type != "node" || value.SharedID == "" {
		return handle{}, false, nil
	}
	return handle{shared: value.SharedID, frame: frame}, true, nil
}

func (g *gecko) callOn(target handle, function string, args ...any) (json.RawMessage, error) {
	arguments := make([]geckoValue, 0, len(args))
	for _, arg := range args {
		local, err := geckoLocal(arg)
		if err != nil {
			return nil, err
		}
		arguments = append(arguments, local)
	}
	var result geckoResult
	err := g.b.send("script.callFunction", geckoCall{FunctionDeclaration: function, Target: geckoTarget{Context: g.within(target.frame)}, This: &geckoShared{SharedID: target.shared}, Arguments: arguments, AwaitPromise: true, ResultOwnership: "none"}, &result)
	if err != nil {
		return nil, err
	}
	if result.Type == "exception" {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "the function threw: " + result.Exception.Text}
	}
	raw, err := geckoJSON(result.Result)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return json.RawMessage("null"), nil
	}
	return raw, nil
}

func (g *gecko) release(target handle) {}

func (g *gecko) setFiles(target handle, files []string) error {
	return g.b.send("input.setFiles", geckoFiles{Context: g.within(target.frame), Element: geckoShared{SharedID: target.shared}, Files: files}, nil)
}

func (g *gecko) act(source geckoSource) error {
	return g.b.send("input.performActions", geckoActions{Context: g.current(), Actions: []geckoSource{source}}, nil)
}

func geckoButton(button input.MouseButton) int {
	switch button {
	case input.MouseButtonMiddle:
		return 1
	case input.MouseButtonRight:
		return 2
	}
	return 0
}

func (g *gecko) mouse(kind mouseKind, x float64, y float64, button input.MouseButton, count int64, modifiers keyModifier) error {
	move := geckoAction{Type: "pointerMove", X: math.Round(x), Y: math.Round(y)}
	actions := []geckoAction{move}
	switch kind {
	case mousePressed:
		actions = append(actions, geckoAction{Type: "pointerDown", Button: geckoButton(button)})
	case mouseReleased:
		actions = append(actions, geckoAction{Type: "pointerUp", Button: geckoButton(button)})
	}
	return g.act(geckoSource{Type: "pointer", ID: "mouse", Parameters: &geckoPointer{PointerType: "mouse"}, Actions: actions})
}

const geckoWheel = `((x, y, dx, dy) => {
	const under = document.elementFromPoint(x, y) || document.body;
	let el = under;
	while (el && el !== document.documentElement && el !== document.body) {
		const style = getComputedStyle(el);
		if (/(auto|scroll|overlay)/.test(style.overflowY) && el.scrollHeight > el.clientHeight + 1) break;
		el = el.parentElement;
	}
	const scroller = el && el !== document.documentElement && el !== document.body ? el : document.scrollingElement;
	if (!under.dispatchEvent(new WheelEvent("wheel", {deltaX: dx, deltaY: dy, clientX: x, clientY: y, bubbles: true, cancelable: true}))) return;
	scroller.scrollBy(dx, dy);
})`

func (g *gecko) wheel(x float64, y float64, dx float64, dy float64) error {
	_, exception, err := g.run(geckoWheel+"("+ftoa(x)+", "+ftoa(y)+", "+ftoa(dx)+", "+ftoa(dy)+")", "")
	if err == nil && exception != "" {
		return errors.New(exception)
	}
	return err
}

func (g *gecko) insertText(text string) error {
	var actions []geckoAction
	for _, r := range text {
		value := string(r)
		switch r {
		case '\n':
			value = geckoKeys["Enter"]
		case '\t':
			value = geckoKeys["Tab"]
		}
		actions = append(actions, geckoAction{Type: "keyDown", Value: value}, geckoAction{Type: "keyUp", Value: value})
	}
	if len(actions) == 0 {
		return nil
	}
	return g.act(geckoSource{Type: "key", ID: "keyboard", Actions: actions})
}

func geckoKey(key string) string {
	if runes := []rune(key); len(runes) == 1 {
		if named, found := kb.Keys[runes[0]]; found {
			if code, known := geckoKeys[named.Key]; known {
				return code
			}
		}
	}
	return key
}

func (g *gecko) keyActions(key string, modifiers []keyModifier, down bool, up bool) error {
	value := geckoKey(key)
	var actions []geckoAction
	for _, modifier := range modifiers {
		actions = append(actions, geckoAction{Type: "keyDown", Value: geckoModifiers[modifier]})
	}
	if down {
		actions = append(actions, geckoAction{Type: "keyDown", Value: value})
	}
	if up {
		actions = append(actions, geckoAction{Type: "keyUp", Value: value})
	}
	for index := len(modifiers) - 1; index >= 0; index-- {
		actions = append(actions, geckoAction{Type: "keyUp", Value: geckoModifiers[modifiers[index]]})
	}
	return g.act(geckoSource{Type: "key", ID: "keyboard", Actions: actions})
}

func (g *gecko) key(key string, modifiers []keyModifier) error {
	return g.keyActions(key, modifiers, true, true)
}

func (g *gecko) keyDown(key string, modifiers []keyModifier) error {
	return g.keyActions(key, nil, true, false)
}

func (g *gecko) keyUp(key string, modifiers []keyModifier) error {
	return g.keyActions(key, nil, false, true)
}

func (g *gecko) touch(x float64, y float64) error {
	actions := []geckoAction{{Type: "pointerMove", X: math.Round(x), Y: math.Round(y)}, {Type: "pointerDown"}, {Type: "pointerUp"}}
	return g.act(geckoSource{Type: "pointer", ID: "touch", Parameters: &geckoPointer{PointerType: "touch"}, Actions: actions})
}

func (g *gecko) navigate(url string) error {
	return g.b.send("browsingContext.navigate", geckoNavigate{Context: g.current(), URL: url, Wait: "complete"}, nil)
}

func (g *gecko) history(step int64) error {
	if step == 0 {
		return g.b.send("browsingContext.reload", geckoReload{Context: g.current(), Wait: "complete"}, nil)
	}
	err := g.b.send("browsingContext.traverseHistory", geckoTraverse{Context: g.current(), Delta: step}, nil)
	var refused *bidiError
	if errors.As(err, &refused) && refused.Code == "no such history entry" {
		return errNoHistory
	}
	return err
}

func (g *gecko) pageInfo() (string, string) {
	raw, _, err := g.evaluate("[location.href, document.title]")
	var info []string
	if err != nil || json.Unmarshal(raw, &info) != nil || len(info) != 2 {
		return "", ""
	}
	return info[0], info[1]
}

func (g *gecko) shot(context string, clip *box, beyond bool, format geckoFormat) (string, error) {
	params := geckoShot{Context: context, Origin: "viewport", Format: format}
	if beyond {
		params.Origin = "document"
	}
	if clip != nil {
		params.Clip = &geckoClip{Type: "box", X: clip.X, Y: clip.Y, Width: clip.W, Height: clip.H}
	}
	var shot geckoData
	if err := g.b.send("browsingContext.captureScreenshot", params, &shot); err != nil {
		return "", err
	}
	return shot.Data, nil
}

func (g *gecko) capture(clip *box, beyond bool) ([]byte, error) {
	data, err := g.shot(g.current(), clip, beyond, geckoFormat{Type: "image/png"})
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(data)
}

func (g *gecko) dialog(accept bool, text string) error {
	return g.b.send("browsingContext.handleUserPrompt", geckoPrompt{Context: g.current(), Accept: accept, UserText: text}, nil)
}

func (g *gecko) metrics(width int, height int, scale float64) error {
	params := geckoViewport{Context: g.current()}
	if width > 0 {
		params.Viewport = &geckoSize{Width: width, Height: height}
		params.DevicePixelRatio = &scale
	}
	return g.b.send("browsingContext.setViewport", params, nil)
}

func (g *gecko) media(features []*emulation.MediaFeature) error {
	return cli.Refused(g.s.browser+" has no command for emulating media features", "Run this in a Chromium browser.")
}

func (g *gecko) tabs() ([]tab, error) {
	pages, err := g.tree("", 0)
	if err != nil {
		return nil, err
	}
	current := g.current()
	g.mu.Lock()
	g.owned[current] = true
	for grown := true; grown; {
		grown = false
		for _, page := range pages {
			if !g.owned[page.Context] && g.owned[page.OriginalOpener] {
				g.owned[page.Context] = true
				grown = true
			}
		}
	}
	owned := g.owned
	g.mu.Unlock()
	out := []tab{}
	for _, page := range pages {
		if !owned[page.Context] {
			continue
		}
		title := ""
		var result geckoResult
		if err := g.b.send("script.evaluate", geckoEvaluate{Expression: "document.title", Target: geckoTarget{Context: page.Context}, ResultOwnership: "none"}, &result); err == nil {
			title, _ = geckoPlain(result.Result).(string)
		}
		out = append(out, tab{Index: len(out) + 1, ID: page.Context, URL: page.URL, Title: title, Current: page.Context == current})
	}
	return out, nil
}

func (g *gecko) useTab(id string) error {
	g.mu.Lock()
	g.context = id
	collector := g.collector
	g.collector = ""
	g.mu.Unlock()
	if collector != "" {
		_ = g.b.send("network.removeDataCollector", geckoCollector{Collector: collector}, nil)
	}
	if err := g.b.send("browsingContext.activate", geckoContextParams{Context: id}, nil); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not bring the tab forward", Cause: err}
	}
	return g.prepare(false)
}

func (g *gecko) openTab(url string) (string, error) {
	var created geckoContextParams
	if err := g.b.send("browsingContext.create", geckoCreate{Type: "tab", Background: true, UserContext: g.user}, &created); err != nil {
		return "", err
	}
	return created.Context, g.b.send("browsingContext.navigate", geckoNavigate{Context: created.Context, URL: url, Wait: "none"}, nil)
}

func (g *gecko) closeTab(id string) error {
	return g.b.send("browsingContext.close", geckoContextParams{Context: id}, nil)
}

func (g *gecko) collect() string {
	g.mu.Lock()
	known := g.collector
	g.mu.Unlock()
	if known != "" {
		return known
	}
	var added geckoCollector
	if err := g.b.send("network.addDataCollector", geckoCollect{DataTypes: []string{"response"}, MaxEncodedDataSize: bodyCeiling * 4, Contexts: []string{g.current()}}, &added); err != nil {
		return ""
	}
	g.mu.Lock()
	g.collector = added.Collector
	g.mu.Unlock()
	return added.Collector
}

func (g *gecko) requestBody(id network.RequestID) (string, error) {
	return "", cli.Refused(g.s.browser+" does not hand out request bodies", "")
}

func (g *gecko) responseBody(id network.RequestID) (string, error) {
	collector := g.collect()
	if collector == "" {
		return "", cli.Refused(g.s.browser+" does not hand out response bodies", "")
	}
	var data geckoBytes
	if err := g.b.send("network.getData", geckoGetData{DataType: "response", Request: string(id), Collector: collector}, &data); err != nil {
		return "", err
	}
	if data.Bytes.Type == "base64" {
		raw, err := base64.StdEncoding.DecodeString(data.Bytes.Value)
		return string(raw), err
	}
	return data.Bytes.Value, nil
}

func (g *gecko) intercept(on bool) error {
	g.mu.Lock()
	known := g.blocking
	g.blocking = ""
	g.mu.Unlock()
	if known != "" {
		_ = g.b.send("network.removeIntercept", geckoIntercepted{Intercept: known}, nil)
	}
	if !on {
		return nil
	}
	g.s.mu.Lock()
	var phases []string
	if len(g.s.routes) > 0 {
		phases = append(phases, "beforeRequestSent")
	}
	if g.s.emulated.HTTPCredentials != nil {
		phases = append(phases, "authRequired")
	}
	g.s.mu.Unlock()
	var added geckoIntercepted
	if err := g.b.send("network.addIntercept", geckoIntercept{Phases: phases, Contexts: []string{g.current()}}, &added); err != nil {
		return err
	}
	g.mu.Lock()
	g.blocking = added.Intercept
	g.mu.Unlock()
	return nil
}

func (g *gecko) continueRequest(id fetch.RequestID, override requestOverrides) {
	params := geckoContinue{Request: string(id), URL: override.URL, Method: override.Method}
	for name, value := range override.Headers {
		params.Headers = append(params.Headers, geckoHeader{Name: name, Value: geckoText{Type: "string", Value: value}})
	}
	if override.PostData != nil {
		params.Body = &geckoText{Type: "string", Value: *override.PostData}
	}
	_ = g.b.send("network.continueRequest", params, nil)
}

func (g *gecko) failRequest(id fetch.RequestID, reason network.ErrorReason) {
	_ = g.b.send("network.failRequest", geckoRequestParams{Request: string(id)}, nil)
}

func (g *gecko) fulfillRequest(id fetch.RequestID, status int, headers []*fetch.HeaderEntry, body []byte) {
	list := make([]geckoHeader, 0, len(headers))
	for _, header := range headers {
		list = append(list, geckoHeader{Name: header.Name, Value: geckoText{Type: "string", Value: header.Value}})
	}
	_ = g.b.send("network.provideResponse", geckoProvide{Request: string(id), StatusCode: status, ReasonPhrase: http.StatusText(status), Headers: list, Body: geckoText{Type: "base64", Value: base64.StdEncoding.EncodeToString(body)}}, nil)
}

func (g *gecko) auth(request string, address string) {
	answer, username, password := g.s.authAnswer(request, address)
	params := geckoAuth{Request: request, Action: "cancel"}
	if answer == authProvide {
		params.Action = "provideCredentials"
		params.Credentials = &geckoCredentials{Type: "password", Username: username, Password: password}
	}
	_ = g.b.send("network.continueWithAuth", params, nil)
}

func (g *gecko) chooser(on bool) error {
	return nil
}

func (g *gecko) expose() error {
	channel, err := json.Marshal(geckoChannelValue{Channel: geckoExposeChannel})
	if err != nil {
		return err
	}
	declaration := "(send) => { globalThis." + exposeBinding + " = (payload) => send(payload); }"
	arguments := []geckoValue{{Type: "channel", Value: channel}}
	var added geckoScript
	if err := g.b.send("script.addPreloadScript", geckoPreload{FunctionDeclaration: declaration, Arguments: arguments, Contexts: []string{g.current()}}, &added); err != nil {
		return err
	}
	g.mu.Lock()
	g.exposed = added.Script
	g.mu.Unlock()
	var result geckoResult
	return g.b.send("script.callFunction", geckoCall{FunctionDeclaration: declaration, Target: geckoTarget{Context: g.current()}, Arguments: arguments, ResultOwnership: "none"}, &result)
}

func (g *gecko) helper(context string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.helpers[context]
}

func (g *gecko) visit(origin string, expression string) (json.RawMessage, error) {
	var created geckoContextParams
	if err := g.b.send("browsingContext.create", geckoCreate{Type: "tab", Background: true, UserContext: g.user}, &created); err != nil {
		return nil, err
	}
	g.mu.Lock()
	if g.helpers == nil {
		g.helpers = map[string]bool{}
	}
	g.helpers[created.Context] = true
	g.mu.Unlock()
	var intercepted geckoIntercepted
	err := g.b.send("network.addIntercept", geckoIntercept{Phases: []string{"beforeRequestSent"}, Contexts: []string{created.Context}}, &intercepted)
	defer func() {
		if intercepted.Intercept != "" {
			_ = g.b.send("network.removeIntercept", intercepted, nil)
		}
		_ = g.closeTab(created.Context)
		g.mu.Lock()
		delete(g.helpers, created.Context)
		g.mu.Unlock()
	}()
	if err != nil {
		return nil, err
	}
	if err := g.b.send("browsingContext.navigate", geckoNavigate{Context: created.Context, URL: origin, Wait: "interactive"}, nil); err != nil {
		return nil, err
	}
	var result geckoResult
	if err := g.b.send("script.evaluate", geckoEvaluate{Expression: expression, Target: geckoTarget{Context: created.Context}, AwaitPromise: true, ResultOwnership: "none"}, &result); err != nil {
		return nil, err
	}
	if result.Type == "exception" {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: origin + ": " + result.Exception.Text}
	}
	return geckoJSON(result.Result)
}

func (g *gecko) grant(origin string) {
	g.s.mu.Lock()
	permissions := slices.Clone(g.s.emulated.Permissions)
	g.s.mu.Unlock()
	if origin == "" || len(permissions) == 0 {
		return
	}
	g.mu.Lock()
	if g.granted == nil {
		g.granted = map[string]bool{}
	}
	fresh := !g.granted[origin]
	g.granted[origin] = true
	g.mu.Unlock()
	if fresh {
		for _, name := range permissions {
			_ = g.b.send("permissions.setPermission", geckoPermission{Descriptor: geckoDescriptor{Name: name}, State: "granted", Origin: origin, UserContext: g.user}, nil)
		}
	}
}

func (g *gecko) emulate(next emulateRequest, previous emulateRequest) error {
	contexts := []string{g.current()}
	text := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	type command struct {
		method string
		params any
	}
	var commands []command
	changed := func(pick func(emulateRequest) any) bool {
		return !reflect.DeepEqual(pick(next), pick(previous))
	}
	if flagOf(next.IsMobile) {
		return cli.Refused(g.s.browser+" has no BiDi command for isMobile, a mobile viewport with the meta viewport tag honoured", "Run this in a Chromium browser.")
	}
	if changed(func(r emulateRequest) any { return r.UserAgent }) {
		commands = append(commands, command{"emulation.setUserAgentOverride", geckoUserAgentOverride{UserAgent: text(next.UserAgent), Contexts: contexts}})
	}
	if changed(func(r emulateRequest) any { return r.Locale }) {
		commands = append(commands, command{"emulation.setLocaleOverride", geckoLocaleOverride{Locale: text(next.Locale), Contexts: contexts}})
	}
	if changed(func(r emulateRequest) any { return r.TimezoneID }) {
		commands = append(commands, command{"emulation.setTimezoneOverride", geckoTimezoneOverride{Timezone: text(next.TimezoneID), Contexts: contexts}})
	}
	if changed(func(r emulateRequest) any { return r.Geolocation }) {
		commands = append(commands, command{"emulation.setGeolocationOverride", geckoGeolocationOverride{Coordinates: next.Geolocation, Contexts: contexts}})
	}
	if changed(func(r emulateRequest) any { return flagOf(r.Offline) }) {
		conditions := geckoNetworkConditions{Contexts: contexts}
		if flagOf(next.Offline) {
			conditions.NetworkConditions = &geckoNetworkType{Type: "offline"}
		}
		commands = append(commands, command{"emulation.setNetworkConditions", conditions})
	}
	if changed(func(r emulateRequest) any { return r.ExtraHTTPHeaders }) {
		headers := geckoExtraHeaders{Headers: []geckoHeader{}, Contexts: contexts}
		for name, value := range next.ExtraHTTPHeaders {
			headers.Headers = append(headers.Headers, geckoHeader{Name: name, Value: geckoText{Type: "string", Value: value}})
		}
		commands = append(commands, command{"network.setExtraHeaders", headers})
	}
	if changed(func(r emulateRequest) any { return r.JavaScriptEnabled == nil || *r.JavaScriptEnabled }) {
		scripting := geckoScripting{Contexts: contexts}
		if next.JavaScriptEnabled != nil && !*next.JavaScriptEnabled {
			off := false
			scripting.Enabled = &off
		}
		commands = append(commands, command{"emulation.setScriptingEnabled", scripting})
	}
	if changed(func(r emulateRequest) any { return flagOf(r.HasTouch) }) {
		touch := geckoTouch{Contexts: contexts}
		if flagOf(next.HasTouch) {
			points := 1
			touch.MaxTouchPoints = &points
		}
		commands = append(commands, command{"emulation.setTouchOverride", touch})
	}
	if changed(func(r emulateRequest) any { return r.Permissions }) {
		location, _ := g.pageInfo()
		origin := originOf(location)
		for _, name := range previous.Permissions {
			if origin != "" && !slices.Contains(next.Permissions, name) {
				commands = append(commands, command{"permissions.setPermission", geckoPermission{Descriptor: geckoDescriptor{Name: name}, State: "prompt", Origin: origin, UserContext: g.user}})
			}
		}
		for _, name := range next.Permissions {
			if origin != "" {
				commands = append(commands, command{"permissions.setPermission", geckoPermission{Descriptor: geckoDescriptor{Name: name}, State: "granted", Origin: origin, UserContext: g.user}})
			}
		}
		g.mu.Lock()
		g.granted = map[string]bool{origin: true}
		g.mu.Unlock()
	}
	for _, one := range commands {
		if err := g.b.send(one.method, one.params, nil); err != nil {
			return cli.Refused(g.s.browser+" has no BiDi "+one.method+": "+err.Error(), "Run this in a Chromium browser.")
		}
	}
	return nil
}

func (g *gecko) partition() geckoPartition {
	return geckoPartition{Type: "context", Context: g.current()}
}

func (g *gecko) cookies() ([]*network.Cookie, error) {
	var found geckoCookies
	if err := g.b.send("storage.getCookies", geckoStorage{Partition: g.partition()}, &found); err != nil {
		return nil, err
	}
	out := make([]*network.Cookie, 0, len(found.Cookies))
	for _, cookie := range found.Cookies {
		out = append(out, &network.Cookie{Name: cookie.Name, Value: cookie.Value.Value, Domain: cookie.Domain, Path: cookie.Path, Secure: cookie.Secure, HTTPOnly: cookie.HTTPOnly, SameSite: geckoSameSite(cookie.SameSite), Expires: float64(cookie.Expiry), Session: cookie.Expiry == 0, Priority: network.CookiePriorityMedium, SourceScheme: network.CookieSourceSchemeUnset})
	}
	return out, nil
}

func geckoSameSite(value string) network.CookieSameSite {
	switch strings.ToLower(value) {
	case "strict":
		return network.CookieSameSiteStrict
	case "lax":
		return network.CookieSameSiteLax
	case "none":
		return network.CookieSameSiteNone
	}
	return ""
}

func (g *gecko) setCookies(params []*network.CookieParam) error {
	for _, param := range params {
		cookie := geckoCookie{Name: param.Name, Value: geckoText{Type: "string", Value: param.Value}, Domain: param.Domain, Path: param.Path, Secure: param.Secure, HTTPOnly: param.HTTPOnly, SameSite: strings.ToLower(string(param.SameSite))}
		if param.Expires != 0 {
			cookie.Expiry = epochTime(param.Expires).Unix()
		}
		if err := g.b.send("storage.setCookie", geckoSetCookie{Cookie: cookie, Partition: g.partition()}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (g *gecko) clearCookies() error {
	return g.b.send("storage.deleteCookies", geckoStorage{Partition: g.partition()}, nil)
}

func (g *gecko) clearOrigin(origin string) error {
	_, err := g.visit(origin, "localStorage.clear(); sessionStorage.clear(); indexedDB.databases().then(list => Promise.all(list.map(one => new Promise(done => { const request = indexedDB.deleteDatabase(one.name); request.onsuccess = request.onerror = request.onblocked = () => done(true); }))))")
	return err
}

func (g *gecko) addScript(source string) (string, error) {
	var added geckoScript
	err := g.b.send("script.addPreloadScript", geckoPreload{FunctionDeclaration: "() => {" + source + "}", Contexts: []string{g.current()}}, &added)
	return added.Script, err
}

func (g *gecko) removeScript(id string) error {
	return g.b.send("script.removePreloadScript", geckoScript{Script: id}, nil)
}

func (g *gecko) screencast(on bool) error {
	g.mu.Lock()
	running := g.casting
	g.casting = nil
	g.mu.Unlock()
	if running != nil {
		close(running)
	}
	if !on {
		return nil
	}
	stop := make(chan struct{})
	g.mu.Lock()
	g.casting = stop
	g.mu.Unlock()
	go func() {
		ticker := time.NewTicker(time.Second / geckoFrames)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-g.b.closed:
				return
			case <-ticker.C:
				at := time.Now()
				data, err := g.shot(g.current(), nil, false, geckoFormat{Type: "image/jpeg", Quality: 0.85})
				if err != nil {
					continue
				}
				raw, err := base64.StdEncoding.DecodeString(data)
				if err != nil {
					continue
				}
				g.s.onFrame(raw, at, func() {})
			}
		}
	}()
	return nil
}

func (g *gecko) downloads(dir string) error {
	return g.b.send("browser.setDownloadBehavior", geckoDownloads{DownloadBehavior: geckoDownloadBehavior{Type: "allowed", DestinationFolder: dir}}, nil)
}

func (g *gecko) bind(name string) string {
	return "(send) => { globalThis." + name + " = (payload) => send(payload); }"
}

func (g *gecko) binding(name string, on bool) error {
	g.mu.Lock()
	known := g.bound
	g.bound = ""
	g.mu.Unlock()
	if known != "" {
		_ = g.b.send("script.removePreloadScript", geckoScript{Script: known}, nil)
	}
	if !on {
		_, err := g.eval("delete globalThis." + name)
		return err
	}
	channel, err := json.Marshal(geckoChannelValue{Channel: geckoChannel})
	if err != nil {
		return err
	}
	arguments := []geckoValue{{Type: "channel", Value: channel}}
	var added geckoScript
	if err := g.b.send("script.addPreloadScript", geckoPreload{FunctionDeclaration: g.bind(name), Arguments: arguments, Contexts: []string{g.current()}, Sandbox: worldName}, &added); err != nil {
		return err
	}
	g.mu.Lock()
	g.bound = added.Script
	g.mu.Unlock()
	var result geckoResult
	return g.b.send("script.callFunction", geckoCall{FunctionDeclaration: g.bind(name), Target: geckoTarget{Context: g.current(), Sandbox: worldName}, Arguments: arguments, ResultOwnership: "none"}, &result)
}

func (g *gecko) close(withBrowser bool) {
	s := g.s
	_ = g.screencast(false)
	g.mu.Lock()
	overlay := g.overlay
	g.mu.Unlock()
	if overlay != "" {
		_ = g.b.send("script.removePreloadScript", geckoScript{Script: overlay}, nil)
	}
	switch {
	case !s.ownTab:
	case withBrowser:
		_ = g.b.send("browser.close", nil, nil)
	case g.user != "":
		_ = g.b.send("browser.removeUserContext", geckoUser{UserContext: g.user}, nil)
	case s.closeTab:
		_ = g.closeTab(g.current())
	default:
		_ = g.metrics(0, 0, 0)
	}
	g.b.close()
}
