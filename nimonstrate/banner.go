package nimonstrate

import (
	"fmt"
	"io"
	"sync/atomic"
)

var bannerArt = []string{
	"    _   ___                            __             __",
	"   / | / (_)___ ___  ____  ____  _____/ /__________ _/ /____",
	"  /  |/ / / __ `__ \\/ __ \\/ __ \\/ ___/ __/ ___/ __ `/ __/ _ \\",
	" / /|  / / / / / / / /_/ / / / (__  ) /_/ /  / /_/ / /_/  __/",
	"/_/ |_/_/_/ /_/ /_/\\____/_/ /_/____/\\__/_/   \\__,_/\\__/\\___/",
}

var bannerSuppressed atomic.Bool

func artWidth() int {
	width := 0
	for _, line := range bannerArt {
		if len(line) > width {
			width = len(line)
		}
	}
	return width
}

func tagline() string {
	return style.Dim("  visual pr test and demo tool ") + style.Bold(Version()) + "\n\n"
}

func printBanner(out io.Writer) {
	if bannerSuppressed.Load() {
		return
	}

	width, readable := terminalWidth()
	if readable && width < artWidth() {
		fmt.Fprintln(out, "nimon "+Version())
		return
	}

	for _, line := range bannerArt {
		fmt.Fprintln(out, logo(line))
	}
	fmt.Fprint(out, tagline())
}
