package nimonstrate

import (
	"encoding/json"
	"net/url"
	"time"

	"github.com/spf13/cobra"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

const tabBarScript = `(() => {
	const tiny = /^(no|en|nb|nn|sv|da|de|fr|es)$/i;
	const unsafe = /(logg ?ut|log ?out|sign ?out|tema|theme|språk|language|dark|light|slett|delete|remove|fjern|lever|send|book|bestill(?!ing)|ny |new |create|opprett|lagre|save|submit|godkjenn|approve|før timer|registrer|betal|pay|kjøp|buy)/i;
	const groups = new Map();
	for (const b of document.querySelectorAll('button, [role="tab"], [role="menuitem"], [role="link"]')) {
		if (b.closest('[data-nimonstrate-overlay]') || b.disabled) continue;
		const r = b.getBoundingClientRect();
		if (!r.width || !r.height) continue;
		const name = (b.getAttribute('aria-label') || b.textContent || '').trim().replace(/\s+/g, ' ');
		if (!name || name.length > 30 || tiny.test(name) || unsafe.test(name)) continue;
		const parent = b.parentElement;
		if (!parent) continue;
		if (!groups.has(parent)) groups.set(parent, []);
		groups.get(parent).push({ role: b.getAttribute('role') || (b.tagName === 'BUTTON' ? 'button' : 'link'), name });
	}
	const out = [];
	const seen = new Set();
	for (const [parent, items] of groups) {
		if (items.length < 3 && parent.getAttribute('role') !== 'tablist') continue;
		for (const item of items) {
			if (!seen.has(item.name)) { seen.add(item.name); out.push(item); }
		}
	}
	return out;
})()`

type tabButton struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

type routeFound struct {
	Button string `json:"button"`
	URL    string `json:"url"`
}

func (s *Session) discoverRoutes() ([]routeFound, error) {
	start, _ := s.pageInfo()
	origin, err := url.Parse(start)
	if err != nil {
		return nil, err
	}
	var buttons []tabButton
	if err := chromedp.Run(s.ctx, chromedp.Evaluate(tabBarScript, &buttons)); err != nil {
		return nil, err
	}
	var found []routeFound
	seen := map[string]bool{start: true}
	for _, button := range buttons {
		target := "role=" + button.Role + "[name=" + quoteName(button.Name) + "]"
		hit, err := s.resolve(target)
		if err != nil {
			continue
		}
		if err := s.moveTo(hit.CX, hit.CY, input.None); err != nil {
			continue
		}
		_ = s.mouse(input.MousePressed, hit.CX, hit.CY, input.Left, 1)
		_ = s.mouse(input.MouseReleased, hit.CX, hit.CY, input.Left, 1)
		s.settleVisual(2 * time.Second)
		now, _ := s.pageInfo()
		parsed, err := url.Parse(now)
		if err == nil && parsed.Host == origin.Host && !seen[now] {
			seen[now] = true
			found = append(found, routeFound{Button: button.Name, URL: now})
		}
		if now != start {
			if err := chromedp.Run(s.ctx, chromedp.Navigate(start)); err != nil {
				return found, err
			}
			s.settle(300 * time.Millisecond)
			_ = s.ensureWorld()
			s.settleVisual(2 * time.Second)
		}
	}
	return found, nil
}

func quoteName(name string) string {
	raw, _ := json.Marshal(name)
	return string(raw)
}

func init() {
	ops["routes"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.discoverRoutes()
	}
}

var routesCmd = &cobra.Command{
	Use:     "routes",
	Short:   "Click every button of the page's tab bars and list the same site urls they lead to, then return",
	GroupID: groupBrowser,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("routes", nil)(cmd, args)
	},
}

func init() {
	ops["tabs"] = func(s *Session, payload json.RawMessage) (any, error) {
		var buttons []tabButton
		err := chromedp.Run(s.ctx, chromedp.Evaluate(tabBarScript, &buttons))
		return buttons, err
	}
	rootCmd.AddCommand(routesCmd)
}
