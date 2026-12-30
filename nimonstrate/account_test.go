package nimonstrate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nimling/nimbody/v2/cli"
)

type memoryKeychain map[string]string

func (m memoryKeychain) Get(service, account string) (string, error) {
	held, found := m[service+"/"+account]
	if !found {
		return "", errors.New("not there")
	}
	return held, nil
}

func (m memoryKeychain) Put(service, account, secret string) error {
	m[service+"/"+account] = secret
	return nil
}

func (m memoryKeychain) Delete(service, account string) error {
	delete(m, service+"/"+account)
	return nil
}

func pinKeychain(t *testing.T, ring cli.Keyring) {
	t.Helper()

	was := cli.Keychain
	cli.Keychain = ring
	t.Cleanup(func() { cli.Keychain = was })
}

func TestAnAccountKeepsItsCredentialsInTheKeychainAndNeverInTheFile(t *testing.T) {
	home := pinHome(t)
	ring := memoryKeychain{}
	pinKeychain(t, ring)
	t.Setenv("PROBE_USER", "someone@example.test")
	t.Setenv("PROBE_PASS", "a long secret")

	var added accountView
	jsonCLI(t, &added, "account", "add", "research", "--platform", "reddit", "--browser", "auto", "--user-env", "PROBE_USER", "--pass-env", "PROBE_PASS")
	if added.Secret != secretKeychain || !added.Password || added.Mode != modeRead || added.Profile != "account-research" || added.Session != "account-research" || added.Scope != scopeHome {
		t.Fatalf("got %+v", added)
	}
	if strings.Contains(added.User, "someone") {
		t.Fatalf("the username is shown unmasked: %s", added.User)
	}
	file, err := os.ReadFile(filepath.Join(home, ".nimon", accountsFileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(file), "someone") || strings.Contains(string(file), "a long secret") {
		t.Fatalf("the accounts file holds a credential: %s", file)
	}
	if len(ring) != 1 || ring["nimon/account-research"] == "" || strings.Contains(ring["nimon/account-research"], "a long secret") {
		t.Fatalf("the keychain holds %v", ring)
	}
	found, err := findAccount("research")
	if err != nil {
		t.Fatal(err)
	}
	secret, err := found.secret()
	if err != nil || secret.User != "someone@example.test" || secret.Pass != "a long secret" {
		t.Fatalf("got %+v, %v", secret, err)
	}

	if code, _, errOut := runCLI(t, "account", "add", "research", "--platform", "reddit"); code != cli.ExitRejected || !strings.Contains(errOut, "already there") {
		t.Fatalf("a second account of the same name exited %d: %s", code, errOut)
	}
	var removed map[string]any
	jsonCLI(t, &removed, "account", "remove", "research")
	if removed["removed"] != true || len(ring) != 0 {
		t.Fatalf("got %v with the keychain at %v", removed, ring)
	}
	if code, _, _ := runCLI(t, "account", "show", "research"); code != cli.ExitRejected {
		t.Fatalf("a removed account is still shown, exit %d", code)
	}
}

func TestWithoutAKeychainTheCredentialIsAPrivateFileAtHomeAndRefusedForALocalAccount(t *testing.T) {
	home := pinHome(t)
	pinKeychain(t, nil)
	t.Setenv("PROBE_PASS", "a long secret")

	var added accountView
	jsonCLI(t, &added, "account", "add", "research", "--platform", "linkedin", "--pass-env", "PROBE_PASS")
	if added.Secret != secretFile {
		t.Fatalf("got %+v", added)
	}
	info, err := os.Stat(filepath.Join(home, ".nimon", accountSecretsDir, "research"+accountSecretSuffix))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("got %v, %v", info, err)
	}
	if code, _, errOut := runCLI(t, "account", "add", "shared", "--platform", "linkedin", "--pass-env", "PROBE_PASS", "--local"); code != cli.ExitUnauthenticated || !strings.Contains(errOut, "committed") {
		t.Fatalf("a credential for a local account with no keychain exited %d: %s", code, errOut)
	}
}

func TestALocalAccountTakesOverTheHomeOneAndItsSettingsAreChecked(t *testing.T) {
	pinHome(t)
	pinKeychain(t, memoryKeychain{})

	okCLI(t, "account", "add", "research", "--platform", "reddit")
	okCLI(t, "account", "add", "research", "--platform", "linkedin", "--local", "--mode", "post", "--pause", "8s", "--operations", "company,search-people")
	var listed []accountView
	jsonCLI(t, &listed, "account", "list")
	if len(listed) != 1 || listed[0].Scope != scopeLocal || listed[0].Platform != "linkedin" || listed[0].Mode != modePost || listed[0].Pause != "8s" || len(listed[0].Operations) != 2 {
		t.Fatalf("got %+v", listed)
	}
	found, _ := findAccount("research")
	if !found.allows("company") || found.allows("feed") {
		t.Fatal("the operations of an account are the ones it lists")
	}
	for _, wrong := range [][]string{
		{"account", "add", "Not Ok", "--platform", "reddit"},
		{"account", "add", "other", "--platform", "nowhere"},
		{"account", "set", "research", "--mode", "everything"},
		{"account", "set", "research", "--pause", "soon"},
		{"account", "set", "research", "--browser", "NoSuchBrowser"},
	} {
		if code, _, _ := runCLI(t, wrong...); code == cli.ExitOK {
			t.Fatalf("nimon %v was taken", wrong)
		}
	}
}

func TestAnOperationAboveTheModeOfTheAccountOrOutsideItsListIsRefusedBeforeABrowserOpens(t *testing.T) {
	pinHome(t)
	pinKeychain(t, memoryKeychain{})

	okCLI(t, "account", "add", "research", "--platform", "reddit", "--operations", "subreddit,comment")
	if code, _, errOut := runCLI(t, "account", "run", "research", "comment", "url=https://www.reddit.com/r/x/comments/1/y/", "text=hello"); code != cli.ExitRefused || !strings.Contains(errOut, "needs post mode") {
		t.Fatalf("a post operation on a read account exited %d: %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "account", "run", "research", "search", "query=go"); code != cli.ExitRefused || !strings.Contains(errOut, "is not one of them") {
		t.Fatalf("an operation outside the list exited %d: %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "account", "run", "research", "nothing"); code != cli.ExitRejected || !strings.Contains(errOut, "has no operation called nothing") {
		t.Fatalf("an unknown operation exited %d: %s", code, errOut)
	}
}

func TestTheAccountCommandsAreToolsAndRemoveIsDestructive(t *testing.T) {
	if accountListCmd.Annotations["mcp"] != "read" || accountShowCmd.Annotations["mcp"] != "read" || accountStatusCmd.Annotations["mcp"] != "read" || platformListCmd.Annotations["mcp"] != "read" || platformShowCmd.Annotations["mcp"] != "read" {
		t.Fatal("the commands that only observe say so")
	}
	if accountRemoveCmd.Annotations["mcp"] != "destructive" {
		t.Fatal("remove is destructive")
	}
	for _, sub := range accountCmd.Commands() {
		if flag := sub.Flags().Lookup("pass"); flag != nil {
			t.Fatalf("%s takes a password as a flag value", sub.Name())
		}
		if sub.Example == "" {
			t.Fatalf("%s has no example", sub.Name())
		}
	}
}

func TestTheKeptSessionIsSealedOnDiskWithItsKeyInTheKeychainAndGoesWithTheAccount(t *testing.T) {
	home := pinHome(t)
	ring := memoryKeychain{}
	pinKeychain(t, ring)

	okCLI(t, "account", "add", "research", "--platform", "x")
	found, err := findAccount("research")
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := found.kept(); kept {
		t.Fatal("an account that never signed in has a kept session")
	}
	at := time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC)
	if err := found.putKept(accountKept{At: at, Cookies: []storedCookie{{Name: "auth_token", Value: "a session token", Domain: ".x.com", Path: "/"}}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".nimon", accountSecretsDir, "research"+accountKeptSuffix)
	sealed, err := os.ReadFile(path)
	info, _ := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 || strings.Contains(string(sealed), "a session token") || strings.Contains(string(sealed), "auth_token") {
		t.Fatalf("got %v, %v, %q", info, err, sealed)
	}
	if ring["nimon/account-research-session"] == "" || strings.Contains(ring["nimon/account-research-session"], "a session token") {
		t.Fatalf("the keychain holds %v", ring)
	}
	kept, ok := found.kept()
	if !ok || !kept.At.Equal(at) || len(kept.Cookies) != 1 || kept.Cookies[0].Value != "a session token" {
		t.Fatalf("got %+v, %v", kept, ok)
	}
	var shown accountView
	jsonCLI(t, &shown, "account", "show", "research")
	if shown.Kept != "2026-12-30T17:00:00Z" {
		t.Fatalf("got %+v", shown)
	}

	delete(ring, "nimon/account-research-session")
	if _, ok := found.kept(); ok {
		t.Fatal("a kept session opened without its key")
	}
	if err := found.putKept(kept); err != nil {
		t.Fatal(err)
	}
	okCLI(t, "account", "remove", "research")
	if _, err := os.Stat(path); !os.IsNotExist(err) || len(ring) != 0 {
		t.Fatalf("the kept session outlived the account: %v, keychain %v", err, ring)
	}

	pinKeychain(t, nil)
	if err := found.putKept(kept); err == nil {
		t.Fatal("a session was kept on a machine with no keychain")
	}
}
