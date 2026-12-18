package nimonstrate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const (
	redirectCeiling = 20
	failureShown    = 1000
)

var apiClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type requestRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Data    string            `json:"data,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Status  int               `json:"status,omitempty"`
	Timeout string            `json:"timeout,omitempty"`
}

type requestReply struct {
	Method       string          `json:"method"`
	URL          string          `json:"url"`
	Status       int             `json:"status"`
	StatusText   string          `json:"status_text,omitempty"`
	ResponseBody json.RawMessage `json:"response_body,omitempty"`
}

func domainMatches(host string, domain string) bool {
	if host == domain {
		return true
	}
	return strings.HasPrefix(domain, ".") && strings.HasSuffix("."+host, domain)
}

func pathMatches(requested string, scope string) bool {
	if requested == scope {
		return true
	}
	if !strings.HasSuffix(requested, "/") {
		requested += "/"
	}
	if !strings.HasSuffix(scope, "/") {
		scope += "/"
	}
	return strings.HasPrefix(requested, scope)
}

func localHost(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

func cookieMatches(cookie *network.Cookie, target *url.URL) bool {
	host := strings.ToLower(target.Hostname())
	if cookie.Secure && target.Scheme != "https" && !localHost(host) {
		return false
	}
	if !domainMatches(host, strings.ToLower(cookie.Domain)) {
		return false
	}
	requested := target.EscapedPath()
	if requested == "" {
		requested = "/"
	}
	if !pathMatches(requested, cookie.Path) {
		return false
	}
	return cookie.Session || cookie.Expires <= 0 || cookie.Expires*1000 >= float64(time.Now().UnixMilli())
}

func (s *Session) attachCookies(target *url.URL, headers http.Header) error {
	if headers.Get("Cookie") != "" {
		return nil
	}
	held, err := s.driver.cookies()
	if err != nil {
		return err
	}
	var pairs []string
	for _, cookie := range held {
		if cookieMatches(cookie, target) {
			pairs = append(pairs, cookie.Name+"="+cookie.Value)
		}
	}
	if len(pairs) > 0 {
		headers.Set("Cookie", strings.Join(pairs, "; "))
	}
	return nil
}

func defaultCookiePath(pathname string) string {
	parts := strings.Split(strings.TrimPrefix(pathname, "/"), "/")
	return "/" + strings.Join(parts[:len(parts)-1], "/")
}

func cookieSameSite(mode http.SameSite) network.CookieSameSite {
	switch mode {
	case http.SameSiteStrictMode:
		return network.CookieSameSiteStrict
	case http.SameSiteNoneMode:
		return network.CookieSameSiteNone
	}
	return network.CookieSameSiteLax
}

func (s *Session) storeCookies(target *url.URL, response *http.Response) {
	host := strings.ToLower(target.Hostname())
	var params []*network.CookieParam
	for _, cookie := range response.Cookies() {
		domain := strings.ToLower(cookie.Domain)
		switch {
		case domain == "":
			domain = host
		case strings.Contains(domain, ".") && !strings.HasPrefix(domain, "."):
			domain = "." + domain
		}
		if !domainMatches(host, domain) {
			continue
		}
		path := cookie.Path
		if !strings.HasPrefix(path, "/") {
			path = defaultCookiePath(target.Path)
		}
		param := &network.CookieParam{Name: cookie.Name, Value: cookie.Value, Domain: domain, Path: path, Secure: cookie.Secure, HTTPOnly: cookie.HttpOnly, SameSite: cookieSameSite(cookie.SameSite)}
		var expires time.Time
		switch {
		case cookie.MaxAge < 0:
			expires = time.Unix(1, 0)
		case cookie.MaxAge > 0:
			expires = time.Now().Add(time.Duration(cookie.MaxAge) * time.Second)
		case !cookie.Expires.IsZero():
			expires = cookie.Expires
		}
		if !expires.IsZero() {
			stamp := cdp.TimeSinceEpoch(expires)
			param.Expires = &stamp
		}
		params = append(params, param)
	}
	if len(params) == 0 {
		return
	}
	if err := s.driver.setCookies(params); err != nil {
		for _, param := range params {
			_ = s.driver.setCookies([]*network.CookieParam{param})
		}
	}
}

func redirected(status int) bool {
	return status == http.StatusMovedPermanently || status == http.StatusFound || status == http.StatusSeeOther || status == http.StatusTemporaryRedirect || status == http.StatusPermanentRedirect
}

func send(ctx context.Context, method string, target *url.URL, headers http.Header, body []byte) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	outgoing, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return nil, err
	}
	outgoing.Header = headers.Clone()
	return apiClient.Do(outgoing)
}

func (s *Session) requestHeaders(request requestRequest) (http.Header, []byte, error) {
	headers := http.Header{}
	agent, err := s.pageValue("navigator.userAgent")
	if err != nil {
		return nil, nil, err
	}
	headers.Set("User-Agent", agent)
	headers.Set("Accept", "*/*")
	location, _ := s.pageInfo()
	if opened, err := url.Parse(location); err == nil && (opened.Scheme == "http" || opened.Scheme == "https") {
		headers.Set("Origin", opened.Scheme+"://"+opened.Host)
	}
	for name, value := range request.Headers {
		headers.Set(name, value)
	}
	if request.Data == "" {
		return headers, nil, nil
	}
	if !json.Valid([]byte(request.Data)) {
		return nil, nil, cli.Rejected("--data is json, got "+request.Data, "")
	}
	if headers.Get("Content-Type") == "" {
		headers.Set("Content-Type", "application/json")
	}
	return headers, []byte(request.Data), nil
}

type transferred struct {
	URL        *url.URL
	Status     int
	StatusText string
	Header     http.Header
	Body       []byte
}

func (s *Session) transfer(method string, target *url.URL, headers http.Header, body []byte, limit time.Duration, redirects int) (transferred, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	first := target.String()
	for hops := 0; ; hops++ {
		if err := s.attachCookies(target, headers); err != nil {
			return transferred{}, err
		}
		response, err := send(ctx, method, target, headers, body)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return transferred{}, &cli.Error{Code: cli.ExitFailure, Message: method + " " + target.String() + " did not answer within " + limit.String()}
			}
			return transferred{}, &cli.Error{Code: cli.ExitFailure, Message: method + " " + target.String() + " failed", Cause: err}
		}
		received, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil {
			return transferred{}, &cli.Error{Code: cli.ExitFailure, Message: method + " " + target.String() + " broke off while answering", Cause: err}
		}
		s.storeCookies(target, response)
		location := response.Header.Get("Location")
		if redirected(response.StatusCode) && location != "" && hops < redirects {
			next, err := target.Parse(location)
			if err != nil {
				return transferred{}, &cli.Error{Code: cli.ExitFailure, Message: first + " answered a redirect to " + location + ", which is no url"}
			}
			headers = headers.Clone()
			headers.Del("Cookie")
			if ((response.StatusCode == http.StatusMovedPermanently || response.StatusCode == http.StatusFound) && method == http.MethodPost) || (response.StatusCode == http.StatusSeeOther && method != http.MethodGet && method != http.MethodHead) {
				method, body = http.MethodGet, nil
				for _, name := range []string{"Content-Encoding", "Content-Language", "Content-Length", "Content-Location", "Content-Type"} {
					headers.Del(name)
				}
			}
			if next.Scheme != target.Scheme || next.Host != target.Host {
				headers.Del("Authorization")
			}
			target = next
			continue
		}
		if redirected(response.StatusCode) && location != "" && redirects > 0 {
			return transferred{}, &cli.Error{Code: cli.ExitFailure, Message: method + " " + first + " went past " + strconv.Itoa(redirects) + " redirects"}
		}
		return transferred{URL: target, Status: response.StatusCode, StatusText: strings.TrimPrefix(response.Status, strconv.Itoa(response.StatusCode)+" "), Header: response.Header, Body: received}, nil
	}
}

func (s *Session) request(request requestRequest) (requestReply, error) {
	target, err := url.Parse(request.URL)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return requestReply{}, cli.Rejected("a request needs a full http or https url, got "+request.URL, "")
	}
	if request.Method != http.MethodGet {
		if err := s.guardInput("request " + strings.ToLower(request.Method)); err != nil {
			return requestReply{}, err
		}
	}
	limit, err := patience(request.Timeout)
	if err != nil {
		return requestReply{}, err
	}
	headers, body, err := s.requestHeaders(request)
	if err != nil {
		return requestReply{}, err
	}
	done, err := s.transfer(request.Method, target, headers, body, limit, redirectCeiling)
	if err != nil {
		return requestReply{}, err
	}
	reply := requestReply{Method: request.Method, URL: done.URL.String(), Status: done.Status, StatusText: done.StatusText, ResponseBody: bodyJSON(string(done.Body))}
	if request.Status != 0 && done.Status != request.Status {
		message := request.Method + " " + done.URL.String() + " answered " + strconv.Itoa(done.Status) + " " + reply.StatusText + ", expected " + strconv.Itoa(request.Status)
		if text := []rune(redactBody(string(done.Body), "application/json")); len(text) > 0 {
			message += "\nResponse text:\n" + string(text[:min(len(text), failureShown)])
		}
		return reply, &cli.Error{Code: cli.ExitFailure, Message: message}
	}
	return reply, nil
}

var (
	requestData    string
	requestHeaders []string
	requestStatus  int
)

var requestCmd = &cobra.Command{
	Use:     "request",
	Short:   "Send an http request from the open session with its cookies and origin, the way Playwright's page.request does, and print the status and the json body",
	GroupID: groupProject,
}

func init() {
	ops["request"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[requestRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.request(request)
	}
	for _, verb := range []string{"get", "post", "put", "patch", "delete"} {
		method := strings.ToUpper(verb)
		requestCmd.AddCommand(&cobra.Command{
			Use:   verb + " <url>",
			Short: "Send a " + method + " request from the open session and print its status and json body, --status asserts the status",
			Long: `Send a ` + method + ` request from the open session: the cookies it holds go with the request, the origin of the open page is sent as Origin, a cookie the answer sets is kept in the session, and a redirect is followed.
The url is a full url or a route resolved against NIMON_BASE_URL, as go does. --data is a json body, sent as application/json unless a --header says otherwise. --header is name:value, repeatable.
The reply is the method, the final url, the status and response_body as json. With --status the command fails unless the response has that status, and says what the body was.`,
			Example: "  nimon request " + verb + " http://localhost:4202/api/code --status 200\n  nimon request post /api/code --data '{\"name\":\"Door\"}' --header 'x-tenant:acme' --status 201 --as code",
			Args:    cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				target, err := resolveRoute(args[0])
				if err != nil {
					return err
				}
				request := requestRequest{Method: method, URL: target, Data: requestData, Status: requestStatus, Timeout: Setting("NIMON_TIMEOUT")}
				if len(requestHeaders) > 0 {
					request.Headers = map[string]string{}
				}
				for _, header := range requestHeaders {
					name, value, found := strings.Cut(header, ":")
					if !found || strings.TrimSpace(name) == "" {
						return cli.Rejected("a header looks like name:value, got "+header, "")
					}
					request.Headers[strings.TrimSpace(name)] = strings.TrimSpace(value)
				}
				return remote("request", request)(cmd, args)
			},
		})
	}
	requestCmd.PersistentFlags().StringVar(&requestData, "data", "", "the request body as json")
	requestCmd.PersistentFlags().StringArrayVar(&requestHeaders, "header", nil, "a request header as name:value, repeatable")
	requestCmd.PersistentFlags().IntVar(&requestStatus, "status", 0, "fail unless the response has this status")
	rootCmd.AddCommand(requestCmd)
}
