package nimonstrate

import (
	"os"
	"path/filepath"
	"strings"
)

func browserExecutable() (string, error) {
	path := Setting("NIMONSTRATE_BROWSER")
	if path == "" {
		return "", refused("NIMONSTRATE_BROWSER is empty, set it to a .app or an executable")
	}
	if strings.HasSuffix(path, ".app") {
		name := strings.TrimSuffix(filepath.Base(path), ".app")
		path = filepath.Join(path, "Contents", "MacOS", name)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", refused("no browser at " + path + ", set NIMONSTRATE_BROWSER to a .app or an executable")
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", refused(path + " is not an executable")
	}
	return path, nil
}
