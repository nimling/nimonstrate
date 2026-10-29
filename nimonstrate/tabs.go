package nimonstrate

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type tabsRequest struct {
	Use   string `json:"use,omitempty"`
	Close string `json:"close,omitempty"`
}

type tab struct {
	Index   int    `json:"index"`
	ID      string `json:"id"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Current bool   `json:"current"`
}

func (s *Session) tabs() ([]tab, error) {
	infos, err := target.GetTargets().Do(s.browserExecutor())
	if err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not read the tabs", Cause: err}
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

func pickTab(tabs []tab, wanted string) (tab, error) {
	if index, err := strconv.Atoi(wanted); err == nil {
		for _, one := range tabs {
			if one.Index == index {
				return one, nil
			}
		}
	}
	found := []tab{}
	for _, one := range tabs {
		if strings.HasPrefix(one.ID, wanted) || strings.Contains(one.URL, wanted) {
			found = append(found, one)
		}
	}
	if len(found) != 1 {
		return tab{}, cli.Refused("no single tab matches "+wanted+", run nimon tabs for the list", "")
	}
	return found[0], nil
}

func (s *Session) useTab(chosen tab) error {
	next, _ := chromedp.NewContext(s.ctx, chromedp.WithTargetID(target.ID(chosen.ID)))
	if err := chromedp.Run(next); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not attach to the tab", Cause: err}
	}
	s.mu.Lock()
	s.ctx = next
	s.world = 0
	s.frame = ""
	s.mu.Unlock()
	s.listen()
	if err := target.ActivateTarget(target.ID(chosen.ID)).Do(s.browserExecutor()); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "could not bring the tab forward", Cause: err}
	}
	return s.prepare(false)
}

var (
	tabsUse   string
	tabsClose string
)

var tabsCmd = &cobra.Command{
	Use:     "tabs [--use n|id|url] [--close n|id|url]",
	Short:   "The tabs this session drives and the ones they opened, the current one marked; --use drives another, such as a popup the page opened, --close shuts one",
	Example: "  nimon tabs\n  nimon tabs --use 2\n  nimon tabs --close checkout",
	GroupID: groupBrowser,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("tabs", tabsRequest{Use: tabsUse, Close: tabsClose})(cmd, args)
	},
}

func init() {
	ops["tabs"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[tabsRequest](payload)
		if err != nil {
			return nil, err
		}
		list, err := s.tabs()
		if err != nil {
			return nil, err
		}
		if request.Use != "" {
			chosen, err := pickTab(list, request.Use)
			if err != nil {
				return nil, err
			}
			if !chosen.Current {
				s.step("tabs", chosen.URL, "")
				if err := s.useTab(chosen); err != nil {
					return nil, err
				}
			}
		}
		if request.Close != "" {
			if list, err = s.tabs(); err != nil {
				return nil, err
			}
			chosen, err := pickTab(list, request.Close)
			if err != nil {
				return nil, err
			}
			if chosen.Current {
				return nil, cli.Refused("that is the tab the session drives, use another first or nimon close", "")
			}
			if err := target.CloseTarget(target.ID(chosen.ID)).Do(s.browserExecutor()); err != nil {
				return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not close the tab", Cause: err}
			}
			for wait := 0; wait < 20; wait++ {
				left, err := s.tabs()
				if err != nil {
					return nil, err
				}
				if !slices.ContainsFunc(left, func(one tab) bool { return one.ID == chosen.ID }) {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		return s.tabs()
	}
	tabsCmd.Flags().StringVar(&tabsUse, "use", "", "drive this tab: its number, an id prefix or part of its url")
	tabsCmd.Flags().StringVar(&tabsClose, "close", "", "close this tab: its number, an id prefix or part of its url")
	rootCmd.AddCommand(tabsCmd)
}
