package nimonstrate

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/spf13/cobra"
)

const autoSystem = `You drive a real browser through the nimonstrate cli to reach a goal a person set. You see the page as a screenshot with numbered marks over every clickable element, plus the list of those elements with their ref numbers, roles and names. Act one command at a time with the nimonstrate tool, read the result and the new screenshot, and continue until the goal is reached or clearly cannot be.

Commands, each an args array, the first item is the command name:
  go <route|url>
  click <target> | dblclick <target> | rightclick <target> | hover <target>
  type <target> <text> | type <text> | press <keys such as Enter, Tab, Escape, Meta+K>
  select <target> <value> | scroll --by <dy> | drag <from> <to>
  wait <target> | wait --text <text> | wait --url <part> | wait --idle
  expect <target> <visible|hidden|text:<str>|value:<str>|url:<str>>
  caption <text>      narrate the step for the recording, do it before each meaningful action
  focus <target> | zoom <target> | zoom reset
  inspect console | inspect network

A target is ref=<n> from the marks, role=<role>[name="<name>"], text="<text>", label="<label>", css=<selector>, or @x,y. Prefer ref=<n>. Never guess coordinates when a mark exists.

When the goal is reached, or cannot be reached, stop calling the tool and answer with two lines: a first line that is exactly DONE or BLOCKED, then one sentence on what you saw.`

var (
	autoMaxSteps int
	autoModel    string
	autoRecord   bool
)

var autoCmd = &cobra.Command{
	Use:     "auto <goal>",
	Short:   "Let a model drive the open session toward a goal from screenshots, NIMONSTRATE_AI_MODEL, needs ANTHROPIC_API_KEY or ant auth login",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAuto(cmd, args[0])
	},
}

func runAuto(cmd *cobra.Command, goal string) error {
	var status statusReply
	if err := call("status", nil, &status); err != nil {
		return err
	}
	if autoRecord {
		if _, err := runOwn("record", "start", "--name", "auto "+goal); err != nil {
			return err
		}
	}
	model := autoModel
	if model == "" {
		model = Setting("NIMONSTRATE_AI_MODEL")
	}
	client := anthropic.NewClient()
	tool := anthropic.ToolParam{
		Name:        "nimonstrate",
		Description: anthropic.String("Run one nimonstrate cli command against the open browser session. Returns the command output, then a fresh screenshot with numbered marks and the list of marked elements."),
		InputSchema: anthropic.ToolInputSchemaParam{
			Properties: map[string]any{
				"args": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "the command name followed by its arguments, one array item each"},
			},
			Required:    []string{"args"},
			ExtraFields: map[string]any{"additionalProperties": false},
		},
		Strict: anthropic.Bool(true),
	}

	first, err := autoView("Goal: " + goal)
	if err != nil {
		return err
	}
	messages := []anthropic.MessageParam{anthropic.NewUserMessage(first...)}
	for step := 1; step <= autoMaxSteps; step++ {
		response, err := client.Messages.New(cmd.Context(), anthropic.MessageNewParams{
			Model:        model,
			MaxTokens:    4096,
			System:       []anthropic.TextBlockParam{{Text: autoSystem, CacheControl: anthropic.NewCacheControlEphemeralParam()}},
			Tools:        []anthropic.ToolUnionParam{{OfTool: &tool}},
			OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortMedium},
			Messages:     messages,
		})
		if err != nil {
			return &codedError{code: exitFailure, message: "the model call failed", cause: err}
		}
		if response.StopReason == anthropic.StopReasonRefusal {
			return refused("the model declined: " + response.StopDetails.Explanation)
		}
		messages = append(messages, response.ToParam())

		var results []anthropic.ContentBlockParamUnion
		finished := false
		for _, block := range response.Content {
			switch variant := block.AsAny().(type) {
			case anthropic.TextBlock:
				text := strings.TrimSpace(variant.Text)
				if text != "" {
					cmd.Println(dim("model  ") + text)
				}
				if response.StopReason == anthropic.StopReasonEndTurn {
					finished = true
				}
			case anthropic.ToolUseBlock:
				var input struct {
					Args []string `json:"args"`
				}
				if err := json.Unmarshal(variant.Input, &input); err != nil || len(input.Args) == 0 {
					results = append(results, anthropic.NewToolResultBlock(variant.ID, "the input needs an args array with the command name first", true))
					continue
				}
				cmd.Println(accent("step "+strconv.Itoa(step)) + "  nimonstrate " + strings.Join(input.Args, " "))
				text, runErr := runOwn(input.Args...)
				if text != "" {
					cmd.Println(dim(indent(text)))
				}
				results = append(results, anthropic.NewToolResultBlock(variant.ID, text, runErr != nil))
			}
		}
		if finished || len(results) == 0 {
			break
		}
		view, err := autoView("The page after that command.")
		if err != nil {
			return err
		}
		messages = append(messages, anthropic.NewUserMessage(append(results, view...)...))
	}
	if autoRecord {
		text, err := runOwn("record", "stop")
		if err != nil {
			return err
		}
		cmd.Println(text)
	}
	return nil
}

func autoView(lead string) ([]anthropic.ContentBlockParamUnion, error) {
	var reply snapshotReply
	if err := call("snapshot", snapshotRequest{Marks: true}, &reply); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(reply.Path)
	if err != nil {
		return nil, err
	}
	hits, err := json.Marshal(reply.Hits)
	if err != nil {
		return nil, err
	}
	return []anthropic.ContentBlockParamUnion{
		anthropic.NewTextBlock(lead),
		anthropic.NewImageBlockBase64("image/png", base64.StdEncoding.EncodeToString(raw)),
		anthropic.NewTextBlock("Marked elements: " + string(hits)),
	}, nil
}

func indent(text string) string {
	return "  " + strings.ReplaceAll(text, "\n", "\n  ")
}

func init() {
	autoCmd.Flags().IntVar(&autoMaxSteps, "max-steps", 25, "stop after this many commands")
	autoCmd.Flags().StringVar(&autoModel, "model", "", "the model, NIMONSTRATE_AI_MODEL")
	autoCmd.Flags().BoolVar(&autoRecord, "record", false, "record the run and compose it at the end")
	rootCmd.AddCommand(autoCmd)
}
