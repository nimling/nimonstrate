package nimonstrate

import (
	"os"

	"github.com/nimling/nimbody/v2/cli"
	"golang.org/x/term"
)

const (
	ansiReset = "\033[0m"
	ansiLogo  = "\033[38;2;153;112;255m"
)

var (
	styled = cli.Colour(os.Stdout)
	style  = cli.StyleFor(os.Stdout)
)

func terminalWidth() (int, bool) {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		return 0, false
	}
	return width, true
}

func logo(text string) string {
	if !styled || text == "" {
		return text
	}
	return ansiLogo + text + ansiReset
}
