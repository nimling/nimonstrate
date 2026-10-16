package nimonstrate

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var outsideMCP = map[string]bool{
	"completion": true,
	"help":       true,
	"mcp":        true,
	"plugin":     true,
	"skill":      true,
}

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Serve every command as a tool over the model context protocol on stdio",
	Long: `Serve every command as a tool over the model context protocol on stdio. The nimon
plugin starts it; nimon plugin install installs that. A tool runs this binary with the
arguments and flags it is given, with no terminal attached.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return serveMCP(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
	},
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	path        []string
	flags       map[string]string
}

type mcpRequest struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type mcpCall struct {
	Name      string `json:"name"`
	Arguments struct {
		Args  []string       `json:"args"`
		Flags map[string]any `json:"flags"`
	} `json:"arguments"`
}

type mcpText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpResult struct {
	Content []mcpText `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

func mcpTools(root *cobra.Command) []mcpTool {
	var tools []mcpTool
	var walk func(cmd *cobra.Command, path []string)
	walk = func(cmd *cobra.Command, path []string) {
		if cmd.Hidden || outsideMCP[strings.Join(path, " ")] {
			return
		}
		if cmd.HasAvailableSubCommands() {
			for _, child := range cmd.Commands() {
				if child.IsAvailableCommand() {
					walk(child, append(append([]string{}, path...), child.Name()))
				}
			}
			if cmd.RunE == nil || len(path) == 0 {
				return
			}
		}
		if !cmd.Runnable() || len(path) == 0 {
			return
		}
		tools = append(tools, mcpToolFor(cmd, path))
	}
	walk(root, nil)
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools
}

func mcpToolFor(cmd *cobra.Command, path []string) mcpTool {
	properties := map[string]any{}
	kinds := map[string]string{}
	add := func(flag *pflag.Flag) {
		if flag.Hidden || flag.Name == "help" || flag.Name == "version" {
			return
		}
		kind := flag.Value.Type()
		kinds[flag.Name] = kind
		switch {
		case kind == "bool":
			properties[flag.Name] = map[string]any{"type": "boolean", "description": flag.Usage}
		case strings.HasSuffix(kind, "Slice") || strings.HasSuffix(kind, "Array"):
			properties[flag.Name] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": flag.Usage}
		default:
			properties[flag.Name] = map[string]any{"type": "string", "description": flag.Usage}
		}
	}
	cmd.LocalFlags().VisitAll(add)
	cmd.InheritedFlags().VisitAll(add)

	return mcpTool{
		Name:        strings.ReplaceAll(strings.Join(path, "_"), "-", "_"),
		Description: cmd.CommandPath() + ": " + cmd.Short + "\nusage: " + cmd.UseLine(),
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"args":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "positional arguments, in the order the usage line names them"},
				"flags": map[string]any{"type": "object", "properties": properties, "additionalProperties": false},
			},
			"additionalProperties": false,
		},
		path:  path,
		flags: kinds,
	}
}

func mcpArgv(tool mcpTool, call mcpCall) ([]string, error) {
	argv := append(append([]string{}, tool.path...), "--no-banner", "--no-color")
	names := make([]string, 0, len(call.Arguments.Flags))
	for name := range call.Arguments.Flags {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, known := tool.flags[name]; !known {
			return nil, rejected(tool.Name + " takes no flag --" + name)
		}
		switch value := call.Arguments.Flags[name].(type) {
		case bool:
			argv = append(argv, fmt.Sprintf("--%s=%t", name, value))
		case []any:
			for _, item := range value {
				argv = append(argv, fmt.Sprintf("--%s=%v", name, item))
			}
		case nil:
		default:
			argv = append(argv, fmt.Sprintf("--%s=%v", name, value))
		}
	}
	return append(argv, call.Arguments.Args...), nil
}

func mcpRun(ctx context.Context, executable string, tools []mcpTool, raw json.RawMessage) mcpResult {
	var call mcpCall
	if err := json.Unmarshal(raw, &call); err != nil {
		return mcpResult{Content: []mcpText{{Type: "text", Text: err.Error()}}, IsError: true}
	}
	for _, tool := range tools {
		if tool.Name != call.Name {
			continue
		}
		argv, err := mcpArgv(tool, call)
		if err != nil {
			return mcpResult{Content: []mcpText{{Type: "text", Text: err.Error()}}, IsError: true}
		}
		var out bytes.Buffer
		run := exec.CommandContext(ctx, executable, argv...)
		run.Stdout = &out
		run.Stderr = &out
		err = run.Run()
		text := out.String()
		if text == "" {
			text = "(no output)"
		}
		return mcpResult{Content: []mcpText{{Type: "text", Text: text}}, IsError: err != nil}
	}
	return mcpResult{Content: []mcpText{{Type: "text", Text: "no tool is called " + call.Name}}, IsError: true}
}

func serveMCP(ctx context.Context, in io.Reader, out io.Writer) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	tools := mcpTools(rootCmd)

	var writing sync.Mutex
	var pending sync.WaitGroup
	reply := func(id json.RawMessage, body map[string]any) {
		body["jsonrpc"] = "2.0"
		body["id"] = id
		line, _ := json.Marshal(body)
		writing.Lock()
		defer writing.Unlock()
		fmt.Fprintln(out, string(line))
	}

	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 0, 1<<16), 1<<24)
	for lines.Scan() {
		if strings.TrimSpace(lines.Text()) == "" {
			continue
		}
		var request mcpRequest
		if err := json.Unmarshal(lines.Bytes(), &request); err != nil {
			reply(json.RawMessage("null"), map[string]any{"error": map[string]any{"code": -32700, "message": "parse error"}})
			continue
		}
		if len(request.ID) == 0 {
			continue
		}
		switch request.Method {
		case "initialize":
			var params struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(request.Params, &params)
			if params.ProtocolVersion == "" {
				params.ProtocolVersion = "2025-06-18"
			}
			reply(request.ID, map[string]any{"result": map[string]any{
				"protocolVersion": params.ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": pluginName, "version": Version()},
			}})
		case "ping":
			reply(request.ID, map[string]any{"result": map[string]any{}})
		case "tools/list":
			reply(request.ID, map[string]any{"result": map[string]any{"tools": tools}})
		case "tools/call":
			pending.Add(1)
			go func(request mcpRequest) {
				defer pending.Done()
				reply(request.ID, map[string]any{"result": mcpRun(ctx, executable, tools, request.Params)})
			}(request)
		default:
			reply(request.ID, map[string]any{"error": map[string]any{"code": -32601, "message": "method not found: " + request.Method}})
		}
	}
	pending.Wait()
	return lines.Err()
}
