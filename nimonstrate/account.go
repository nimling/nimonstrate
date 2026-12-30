package nimonstrate

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

const (
	accountsFileName    = "accounts.yaml"
	accountSecretsDir   = "accounts"
	accountSecretSuffix = ".secret"
	accountKeptSuffix   = ".session"
	accountKeptKey      = "-session"
	accountKeyPrefix    = "account-"
	accountProfileStart = "account-"
	accountSessionStart = "account-"
	accountsHolder      = "accounts"
	accountIdle         = "10m"
	accountPause        = 3 * time.Second
	accountLoginWait    = 5 * time.Minute
	accountLoginPoll    = 3 * time.Second
	accountLoginSilent  = 4
	accountUserEnv      = "NIMON_ACCOUNT_USER"
	accountPassEnv      = "NIMON_ACCOUNT_PASS"
	browserAuto         = "auto"
	scopeHome           = "home"
	scopeLocal          = "local"
	secretKeychain      = "keychain"
	secretFile          = "file"
	secretNone          = "none"
)

var (
	accountName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	modeRank    = map[string]int{modeRead: 1, modePost: 2, modeWrite: 3}
)

type account struct {
	Name       string   `yaml:"-" json:"name"`
	Scope      string   `yaml:"-" json:"scope"`
	Platform   string   `yaml:"platform" json:"platform"`
	Profile    string   `yaml:"profile,omitempty" json:"profile"`
	Browser    string   `yaml:"browser,omitempty" json:"browser"`
	Mode       string   `yaml:"mode,omitempty" json:"mode"`
	Pause      string   `yaml:"pause,omitempty" json:"pause"`
	Operations []string `yaml:"operations,omitempty" json:"operations"`
	Secret     string   `yaml:"secret,omitempty" json:"secret"`
}

type accountsDocument struct {
	Accounts map[string]account `yaml:"accounts"`
}

type accountSecret struct {
	User string `json:"user,omitempty"`
	Pass string `json:"pass,omitempty"`
}

type accountKept struct {
	At      time.Time      `json:"at"`
	Cookies []storedCookie `json:"cookies"`
}

type accountView struct {
	account
	User     string `json:"user"`
	Password bool   `json:"password"`
	Kept     string `json:"kept"`
	Runs     string `json:"runs"`
	Session  string `json:"session"`
	File     string `json:"file"`
}

type accountState struct {
	Account  string `json:"account"`
	Platform string `json:"platform"`
	SignedIn bool   `json:"signed_in"`
	Blocked  bool   `json:"blocked"`
	How      string `json:"how,omitempty"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	Browser  string `json:"browser"`
	Session  string `json:"session"`
}

func accountsPath(scope string) (string, error) {
	if scope == scopeLocal {
		return filepath.Join(sourceRoot(), accountsFileName), nil
	}
	home, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, accountsFileName), nil
}

func readAccountsFile(scope string) (accountsDocument, string, error) {
	document := accountsDocument{Accounts: map[string]account{}}
	path, err := accountsPath(scope)
	if err != nil {
		return document, "", err
	}
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return document, path, nil
	}
	if err != nil {
		return document, path, err
	}
	if err := yaml.Unmarshal(body, &document); err != nil {
		return document, path, cli.Rejected("cannot read "+path+": "+err.Error(), "")
	}
	if document.Accounts == nil {
		document.Accounts = map[string]account{}
	}
	return document, path, nil
}

func writeAccountsFile(scope string, document accountsDocument) (string, error) {
	path, err := accountsPath(scope)
	if err != nil {
		return "", err
	}
	body, err := yaml.Marshal(document)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, body, 0o600)
}

func (a account) filled(name string, scope string) account {
	a.Name, a.Scope = name, scope
	if a.Profile == "" {
		a.Profile = accountProfileStart + name
	}
	if a.Browser == "" {
		a.Browser = browserAuto
	}
	if a.Mode == "" {
		a.Mode = modeRead
	}
	if a.Pause == "" {
		a.Pause = accountPause.String()
	}
	if a.Secret == "" {
		a.Secret = secretNone
	}
	return a
}

func readAccounts() ([]account, error) {
	merged := map[string]account{}
	for _, scope := range []string{scopeHome, scopeLocal} {
		document, _, err := readAccountsFile(scope)
		if err != nil {
			return nil, err
		}
		for name, entry := range document.Accounts {
			merged[name] = entry.filled(name, scope)
		}
	}
	accounts := make([]account, 0, len(merged))
	for _, entry := range merged {
		accounts = append(accounts, entry)
	}
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].Name < accounts[j].Name })
	return accounts, nil
}

func findAccount(name string) (account, error) {
	accounts, err := readAccounts()
	if err != nil {
		return account{}, err
	}
	for _, entry := range accounts {
		if entry.Name == name {
			return entry, nil
		}
	}
	return account{}, cli.Rejected("no account is called "+name, "nimon account list prints them, nimon account add "+name+" --platform <name> makes one.")
}

func (a account) validate() error {
	if !accountName.MatchString(a.Name) {
		return cli.Rejected("an account name is lower case letters, digits and dashes, got "+a.Name, "")
	}
	if _, err := findPlatform(a.Platform); err != nil {
		return err
	}
	if modeRank[a.Mode] == 0 {
		return cli.Rejected("mode is read, post or write, got "+a.Mode, "")
	}
	if _, err := time.ParseDuration(a.Pause); err != nil {
		return cli.Rejected("pause is a duration such as 3s, got "+a.Pause, "")
	}
	if a.Browser != browserAuto {
		if _, _, err := a.browser(); err != nil {
			return err
		}
	}
	return nil
}

func (a account) save() (string, error) {
	document, _, err := readAccountsFile(a.Scope)
	if err != nil {
		return "", err
	}
	document.Accounts[a.Name] = a
	return writeAccountsFile(a.Scope, document)
}

func secretKey(name string) string {
	return accountKeyPrefix + name
}

func secretPath(name string) (string, error) {
	home, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, accountSecretsDir, name+accountSecretSuffix), nil
}

func putSecret(name string, secret accountSecret) (string, error) {
	raw, err := json.Marshal(secret)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	path, err := secretPath(name)
	if err != nil {
		return "", err
	}
	if cli.Keychain != nil && cli.Keychain.Put(settings.Name, secretKey(name), encoded) == nil {
		_ = os.Remove(path)
		return secretKeychain, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return secretFile, os.WriteFile(path, []byte(encoded), 0o600)
}

func (a account) secret() (accountSecret, error) {
	var encoded string
	switch a.Secret {
	case secretKeychain:
		if cli.Keychain == nil {
			return accountSecret{}, cli.Unauthenticated("the credentials of "+a.Name+" live in a keychain this machine does not offer", "nimon account set "+a.Name+" --pass-env <VAR> stores them again.")
		}
		found, err := cli.Keychain.Get(settings.Name, secretKey(a.Name))
		if err != nil {
			return accountSecret{}, cli.Unauthenticated("the keychain holds no credentials for "+a.Name, "nimon account set "+a.Name+" --pass-env <VAR> stores them again.")
		}
		encoded = found
	case secretFile:
		path, err := secretPath(a.Name)
		if err != nil {
			return accountSecret{}, err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return accountSecret{}, cli.Unauthenticated("no credentials for "+a.Name+" at "+path, "nimon account set "+a.Name+" --pass-env <VAR> stores them again.")
		}
		encoded = string(body)
	default:
		return accountSecret{}, nil
	}
	var secret accountSecret
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || json.Unmarshal(raw, &secret) != nil {
		return accountSecret{}, cli.Unauthenticated("what is stored for "+a.Name+" is not a credential", "nimon account set "+a.Name+" --pass-env <VAR> stores it again.")
	}
	return secret, nil
}

func (a account) dropSecret() {
	if cli.Keychain != nil {
		_ = cli.Keychain.Delete(settings.Name, secretKey(a.Name))
	}
	if path, err := secretPath(a.Name); err == nil {
		_ = os.Remove(path)
	}
}

func keptPath(name string) (string, error) {
	home, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, accountSecretsDir, name+accountKeptSuffix), nil
}

func (a account) keptSeal(create bool) (cipher.AEAD, error) {
	if cli.Keychain == nil {
		return nil, errors.New("this machine has no keychain")
	}
	name := secretKey(a.Name) + accountKeptKey
	encoded, err := cli.Keychain.Get(settings.Name, name)
	key, decodeErr := base64.RawURLEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || decodeErr != nil || len(key) != 32 {
		if !create {
			return nil, errors.New("the keychain holds no key for the session of " + a.Name)
		}
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := cli.Keychain.Put(settings.Name, name, base64.RawURLEncoding.EncodeToString(key)); err != nil {
			return nil, err
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// keep saves the cookies the platform holds for the signed in account beside
// the profile, sealed with a key that lives only in the keychain, so the sign
// in outlives a profile that lost it. A machine with no keychain keeps none.
func (a account) keep(d steered, held platform) {
	args := []string{"cookies", "get"}
	for _, host := range held.Hosts {
		args = append(args, "https://"+host+"/")
	}
	var cookies []storedCookie
	if d.json(&cookies, args...) == nil && len(cookies) > 0 {
		_ = a.putKept(accountKept{At: time.Now().UTC(), Cookies: cookies})
	}
}

func (a account) putKept(kept accountKept) error {
	seal, err := a.keptSeal(true)
	if err != nil {
		return err
	}
	body, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	nonce := make([]byte, seal.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	path, err := keptPath(a.Name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, seal.Seal(nonce, nonce, body, []byte(a.Name)), 0o600)
}

func (a account) kept() (accountKept, bool) {
	path, err := keptPath(a.Name)
	if err != nil {
		return accountKept{}, false
	}
	sealed, err := os.ReadFile(path)
	if err != nil {
		return accountKept{}, false
	}
	seal, err := a.keptSeal(false)
	if err != nil || len(sealed) < seal.NonceSize() {
		return accountKept{}, false
	}
	body, err := seal.Open(nil, sealed[:seal.NonceSize()], sealed[seal.NonceSize():], []byte(a.Name))
	var kept accountKept
	if err != nil || json.Unmarshal(body, &kept) != nil || len(kept.Cookies) == 0 {
		return accountKept{}, false
	}
	return kept, true
}

// restore puts the kept cookies back into the session of the account. The
// platform decides whether they still sign it in: a session it ended on its
// side stays ended.
func (a account) restore(d steered) bool {
	kept, found := a.kept()
	if !found {
		return false
	}
	dir, err := runDir()
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return false
	}
	body, err := json.Marshal(kept.Cookies)
	if err != nil {
		return false
	}
	file := filepath.Join(dir, a.session()+accountKeptSuffix)
	if os.WriteFile(file, body, 0o600) != nil {
		return false
	}
	defer func() { _ = os.Remove(file) }()
	_, err = d.run("cookies", "set", file)
	return err == nil
}

func (a account) dropKept() {
	if cli.Keychain != nil {
		_ = cli.Keychain.Delete(settings.Name, secretKey(a.Name)+accountKeptKey)
	}
	if path, err := keptPath(a.Name); err == nil {
		_ = os.Remove(path)
	}
}
func (a account) browser() (string, string, error) {
	if a.Browser == "" || a.Browser == browserAuto {
		path, name, _ := chosenBrowser()
		if path == "" {
			return "", "", cli.Refused(name+" is not installed, and it is the browser nimon runs", "nimon config set browser=<"+browserNames()+"> picks another.")
		}
		return name, path, nil
	}
	if kind := kindNamed(a.Browser); kind != nil {
		path := installedPath(kind)
		if path == "" {
			return "", "", cli.Refused(kind.Name+" is not installed", "nimon account set "+a.Name+" browser=auto picks one that is.")
		}
		return kind.Name, path, nil
	}
	if _, err := resolveExecutable(a.Browser); err != nil {
		return "", "", err
	}
	return filepath.Base(a.Browser), a.Browser, nil
}

func (a account) session() string {
	return accountSessionStart + a.Name
}

func (a account) pause() time.Duration {
	pause, err := time.ParseDuration(a.Pause)
	if err != nil {
		return accountPause
	}
	return pause
}

func (a account) allows(operation string) bool {
	if len(a.Operations) == 0 {
		return true
	}
	for _, allowed := range a.Operations {
		if allowed == operation {
			return true
		}
	}
	return false
}

func (a account) profileStore() (string, error) {
	if a.Scope == scopeLocal {
		return storeRoot(), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, storeDirName), nil
}

type steered struct {
	session string
	env     []string
	mode    string
}

func (d steered) run(args ...string) (string, error) {
	executable, err := cli.Executable()
	if err != nil {
		return "", err
	}
	argv := append(append([]string{}, args...), "--no-banner", "--no-color")
	if d.session != "" {
		argv = append(argv, "--session", d.session)
	}
	cmd := exec.Command(executable, argv...)
	cmd.Env = append(os.Environ(), d.env...)
	cmd.Dir = workDir()
	var out, failed bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &failed
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(failed.String())
		if text == "" {
			text = strings.TrimSpace(out.String())
		}
		if text == "" {
			text = err.Error()
		}
		code := cli.ExitFailure
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		}
		return text, &cli.Error{Code: code, Message: "nimon " + args[0] + ": " + text}
	}
	return strings.TrimSpace(out.String()), nil
}

func (d steered) json(into any, args ...string) error {
	text, err := d.run(append(args, "--json")...)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), into)
}

func (d steered) evaluate(script string, into any) error {
	back := d.mode
	if back == "" {
		status, open := d.status()
		if !open {
			return cli.Refused("no session called "+d.session+" is open", "")
		}
		back = status.Mode
	}
	if back != modeWrite {
		if _, err := d.run("mode", modeWrite); err != nil {
			return err
		}
		defer func() { _, _ = d.run("mode", back) }()
	}
	text, err := d.run("eval", "--full", "--json", script)
	if err != nil {
		return err
	}
	var inner string
	if json.Unmarshal([]byte(text), &inner) == nil {
		text = inner
	}
	if err := json.Unmarshal([]byte(text), into); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "the page answered something that is not json: " + clipped(text, 200)}
	}
	return nil
}

func (d steered) truth(expression string) (bool, error) {
	if strings.TrimSpace(expression) == "" {
		return false, nil
	}
	var held bool
	err := d.evaluate("JSON.stringify(!!("+expression+"))", &held)
	return held, err
}

func (d steered) status() (statusReply, bool) {
	var status statusReply
	path, err := socketPath(d.session)
	if err != nil || !fileExists(path) {
		return status, false
	}
	return status, d.json(&status, "status") == nil
}

func clipped(text string, most int) string {
	if len(text) <= most {
		return text
	}
	return text[:most] + "…"
}

func (a account) driver() (steered, string, error) {
	name, path, err := a.browser()
	if err != nil {
		return steered{}, "", err
	}
	return steered{session: a.session(), env: []string{"NIMON_BROWSER=" + path, "NIMON_NEW_BROWSER=false"}, mode: a.Mode}, name, nil
}

// open puts the account on its platform in one browser instance that every
// account shares: the holder session owns the instance and its profile, and
// each account is a tab of it, so the accounts are tabs of one window, never a
// window each. A tab-of session owns only its tab, so closing it never ends
// the instance.
func (a account) open(d steered, headed bool, start string) error {
	if held, err := findPlatform(a.Platform); err == nil && held.Window {
		headed = true
	}
	if err := a.openHolder(d, headed); err != nil {
		return err
	}
	if _, open := d.status(); open {
		if start != "" && start != "about:blank" {
			if err := a.visit(d, start); err != nil {
				return err
			}
		}
	} else if _, err := d.run("open", start, "--tab-of", accountsHolder); err != nil {
		return err
	}
	_, err := d.run("mode", a.Mode)
	return err
}

// leave ends the session of the account and leaves the instance the accounts
// share running for the others in it. The instance ends with the last account.
func (a account) leave(d steered) error {
	if _, err := d.run("close"); err != nil {
		return err
	}
	for _, entry := range readRegistry() {
		if entry.State == stateLive && entry.Session != a.session() && strings.HasPrefix(entry.Session, accountSessionStart) {
			return nil
		}
	}
	holder := d
	holder.session = accountsHolder
	if _, up := holder.status(); up {
		_, err := holder.run("close", "--browser")
		return err
	}
	return nil
}

// openHolder makes sure the one shared instance is up. It runs headless unless
// a window is asked for, which a platform that refuses a headless browser
// does with window: true. A headless holder is replaced when a window is
// asked for, and a holder with a window is kept when a headless read comes in.
func (a account) openHolder(d steered, headed bool) error {
	holder := d
	holder.session = accountsHolder
	if status, up := holder.status(); up {
		if !headed || !status.Headless {
			return nil
		}
		if _, err := holder.run("close", "--browser"); err != nil {
			return err
		}
	}
	args := []string{"open", "about:blank", "--profile", accountsHolder}
	opened := holder
	if _, stored := storedProfile(accountsHolder); !stored {
		store, err := a.profileStore()
		if err != nil {
			return err
		}
		args = append(args, "--store")
		opened.env = append(append([]string{}, holder.env...), "NIMON_STORE="+store)
	}
	if headed {
		args = append(args, "--idle", accountIdle)
	} else {
		args = append(args, "--headless", "--idle", accountIdle)
	}
	_, err := opened.run(args...)
	return err
}

func lastVisitPath(name string) (string, error) {
	dir, err := runDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, accountSessionStart+name+".last"), nil
}

func (a account) wait() {
	path, err := lastVisitPath(a.Name)
	if err != nil {
		return
	}
	if info, err := os.Stat(path); err == nil {
		if since := time.Since(info.ModTime()); since < a.pause() {
			time.Sleep(a.pause() - since)
		}
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = os.WriteFile(path, nil, 0o600)
}

func (a account) visit(d steered, target string) error {
	a.wait()
	if _, err := d.run("run", "go "+target, "still"); err == nil {
		return nil
	}
	_, err := d.run("run", "go "+target, "still")
	return err
}

func (a account) state(d steered, held platform, browser string, how string) (accountState, error) {
	status, _ := d.status()
	state := accountState{Account: a.Name, Platform: held.Name, How: how, URL: status.URL, Title: status.Title, Browser: browser, Session: a.session()}
	var err error
	if state.SignedIn, err = d.truth(held.SignedIn); err != nil {
		return state, err
	}
	state.Blocked, err = d.truth(held.Blocked)
	if !state.SignedIn {
		state.How = ""
	} else {
		a.keep(d, held)
	}
	return state, err
}

func (a account) signIn(headed bool, wait time.Duration) (accountState, error) {
	held, err := findPlatform(a.Platform)
	if err != nil {
		return accountState{}, err
	}
	d, browser, err := a.driver()
	if err != nil {
		return accountState{}, err
	}
	if headed {
		return one(signInByHand([]account{a}, wait))
	}
	if err := a.open(d, false, "about:blank"); err != nil {
		return accountState{}, err
	}
	if err := a.visit(d, held.Home); err != nil {
		return accountState{}, err
	}
	state, err := a.state(d, held, browser, "the login kept in the profile")
	if err != nil || state.SignedIn {
		return state, err
	}
	if a.restore(d) {
		if err := a.visit(d, held.Home); err != nil {
			return accountState{}, err
		}
		if state, err = a.state(d, held, browser, "the session kept beside the profile"); err != nil || state.SignedIn {
			return state, err
		}
	}
	secret, _ := a.secret()
	if secret.Pass != "" && held.Login.Pass != "" {
		if state, err = a.fillLogin(d, held, browser, secret); err != nil || state.SignedIn {
			return state, err
		}
	}
	if err := a.leave(d); err != nil {
		return state, err
	}
	return one(signInByHand([]account{a}, wait))
}

func one(states []accountState, err error) (accountState, error) {
	if len(states) == 0 {
		return accountState{}, err
	}
	return states[0], err
}

func (a account) fillLogin(d steered, held platform, browser string, secret accountSecret) (accountState, error) {
	if err := a.visit(d, held.Login.URL); err != nil {
		return accountState{}, err
	}
	args := []string{"login", "--pass-env", accountPassEnv, "--pass-field", held.Login.Pass}
	if secret.User != "" && held.Login.User != "" {
		args = append(args, "--user-env", accountUserEnv, "--user-field", held.Login.User)
	}
	if held.Login.Submit != "" {
		args = append(args, "--submit", held.Login.Submit)
	}
	filling := d
	filling.env = append(append([]string{}, d.env...), accountUserEnv+"="+secret.User, accountPassEnv+"="+secret.Pass)
	if _, err := filling.run(args...); err == nil {
		_, _ = d.run("still")
	}
	return a.state(d, held, browser, "the credentials in the "+a.Secret)
}

// signInByHand opens the login pages of the accounts in a browser nothing
// drives: it is started plainly on the profile the accounts share, the way a
// person starts it, one tab per account, since a sign in is refused in a
// browser that a tool controls. It waits until the person quits the browser,
// then reads headless which accounts are signed in.
func signInByHand(accounts []account, wait time.Duration) ([]accountState, error) {
	first := accounts[0]
	d, _, err := first.driver()
	if err != nil {
		return nil, err
	}
	_, path, err := first.browser()
	if err != nil {
		return nil, err
	}
	pages := []string{}
	for _, a := range accounts {
		held, err := findPlatform(a.Platform)
		if err != nil {
			return nil, err
		}
		pages = append(pages, held.Login.URL)
		if own, _, err := a.driver(); err == nil {
			if _, open := own.status(); open {
				_ = a.leave(own)
			}
		}
	}
	holder := d
	holder.session = accountsHolder
	if _, stored := storedProfile(accountsHolder); !stored {
		if err := first.openHolder(d, false); err != nil {
			return nil, err
		}
	}
	if _, up := holder.status(); up {
		if _, err := holder.run("close", "--browser"); err != nil {
			return nil, err
		}
	}
	dir, stored := storedProfile(accountsHolder)
	if !stored {
		return nil, cli.Refused("the profile "+accountsHolder+" the accounts share is not stored", "")
	}
	executable := path
	if strings.HasSuffix(path, ".app") {
		executable = filepath.Join(path, "Contents", "MacOS", strings.TrimSuffix(filepath.Base(path), ".app"))
	}
	args := []string{"--user-data-dir=" + dir, "--no-first-run", "--no-default-browser-check"}
	if kind := kindOf(executable); kind != nil && kind.BiDi {
		args = []string{"--profile", dir, "--no-remote"}
	}
	window := exec.Command(executable, append(args, pages...)...)
	if err := window.Start(); err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "nimon: sign in in the window that opened, one tab per account, then quit that browser; nimon reads who is signed in once it is gone")
	gone := make(chan struct{})
	go func() { _ = window.Wait(); close(gone) }()
	select {
	case <-gone:
	case <-time.After(wait):
		return nil, cli.Unauthenticated("the sign in window was still open after "+wait.String(), "Quit that browser when you are signed in, then nimon account status <name> says who is in.")
	}
	states := []accountState{}
	var missing []string
	for _, a := range accounts {
		held, err := findPlatform(a.Platform)
		if err != nil {
			return states, err
		}
		own, browser, err := a.driver()
		if err != nil {
			return states, err
		}
		if err := a.open(own, false, "about:blank"); err != nil {
			return states, err
		}
		if err := a.visit(own, held.Home); err != nil {
			return states, err
		}
		state, err := a.state(own, held, browser, "by hand in the window that opened")
		if err != nil {
			return states, err
		}
		states = append(states, state)
		if !state.SignedIn {
			missing = append(missing, a.Name)
		}
	}
	if len(missing) > 0 {
		return states, cli.Unauthenticated("not signed in: "+strings.Join(missing, ", "), "nimon account login "+strings.Join(missing, " ")+" --headed opens the window again.")
	}
	return states, nil
}

func (a account) view() accountView {
	view := accountView{account: a, Session: a.session()}
	if secret, err := a.secret(); err == nil {
		view.User = cli.Mask(secret.User)
		view.Password = secret.Pass != ""
	}
	if kept, found := a.kept(); found {
		view.Kept = kept.At.Format(time.RFC3339)
	}
	if name, _, err := a.browser(); err == nil {
		view.Runs = name
	}
	view.File, _ = accountsPath(a.Scope)
	if view.Operations == nil {
		view.Operations = []string{}
	}
	return view
}

func readSecretLine(cmd *cobra.Command, fromEnv string, fromStdin bool) (string, error) {
	if fromEnv != "" {
		value := os.Getenv(fromEnv)
		if value == "" {
			return "", cli.Rejected("the environment variable "+fromEnv+" is empty", "")
		}
		return value, nil
	}
	if fromStdin {
		line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		if line = strings.TrimRight(line, "\r\n"); line == "" {
			if err == nil {
				err = errors.New("empty")
			}
			return "", cli.Rejected("no password on stdin: "+err.Error(), "")
		}
		return line, nil
	}
	if tty, ok := terminalIn(cmd); ok {
		fmt.Fprint(cmd.ErrOrStderr(), "password (blank to sign in by hand in a window): ")
		raw, err := term.ReadPassword(int(tty.Fd()))
		fmt.Fprintln(cmd.ErrOrStderr())
		if err != nil {
			return "", cli.Rejected("could not read the password: "+err.Error(), "")
		}
		return string(raw), nil
	}
	return "", nil
}

func terminalIn(cmd *cobra.Command) (*os.File, bool) {
	file, ok := cmd.InOrStdin().(*os.File)
	if ok && term.IsTerminal(int(file.Fd())) {
		return file, true
	}
	return nil, false
}

var (
	accountPlatform    string
	accountUser        string
	accountUserFrom    string
	accountPassFrom    string
	accountPassStdin   bool
	accountBrowser     string
	accountMode        string
	accountPauseFlag   string
	accountOps         []string
	accountHeaded      bool
	accountLocal       bool
	accountDropProfile bool
	accountWait        string
)

func (a account) withFlags(cmd *cobra.Command) account {
	flags := cmd.Flags()
	if flags.Changed("platform") {
		a.Platform = accountPlatform
	}
	if flags.Changed("browser") {
		a.Browser = accountBrowser
	}
	if flags.Changed("mode") {
		a.Mode = accountMode
	}
	if flags.Changed("pause") {
		a.Pause = accountPauseFlag
	}
	if flags.Changed("operations") {
		a.Operations = accountOps
	}
	return a
}

func (a account) withSecret(cmd *cobra.Command) (account, error) {
	user := accountUser
	if accountUserFrom != "" {
		user = os.Getenv(accountUserFrom)
	}
	if user == "" && accountUserFrom == "" {
		if tty, ok := terminalIn(cmd); ok {
			fmt.Fprint(cmd.ErrOrStderr(), "username or email for "+a.Name+": ")
			line, _ := bufio.NewReader(tty).ReadString('\n')
			user = strings.TrimSpace(line)
		}
	}
	pass, err := readSecretLine(cmd, accountPassFrom, accountPassStdin)
	if err != nil {
		return a, err
	}
	if user == "" && pass == "" {
		return a, nil
	}
	held, _ := a.secret()
	if user != "" {
		held.User = user
	}
	if pass != "" {
		held.Pass = pass
	}
	if a.Scope == scopeLocal && cli.Keychain == nil {
		return a, cli.Unauthenticated("this machine has no keychain, and a credential is never written for a local "+projectDirName+", which is committed", "Add the account without --local.")
	}
	a.Secret, err = putSecret(a.Name, held)
	return a, err
}

var accountCmd = &cobra.Command{
	Use:     "account",
	Short:   "Accounts on platforms such as linkedin, reddit, x and facebook: where each signs in, the browser it runs headless in, what it may do, and its credentials in the keychain",
	GroupID: groupProject,
}

var accountListCmd = &cobra.Command{
	Use:         "list",
	Short:       "Every account in ~/.nimon/accounts.yaml and the local .nimon/accounts.yaml, with its platform, mode and the browser it runs in",
	Example:     "  nimon account list --json",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		accounts, err := readAccounts()
		if err != nil {
			return err
		}
		views := make([]accountView, 0, len(accounts))
		for _, entry := range accounts {
			views = append(views, entry.view())
		}
		return printValue(cmd.OutOrStdout(), views)
	},
}

var accountShowCmd = &cobra.Command{
	Use:         "show <name>",
	Short:       "One account in full: its settings, the browser detected for it, and whether a username and a password are stored, never their values",
	Example:     "  nimon account show research",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		found, err := findAccount(args[0])
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), found.view())
	},
}

var accountAddCmd = &cobra.Command{
	Use:     "add <name> --platform <name>",
	Short:   "Add an account on a platform to ~/.nimon/accounts.yaml, or to the local .nimon with --local; on a terminal it asks for the username and the password, which go to the keychain, never to the file",
	Example: "  nimon account add research --platform linkedin --user-env LI_USER --pass-env LI_PASS",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		scope := scopeHome
		if accountLocal {
			scope = scopeLocal
		}
		document, _, err := readAccountsFile(scope)
		if err != nil {
			return err
		}
		if _, exists := document.Accounts[args[0]]; exists {
			return cli.Rejected("an account called "+args[0]+" is already there", "nimon account set "+args[0]+" changes it.")
		}
		added := account{}.withFlags(cmd).filled(args[0], scope)
		if err := added.validate(); err != nil {
			return err
		}
		if added, err = added.withSecret(cmd); err != nil {
			return err
		}
		if _, err := added.save(); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), added.view())
	},
}

var accountSetCmd = &cobra.Command{
	Use:     "set <name>",
	Short:   "Change an account: its browser, mode, pause, the operations it may run, whether it runs with a window, or the credentials in the keychain",
	Example: "  nimon account set research --mode post --operations company,search-people",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		found, err := findAccount(args[0])
		if err != nil {
			return err
		}
		changed := found.withFlags(cmd)
		if err := changed.validate(); err != nil {
			return err
		}
		if changed, err = changed.withSecret(cmd); err != nil {
			return err
		}
		if _, err := changed.save(); err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), changed.view())
	},
}

var accountRemoveCmd = &cobra.Command{
	Use:         "remove <name>",
	Short:       "Remove an account, its credentials and its kept session; its browser profile and its sign in are kept unless --profile is given",
	Example:     "  nimon account remove research",
	Annotations: map[string]string{"mcp": "destructive"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		found, err := findAccount(args[0])
		if err != nil {
			return err
		}
		if d, _, err := found.driver(); err == nil {
			if _, open := d.status(); open {
				_ = found.leave(d)
			}
		}
		found.dropSecret()
		found.dropKept()
		document, _, err := readAccountsFile(found.Scope)
		if err != nil {
			return err
		}
		delete(document.Accounts, found.Name)
		if _, err := writeAccountsFile(found.Scope, document); err != nil {
			return err
		}
		removed := map[string]any{"account": found.Name, "removed": true, "profile": "kept"}
		if !accountDropProfile {
			return printValue(cmd.OutOrStdout(), removed)
		}
		if path, stored := storedProfile(found.Profile); stored {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
			removed["profile"] = "removed"
		}
		return printValue(cmd.OutOrStdout(), removed)
	},
}

var accountLoginCmd = &cobra.Command{
	Use:     "login <name>...",
	Short:   "Sign accounts in and keep the logins in the profile they share: reuses the login already there, else puts back the session kept beside the profile, else fills the username and password from the keychain headless; when that cannot finish, or with --headed, the login pages open as tabs of one browser that nothing drives, for a person to sign in and quit",
	Example: "  nimon account login research\n  nimon account login linkedin reddit x facebook --headed",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wait, err := parseDuration(accountWait, accountLoginWait)
		if err != nil {
			return cli.Rejected("--wait is a duration such as 5m, got "+accountWait, "")
		}
		found := []account{}
		for _, name := range args {
			one, err := findAccount(name)
			if err != nil {
				return err
			}
			found = append(found, one)
		}
		if accountHeaded {
			states, err := signInByHand(found, wait)
			if len(states) > 0 {
				_ = printValue(cmd.OutOrStdout(), states)
			}
			return err
		}
		states := []accountState{}
		var failed error
		for _, one := range found {
			state, err := one.signIn(false, wait)
			if state.Account != "" {
				states = append(states, state)
			}
			if err != nil && failed == nil {
				failed = err
			}
		}
		if len(states) == 1 && len(found) == 1 {
			_ = printValue(cmd.OutOrStdout(), states[0])
		} else if len(states) > 0 {
			_ = printValue(cmd.OutOrStdout(), states)
		}
		return failed
	},
}

var accountStatusCmd = &cobra.Command{
	Use:         "status <name>",
	Short:       "Open the account headless on its platform and say whether it is signed in, or stopped by a check that needs a person",
	Example:     "  nimon account status research",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		found, err := findAccount(args[0])
		if err != nil {
			return err
		}
		held, err := findPlatform(found.Platform)
		if err != nil {
			return err
		}
		d, browser, err := found.driver()
		if err != nil {
			return err
		}
		if err := found.open(d, false, "about:blank"); err != nil {
			return err
		}
		if err := found.visit(d, held.Home); err != nil {
			return err
		}
		state, err := found.state(d, held, browser, "the login kept in the profile")
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), state)
	},
}

var accountOpenCmd = &cobra.Command{
	Use:     "open <name> [url]",
	Short:   "Open the session of an account without a window, on its own profile in the browser engine detected on this machine, and go to a url; every command then reaches it with --session account-<name>",
	Example: "  nimon account open research https://www.linkedin.com/feed/",
	Args:    cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		found, err := findAccount(args[0])
		if err != nil {
			return err
		}
		d, _, err := found.driver()
		if err != nil {
			return err
		}
		if err := found.open(d, false, "about:blank"); err != nil {
			return err
		}
		if len(args) == 2 {
			if err := found.visit(d, args[1]); err != nil {
				return err
			}
		}
		status, _ := d.status()
		return printValue(cmd.OutOrStdout(), status)
	},
}

var accountCloseCmd = &cobra.Command{
	Use:     "close <name>",
	Short:   "Close the session of an account and quit its browser; the login stays in its profile",
	Example: "  nimon account close research",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		found, err := findAccount(args[0])
		if err != nil {
			return err
		}
		d, _, err := found.driver()
		if err != nil {
			return err
		}
		if _, open := d.status(); open {
			if err := found.leave(d); err != nil {
				return err
			}
		}
		return printValue(cmd.OutOrStdout(), map[string]any{"account": found.Name, "closed": true})
	},
}

func init() {
	for _, sub := range []*cobra.Command{accountAddCmd, accountSetCmd} {
		flags := sub.Flags()
		flags.StringVar(&accountPlatform, "platform", "", "the platform the account is on, one of nimon platform list")
		flags.StringVar(&accountUser, "user", "", "the username or email, stored in the keychain")
		flags.StringVar(&accountUserFrom, "user-env", "", "an environment variable holding the username, preferred over --user")
		flags.StringVar(&accountPassFrom, "pass-env", "", "the environment variable holding the password, stored in the keychain; a password is never a flag value")
		flags.BoolVar(&accountPassStdin, "pass-stdin", false, "read the password from the first line of stdin, stored in the keychain")
		flags.StringVar(&accountBrowser, "browser", browserAuto, "auto is the browser nimon runs, the default browser of this machine unless NIMON_BROWSER names another; or a browser name, or a path")
		flags.StringVar(&accountMode, "mode", modeRead, "the most the account may do: read, post or write")
		flags.StringVar(&accountPauseFlag, "pause", accountPause.String(), "the least time between two pages the account opens")
		flags.StringSliceVar(&accountOps, "operations", nil, "the operations the account may run, comma separated; all that its mode allows when empty")
	}
	accountAddCmd.Flags().BoolVar(&accountLocal, "local", false, "write the account to the local "+projectDirName+"/"+accountsFileName+" of this working folder instead of the home one")
	accountRemoveCmd.Flags().BoolVar(&accountDropProfile, "profile", false, "also remove the browser profile of the account, and with it the sign in")
	accountLoginCmd.Flags().BoolVar(&accountHeaded, "headed", false, "open a window for a person to sign in by hand, the one time an account shows a window")
	accountLoginCmd.Flags().StringVar(&accountWait, "wait", accountLoginWait.String(), "with --headed, how long the window waits for a person to sign in")
	accountCmd.AddCommand(accountListCmd, accountShowCmd, accountAddCmd, accountSetCmd, accountRemoveCmd, accountLoginCmd, accountStatusCmd, accountOpenCmd, accountCloseCmd, accountRunCmd)
	rootCmd.AddCommand(accountCmd)
}
