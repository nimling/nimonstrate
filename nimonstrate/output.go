package nimonstrate

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/nimling/nimbody/v2/cli"
)

const cellCeiling = 64

var output = &cli.Output{}

func init() {
	cli.LeadingColumns = []string{"setting", "value", "source", "check", "state", "detail", "fix", "name"}
}

type listPage struct {
	Data       json.RawMessage `json:"data"`
	RequestID  string          `json:"request_id"`
	Count      int             `json:"count"`
	Pagination listPaging      `json:"pagination"`
}

type listPaging struct {
	Total int     `json:"total"`
	Next  *string `json:"next"`
}

func machine(out io.Writer) bool {
	return cli.FormatFor(out, output.JSON || output.Raw) == cli.FormatJSON || len(output.Fields) > 0 || output.Sort != "" || output.JQ != "" || output.Template != ""
}

func printValue(out io.Writer, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var rows []json.RawMessage
	if json.Unmarshal(raw, &rows) != nil || rows == nil {
		return output.Print(out, rootCmd.ErrOrStderr(), raw)
	}
	offset := 0
	if output.Cursor != "" {
		offset, err = strconv.Atoi(output.Cursor)
		if err != nil || offset < 0 {
			return cli.Rejected("--cursor is the row offset a truncated list printed, got "+output.Cursor, "")
		}
	}
	if offset > len(rows) {
		offset = len(rows)
	}
	end := len(rows)
	if output.Limit > 0 && offset+output.Limit < end {
		end = offset + output.Limit
	}
	shown, err := json.Marshal(rows[offset:end])
	if err != nil {
		return err
	}
	listed := listPage{Data: shown, Count: len(rows), Pagination: listPaging{Total: len(rows)}}
	if end < len(rows) {
		next := "?cursor=" + strconv.Itoa(end)
		listed.Pagination.Next = &next
	}
	body, err := json.Marshal(listed)
	if err != nil {
		return err
	}
	return output.Print(out, rootCmd.ErrOrStderr(), body)
}

func clip(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\n", " "), "\t", " ")
	runes := []rune(text)
	if len(runes) <= cellCeiling {
		return text
	}
	return string(runes[:cellCeiling-1]) + "…"
}

func pad(text string, width int) string {
	gap := width - len([]rune(text))
	if gap <= 0 {
		return text
	}
	return text + strings.Repeat(" ", gap)
}

var traceOut io.Writer = os.Stderr

func trace(format string, args ...any) {
	if !verboseFlag {
		return
	}
	fmt.Fprintln(traceOut, style.Dim("nimon  ")+fmt.Sprintf(format, args...))
}

func jsonInto(text string, value any) error {
	return json.Unmarshal([]byte(text), value)
}
