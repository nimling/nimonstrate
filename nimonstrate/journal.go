package nimonstrate

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type journalEntry struct {
	Kind  string `json:"kind"`
	Line  string `json:"line,omitempty"`
	Text  string `json:"text,omitempty"`
	Name  string `json:"name,omitempty"`
	Start string `json:"start,omitempty"`
	Video bool   `json:"video,omitempty"`
}

var unjournaled = map[string]bool{"open": true, "close": true, "status": true, "attach": true, "browsers": true, "mode": true, "look": true, "shot": true, "inspect": true, "run": true, "auto": true}

var globalFlags = map[string]bool{"--no-banner": false, "--no-color": false, "--json": false, "--raw": false, "--plain": false, "--verbose": false, "--global": false, "--yes": false, "--plan": false, "--session": true, "--env": true, "--config": true, "--fields": true, "--sort": true, "--jq": true, "--template": true, "--limit": true, "--cursor": true, "--pace": true, "--base-url": true}

func commandArgs(args []string) []string {
	var kept []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		name, _, hasValue := strings.Cut(arg, "=")
		if takesValue, global := globalFlags[name]; global {
			if takesValue && !hasValue {
				index++
			}
			continue
		}
		kept = append(kept, arg)
	}
	return kept
}

func journalPath() (string, error) {
	dir, err := runDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, sessionName()+".story.jsonl"), nil
}

func appendJournal(entry journalEntry) error {
	path, err := journalPath()
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = file.Write(append(raw, '\n'))
	return err
}

func quoteArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\"'\\") {
		return arg
	}
	if !strings.Contains(arg, "'") {
		return "'" + arg + "'"
	}
	return strconv.Quote(arg)
}

func journalCommand(cmd *cobra.Command, args []string) {
	if cmd == nil || cmd.Parent() == nil {
		return
	}
	top := cmd
	for top.Parent() != nil && top.Parent() != rootCmd {
		top = top.Parent()
	}
	if top.GroupID != groupBrowser || unjournaled[top.Name()] {
		return
	}
	path, err := journalPath()
	if err != nil {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	var kept []string
	for _, arg := range commandArgs(args) {
		kept = append(kept, quoteArg(arg))
	}
	if len(kept) == 0 {
		return
	}
	if top.Name() == "caption" && len(cmd.Flags().Args()) > 0 {
		_ = appendJournal(journalEntry{Kind: "caption", Text: cmd.Flags().Args()[0]})
		return
	}
	_ = appendJournal(journalEntry{Kind: "command", Line: strings.Join(kept, " ")})
}

const codegenBinding = "__nimonCodegen"

type codegenRequest struct {
	On bool `json:"on"`
}

type codegenEvent struct {
	Line string `json:"line"`
	URL  string `json:"url"`
}

func (s *Session) setCodegen(on bool) error {
	executor := s.executor()
	if on {
		if err := runtime.AddBinding(codegenBinding).WithExecutionContextName(worldName).Do(executor); err != nil {
			return err
		}
	} else if err := runtime.RemoveBinding(codegenBinding).Do(executor); err != nil {
		return err
	}
	s.mu.Lock()
	s.codegen = on
	s.mu.Unlock()
	_, err := s.overlay("codegen", on)
	return err
}

func (s *Session) onCodegen(payload string) {
	var event codegenEvent
	if json.Unmarshal([]byte(payload), &event) != nil || event.Line == "" {
		return
	}
	_ = appendJournal(journalEntry{Kind: "command", Line: event.Line})
}

var (
	storyRecordVideo bool
	storyRecordGIF   bool
	storyCodegen     bool
	storyFile        string
)

var storyStartCmd = &cobra.Command{
	Use:   "start <name>",
	Short: "Journal every command run in this session from now on; captions start steps; story stop writes the story",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var status statusReply
		if err := call("status", nil, &status); err != nil {
			return err
		}
		path, err := journalPath()
		if err != nil {
			return err
		}
		if _, err := os.Stat(path); err == nil {
			return cli.Refused("a story is already being recorded in this session; nimon story stop writes it", "")
		}
		raw, err := json.Marshal(journalEntry{Kind: "story", Name: args[0], Start: status.URL, Video: storyRecordVideo || storyRecordGIF})
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
			return err
		}
		if storyRecordVideo || storyRecordGIF {
			if _, err := runOwn("record", "start", "--name", args[0]); err != nil {
				return err
			}
		}
		if storyCodegen {
			if err := call("codegen", codegenRequest{On: true}, nil); err != nil {
				return err
			}
		}
		cmd.Println("recording the story " + args[0] + " from " + status.URL + "; caption each step, then nimon story stop")
		return nil
	},
}

var storyStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Write the journaled commands as a story under <store>/<host>/stories, one step per caption",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := journalPath()
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return cli.Refused("no story is being recorded in this session; nimon story start <name> begins one", "")
		}
		var head journalEntry
		var steps []storyStep
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 0, 1<<16), 1<<22)
		for scanner.Scan() {
			var entry journalEntry
			if json.Unmarshal(scanner.Bytes(), &entry) != nil {
				continue
			}
			switch entry.Kind {
			case "story":
				head = entry
			case "caption":
				steps = append(steps, storyStep{Number: len(steps) + 1, Prose: entry.Text})
			case "command":
				if len(steps) == 0 {
					steps = append(steps, storyStep{Number: 1, Prose: "Start where the story begins."})
				}
				steps[len(steps)-1].Commands = append(steps[len(steps)-1].Commands, entry.Line)
			}
		}
		file.Close()
		_ = call("codegen", codegenRequest{On: false}, nil)
		home, err := storyHome(head.Start)
		if err != nil {
			return err
		}
		sc := story{Name: slugify(head.Name), Path: filepath.Join(home, slugify(head.Name)+".md"), Title: strings.ReplaceAll(head.Name, "-", " "), Host: filepath.Base(filepath.Dir(home)), Start: head.Start, Steps: steps}
		if storyFile != "" {
			sc.Path = storyFile
			if !filepath.IsAbs(sc.Path) {
				sc.Path = filepath.Join(workDir(), sc.Path)
			}
		}
		sc.LastRun = time.Now().Format(time.RFC3339)
		sc.LastResult = "recorded"
		if head.Video {
			stopArgs := []string{"record", "stop", "--json", "--mp4"}
			if storyRecordGIF {
				stopArgs = append(stopArgs, "--gif")
			}
			if text, err := runOwn(stopArgs...); err == nil {
				var result composeResult
				if jsonInto(text, &result) == nil {
					sc.Video = orDefault(result.GIF, result.MP4)
				}
			}
		}
		if err := writeStory(sc); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		cmd.Println("wrote " + sc.Path + ", " + strconv.Itoa(len(steps)) + " steps")
		return nil
	},
}

func init() {
	ops["codegen"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[codegenRequest](payload)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"codegen": request.On}, s.setCodegen(request.On)
	}
	storyStartCmd.Flags().BoolVar(&storyCodegen, "codegen", false, "also write what a person clicks, fills, checks, selects and presses in the browser as commands with the best locator")
	storyStopCmd.Flags().StringVar(&storyFile, "file", "", "write the story to this path, a test file such as tests/home.nimon.md, instead of the store")
	storyStartCmd.Flags().BoolVar(&storyRecordVideo, "video", false, "record the session as the story is made, an mp4 by story stop")
	storyStartCmd.Flags().BoolVar(&storyRecordGIF, "gif", false, "record the session as the story is made, a gif too")
	storyStopCmd.Flags().BoolVar(&storyRecordGIF, "gif", false, "compose a gif too when the recording stops")
	storyCmd.AddCommand(storyStartCmd, storyStopCmd)
}
