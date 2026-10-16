package nimonstrate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

const cellCeiling = 64

var leadingColumns = []string{"setting", "value", "source", "check", "state", "detail", "fix", "name"}

func printJSON(out io.Writer, payload []byte) error {
	if len(payload) == 0 {
		return nil
	}

	var pretty bytes.Buffer
	if err := json.Indent(&pretty, payload, "", "  "); err != nil {
		_, writeErr := out.Write(append(payload, '\n'))
		return writeErr
	}
	pretty.WriteByte('\n')

	_, err := out.Write(pretty.Bytes())
	return err
}

func printValue(out io.Writer, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if jsonFlag {
		return printJSON(out, payload)
	}
	return printTable(out, payload)
}

func printTable(out io.Writer, payload []byte) error {
	var decoded any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return printJSON(out, payload)
	}

	switch shaped := decoded.(type) {
	case []any:
		return printRows(out, shaped)
	case map[string]any:
		return printFields(out, shaped)
	case nil:
		return nil
	default:
		fmt.Fprintln(out, cellText(shaped))
		return nil
	}
}

func printRows(out io.Writer, rows []any) error {
	if len(rows) == 0 {
		fmt.Fprintln(out, dim("no rows"))
		return nil
	}

	objects := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		object, ok := row.(map[string]any)
		if !ok {
			fmt.Fprintln(out, cellText(row))
			continue
		}
		objects = append(objects, object)
	}
	if len(objects) == 0 {
		return nil
	}

	columns := tableColumns(objects)
	widths := make([]int, len(columns))
	for index, column := range columns {
		widths[index] = len(column)
	}

	cells := make([][]string, len(objects))
	for rowIndex, object := range objects {
		cells[rowIndex] = make([]string, len(columns))
		for index, column := range columns {
			text := cellText(object[column])
			cells[rowIndex][index] = text
			if len([]rune(text)) > widths[index] {
				widths[index] = len([]rune(text))
			}
		}
	}

	header := make([]string, len(columns))
	for index, column := range columns {
		header[index] = pad(strings.ToUpper(column), widths[index])
	}
	fmt.Fprintln(out, bold(strings.TrimRight(strings.Join(header, "  "), " ")))

	for _, row := range cells {
		padded := make([]string, len(row))
		for index, text := range row {
			padded[index] = pad(text, widths[index])
		}
		fmt.Fprintln(out, strings.TrimRight(strings.Join(padded, "  "), " "))
	}

	fmt.Fprintln(out, dim(strconv.Itoa(len(objects))+" rows"))
	return nil
}

func printFields(out io.Writer, object map[string]any) error {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	width := 0
	for _, key := range keys {
		if len(key) > width {
			width = len(key)
		}
	}

	for _, key := range keys {
		fmt.Fprintln(out, dim(pad(key, width))+"  "+fieldText(object[key]))
	}
	return nil
}

func tableColumns(objects []map[string]any) []string {
	var columns []string
	seen := map[string]bool{}
	for _, preferred := range leadingColumns {
		for _, object := range objects {
			if _, found := object[preferred]; found && !seen[preferred] {
				seen[preferred] = true
				columns = append(columns, preferred)
			}
		}
	}
	for _, object := range objects {
		keys := make([]string, 0, len(object))
		for key := range object {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if seen[key] {
				continue
			}
			seen[key] = true
			columns = append(columns, key)
		}
	}
	return columns
}

func cellText(value any) string {
	switch shaped := value.(type) {
	case nil:
		return ""
	case string:
		return clip(shaped)
	case bool:
		return strconv.FormatBool(shaped)
	case float64:
		if shaped == float64(int64(shaped)) {
			return strconv.FormatInt(int64(shaped), 10)
		}
		return strconv.FormatFloat(shaped, 'f', -1, 64)
	default:
		encoded, err := json.Marshal(shaped)
		if err != nil {
			return ""
		}
		return clip(string(encoded))
	}
}

func fieldText(value any) string {
	if text, ok := value.(string); ok {
		return strings.ReplaceAll(text, "\n", " ")
	}
	return cellText(value)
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
	fmt.Fprintln(traceOut, dim("nimonstrate  ")+fmt.Sprintf(format, args...))
}

func jsonInto(text string, value any) error {
	return json.Unmarshal([]byte(text), value)
}
