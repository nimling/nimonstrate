package nimonstrate

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

const (
	platformsDirName  = "platforms"
	platformFileName  = "platform.yaml"
	platformBuiltIn   = "built in"
	platformScrollBy  = "2400"
	platformGoalSteps = 25
	indexKind         = "page"
)

//go:embed platforms
var builtInPlatforms embed.FS

var argumentSlot = regexp.MustCompile(`\$\{([a-z][a-z0-9_]*)\}`)

type platformLogin struct {
	URL    string `yaml:"url" json:"url"`
	User   string `yaml:"user,omitempty" json:"user,omitempty"`
	Pass   string `yaml:"pass,omitempty" json:"pass,omitempty"`
	Submit string `yaml:"submit,omitempty" json:"submit,omitempty"`
}

type platformPage struct {
	Name  string `yaml:"name" json:"name"`
	About string `yaml:"about" json:"about"`
	Match string `yaml:"match" json:"match"`
	Read  string `yaml:"read" json:"read"`
}

type operationArgument struct {
	Name     string `yaml:"name" json:"name"`
	About    string `yaml:"about" json:"about"`
	Required bool   `yaml:"required,omitempty" json:"required"`
	Default  string `yaml:"default,omitempty" json:"default,omitempty"`
}

type platformOperation struct {
	Name     string              `yaml:"name" json:"name"`
	About    string              `yaml:"about" json:"about"`
	Mode     string              `yaml:"mode,omitempty" json:"mode"`
	Args     []operationArgument `yaml:"args,omitempty" json:"args"`
	URL      string              `yaml:"url,omitempty" json:"url,omitempty"`
	Scroll   int                 `yaml:"scroll,omitempty" json:"scroll,omitempty"`
	Page     string              `yaml:"page,omitempty" json:"page,omitempty"`
	Goal     string              `yaml:"goal,omitempty" json:"goal,omitempty"`
	MaxSteps int                 `yaml:"max_steps,omitempty" json:"max_steps,omitempty"`
}

type platform struct {
	Name       string              `yaml:"name" json:"name"`
	About      string              `yaml:"about" json:"about"`
	Hosts      []string            `yaml:"hosts" json:"hosts"`
	Home       string              `yaml:"home" json:"home"`
	Login      platformLogin       `yaml:"login" json:"login"`
	Window     bool                `yaml:"window,omitempty" json:"window,omitempty"`
	SignedIn   string              `yaml:"signed_in" json:"signed_in"`
	Blocked    string              `yaml:"blocked,omitempty" json:"blocked,omitempty"`
	Pages      []platformPage      `yaml:"pages" json:"pages"`
	Operations []platformOperation `yaml:"operations" json:"operations"`
	Source     string              `yaml:"-" json:"source"`
	files      fs.FS
}

type indexed struct {
	Account   string          `json:"account,omitempty"`
	Platform  string          `json:"platform"`
	Operation string          `json:"operation,omitempty"`
	Page      string          `json:"page,omitempty"`
	URL       string          `json:"url"`
	SignedIn  bool            `json:"signed_in"`
	Count     int             `json:"count"`
	File      string          `json:"file,omitempty"`
	Answer    string          `json:"answer,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}

func loadPlatform(files fs.FS, source string) (platform, error) {
	body, err := fs.ReadFile(files, platformFileName)
	if err != nil {
		return platform{}, err
	}
	var held platform
	if err := yaml.Unmarshal(body, &held); err != nil {
		return platform{}, cli.Rejected("cannot read "+platformFileName+" of "+source+": "+err.Error(), "")
	}
	held.Source, held.files = source, files
	for at := range held.Operations {
		held.Operations[at].Mode = held.Operations[at].mode()
	}
	return held, held.validate()
}

func (p platform) validate() error {
	wrong := func(what string) error {
		return cli.Rejected("the platform "+p.Name+" from "+p.Source+" "+what, "")
	}
	if !accountName.MatchString(p.Name) {
		return cli.Rejected("a platform name is lower case letters, digits and dashes, got "+p.Name+" in "+p.Source, "")
	}
	if len(p.Hosts) == 0 || p.Home == "" || p.Login.URL == "" || p.SignedIn == "" {
		return wrong("needs hosts, home, login.url and signed_in")
	}
	pages := map[string]bool{}
	for _, page := range p.Pages {
		if _, err := regexp.Compile(page.Match); err != nil || page.Name == "" || page.Match == "" {
			return wrong("has a page whose name or match does not hold: " + page.Name)
		}
		if _, err := fs.Stat(p.files, page.Read); err != nil {
			return wrong("names the reader " + page.Read + " for the page " + page.Name + ", and no such file is beside it")
		}
		pages[page.Name] = true
	}
	for _, operation := range p.Operations {
		if operation.Name == "" || (operation.URL == "" && operation.Goal == "") {
			return wrong("has an operation with no name, or with neither a url nor a goal: " + operation.Name)
		}
		if modeRank[operation.mode()] == 0 {
			return wrong("has the operation " + operation.Name + " with a mode that is not read, post or write")
		}
		if operation.Page != "" && !pages[operation.Page] {
			return wrong("has the operation " + operation.Name + " reading the page " + operation.Page + ", which it does not define")
		}
		known := map[string]bool{}
		for _, argument := range operation.Args {
			known[argument.Name] = true
		}
		for _, slot := range argumentSlot.FindAllStringSubmatch(operation.URL+" "+operation.Goal, -1) {
			if !known[slot[1]] {
				return wrong("has the operation " + operation.Name + " using ${" + slot[1] + "}, which is not one of its args")
			}
		}
	}
	return nil
}

func platformRoots() []string {
	var roots []string
	if home, err := settings.Home(); err == nil {
		roots = append(roots, filepath.Join(home, platformsDirName))
	}
	return append(roots, filepath.Join(sourceRoot(), platformsDirName))
}

func readPlatforms() ([]platform, error) {
	found := map[string]platform{}
	entries, err := fs.ReadDir(builtInPlatforms, platformsDirName)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		files, err := fs.Sub(builtInPlatforms, platformsDirName+"/"+entry.Name())
		if err != nil {
			return nil, err
		}
		held, err := loadPlatform(files, platformBuiltIn)
		if err != nil {
			return nil, err
		}
		found[held.Name] = held
	}
	for _, root := range platformRoots() {
		dirs, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, dir := range dirs {
			path := filepath.Join(root, dir.Name())
			if !dir.IsDir() || !fileExists(filepath.Join(path, platformFileName)) {
				continue
			}
			held, err := loadPlatform(os.DirFS(path), path)
			if err != nil {
				return nil, err
			}
			found[held.Name] = held
		}
	}
	platforms := make([]platform, 0, len(found))
	for _, held := range found {
		platforms = append(platforms, held)
	}
	sort.Slice(platforms, func(i, j int) bool { return platforms[i].Name < platforms[j].Name })
	return platforms, nil
}

func platformNames(platforms []platform) string {
	names := make([]string, 0, len(platforms))
	for _, held := range platforms {
		names = append(names, held.Name)
	}
	return strings.Join(names, ", ")
}

func findPlatform(name string) (platform, error) {
	platforms, err := readPlatforms()
	if err != nil {
		return platform{}, err
	}
	for _, held := range platforms {
		if held.Name == name {
			return held, nil
		}
	}
	return platform{}, cli.Rejected("no platform is called "+orDefault(name, "nothing")+", the platforms are "+platformNames(platforms), "A platform of your own is a folder with a "+platformFileName+" under "+projectDirName+"/"+platformsDirName+".")
}

func platformOf(pageURL string) (platform, error) {
	parsed, err := url.Parse(pageURL)
	if err != nil || parsed.Host == "" {
		return platform{}, cli.Refused("the session is on "+orDefault(pageURL, "no page")+", which is not a page of a platform", "")
	}
	platforms, err := readPlatforms()
	if err != nil {
		return platform{}, err
	}
	for _, held := range platforms {
		for _, host := range held.Hosts {
			if parsed.Host == host {
				return held, nil
			}
		}
	}
	return platform{}, cli.Refused("no platform covers "+parsed.Host+", the platforms are "+platformNames(platforms), "nimon collect page reads any page without one.")
}

func (p platform) page(name string) (platformPage, bool) {
	for _, page := range p.Pages {
		if page.Name == name {
			return page, true
		}
	}
	return platformPage{}, false
}

func (p platform) pageAt(pageURL string) (platformPage, bool) {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return platformPage{}, false
	}
	for _, page := range p.Pages {
		if matched, _ := regexp.MatchString(page.Match, parsed.RequestURI()); matched {
			return page, true
		}
	}
	return platformPage{}, false
}

func (p platform) operation(name string) (platformOperation, error) {
	var names []string
	for _, operation := range p.Operations {
		if operation.Name == name {
			return operation, nil
		}
		names = append(names, operation.Name)
	}
	return platformOperation{}, cli.Rejected(p.Name+" has no operation called "+name+", it has "+strings.Join(names, ", "), "nimon platform show "+p.Name+" prints each with its args.")
}

func (o platformOperation) mode() string {
	return orDefault(o.Mode, modeRead)
}

func (o platformOperation) values(given []string) (map[string]string, error) {
	values := map[string]string{}
	for _, argument := range o.Args {
		if argument.Default != "" {
			values[argument.Name] = argument.Default
		}
	}
	for _, pair := range given {
		key, value, found := strings.Cut(pair, "=")
		if !found {
			return nil, cli.Rejected("an argument is name=value, got "+pair, "")
		}
		known := false
		for _, argument := range o.Args {
			known = known || argument.Name == key
		}
		if !known {
			return nil, cli.Rejected("the operation "+o.Name+" takes no argument called "+key, "")
		}
		values[key] = value
	}
	for _, argument := range o.Args {
		if argument.Required && values[argument.Name] == "" {
			return nil, cli.Rejected("the operation "+o.Name+" needs "+argument.Name+"=<"+argument.About+">", "")
		}
	}
	return values, nil
}

func fillURL(template string, values map[string]string) string {
	if whole := argumentSlot.FindStringSubmatch(template); whole != nil && whole[0] == template {
		return values[whole[1]]
	}
	path, query, _ := strings.Cut(template, "?")
	path = argumentSlot.ReplaceAllStringFunc(path, func(slot string) string {
		return url.PathEscape(values[argumentSlot.FindStringSubmatch(slot)[1]])
	})
	if query == "" {
		return path
	}
	return path + "?" + argumentSlot.ReplaceAllStringFunc(query, func(slot string) string {
		return url.QueryEscape(values[argumentSlot.FindStringSubmatch(slot)[1]])
	})
}

func fillGoal(template string, values map[string]string) string {
	return argumentSlot.ReplaceAllStringFunc(template, func(slot string) string {
		return values[argumentSlot.FindStringSubmatch(slot)[1]]
	})
}

func itemCount(data json.RawMessage) int {
	var list []json.RawMessage
	if json.Unmarshal(data, &list) == nil {
		return len(list)
	}
	var held struct {
		Items []json.RawMessage `json:"items"`
	}
	if json.Unmarshal(data, &held) == nil && held.Items != nil {
		return len(held.Items)
	}
	return 1
}

func (p platform) read(d steered, page platformPage) (json.RawMessage, error) {
	script, err := fs.ReadFile(p.files, page.Read)
	if err != nil {
		return nil, err
	}
	var data json.RawMessage
	if err := d.evaluate("Promise.resolve("+strings.TrimSpace(string(script))+").then(held => JSON.stringify(held))", &data); err != nil {
		return nil, err
	}
	var failed struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &failed) == nil && failed.Error != "" {
		return nil, cli.Refused(p.Name+" did not give the "+page.Name+" page: "+failed.Error, "")
	}
	return data, nil
}

func (r indexed) markdown(route string) string {
	var pretty strings.Builder
	var value any
	if json.Unmarshal(r.Data, &value) == nil {
		encoder := json.NewEncoder(&pretty)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(value)
	}
	var out strings.Builder
	title := r.Platform + " " + r.Page
	out.WriteString("---\n")
	out.WriteString("data: " + yamlString(title) + "\n")
	out.WriteString("kind: " + indexKind + "\n")
	out.WriteString("host: " + yamlString(hostSlug(r.URL)) + "\n")
	out.WriteString("route: " + yamlString(route) + "\n")
	out.WriteString("url: " + yamlString(r.URL) + "\n")
	out.WriteString("platform: " + yamlString(r.Platform) + "\n")
	out.WriteString("component: " + yamlString(r.Page) + "\n")
	out.WriteString("count: " + strconv.Itoa(r.Count) + "\n")
	out.WriteString("signed_in: " + strconv.FormatBool(r.SignedIn) + "\n")
	out.WriteString("collected: " + time.Now().Format(time.RFC3339) + "\n")
	out.WriteString("---\n\n# " + title + "\n\n")
	out.WriteString("The `" + r.Page + "` page of " + r.Platform + " at " + r.URL + ", as its reader gave it.\n\n```json\n" + pretty.String() + "```\n")
	return out.String()
}

func (r indexed) write() (string, error) {
	dir, err := storePath(r.URL, "data")
	if err != nil {
		return "", err
	}
	route := "/"
	if parsed, err := url.Parse(r.URL); err == nil {
		route = parsed.RequestURI()
	}
	pageDir := filepath.Join(dir, routeSlug(route))
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return "", err
	}
	file := filepath.Join(pageDir, slugify(r.Platform+"-"+r.Page)+".md")
	return file, os.WriteFile(file, []byte(r.markdown(route)), 0o644)
}

func (p platform) index(d steered, wanted string) (indexed, error) {
	status, open := d.status()
	if !open {
		return indexed{}, cli.Refused("no session is open to index a page of", "nimon open <url>, or nimon account open <name> <url>.")
	}
	if blocked, err := d.truth(p.Blocked); err != nil || blocked {
		if err != nil {
			return indexed{}, err
		}
		return indexed{}, cli.Refused(p.Name+" stopped the session at "+status.URL+" with a check that needs a person", "nimon look --session "+d.session+" reads what it asks for.")
	}
	page, found := p.pageAt(status.URL)
	if wanted != "" {
		page, found = p.page(wanted)
	}
	if !found {
		var names []string
		for _, known := range p.Pages {
			names = append(names, known.Name)
		}
		return indexed{}, cli.Refused(p.Name+" has no reader for "+orDefault(wanted, status.URL)+", its pages are "+strings.Join(names, ", "), "nimon collect page reads any page without one.")
	}
	data, err := p.read(d, page)
	if err != nil {
		return indexed{}, err
	}
	result := indexed{Platform: p.Name, Page: page.Name, URL: status.URL, Count: itemCount(data), Data: data}
	if result.SignedIn, err = d.truth(p.SignedIn); err != nil {
		return indexed{}, err
	}
	result.File, err = result.write()
	return result, err
}

// operate runs the operation, and when the account turns out signed out it
// puts the kept session back and runs it once more. A run that ends signed in
// keeps the session as the platform left it.
func (a account) operate(name string, given []string) (indexed, error) {
	result, err := a.attempt(name, given)
	held, platformErr := findPlatform(a.Platform)
	d, _, driverErr := a.driver()
	if platformErr != nil || driverErr != nil {
		return result, err
	}
	var failed *cli.Error
	signedOut := err == nil && !result.SignedIn || errors.As(err, &failed) && failed.Code == cli.ExitUnauthenticated
	if signedOut && a.restore(d) {
		result, err = a.attempt(name, given)
	}
	if err == nil && result.SignedIn {
		a.keep(d, held)
	}
	return result, err
}

func (a account) attempt(name string, given []string) (indexed, error) {
	held, err := findPlatform(a.Platform)
	if err != nil {
		return indexed{}, err
	}
	operation, err := held.operation(name)
	if err != nil {
		return indexed{}, err
	}
	if !a.allows(operation.Name) {
		return indexed{}, cli.Refused("the account "+a.Name+" may run "+strings.Join(a.Operations, ", ")+", and "+operation.Name+" is not one of them", "nimon account set "+a.Name+" --operations <names> changes that.")
	}
	if modeRank[operation.mode()] > modeRank[a.Mode] {
		return indexed{}, cli.Refused("the operation "+operation.Name+" needs "+operation.mode()+" mode and the account "+a.Name+" is held to "+a.Mode, "nimon account set "+a.Name+" --mode "+operation.mode()+" allows it.")
	}
	values, err := operation.values(given)
	if err != nil {
		return indexed{}, err
	}
	d, _, err := a.driver()
	if err != nil {
		return indexed{}, err
	}
	if err := a.open(d, false, "about:blank"); err != nil {
		return indexed{}, err
	}
	d.mode = operation.mode()
	if _, err := d.run("mode", d.mode); err != nil {
		return indexed{}, err
	}
	if operation.URL != "" {
		if err := a.visit(d, fillURL(operation.URL, values)); err != nil {
			return indexed{}, err
		}
	}
	for range operation.Scroll {
		if _, err := d.run("run", "scroll --by "+platformScrollBy, "still"); err != nil {
			return indexed{}, err
		}
	}
	result := indexed{Account: a.Name, Platform: held.Name, Operation: operation.Name}
	if err := a.arrived(d, held, operation); err != nil {
		return indexed{}, err
	}
	if operation.Goal == "" {
		read, err := held.index(d, operation.Page)
		if err != nil {
			return indexed{}, err
		}
		read.Account, read.Operation = a.Name, operation.Name
		return read, nil
	}
	if blocked, err := d.truth(held.Blocked); err != nil || blocked {
		if err != nil {
			return indexed{}, err
		}
		return indexed{}, cli.Refused(held.Name+" stopped the session with a check that needs a person", "nimon look --session "+d.session+" reads what it asks for.")
	}
	if signedIn, err := d.truth(held.SignedIn); err != nil || !signedIn {
		if err != nil {
			return indexed{}, err
		}
		return indexed{}, cli.Unauthenticated("the account "+a.Name+" is not signed in to "+held.Name, "nimon account login "+a.Name+".")
	}
	steps := operation.MaxSteps
	if steps == 0 {
		steps = platformGoalSteps
	}
	args := []string{"auto", fillGoal(operation.Goal, values), "--max-steps", strconv.Itoa(steps)}
	if operation.mode() == modePost {
		args = append(args, "--post")
	}
	result.Answer, err = d.run(args...)
	status, _ := d.status()
	result.URL, result.SignedIn = status.URL, true
	if err != nil {
		return result, err
	}
	if !strings.HasPrefix(strings.TrimSpace(result.Answer), "DONE") {
		return result, &cli.Error{Code: cli.ExitFailure, Message: "the operation " + operation.Name + " did not finish: " + clipped(result.Answer, 400)}
	}
	return result, nil
}

func (a account) arrived(d steered, held platform, operation platformOperation) error {
	page, named := held.page(operation.Page)
	status, _ := d.status()
	parsed, err := url.Parse(status.URL)
	if !named || err != nil {
		return nil
	}
	if matched, _ := regexp.MatchString(page.Match, parsed.RequestURI()); matched {
		return nil
	}
	if blocked, err := d.truth(held.Blocked); err != nil || blocked {
		if err != nil {
			return err
		}
		return cli.Refused(held.Name+" stopped the session at "+parsed.Host+parsed.Path+" with a check that needs a person", "nimon look --session "+d.session+" reads what it asks for.")
	}
	if signedIn, err := d.truth(held.SignedIn); err != nil || !signedIn {
		if err != nil {
			return err
		}
		return cli.Unauthenticated(held.Name+" sent the account "+a.Name+" to "+parsed.Host+parsed.Path+" instead of the "+page.Name+" page, and it is not signed in", "nimon account login "+a.Name+".")
	}
	return cli.Refused(held.Name+" sent the account "+a.Name+" to "+parsed.Host+parsed.Path+" instead of the "+page.Name+" page", "nimon look --session "+d.session+" reads what is there.")
}

var (
	indexAccount string
	indexPage    string
)

var platformCmd = &cobra.Command{
	Use:     "platform",
	Short:   "The platforms nimon knows by their pages, linkedin, reddit, x and facebook built in and your own under " + projectDirName + "/" + platformsDirName + ": where each signs in, the pages it reads and the operations it runs",
	GroupID: groupProject,
}

var platformListCmd = &cobra.Command{
	Use:         "list",
	Short:       "Every platform, built in or from a " + platformsDirName + " folder, with how many pages it reads and operations it runs",
	Example:     "  nimon platform list",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		platforms, err := readPlatforms()
		if err != nil {
			return err
		}
		type row struct {
			Platform   string `json:"platform"`
			About      string `json:"about"`
			Pages      int    `json:"pages"`
			Operations int    `json:"operations"`
			Source     string `json:"source"`
		}
		rows := make([]row, 0, len(platforms))
		for _, held := range platforms {
			rows = append(rows, row{Platform: held.Name, About: held.About, Pages: len(held.Pages), Operations: len(held.Operations), Source: held.Source})
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var platformShowCmd = &cobra.Command{
	Use:         "show <platform>",
	Short:       "One platform in full: its hosts, its login page, every page it reads with the url it matches, and every operation with its mode and args",
	Example:     "  nimon platform show reddit --json",
	Annotations: map[string]string{"mcp": "read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		held, err := findPlatform(args[0])
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), held)
	},
}

var indexCmd = &cobra.Command{
	Use:     "index [url]",
	Short:   "Read the open page with the reader its platform has for it, a linkedin company, a reddit thread, an x profile or a facebook page, print it as json and write it under <store>/<host>/data; --account indexes in the session of an account",
	Example: "  nimon index https://www.reddit.com/r/golang/ --account research",
	GroupID: groupProject,
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		d := steered{session: sessionName()}
		var visit func(string) error
		name := ""
		if indexAccount != "" {
			found, err := findAccount(indexAccount)
			if err != nil {
				return err
			}
			if d, _, err = found.driver(); err != nil {
				return err
			}
			if err := found.open(d, false, "about:blank"); err != nil {
				return err
			}
			name, visit = found.Name, func(target string) error { return found.visit(d, target) }
		} else {
			visit = func(target string) error {
				_, err := d.run("run", "go "+target, "still")
				return err
			}
		}
		if len(args) == 1 {
			if err := visit(args[0]); err != nil {
				return err
			}
		}
		status, open := d.status()
		if !open {
			return cli.Refused("no session is open to index a page of", "nimon open <url>, or nimon index <url> --account <name>.")
		}
		held, err := platformOf(status.URL)
		if err != nil {
			return err
		}
		result, err := held.index(d, indexPage)
		if err != nil {
			return err
		}
		result.Account = name
		return printValue(cmd.OutOrStdout(), result)
	},
}

var accountRunCmd = &cobra.Command{
	Use:     "run <name> <operation> [arg=value]...",
	Short:   "Run an operation of the account's platform in its headless session: a read operation opens the page, reads it and writes it under <store>/<host>/data; an operation that posts hands its goal to nimon auto, and runs only when the account's mode allows it; an account found signed out gets its kept session back and the operation runs once more",
	Example: "  nimon account run research subreddit name=golang sort=new",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		found, err := findAccount(args[0])
		if err != nil {
			return err
		}
		result, err := found.operate(args[1], args[2:])
		if err != nil {
			var failed *cli.Error
			if errors.As(err, &failed) && result.Answer != "" {
				_ = printValue(cmd.OutOrStdout(), result)
			}
			return err
		}
		return printValue(cmd.OutOrStdout(), result)
	},
}

func init() {
	indexCmd.Flags().StringVar(&indexAccount, "account", "", "index in the session of this account instead of the session of this working folder")
	indexCmd.Flags().StringVar(&indexPage, "page", "", "read the page as this page of its platform instead of the one its url matches")
	platformCmd.AddCommand(platformListCmd, platformShowCmd)
	rootCmd.AddCommand(platformCmd, indexCmd)
}
