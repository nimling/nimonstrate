package nimonstrate

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nimling/nimbody/cli"
)

const cellCeiling = 64

func init() {
	cli.LeadingColumns = []string{"setting", "value", "source", "check", "state", "detail", "fix", "name"}
}

func printValue(out io.Writer, value any) error {
	return cli.PrintValue(out, value, cli.FormatFor(out, jsonFlag))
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
