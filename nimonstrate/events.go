package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const (
	exposeBinding = "__nimonExpose"
	authProvide   = "ProvideCredentials"
	authCancel    = "CancelAuth"
	authDefault   = "Default"
	eventCeiling  = 200
)

type socketEvent struct {
	ID      string `json:"id"`
	URL     string `json:"url,omitempty"`
	Sent    bool   `json:"sent,omitempty"`
	Payload string `json:"payload,omitempty"`
	Opcode  int    `json:"opcode,omitempty"`
}

type dialogEvent struct {
	Type         string `json:"type"`
	Message      string `json:"message"`
	DefaultValue string `json:"defaultValue,omitempty"`
}

type chooserEvent struct {
	ID       string `json:"id"`
	Multiple bool   `json:"multiple"`
}

type exposedCall struct {
	Name string            `json:"name"`
	ID   int               `json:"id"`
	Args []json.RawMessage `json:"args"`
}

type sessionEvent struct {
	Seq    int             `json:"seq"`
	At     time.Time       `json:"at"`
	Name   string          `json:"name"`
	Params json.RawMessage `json:"params,omitempty"`
}

type eventWaitRequest struct {
	Name    string `json:"name"`
	Timeout string `json:"timeout,omitempty"`
}

type exposeRequest struct {
	Name string `json:"name"`
}

type exposeReply struct {
	ID    int             `json:"id"`
	Value json.RawMessage `json:"value,omitempty"`
	Error string          `json:"error,omitempty"`
}

const exposeScript = `(() => {
	const name = %s;
	const state = (globalThis.__nimonExposed ||= { next: 0, pending: new Map() });
	globalThis.__nimonSettle ||= (id, error, value) => {
		const waiting = state.pending.get(id);
		if (!waiting) return;
		state.pending.delete(id);
		if (error) waiting.reject(new Error(error)); else waiting.resolve(value);
	};
	globalThis[name] = (...args) => new Promise((resolve, reject) => {
		const id = ++state.next;
		state.pending.set(id, { resolve, reject });
		globalThis.` + exposeBinding + `(JSON.stringify({ name, id, args }));
	});
})()`

func (s *Session) emit(name string, params any) {
	raw, err := json.Marshal(params)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.eventSeq++
	s.events = append(s.events, sessionEvent{Seq: s.eventSeq, At: time.Now(), Name: name, Params: raw})
	if len(s.events) > eventCeiling {
		s.events = s.events[len(s.events)-eventCeiling:]
	}
	channel := s.channel
	s.mu.Unlock()
	if channel != nil {
		channel.push(channelMessage{GUID: pageGUID, Method: name, Params: raw})
	}
}

func (s *Session) eventWait(request eventWaitRequest) (sessionEvent, error) {
	limit, err := patience(request.Timeout)
	if err != nil {
		return sessionEvent{}, err
	}
	deadline := time.Now().Add(limit)
	for {
		s.mu.Lock()
		for _, event := range s.events {
			if event.Seq > s.eventMark && event.Name == request.Name {
				s.mu.Unlock()
				return event, nil
			}
		}
		s.mu.Unlock()
		if time.Now().After(deadline) {
			return sessionEvent{}, &cli.Error{Code: cli.ExitFailure, Message: "no " + request.Name + " event since the last action within " + limit.String()}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *Session) onDialog(event dialogEvent) {
	s.emit("dialog", event)
	s.mu.Lock()
	plan := s.dialogPlan
	s.dialogPlan = nil
	s.mu.Unlock()
	if plan != nil {
		_ = s.handleDialog(plan.Accept, plan.Text)
	}
}

func (s *Session) onChooser(id string, target handle, multiple bool) {
	s.mu.Lock()
	if s.choosers == nil {
		s.choosers = map[string]handle{}
	}
	s.choosers[id] = target
	s.chooserLast = id
	plan := s.uploadPlan
	s.uploadPlan = nil
	s.mu.Unlock()
	s.emit("filechooser", chooserEvent{ID: id, Multiple: multiple})
	if plan != nil {
		_ = s.answerChooser(id, plan.Files, plan.Payloads)
	}
}

func (s *Session) answerChooser(id string, files []string, payloads []filePayload) error {
	s.mu.Lock()
	target, found := s.choosers[id]
	delete(s.choosers, id)
	s.mu.Unlock()
	if !found {
		return cli.Refused("no file chooser "+id+" is open", "")
	}
	defer s.driver.release(target)
	_, err := s.fillFiles(target, files, payloads)
	return err
}

func (s *Session) pendingChooser() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, found := s.choosers[s.chooserLast]
	return s.chooserLast, found
}

func (s *Session) authAnswer(id string, address string) (string, string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempted == nil {
		s.attempted = map[string]bool{}
	}
	credentials := s.emulated.HTTPCredentials
	if s.attempted[id] {
		return authCancel, "", ""
	}
	if credentials != nil && (credentials.Origin == "" || strings.EqualFold(originOf(address), credentials.Origin)) {
		s.attempted[id] = true
		return authProvide, credentials.Username, credentials.Password
	}
	return authDefault, "", ""
}

func (s *Session) syncFetch() error {
	s.mu.Lock()
	need := len(s.routes) > 0 || s.emulated.HTTPCredentials != nil
	was := s.fetching
	s.fetching = need
	s.mu.Unlock()
	if need {
		return s.driver.intercept(true)
	}
	if was {
		return s.driver.intercept(false)
	}
	return nil
}

func (s *Session) onExpose(payload string) {
	var call exposedCall
	if json.Unmarshal([]byte(payload), &call) != nil {
		return
	}
	s.emit("expose", call)
}

func (s *Session) expose(request exposeRequest) (map[string]string, error) {
	if request.Name == "" {
		return nil, cli.Rejected("expose needs a name for the function on the page", "")
	}
	s.mu.Lock()
	first := !s.exposed
	s.exposed = true
	s.mu.Unlock()
	if first {
		if err := s.driver.expose(); err != nil {
			return nil, err
		}
	}
	source := strings.Replace(exposeScript, "%s", strconv.Quote(request.Name), 1)
	if _, err := s.initScript(source); err != nil {
		return nil, err
	}
	return map[string]string{"exposed": request.Name}, s.pageEval(source, nil)
}

func (s *Session) exposeSettle(reply exposeReply) error {
	value := string(reply.Value)
	if value == "" {
		value = "undefined"
	}
	return s.pageEval("globalThis.__nimonSettle("+strconv.Itoa(reply.ID)+", "+strconv.Quote(reply.Error)+", "+value+")", nil)
}

func (s *Session) initScript(source string) (string, error) {
	id, err := s.driver.addScript(source)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.scripts = append(s.scripts, id)
	s.mu.Unlock()
	return id, nil
}

func init() {
	ops["event.wait"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[eventWaitRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.eventWait(request)
	}
	ops["expose"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[exposeRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.expose(request)
	}
	ops["expose.reply"] = func(s *Session, payload json.RawMessage) (any, error) {
		reply, err := decode[exposeReply](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"settled": true}, s.exposeSettle(reply)
	}
}

type initScriptRequest struct {
	Source string `json:"source,omitempty"`
	Clear  bool   `json:"clear,omitempty"`
}

var initScriptClear bool

var initScriptCmd = &cobra.Command{
	Use:     "init-script <file|code>",
	Short:   "Run a script in every page before its own scripts do, on every navigation of the session, after Playwright's addInitScript; --clear removes the ones added",
	Example: "  nimon init-script ./stub-date.js\n  nimon init-script \"window.__flag = true\"\n  nimon init-script --clear",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if initScriptClear {
			return remote("init-script", initScriptRequest{Clear: true})(cmd, args)
		}
		if len(args) != 1 {
			return cli.Rejected("init-script needs a file or code, or --clear", "")
		}
		source := args[0]
		path := source
		if !filepath.IsAbs(path) {
			path = filepath.Join(workDir(), path)
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return cli.Rejected("cannot read "+path+": "+err.Error(), "")
			}
			source = string(raw)
		}
		return remote("init-script", initScriptRequest{Source: source})(cmd, args)
	},
}

func init() {
	ops["init-script"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[initScriptRequest](payload)
		if err != nil {
			return nil, err
		}
		if request.Clear {
			s.mu.Lock()
			ids := s.scripts
			s.scripts = nil
			s.mu.Unlock()
			for _, id := range ids {
				_ = s.driver.removeScript(id)
			}
			return map[string]int{"removed": len(ids)}, nil
		}
		id, err := s.initScript(request.Source)
		return map[string]string{"script": id}, err
	}
	initScriptCmd.Flags().BoolVar(&initScriptClear, "clear", false, "remove every init script added, and the exposed functions with them")
	rootCmd.AddCommand(initScriptCmd)
}
