package nimonstrate

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

const playSuffix = ".nimon.ts"

var playwrightSpec = regexp.MustCompile(`\.(spec|test)\.[cm]?[jt]s$`)

type jsValue struct {
	kind  string
	text  string
	flags string
	obj   map[string]jsValue
	chain *jsChain
}

type jsCall struct {
	name string
	args []jsValue
	call bool
}

type jsChain struct {
	root  string
	calls []jsCall
}

type jsParser struct {
	src string
	pos int
}

func (p *jsParser) space() {
	for p.pos < len(p.src) && strings.ContainsRune(" \t\r\n", rune(p.src[p.pos])) {
		p.pos++
	}
}

func (p *jsParser) peek() byte {
	p.space()
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *jsParser) ident() string {
	p.space()
	start := p.pos
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' && p.pos > start {
			p.pos++
			continue
		}
		break
	}
	return p.src[start:p.pos]
}

func (p *jsParser) quoted() (string, bool, error) {
	quote := p.src[p.pos]
	p.pos++
	var out strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c == '\\' && p.pos+1 < len(p.src):
			switch next := p.src[p.pos+1]; next {
			case 'n':
				out.WriteByte('\n')
			case 't':
				out.WriteByte('\t')
			default:
				out.WriteByte(next)
			}
			p.pos += 2
			continue
		case c == quote:
			p.pos++
			return out.String(), false, nil
		case quote == '`' && c == '$' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '{':
			return "", true, nil
		}
		out.WriteByte(c)
		p.pos++
	}
	return "", false, cli.Rejected("an unclosed string", "")
}

func (p *jsParser) value() (jsValue, error) {
	c := p.peek()
	switch {
	case c == '\'' || c == '"' || c == '`':
		text, dynamic, err := p.quoted()
		if err != nil {
			return jsValue{}, err
		}
		if dynamic {
			return jsValue{}, cli.Rejected("a template string with ${...}", "")
		}
		return jsValue{kind: "str", text: text}, nil
	case c == '-' || c >= '0' && c <= '9':
		start := p.pos
		p.pos++
		for p.pos < len(p.src) && (p.src[p.pos] >= '0' && p.src[p.pos] <= '9' || p.src[p.pos] == '.' || p.src[p.pos] == '_') {
			p.pos++
		}
		return jsValue{kind: "num", text: strings.ReplaceAll(p.src[start:p.pos], "_", "")}, nil
	case c == '/':
		p.pos++
		start := p.pos
		inClass := false
		for p.pos < len(p.src) {
			ch := p.src[p.pos]
			if ch == '\\' {
				p.pos += 2
				continue
			}
			if ch == '[' {
				inClass = true
			} else if ch == ']' {
				inClass = false
			} else if ch == '/' && !inClass {
				break
			}
			p.pos++
		}
		if p.pos >= len(p.src) {
			return jsValue{}, cli.Rejected("an unclosed regular expression", "")
		}
		body := p.src[start:p.pos]
		p.pos++
		flagStart := p.pos
		for p.pos < len(p.src) && strings.ContainsRune("dgimsuyv", rune(p.src[p.pos])) {
			p.pos++
		}
		return jsValue{kind: "regex", text: body, flags: p.src[flagStart:p.pos]}, nil
	case c == '{':
		p.pos++
		obj := map[string]jsValue{}
		for {
			if p.peek() == '}' {
				p.pos++
				return jsValue{kind: "obj", obj: obj}, nil
			}
			var key string
			if ch := p.peek(); ch == '\'' || ch == '"' {
				text, _, err := p.quoted()
				if err != nil {
					return jsValue{}, err
				}
				key = text
			} else {
				key = p.ident()
			}
			if key == "" {
				return jsValue{}, cli.Rejected("an object this reader cannot follow", "")
			}
			if p.peek() == ':' {
				p.pos++
				item, err := p.value()
				if err != nil {
					return jsValue{}, err
				}
				obj[key] = item
			} else {
				obj[key] = jsValue{kind: "ident", text: key}
			}
			if p.peek() == ',' {
				p.pos++
			}
		}
	}
	chain, err := p.chain()
	if err != nil {
		return jsValue{}, err
	}
	if chain.root == "true" || chain.root == "false" {
		return jsValue{kind: "bool", text: chain.root}, nil
	}
	if len(chain.calls) == 0 {
		return jsValue{kind: "ident", text: chain.root, chain: &chain}, nil
	}
	return jsValue{kind: "chain", chain: &chain}, nil
}

func (p *jsParser) chain() (jsChain, error) {
	chain := jsChain{root: p.ident()}
	if chain.root == "" {
		return chain, cli.Rejected("an expression this reader cannot follow", "")
	}
	for index := 0; ; index++ {
		name := ""
		switch {
		case index == 0 && p.peek() == '(':
		case p.peek() == '.':
			p.pos++
			name = p.ident()
		default:
			return chain, nil
		}
		if name == "" && !(index == 0 && p.peek() == '(') {
			return chain, cli.Rejected("an expression this reader cannot follow", "")
		}
		item := jsCall{name: name}
		if p.peek() == '(' {
			p.pos++
			item.call = true
			for p.peek() != ')' {
				arg, err := p.value()
				if err != nil {
					return chain, err
				}
				item.args = append(item.args, arg)
				if p.peek() == ',' {
					p.pos++
				} else if p.peek() != ')' {
					return chain, cli.Rejected("arguments this reader cannot follow", "")
				}
			}
			p.pos++
		}
		chain.calls = append(chain.calls, item)
	}
}

func parseChain(text string) (jsChain, error) {
	p := &jsParser{src: text}
	chain, err := p.chain()
	if err != nil {
		return chain, err
	}
	p.space()
	if p.pos != len(p.src) {
		return chain, cli.Rejected("more after the expression than this reader follows", "")
	}
	return chain, nil
}

func pattern(v jsValue) (string, bool) {
	switch v.kind {
	case "str":
		return v.text, true
	case "regex":
		return "/" + v.text + "/" + strings.ReplaceAll(v.flags, "g", ""), true
	}
	return "", false
}

func plain(v jsValue) (string, bool) {
	if v.kind == "str" {
		return v.text, true
	}
	if v.kind == "regex" && regexp.QuoteMeta(v.text) == v.text {
		return v.text, true
	}
	return "", false
}

var roleOptionOrder = []string{"name", "exact", "level", "checked", "pressed", "expanded", "selected", "disabled", "includeHidden"}

var roleFlags = map[string]string{"checked": "checked", "pressed": "pressed", "expanded": "expanded", "selected": "selected", "disabled": "disabled", "includeHidden": "include-hidden"}

func roleName(text string) string {
	if strings.Contains(text, `"`) {
		return "'" + text + "'"
	}
	return `"` + text + `"`
}

func locatorTarget(chain jsChain, calls []jsCall, vars map[string]string) (string, error) {
	var parts []string
	switch {
	case chain.root == "page":
	case vars[chain.root] != "":
		parts = append(parts, vars[chain.root])
	default:
		return "", cli.Rejected("an unknown locator "+chain.root, "")
	}
	for _, item := range calls {
		arg := func(index int) (jsValue, bool) {
			if index < len(item.args) {
				return item.args[index], true
			}
			return jsValue{}, false
		}
		text := func(prefix string) error {
			first, ok := arg(0)
			value, isPlain := plain(first)
			if !ok || !isPlain {
				return cli.Rejected(item.name+" with a value this reader cannot follow", "")
			}
			quoted := roleName(value)
			if prefix == "text" || prefix == "label" {
				if options, ok := arg(1); !ok || options.kind != "obj" || options.obj["exact"].text != "true" {
					quoted += "i"
				}
			}
			parts = append(parts, prefix+"="+quoted)
			return nil
		}
		var err error
		switch item.name {
		case "getByRole":
			role, ok := arg(0)
			if !ok || role.kind != "str" {
				return "", cli.Rejected("getByRole without a role", "")
			}
			spec := "role=" + role.text
			if options, ok := arg(1); ok && options.kind == "obj" {
				keys := slices.SortedFunc(maps.Keys(options.obj), func(a, b string) int {
					return slices.Index(roleOptionOrder, a) - slices.Index(roleOptionOrder, b)
				})
				for _, key := range keys {
					option := options.obj[key]
					switch key {
					case "name":
						name, isPlain := plain(option)
						if !isPlain {
							return "", cli.Rejected("getByRole with a name this reader cannot follow", "")
						}
						spec += "[name=" + roleName(name) + "]"
					case "exact":
						if option.text == "true" {
							spec += "[exact]"
						}
					case "level":
						spec += "[level=" + option.text + "]"
					case "checked", "pressed", "expanded", "selected", "disabled", "includeHidden":
						if option.kind != "bool" {
							return "", cli.Rejected("getByRole with a "+key+" this reader cannot follow", "")
						}
						spec += "[" + roleFlags[key] + "=" + option.text + "]"
					default:
						return "", cli.Rejected("getByRole with the option "+key, "")
					}
				}
			}
			parts = append(parts, spec)
		case "getByText":
			err = text("text")
		case "getByLabel":
			err = text("label")
		case "getByPlaceholder":
			err = text("placeholder")
		case "getByTestId":
			err = text("testid")
		case "getByAltText":
			err = text("alt")
		case "getByTitle":
			err = text("title")
		case "locator":
			first, ok := arg(0)
			if !ok || first.kind != "str" {
				return "", cli.Rejected("locator without a selector", "")
			}
			switch {
			case strings.HasPrefix(first.text, "xpath=") || strings.HasPrefix(first.text, "//"):
				parts = append(parts, "xpath="+strings.TrimPrefix(first.text, "xpath="))
			case strings.HasPrefix(first.text, "text="):
				parts = append(parts, first.text)
			default:
				parts = append(parts, "css="+strings.TrimPrefix(first.text, "css="))
			}
		case "first", "last":
			parts = append(parts, item.name)
		case "nth":
			first, ok := arg(0)
			if !ok || first.kind != "num" {
				return "", cli.Rejected("nth without a number", "")
			}
			parts = append(parts, "nth="+first.text)
		case "filter":
			options, ok := arg(0)
			if !ok || options.kind != "obj" {
				return "", cli.Rejected("filter without options", "")
			}
			for _, key := range slices.Sorted(maps.Keys(options.obj)) {
				option := options.obj[key]
				switch key {
				case "hasText", "hasNotText":
					value, isPlain := plain(option)
					if !isPlain {
						return "", cli.Rejected("filter with a text this reader cannot follow", "")
					}
					parts = append(parts, map[string]string{"hasText": "has-text=", "hasNotText": "has-not-text="}[key]+value)
				case "has", "hasNot":
					if option.chain == nil {
						return "", cli.Rejected("filter with a has this reader cannot follow", "")
					}
					inner, err := locatorTarget(*option.chain, option.chain.calls, vars)
					if err != nil {
						return "", err
					}
					parts = append(parts, map[string]string{"has": "has=", "hasNot": "has-not="}[key]+inner)
				case "visible":
					parts = append(parts, "visible="+option.text)
				default:
					return "", cli.Rejected("filter with the option "+key, "")
				}
			}
		default:
			return "", cli.Rejected("the locator method "+item.name, "")
		}
		if err != nil {
			return "", err
		}
	}
	if len(parts) == 0 {
		return "", cli.Rejected("a locator with no target", "")
	}
	return strings.Join(parts, " >> "), nil
}

var expectMatchers = map[string]string{
	"toBeVisible": "visible", "toBeHidden": "hidden", "toBeEnabled": "enabled", "toBeDisabled": "disabled",
	"toBeEditable": "editable", "toBeChecked": "checked", "toBeFocused": "focused",
}

var evaluatePattern = regexp.MustCompile(`^expect\(\s*await\s+page\.evaluate\(\s*\(\)\s*=>\s*(.+?)\s*\)\s*\)\.(not\.)?toBeTruthy\(\)$`)

func playwrightLine(statement string, vars map[string]string, sc *story) ([][]string, error) {
	statement = strings.TrimSuffix(strings.TrimSpace(statement), ";")
	statement = strings.TrimSpace(strings.TrimPrefix(statement, "await "))
	if match := evaluatePattern.FindStringSubmatch(statement); match != nil {
		line := []string{"expect", "page", "js:" + match[1]}
		if match[2] != "" {
			line = []string{"expect", "--not", "page", "js:" + match[1]}
		}
		return [][]string{line}, nil
	}
	for _, keyword := range []string{"const ", "let ", "var "} {
		if strings.HasPrefix(statement, keyword) {
			name, expression, found := strings.Cut(strings.TrimPrefix(statement, keyword), "=")
			if !found {
				return nil, cli.Rejected("a declaration this reader cannot follow", "")
			}
			chain, err := parseChain(strings.TrimSpace(expression))
			if err != nil {
				return nil, err
			}
			target, err := locatorTarget(chain, chain.calls, vars)
			if err != nil {
				return nil, err
			}
			vars[strings.TrimSpace(name)] = target
			return nil, nil
		}
	}
	chain, err := parseChain(statement)
	if err != nil {
		return nil, err
	}
	if chain.root == "test" && len(chain.calls) == 1 && chain.calls[0].name == "use" {
		if options := chain.calls[0].args; len(options) == 1 && options[0].kind == "obj" {
			if base, ok := options[0].obj["baseURL"]; ok && base.kind == "str" {
				sc.BaseURL = base.text
				return nil, nil
			}
		}
		return nil, cli.Rejected("test.use with options other than baseURL", "")
	}
	if chain.root == "expect" {
		if len(chain.calls) < 2 || chain.calls[0].name != "" || len(chain.calls[0].args) != 1 {
			return nil, cli.Rejected("an expect this reader cannot follow", "")
		}
		line, err := expectArgs(chain.calls[0].args[0], chain.calls[1:], vars)
		return [][]string{line}, err
	}
	if chain.root == "page" && len(chain.calls) > 0 {
		if line, handled, err := pageLine(chain); handled {
			return [][]string{line}, err
		}
	}
	if len(chain.calls) == 0 || !chain.calls[len(chain.calls)-1].call {
		return nil, cli.Rejected("a statement that does nothing nimon runs", "")
	}
	action := chain.calls[len(chain.calls)-1]
	target, err := locatorTarget(chain, chain.calls[:len(chain.calls)-1], vars)
	if err != nil {
		return nil, err
	}
	first := func() (string, error) {
		if len(action.args) == 0 || action.args[0].kind != "str" {
			return "", cli.Rejected(action.name+" without a string", "")
		}
		return action.args[0].text, nil
	}
	line, err := actionLine(action, target, first)
	if err != nil {
		return nil, err
	}
	if action.name == "press" {
		return [][]string{{"click", target}, line}, nil
	}
	return [][]string{line}, nil
}

func actionLine(action jsCall, target string, first func() (string, error)) ([]string, error) {
	switch action.name {
	case "click":
		if len(action.args) == 1 && action.args[0].kind == "obj" {
			if button := action.args[0].obj["button"]; button.text == "right" {
				return []string{"click", target, "--right"}, nil
			}
			return nil, cli.Rejected("click with options other than a right button", "")
		}
		return []string{"click", target}, nil
	case "dblclick":
		return []string{"click", target, "--double"}, nil
	case "hover":
		return []string{"move", target}, nil
	case "check", "uncheck":
		return []string{action.name, target}, nil
	case "fill":
		value, err := first()
		return []string{"fill", target, value}, err
	case "clear":
		return []string{"fill", target, ""}, nil
	case "type", "pressSequentially":
		value, err := first()
		return []string{"type", target, value}, err
	case "press":
		value, err := first()
		return []string{"press", value}, err
	case "selectOption":
		value, err := first()
		return []string{"select", target, value}, err
	case "setInputFiles":
		value, err := first()
		return []string{"upload", target, value}, err
	case "waitFor":
		return []string{"wait", target}, nil
	}
	return nil, cli.Rejected("the action "+action.name, "")
}

func pageLine(chain jsChain) ([]string, bool, error) {
	first := chain.calls[0]
	argument := func(item jsCall) (jsValue, bool) {
		if len(item.args) == 0 {
			return jsValue{}, false
		}
		return item.args[0], true
	}
	switch {
	case first.name == "goto" && len(chain.calls) == 1:
		url, ok := argument(first)
		if !ok || url.kind != "str" {
			return nil, true, cli.Rejected("goto without a url", "")
		}
		return []string{"go", url.text}, true, nil
	case first.name == "keyboard" && len(chain.calls) == 2:
		key, ok := argument(chain.calls[1])
		if !ok || key.kind != "str" {
			return nil, true, cli.Rejected("keyboard without a string", "")
		}
		switch chain.calls[1].name {
		case "press":
			return []string{"press", key.text}, true, nil
		case "type", "insertText":
			return []string{"type", key.text}, true, nil
		}
		return nil, true, cli.Rejected("keyboard."+chain.calls[1].name, "")
	case first.name == "setViewportSize" && len(chain.calls) == 1:
		size, ok := argument(first)
		if !ok || size.kind != "obj" {
			return nil, true, cli.Rejected("setViewportSize without a size", "")
		}
		return []string{"resize", size.obj["width"].text + "x" + size.obj["height"].text}, true, nil
	case first.name == "waitForURL" && len(chain.calls) == 1:
		url, ok := argument(first)
		if !ok {
			return nil, true, cli.Rejected("waitForURL without a url", "")
		}
		value, isPlain := plain(url)
		if !isPlain {
			return nil, true, cli.Rejected("waitForURL with a pattern this reader cannot follow", "")
		}
		return []string{"wait", "--url", strings.Trim(value, "*")}, true, nil
	case first.name == "waitForLoadState" && len(chain.calls) == 1:
		return []string{"wait", "--idle"}, true, nil
	case first.name == "waitForTimeout" && len(chain.calls) == 1:
		ms, ok := argument(first)
		if !ok || ms.kind != "num" {
			return nil, true, cli.Rejected("waitForTimeout without a number", "")
		}
		return []string{"still", "--for", ms.text + "ms"}, true, nil
	}
	return nil, false, nil
}

func expectArgs(subject jsValue, calls []jsCall, vars map[string]string) ([]string, error) {
	not := false
	if len(calls) > 0 && calls[0].name == "not" && !calls[0].call {
		not, calls = true, calls[1:]
	}
	if len(calls) != 1 || !calls[0].call {
		return nil, cli.Rejected("an expect this reader cannot follow", "")
	}
	matcher := calls[0]
	line := []string{"expect"}
	if not {
		line = append(line, "--not")
	}
	var options jsValue
	args := matcher.args
	if n := len(args); n > 0 && args[n-1].kind == "obj" && matcher.name != "toHaveAttribute" {
		options, args = args[n-1], args[:n-1]
	}
	if timeout, ok := options.obj["timeout"]; ok {
		line = append(line, "--timeout", timeout.text+"ms")
	}
	if subject.kind == "ident" && subject.text == "page" {
		value, ok := jsValue{}, false
		if len(args) == 1 {
			value, ok = args[0], true
		}
		text, isPattern := pattern(value)
		if !ok || !isPattern {
			return nil, cli.Rejected(matcher.name+" without a value", "")
		}
		switch matcher.name {
		case "toHaveURL":
			return append(line, "page", "url:"+text), nil
		case "toHaveTitle":
			return append(line, "page", "title:"+text), nil
		}
		return nil, cli.Rejected("the page matcher "+matcher.name, "")
	}
	if subject.chain == nil {
		return nil, cli.Rejected("expect on something other than a locator or the page", "")
	}
	target, err := locatorTarget(*subject.chain, subject.chain.calls, vars)
	if err != nil {
		return nil, err
	}
	line = append(line, target)
	if kind, simple := expectMatchers[matcher.name]; simple {
		return append(line, kind), nil
	}
	value := func(index int) (string, bool) {
		if index >= len(args) {
			return "", false
		}
		return pattern(args[index])
	}
	switch matcher.name {
	case "toBeAttached":
		return append(line, "count>=1"), nil
	case "toHaveText", "toContainText", "toHaveValue", "toHaveClass":
		text, ok := value(0)
		if !ok {
			return nil, cli.Rejected(matcher.name+" with a value this reader cannot follow", "")
		}
		kind := map[string]string{"toHaveText": "exact", "toContainText": "text", "toHaveValue": "value", "toHaveClass": "attr"}[matcher.name]
		if kind == "exact" && strings.HasPrefix(text, "/") {
			kind = "text"
		}
		if matcher.name == "toHaveClass" {
			return append(line, "attr:class="+text), nil
		}
		return append(line, kind+":"+text), nil
	case "toHaveCount":
		if len(args) != 1 || args[0].kind != "num" {
			return nil, cli.Rejected("toHaveCount without a number", "")
		}
		return append(line, "count="+args[0].text), nil
	case "toHaveAttribute":
		name, ok := value(0)
		if !ok {
			return nil, cli.Rejected("toHaveAttribute without a name", "")
		}
		if wanted, has := value(1); has {
			return append(line, "attr:"+name+"="+wanted), nil
		}
		return append(line, "attr:"+name), nil
	case "toHaveCSS":
		property, ok := value(0)
		wanted, has := value(1)
		if !ok || !has {
			return nil, cli.Rejected("toHaveCSS without a property and a value", "")
		}
		return append(line, "css:"+property+"="+wanted), nil
	case "toHaveScreenshot":
		name, ok := value(0)
		if !ok {
			return nil, cli.Rejected("toHaveScreenshot without a name", "")
		}
		return append(line, "screenshot:"+strings.TrimSuffix(name, ".png")), nil
	}
	return nil, cli.Rejected("the matcher "+matcher.name, "")
}

type jsStatement struct {
	kind string
	text string
	line int
}

func splitStatements(src string) []jsStatement {
	var out []jsStatement
	var current strings.Builder
	line, start := 1, 1
	depth := 0
	var saved []int
	flush := func(kind string) {
		text := strings.TrimSpace(current.String())
		current.Reset()
		if kind != "stmt" || (text != "" && strings.Trim(text, ");,") != "") {
			out = append(out, jsStatement{kind: kind, text: text, line: start})
		}
		start = line
	}
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\n':
			line++
			rest := strings.TrimLeft(src[i+1:], " \t\r")
			text := strings.TrimSpace(current.String())
			if depth == 0 && text != "" && !strings.HasPrefix(rest, ".") && !strings.HasSuffix(text, "(") && !strings.HasSuffix(text, ",") && !strings.HasSuffix(text, "=") {
				flush("stmt")
				continue
			}
			if strings.TrimSpace(current.String()) == "" {
				start = line
			}
			current.WriteByte(' ')
			continue
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			i--
			continue
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return out
			}
			line += strings.Count(src[i:i+2+end], "\n")
			i += end + 3
			continue
		case c == '\'' || c == '"' || c == '`':
			j := i + 1
			for j < len(src) && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			current.WriteString(src[i:min(j+1, len(src))])
			i = j
			continue
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == '{':
			if strings.HasSuffix(strings.TrimSpace(current.String()), "=>") {
				flush("open")
				saved = append(saved, depth)
				depth = 0
				continue
			}
			depth++
		case c == '}':
			if depth == 0 && len(saved) > 0 {
				flush("stmt")
				out = append(out, jsStatement{kind: "close", line: line})
				depth = saved[len(saved)-1]
				saved = saved[:len(saved)-1]
				continue
			}
			depth--
		case c == ';' && depth == 0:
			flush("stmt")
			continue
		}
		current.WriteByte(c)
	}
	flush("stmt")
	return out
}

var (
	openerPattern = regexp.MustCompile(`^test(\.describe(?:\.(?:serial|parallel|only))?|\.only|\.skip|\.beforeEach|\.afterEach|\.beforeAll|\.afterAll)?\(\s*(?:(['"\x60])(.*?)['"\x60]\s*,)?\s*(?:async\s*)?\([^)]*\)\s*=>$`)
	ignoredLine   = regexp.MustCompile(`^(import\s|export\s|const\s*\{[^}]*\}\s*=\s*require|['"]use strict|test\.describe\.configure|test\.setTimeout|test\.slow)`)
)

type unmapped struct {
	Line int    `json:"line"`
	Code string `json:"code"`
	Why  string `json:"why"`
}

func parsePlaywright(path string) (story, []unmapped, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return story{}, nil, cli.Refused("cannot read "+path, "")
	}
	name := filepath.Base(path)
	for _, suffix := range []string{playSuffix, ".spec.ts", ".test.ts", ".spec.js", ".test.js", ".ts", ".js"} {
		name = strings.TrimSuffix(name, suffix)
	}
	sc := story{Name: name, Path: path, Title: strings.ReplaceAll(name, "-", " ")}
	type frame struct {
		kind  string
		name  string
		steps []storyStep
	}
	var stack []frame
	var missed []unmapped
	vars := map[string]string{}
	var titles []string
	for _, statement := range splitStatements(string(raw)) {
		switch statement.kind {
		case "open":
			match := openerPattern.FindStringSubmatch(statement.text)
			if match == nil {
				missed = append(missed, unmapped{Line: statement.line, Code: statement.text, Why: "a block this reader cannot follow"})
				stack = append(stack, frame{kind: "skip"})
				continue
			}
			kind := strings.TrimPrefix(strings.SplitN(match[1]+".", ".", 3)[1], "")
			switch {
			case strings.HasPrefix(match[1], ".describe"):
				titles = append(titles, match[3])
				stack = append(stack, frame{kind: "describe"})
			case kind == "beforeEach" || kind == "afterEach" || kind == "beforeAll" || kind == "afterAll":
				stack = append(stack, frame{kind: "hook", name: map[string]string{"beforeEach": "before each", "afterEach": "after each", "beforeAll": "before all", "afterAll": "after all"}[kind]})
			case match[1] == ".skip":
				stack = append(stack, frame{kind: "skip"})
			default:
				stack = append(stack, frame{kind: "test", name: strings.Join(append(append([]string{}, titles...), match[3]), " › ")})
			}
		case "close":
			if len(stack) == 0 {
				continue
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			switch top.kind {
			case "describe":
				titles = titles[:len(titles)-1]
			case "hook":
				if sc.Hooks == nil {
					sc.Hooks = map[string][]storyStep{}
				}
				sc.Hooks[top.name] = append(sc.Hooks[top.name], top.steps...)
			case "test":
				sc.Tests = append(sc.Tests, storyTest{Name: top.name, Steps: top.steps})
			}
		default:
			if ignoredLine.MatchString(statement.text) {
				continue
			}
			inBlock := len(stack) > 0 && (stack[len(stack)-1].kind == "test" || stack[len(stack)-1].kind == "hook")
			if len(stack) > 0 && stack[len(stack)-1].kind == "skip" {
				continue
			}
			lines, err := playwrightLine(statement.text, vars, &sc)
			if err != nil {
				missed = append(missed, unmapped{Line: statement.line, Code: statement.text, Why: err.Error()})
				continue
			}
			if len(lines) > 0 && !inBlock {
				missed = append(missed, unmapped{Line: statement.line, Code: statement.text, Why: "a step outside a test or a hook"})
				continue
			}
			for _, line := range lines {
				quoted := make([]string, len(line))
				for index, arg := range line {
					quoted[index] = quoteArg(arg)
				}
				top := &stack[len(stack)-1]
				top.steps = append(top.steps, storyStep{Number: len(top.steps) + 1, Prose: "Line " + strconv.Itoa(statement.line) + ".", Commands: []string{strings.Join(quoted, " ")}})
			}
		}
	}
	return sc, missed, nil
}

func cleanSteps(steps []storyStep) []storyStep {
	if len(steps) == 0 {
		return nil
	}
	merged := storyStep{Number: 1}
	for _, step := range steps {
		merged.Commands = append(merged.Commands, step.Commands...)
	}
	return []storyStep{merged}
}

type importRow struct {
	File     string     `json:"file"`
	Wrote    string     `json:"wrote"`
	Tests    int        `json:"tests"`
	Unmapped []unmapped `json:"unmapped,omitempty"`
}

var (
	importOut  string
	importBase string
)

var testsImportCmd = &cobra.Command{
	Use:   "import <playwright spec|dir>...",
	Short: "Convert Playwright spec files into .nimon.md tests, naming every line that does not map",
	Long: `Convert Playwright spec files, *.spec.ts, *.test.ts and their js forms, into .nimon.md test files nimon runs.
test, test.describe and the before and after hooks become sections; page.goto, getByRole, getByText, getByLabel,
getByPlaceholder, getByTestId, locator, first, last, nth and filter become nimon targets; click, fill, press, check,
selectOption, hover and setInputFiles become commands; expect matchers become expect assertions. A line that does not
map is listed with its line number and kept in the file as a comment, never guessed.`,
	Example: "  nimon tests import web/e2e --out tests/imported --base-url http://localhost:5173",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var files []string
		for _, arg := range args {
			if info, err := os.Stat(arg); err == nil && info.IsDir() {
				_ = filepath.WalkDir(arg, func(path string, entry os.DirEntry, err error) error {
					if err == nil && entry.IsDir() && path != arg && skippedDirs[entry.Name()] {
						return filepath.SkipDir
					}
					if err == nil && !entry.IsDir() && playwrightSpec.MatchString(path) {
						files = append(files, path)
					}
					return nil
				})
				continue
			}
			files = append(files, arg)
		}
		if len(files) == 0 {
			return cli.Rejected("no Playwright spec files in "+strings.Join(args, " "), "")
		}
		rows := make([]importRow, 0, len(files))
		for _, file := range files {
			sc, missed, err := parsePlaywright(file)
			if err != nil {
				return err
			}
			if importBase != "" {
				sc.BaseURL = importBase
			}
			dir := filepath.Dir(file)
			if importOut != "" {
				dir = importOut
				if !filepath.IsAbs(dir) {
					dir = filepath.Join(workDir(), dir)
				}
			}
			for index := range sc.Tests {
				sc.Tests[index].Steps = cleanSteps(sc.Tests[index].Steps)
			}
			for hook, steps := range sc.Hooks {
				sc.Hooks[hook] = cleanSteps(steps)
			}
			for _, miss := range missed {
				sc.Unmapped = append(sc.Unmapped, "line "+strconv.Itoa(miss.Line)+": `"+miss.Code+"`, "+miss.Why)
			}
			sc.Path = filepath.Join(dir, sc.Name+specSuffix)
			if err := writeStory(sc); err != nil {
				return err
			}
			rows = append(rows, importRow{File: relative(file), Wrote: relative(sc.Path), Tests: len(sc.Tests), Unmapped: missed})
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

func init() {
	testsImportCmd.Flags().StringVar(&importOut, "out", "", "write the .nimon.md files here instead of beside each spec")
	testsImportCmd.Flags().StringVar(&importBase, "base-url", "", "the base_url the imported tests run against, as the Playwright config gives it")
	testsCmd.AddCommand(testsImportCmd)
}

func jsString(text string) string {
	if strings.HasPrefix(text, "/") && strings.LastIndex(text, "/") > 0 {
		return text
	}
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`).Replace(text) + "'"
}

func splitTarget(target string) []string {
	var parts []string
	quote, depth, start := byte(0), 0, 0
	for i := 0; i < len(target); i++ {
		c := target[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			depth++
		case c == ']':
			depth--
		case depth == 0 && strings.HasPrefix(target[i:], ">>"):
			parts = append(parts, strings.TrimSpace(target[start:i]))
			start = i + 2
			i++
		}
	}
	return append(parts, strings.TrimSpace(target[start:]))
}

var roleSpec = regexp.MustCompile(`^([\w-]+)\s*((?:\[[^\]]*\]\s*)*)$`)
var roleAttr = regexp.MustCompile(`\[\s*([\w-]+)\s*(?:=\s*("[^"]*"|'[^']*'|[^\]]*?))?\s*\]`)

func unquoteValue(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

func locatorSource(target string) (string, bool) {
	source := "page"
	for index, part := range splitTarget(target) {
		kind, value, found := strings.Cut(part, "=")
		if !found {
			kind, value = part, ""
		}
		raw := strings.TrimSpace(value)
		value = unquoteValue(raw)
		exact := value != raw
		if n := len(raw); n > 2 && (raw[0] == '"' || raw[0] == '\'') && raw[n-2] == raw[0] && (raw[n-1] == 'i' || raw[n-1] == 's') {
			value, exact = raw[1:n-2], raw[n-1] == 's'
		}
		getter := map[string]string{"text": "getByText", "label": "getByLabel", "placeholder": "getByPlaceholder", "testid": "getByTestId", "alt": "getByAltText", "title": "getByTitle"}
		switch {
		case getter[kind] != "":
			args := jsString(value)
			if (kind == "text" || kind == "label") && exact {
				args += ", { exact: true }"
			}
			source += "." + getter[kind] + "(" + args + ")"
		case kind == "role":
			match := roleSpec.FindStringSubmatch(value)
			if match == nil {
				return "", false
			}
			var options []string
			for _, attr := range roleAttr.FindAllStringSubmatch(match[2], -1) {
				switch attr[1] {
				case "name":
					options = append(options, "name: "+jsString(unquoteValue(attr[2])))
				case "exact":
					options = append(options, "exact: true")
				case "level":
					options = append(options, "level: "+attr[2])
				default:
					option := ""
					for key, name := range roleFlags {
						if name == attr[1] {
							option = key
						}
					}
					flag := map[string]string{"": "true", "true": "true", "false": "false"}[unquoteValue(attr[2])]
					if option == "" || flag == "" {
						return "", false
					}
					options = append(options, option+": "+flag)
				}
			}
			call := "getByRole(" + jsString(match[1])
			if len(options) > 0 {
				call += ", { " + strings.Join(options, ", ") + " }"
			}
			source += "." + call + ")"
		case kind == "css":
			source += ".locator(" + jsString(value) + ")"
		case kind == "xpath":
			source += ".locator(" + jsString("xpath="+value) + ")"
		case kind == "nim":
			source += ".locator(" + jsString(`[data-nim-name="`+value+`"]`) + ")"
		case (kind == "first" || kind == "last") && index > 0:
			source += "." + kind + "()"
		case kind == "nth" && index > 0:
			source += ".nth(" + value + ")"
		case kind == "visible" && index > 0:
			source += ".filter({ visible: " + map[bool]string{true: "false", false: "true"}[value == "false"] + " })"
		case (kind == "has-text" || kind == "has-not-text") && index > 0:
			source += ".filter({ " + map[string]string{"has-text": "hasText", "has-not-text": "hasNotText"}[kind] + ": " + jsString(value) + " })"
		case (kind == "has" || kind == "has-not") && index > 0:
			inner, ok := locatorSource(strings.TrimSpace(strings.SplitN(part, "=", 2)[1]))
			if !ok {
				return "", false
			}
			source += ".filter({ " + map[string]string{"has": "has", "has-not": "hasNot"}[kind] + ": " + inner + " })"
		case !found && !strings.HasPrefix(part, "@"):
			bare := ".getByText(" + jsString(unquoteValue(part))
			if unquoteValue(part) != part {
				bare += ", { exact: true }"
			}
			source += bare + ")"
		default:
			return "", false
		}
	}
	return source, source != "page"
}

func regexFor(text string) string {
	if strings.HasPrefix(text, "/") && strings.LastIndex(text, "/") > 0 {
		return text
	}
	return "/" + strings.ReplaceAll(regexp.QuoteMeta(text), "/", `\/`) + "/"
}

func expectSource(args []string) (string, bool) {
	not, timeout := false, ""
	var rest []string
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--not":
			not = true
		case "--timeout":
			if index+1 < len(args) {
				timeout = args[index+1]
				index++
			}
		default:
			rest = append(rest, args[index])
		}
	}
	if len(rest) == 0 {
		return "", false
	}
	assertion := "visible"
	if len(rest) > 1 {
		assertion = rest[1]
	}
	kind, arg := parseExpect(assertion)
	options := ""
	if timeout != "" {
		duration, err := parseDuration(timeout, 0)
		if err != nil {
			return "", false
		}
		options = "{ timeout: " + strconv.FormatInt(duration.Milliseconds(), 10) + " }"
	}
	with := func(values ...string) string {
		if options != "" {
			values = append(values, options)
		}
		return "(" + strings.Join(values, ", ") + ")"
	}
	negate := map[bool]string{true: ".not", false: ""}[not]
	if onPage(rest[0]) {
		switch kind {
		case "url":
			return "await expect(page)" + negate + ".toHaveURL" + with(regexFor(arg)), true
		case "title":
			return "await expect(page)" + negate + ".toHaveTitle" + with(regexFor(arg)), true
		case "js":
			return "await expect(await page.evaluate(() => " + arg + "))" + negate + ".toBeTruthy()", options == ""
		}
		return "", false
	}
	locator, ok := locatorSource(rest[0])
	if !ok {
		return "", false
	}
	prefix := "await expect(" + locator + ")" + negate
	simple := map[string]string{"visible": "toBeVisible", "hidden": "toBeHidden", "enabled": "toBeEnabled", "disabled": "toBeDisabled", "editable": "toBeEditable", "checked": "toBeChecked", "focused": "toBeFocused"}
	switch {
	case simple[kind] != "":
		return prefix + "." + simple[kind] + with(), true
	case kind == "unchecked":
		return "await expect(" + locator + ")" + map[bool]string{true: "", false: ".not"}[not] + ".toBeChecked" + with(), true
	case kind == "text":
		return prefix + ".toContainText" + with(jsString(arg)), true
	case kind == "exact":
		return prefix + ".toHaveText" + with(jsString(arg)), true
	case kind == "value":
		return prefix + ".toHaveValue" + with(jsString(arg)), true
	case kind == "count":
		op, number, err := parseCount(arg)
		if err != nil || op != "==" {
			return "", false
		}
		return prefix + ".toHaveCount" + with(strconv.Itoa(number)), true
	case kind == "attr":
		name, value, found := strings.Cut(arg, "=")
		if !found {
			value = "/.*/"
		}
		return prefix + ".toHaveAttribute" + with(jsString(name), jsString(value)), true
	case kind == "class":
		return prefix + ".toHaveClass" + with("/(^|\\s)"+regexp.QuoteMeta(arg)+"(\\s|$)/"), true
	case kind == "css":
		property, value, found := strings.Cut(arg, "=")
		if !found {
			return "", false
		}
		return prefix + ".toHaveCSS" + with(jsString(property), jsString(value)), true
	case kind == "screenshot":
		return prefix + ".toHaveScreenshot" + with(jsString(arg+".png")), true
	}
	return "", false
}

func actionSource(args []string) (string, bool) {
	positional := []string{}
	flags := map[string]bool{}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "--") {
			flags[arg] = true
			continue
		}
		positional = append(positional, arg)
	}
	at := func(index int) string {
		if index < len(positional) {
			return positional[index]
		}
		return ""
	}
	locator := func() (string, bool) { return locatorSource(at(0)) }
	call := func(method string, values ...string) (string, bool) {
		source, ok := locator()
		if !ok {
			return "", false
		}
		return "await " + source + "." + method + "(" + strings.Join(values, ", ") + ")", true
	}
	switch args[0] {
	case "go":
		return "await page.goto(" + jsString(at(0)) + ")", at(0) != ""
	case "click":
		switch {
		case flags["--double"]:
			return call("dblclick")
		case flags["--right"]:
			return call("click", "{ button: 'right' }")
		}
		return call("click")
	case "move":
		return call("hover")
	case "check", "uncheck":
		return call(args[0])
	case "fill":
		return call("fill", jsString(at(1)))
	case "type":
		if len(positional) == 1 {
			return "await page.keyboard.type(" + jsString(at(0)) + ")", true
		}
		return call("pressSequentially", jsString(at(1)))
	case "press":
		return "await page.keyboard.press(" + jsString(at(0)) + ")", at(0) != ""
	case "select":
		return call("selectOption", jsString(at(1)))
	case "upload":
		return call("setInputFiles", jsString(at(1)))
	case "wait":
		for index, arg := range args {
			if arg == "--url" && index+1 < len(args) {
				return "await page.waitForURL(" + jsString("**"+args[index+1]+"**") + ")", true
			}
			if arg == "--idle" {
				return "await page.waitForLoadState('networkidle')", true
			}
		}
		return call("waitFor")
	case "still":
		for index, arg := range args {
			if arg == "--for" && index+1 < len(args) {
				duration, err := parseDuration(args[index+1], 0)
				return "await page.waitForTimeout(" + strconv.FormatInt(duration.Milliseconds(), 10) + ")", err == nil
			}
		}
	case "resize":
		width, height, err := resolveViewport(at(0))
		return "await page.setViewportSize({ width: " + strconv.Itoa(width) + ", height: " + strconv.Itoa(height) + " })", err == nil
	case "expect":
		return expectSource(args[1:])
	}
	return "", false
}

func playwrightSource(lines [][]string, name string, base string) (string, []string) {
	var out strings.Builder
	var missed []string
	out.WriteString("import { test, expect } from '@playwright/test'\n\n")
	if base != "" {
		out.WriteString("test.use({ baseURL: " + jsString(base) + " })\n\n")
	}
	out.WriteString("test(" + jsString(name) + ", async ({ page }) => {\n")
	for _, line := range lines {
		source, ok := actionSource(line)
		quoted := make([]string, len(line))
		for index, arg := range line {
			quoted[index] = quoteArg(arg)
		}
		if !ok {
			missed = append(missed, strings.Join(quoted, " "))
			out.WriteString("  // not mapped: " + strings.Join(quoted, " ") + "\n")
			continue
		}
		out.WriteString("  " + source + "\n")
	}
	out.WriteString("})\n")
	return out.String(), missed
}

var playwrightConfigs = []string{"playwright.config.ts", "playwright.config.mts", "playwright.config.js", "playwright.config.mjs"}

const defaultTestMatch = "**/*.@(spec|test).?(c|m)[jt]s?(x)"

var scriptName = regexp.MustCompile(`\.[cm]?[jt]sx?$`)

type pwExpect struct {
	Timeout *int `json:"timeout"`
}

type pwProject struct {
	Name         string                     `json:"name"`
	TestDir      string                     `json:"testDir"`
	TestMatch    json.RawMessage            `json:"testMatch"`
	TestIgnore   json.RawMessage            `json:"testIgnore"`
	Dependencies []string                   `json:"dependencies"`
	Retries      *int                       `json:"retries"`
	Timeout      *int                       `json:"timeout"`
	Expect       pwExpect                   `json:"expect"`
	Use          map[string]json.RawMessage `json:"use"`
}

type pwConfig struct {
	pwProject
	Projects       []pwProject     `json:"projects"`
	WebServer      json.RawMessage `json:"webServer"`
	GlobalSetup    json.RawMessage `json:"globalSetup"`
	GlobalTeardown json.RawMessage `json:"globalTeardown"`
	file           string
	raw            json.RawMessage
	origin         string
	started        []service
}

type pwServer struct {
	Command             string            `json:"command"`
	URL                 string            `json:"url"`
	Port                int               `json:"port"`
	ReuseExistingServer bool              `json:"reuseExistingServer"`
	Env                 map[string]string `json:"env"`
	Cwd                 string            `json:"cwd"`
	Timeout             int               `json:"timeout"`
}

type pwRun struct {
	name     string
	dir      string
	match    []*regexp.Regexp
	ignore   []*regexp.Regexp
	needs    []string
	retries  int
	settings specTest
}

func playwrightConfig() string {
	for _, name := range playwrightConfigs {
		if path := filepath.Join(workDir(), name); fileExists(path) {
			return path
		}
	}
	return ""
}

func firstInt(values ...*int) int {
	for _, value := range values {
		if value != nil {
			return *value
		}
	}
	return 0
}

func firstRaw(values ...json.RawMessage) json.RawMessage {
	for _, value := range values {
		if trimmed := bytes.TrimSpace(value); len(trimmed) > 0 && string(trimmed) != "null" {
			return value
		}
	}
	return nil
}

func (c *pwConfig) resolve(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(filepath.Dir(c.file), path)
}

func listed(raw json.RawMessage) ([]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	if trimmed[0] != '[' {
		return []json.RawMessage{raw}, nil
	}
	var items []json.RawMessage
	return items, json.Unmarshal(raw, &items)
}

func globRegexp(glob string) (*regexp.Regexp, error) {
	var out strings.Builder
	out.WriteString("(?i)^")
	for index := 0; index < len(glob); index++ {
		char := glob[index]
		switch {
		case strings.HasPrefix(glob[index:], "**/"):
			out.WriteString("(?:.*/)?")
			index += 2
		case strings.HasPrefix(glob[index:], "**"):
			out.WriteString(".*")
			index++
		case strings.ContainsRune("@?+*", rune(char)) && index+1 < len(glob) && glob[index+1] == '(':
			end := strings.IndexByte(glob[index:], ')')
			if end < 0 {
				return nil, cli.Rejected("unreadable glob "+glob, "")
			}
			var alternatives []string
			for _, alternative := range strings.Split(glob[index+2:index+end], "|") {
				alternatives = append(alternatives, regexp.QuoteMeta(alternative))
			}
			out.WriteString("(?:" + strings.Join(alternatives, "|") + ")" + map[byte]string{'@': "", '?': "?", '+': "+", '*': "*"}[char])
			index += end
		case char == '{':
			end := strings.IndexByte(glob[index:], '}')
			if end < 0 {
				return nil, cli.Rejected("unreadable glob "+glob, "")
			}
			var alternatives []string
			for _, alternative := range strings.Split(glob[index+1:index+end], ",") {
				alternatives = append(alternatives, regexp.QuoteMeta(alternative))
			}
			out.WriteString("(?:" + strings.Join(alternatives, "|") + ")")
			index += end
		case char == '[':
			end := strings.IndexByte(glob[index:], ']')
			if end < 0 {
				return nil, cli.Rejected("unreadable glob "+glob, "")
			}
			out.WriteString(glob[index : index+end+1])
			index += end
		case char == '*':
			out.WriteString("[^/]*")
		case char == '?':
			out.WriteString("[^/]")
		default:
			out.WriteString(regexp.QuoteMeta(string(char)))
		}
	}
	out.WriteString("$")
	return regexp.Compile(out.String())
}

func patterns(raw json.RawMessage) ([]*regexp.Regexp, error) {
	items, err := listed(raw)
	if err != nil {
		return nil, err
	}
	var compiled []*regexp.Regexp
	for _, item := range items {
		var glob string
		if json.Unmarshal(item, &glob) == nil {
			if !strings.HasPrefix(glob, "**/") {
				glob = "**/" + glob
			}
			pattern, err := globRegexp(glob)
			if err != nil {
				return nil, err
			}
			compiled = append(compiled, pattern)
			continue
		}
		var source struct {
			Regexp string `json:"regexp"`
			Flags  string `json:"flags"`
		}
		if err := json.Unmarshal(item, &source); err != nil || source.Regexp == "" {
			return nil, cli.Rejected("a testMatch or testIgnore is a glob or a RegExp, got "+string(item), "")
		}
		prefix := ""
		if strings.Contains(source.Flags, "i") {
			prefix = "(?i)"
		}
		pattern, err := regexp.Compile(prefix + source.Regexp)
		if err != nil {
			return nil, cli.Rejected("the RegExp "+source.Regexp+" does not compile in nimon: "+err.Error(), "")
		}
		compiled = append(compiled, pattern)
	}
	return compiled, nil
}

func (c *pwConfig) projects() ([]pwRun, error) {
	list := c.Projects
	if len(list) == 0 {
		list = []pwProject{{}}
	}
	var runs []pwRun
	for _, project := range list {
		match, err := patterns(firstRaw(project.TestMatch, c.TestMatch, json.RawMessage(strconv.Quote(defaultTestMatch))))
		if err != nil {
			return nil, err
		}
		ignore, err := patterns(firstRaw(project.TestIgnore, c.TestIgnore))
		if err != nil {
			return nil, err
		}
		use := maps.Clone(c.Use)
		if use == nil {
			use = map[string]json.RawMessage{}
		}
		maps.Copy(use, project.Use)
		raw, err := json.Marshal(use)
		if err != nil {
			return nil, err
		}
		timeout := firstInt(project.Timeout, c.Timeout)
		if project.Timeout == nil && c.Timeout == nil {
			timeout = 30000
		}
		expect := 5000
		if project.Expect.Timeout != nil || c.Expect.Timeout != nil {
			expect = firstInt(project.Expect.Timeout, c.Expect.Timeout)
		}
		runs = append(runs, pwRun{name: project.Name, dir: c.resolve(orDefault(project.TestDir, c.TestDir)), match: match, ignore: ignore, needs: project.Dependencies, retries: firstInt(project.Retries, c.Retries), settings: specTest{Project: project.Name, Use: raw, Timeout: timeout, Expect: expect}})
	}
	return runs, nil
}

func (r pwRun) holds(file string) bool {
	if inside, err := filepath.Rel(r.dir, file); err != nil || strings.HasPrefix(inside, "..") {
		return false
	}
	path := filepath.ToSlash(file)
	matches := func(list []*regexp.Regexp) bool {
		return slices.ContainsFunc(list, func(pattern *regexp.Regexp) bool { return pattern.MatchString(path) })
	}
	return matches(r.match) && !matches(r.ignore)
}

func (c *pwConfig) globals(raw json.RawMessage) ([]string, error) {
	items, err := listed(raw)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, item := range items {
		var path string
		if err := json.Unmarshal(item, &path); err != nil {
			return nil, cli.Rejected("a globalSetup or globalTeardown is a file path, got "+string(item), "")
		}
		files = append(files, c.resolve(path))
	}
	return files, nil
}

func (c *pwConfig) baseURL() string {
	var base string
	_ = json.Unmarshal(c.Use["baseURL"], &base)
	return base
}

func (c *pwConfig) serve() error {
	items, err := listed(c.WebServer)
	if err != nil {
		return err
	}
	for index, item := range items {
		var server pwServer
		if err := json.Unmarshal(item, &server); err != nil {
			return cli.Rejected("unreadable webServer in "+relative(c.file)+": "+err.Error(), "")
		}
		ready := server.URL
		if ready == "" && server.Port != 0 {
			ready = "http://localhost:" + strconv.Itoa(server.Port)
		}
		if server.Command == "" || ready == "" {
			return cli.Rejected("a webServer in "+relative(c.file)+" needs a command and a url or a port", "")
		}
		limit := server.Timeout
		if limit == 0 {
			limit = 60000
		}
		entry := service{Name: "webServer", Command: server.Command, Cwd: c.resolve(server.Cwd), Env: server.Env, Ready: ready, Timeout: strconv.Itoa(limit) + "ms"}
		if index > 0 {
			entry.Name += "-" + strconv.Itoa(index)
		}
		if serviceReady(entry) {
			if !server.ReuseExistingServer {
				return cli.Refused(ready+" is already used, make sure that nothing is running on it or set reuseExistingServer: true in "+relative(c.file), "")
			}
			continue
		}
		c.started = append(c.started, entry)
		if _, err := serviceUp(entry); err != nil {
			return err
		}
	}
	return nil
}

func (c *pwConfig) stop() {
	for _, entry := range c.started {
		serviceDown(entry)
	}
}
