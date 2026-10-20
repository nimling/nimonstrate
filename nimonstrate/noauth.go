package nimonstrate

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type apiCall struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
}

func (s *Session) rememberAPI(call apiCall) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.apis {
		if existing.URL == call.URL {
			return
		}
	}
	s.apis = append(s.apis, call)
	if len(s.apis) > 400 {
		s.apis = s.apis[len(s.apis)-400:]
	}
}

func (s *Session) apiCalls() []apiCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]apiCall{}, s.apis...)
}

const noAuthScript = `(async () => {
	const urls = __URLS__;
	const out = [];
	for (const u of urls) {
		try {
			const r = await fetch(u, { credentials: 'omit', method: 'GET', redirect: 'manual' });
			const body = await r.text();
			out.push({ url: u, status: r.status, bytes: body.length });
		} catch (e) { out.push({ url: u, status: 0, bytes: 0 }); }
	}
	return out;
})()`

type noAuthResult struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
	Bytes  int    `json:"bytes"`
	Open   bool   `json:"open"`
}

func (s *Session) noauth() ([]noAuthResult, error) {
	page, _ := s.pageInfo()
	origin, err := url.Parse(page)
	if err != nil {
		return nil, err
	}
	var urls []string
	seen := map[string]bool{}
	for _, call := range s.apiCalls() {
		parsed, err := url.Parse(call.URL)
		if err != nil || parsed.Host != origin.Host || seen[call.URL] {
			continue
		}
		seen[call.URL] = true
		urls = append(urls, call.URL)
	}
	if len(urls) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(urls)
	if err != nil {
		return nil, err
	}
	raw, err := s.eval(strings.Replace(noAuthScript, "__URLS__", string(encoded), 1))
	if err != nil {
		return nil, err
	}
	var rows []noAuthResult
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Open = rows[i].Status >= 200 && rows[i].Status < 300 && rows[i].Bytes > 0
	}
	return rows, nil
}

func shortPath(raw string) string {
	if parsed, err := url.Parse(raw); err == nil {
		return parsed.Path
	}
	return raw
}

var noauthAuthorized bool

var noauthCmd = &cobra.Command{
	Use:   "noauth",
	Short: "Refetch each same-origin API call the session has seen with no credentials, and report any that still return data. Never touches another user's object; needs --authorized",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !noauthAuthorized {
			return cli.Refused("this sends requests to the app; run it only against a site you own or are authorized to test, and pass --authorized", "")
		}
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			return err
		}
		first, err := chartNow(cmd, false)
		if err != nil {
			return err
		}
		var rows []noAuthResult
		if err := call("noauth", nil, &rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			cmd.Println("no same-origin API calls were seen yet; drive the page so its requests are captured, then run this again")
			return nil
		}
		var findings []finding
		for _, row := range rows {
			if !row.Open {
				continue
			}
			findings = append(findings, finding{
				Finding:  "endpoint answers without credentials: " + shortPath(row.URL),
				Severity: "high",
				Area:     "access-control",
				Route:    first.Chart.Route,
				URL:      first.Chart.URL,
				Where:    row.URL,
				Detail:   "GET " + row.URL + " returned " + strconv.Itoa(row.Bytes) + " bytes with no cookie or token (status " + strconv.Itoa(row.Status) + "). An endpoint that serves data to an anonymous caller is not behind authentication.",
				Verify:   "Confirm this endpoint should be public. If not, require authentication on the server. This check omitted all credentials and never read another user's object.",
			})
		}
		if len(findings) > 0 {
			if dir, err := storePath(false, status.URL, "security"); err == nil {
				_, _ = writeFindings(dir, first.Chart, findings)
			}
		}
		cmd.Println(strconv.Itoa(len(findings)) + " of " + strconv.Itoa(len(rows)) + " endpoints answered with no credentials")
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var apisCmd = &cobra.Command{
	Use:         "apis",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The same-origin API calls the session has seen",
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("apis", nil)(cmd, args)
	},
}

func init() {
	ops["noauth"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.noauth()
	}
	ops["apis"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.apiCalls(), nil
	}
	noauthCmd.Flags().BoolVar(&noauthAuthorized, "authorized", false, "confirm you own or are authorized to test this app")
	securityCmd.AddCommand(noauthCmd, apisCmd)
}
