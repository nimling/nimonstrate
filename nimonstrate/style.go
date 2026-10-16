package nimonstrate

import (
	"os"
	"strings"

	"golang.org/x/term"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiAccent = "\033[36m"
	ansiGood   = "\033[32m"
	ansiWarn   = "\033[33m"
	ansiFail   = "\033[31m"
	ansiLogo   = "\033[38;2;153;112;255m"
)

var styled = colorAllowed()

func colorAllowed() bool {
	if noColorFlag || os.Getenv("NO_COLOR") != "" {
		return false
	}
	if strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func terminalWidth() (int, bool) {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		return 0, false
	}
	return width, true
}

func paint(code string, text string) string {
	if !styled || text == "" {
		return text
	}
	return code + text + ansiReset
}

func bold(text string) string   { return paint(ansiBold, text) }
func dim(text string) string    { return paint(ansiDim, text) }
func accent(text string) string { return paint(ansiAccent, text) }
func good(text string) string   { return paint(ansiGood, text) }
func warn(text string) string   { return paint(ansiWarn, text) }
func fail(text string) string   { return paint(ansiFail, text) }
func logo(text string) string   { return paint(ansiLogo, text) }
