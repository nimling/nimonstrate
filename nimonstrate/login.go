package nimonstrate

import (
	"encoding/json"
	"os"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type loginRequest struct {
	User       string `json:"user"`
	Pass       string `json:"pass"`
	UserTarget string `json:"user_target,omitempty"`
	PassTarget string `json:"pass_target,omitempty"`
	Submit     string `json:"submit,omitempty"`
}

func (s *Session) login(request loginRequest) (any, error) {
	wasRead := s.readOnly()
	if wasRead {
		s.mu.Lock()
		s.mode = modeWrite
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			s.mode = modeRead
			s.mu.Unlock()
		}()
	}
	userTarget := request.UserTarget
	if userTarget == "" {
		userTarget = "css=input[type=email], input[name=email], input[name=username], input[autocomplete=username], input[type=text]"
	}
	passTarget := request.PassTarget
	if passTarget == "" {
		passTarget = "css=input[type=password]"
	}
	delay := settingDuration("NIMON_TYPING_DELAY", 40*time.Millisecond)
	if request.User != "" {
		if err := s.typeText(userTarget, request.User, delay); err != nil {
			return nil, cli.Refused("could not fill the username field; name it with --user-field css=...: "+err.Error(), "")
		}
	}
	if err := s.typeText(passTarget, request.Pass, delay); err != nil {
		return nil, cli.Refused("could not fill the password field; name it with --pass-field css=...: "+err.Error(), "")
	}
	if request.Submit != "" {
		if _, err := s.click(request.Submit, input.Left, 1); err != nil {
			return nil, err
		}
	} else if _, err := s.press("Enter"); err != nil {
		return nil, err
	}
	s.settle(800 * time.Millisecond)
	url, title := s.pageInfo()
	return map[string]string{"url": url, "title": title}, nil
}

var (
	loginUser      string
	loginUserEnv   string
	loginPassEnv   string
	loginUserField string
	loginPassField string
	loginSubmit    string
)

var loginCmd = &cobra.Command{
	Use:     "login",
	Short:   "Fill a username and password form and submit it, for signing a test account into your own app. The password is read from an environment variable, never typed on the command line or stored",
	GroupID: groupBrowser,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		pass := os.Getenv(loginPassEnv)
		if loginPassEnv == "" || pass == "" {
			return cli.Rejected("set --pass-env to the name of an environment variable holding the password, so it never appears on the command line", "")
		}
		user := loginUser
		if loginUserEnv != "" {
			user = os.Getenv(loginUserEnv)
		}
		request := loginRequest{User: user, Pass: pass, Submit: loginSubmit}
		if loginUserField != "" {
			request.UserTarget = loginUserField
		}
		if loginPassField != "" {
			request.PassTarget = loginPassField
		}
		var result map[string]string
		if err := call("login", request, &result); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), result)
	},
}

func init() {
	ops["login"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[loginRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.login(request)
	}
	loginCmd.Flags().StringVar(&loginUser, "user", "", "the username or email, a literal value")
	loginCmd.Flags().StringVar(&loginUserEnv, "user-env", "", "an environment variable holding the username, preferred over --user")
	loginCmd.Flags().StringVar(&loginPassEnv, "pass-env", "", "the environment variable holding the password; required, so the password is never on the command line")
	loginCmd.Flags().StringVar(&loginUserField, "user-field", "", "css target of the username field, when the default guess misses")
	loginCmd.Flags().StringVar(&loginPassField, "pass-field", "", "css target of the password field, when the default guess misses")
	loginCmd.Flags().StringVar(&loginSubmit, "submit", "", "the submit control to click; Enter is pressed when unset")
	rootCmd.AddCommand(loginCmd)
}
