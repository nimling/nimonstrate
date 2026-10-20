package nimonstrate

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp/kb"
	"github.com/nimling/nimbody/cli"

	"github.com/spf13/cobra"
)

const (
	modeRead  = "read"
	modeWrite = "write"
)

var (
	mutatingName = regexp.MustCompile(`(?i)\b(save|create|add|new|delete|remove|update|edit|submit|send|publish|post|pay|buy|order|confirm|approve|reject|archive|restore|upload|import|export|sync|run|start|stop|reset|clear|apply|sign ?out|log ?out|logout|disconnect|revoke|invite|assign|move|rename|duplicate|copy|share|accept|decline|mark|complete|finish|register|subscribe|unsubscribe|enable|disable|activate|deactivate|generate|regenerate|deploy|release|merge|checkout|transfer|withdraw|deposit|book|cancel booking|lagre|opprett|slett|fjern|oppdater|send inn|publiser|bekreft|godkjenn|avvis|logg ut)\b`)
	safeName     = regexp.MustCompile(`(?i)^(open|close|menu|more|show|hide|expand|collapse|next|previous|prev|back|filter|search|sort|view|details|toggle|tab|cancel|dismiss|skip|refresh|reload|zoom|play|pause|info|help|options|settings|preview|select all|none|all|today|month|week|day|year|list|grid|table|lukk|åpne|vis|skjul|neste|forrige|tilbake|søk|filtrer|detaljer|avbryt)\b`)
	mutatingHref = regexp.MustCompile(`(?i)(logout|log-out|signout|sign-out|/delete|/remove|/destroy)`)
)

func (s *Session) readOnly() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode == modeRead
}

func (s *Session) guardClick(found hit) error {
	if !s.readOnly() {
		return nil
	}
	name := strings.TrimSpace(found.Name)
	if found.Role == "" && found.Tag == "" {
		return cli.Refused("read mode: a click at coordinates cannot be checked; name the control, or nimon mode write lifts the guard", "")
	}
	switch found.Role {
	case "link":
		if mutatingHref.MatchString(found.Href) || mutatingName.MatchString(name) {
			return cli.Refused("read mode: the link "+controlName(name)+" looks like it changes something; nimon mode write lifts the guard", "")
		}
		return nil
	case "button", "menuitem", "switch", "checkbox", "radio", "option", "menuitemcheckbox", "menuitemradio":
		if safeName.MatchString(name) && !mutatingName.MatchString(name) {
			return nil
		}
		if mutatingName.MatchString(name) || found.Tag == "button" || found.Tag == "input" {
			return cli.Refused("read mode: clicking "+controlName(name)+" may change something; nimon mode write lifts the guard", "")
		}
	}
	return nil
}

func controlName(name string) string {
	if name == "" {
		return "an unnamed control"
	}
	return "\"" + name + "\""
}

func (s *Session) guardInput(what string) error {
	if !s.readOnly() {
		return nil
	}
	return cli.Refused("read mode: "+what+" changes page state; nimon mode write lifts the guard", "")
}

type modeRequest struct {
	Mode string `json:"mode,omitempty"`
}

var modeCmd = &cobra.Command{
	Use:     "mode [read|write]",
	Short:   "Read mode refuses typing, selecting, uploading and clicks that look like they change something; write mode allows everything",
	GroupID: groupBrowser,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		request := modeRequest{}
		if len(args) == 1 {
			if args[0] != modeRead && args[0] != modeWrite {
				return cli.Rejected("the modes are read and write", "")
			}
			request.Mode = args[0]
		}
		return remote("mode", request)(cmd, args)
	},
}

func init() {
	ops["mode"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[modeRequest](payload)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		if request.Mode != "" {
			s.mode = request.Mode
		}
		mode := s.mode
		s.mu.Unlock()
		return map[string]string{"mode": mode}, nil
	}
	rootCmd.AddCommand(modeCmd)
}

func (s *Session) guardKey(key string, modifiers []input.Modifier, label string) error {
	if !s.readOnly() {
		return nil
	}
	if len(modifiers) == 0 && (key == kb.Tab || key == kb.Escape || key == kb.ArrowUp || key == kb.ArrowDown || key == kb.ArrowLeft || key == kb.ArrowRight || key == kb.Home || key == kb.End || key == kb.PageUp || key == kb.PageDown) {
		return nil
	}
	return cli.Refused("read mode: pressing "+label+" may act on the page; Tab, Escape, the arrows, Home, End, PageUp and PageDown are allowed, nimon mode write lifts the guard", "")
}
