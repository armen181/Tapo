package gui

import "strings"

// picturesDir is where snapshots go: the system Pictures folder (XDG on
// Linux) plus Tapo.
func picturesDir(goos, home string, readFile func(string) ([]byte, error), getenv func(string) string) string {
	sep := "/"
	if goos == "windows" {
		sep = `\`
	}
	pics := strings.TrimRight(home, sep) + sep + "Pictures"
	if goos == "linux" {
		if p := xdgPictures(home, readFile, getenv); p != "" {
			pics = p
		}
	}
	return pics + sep + "Tapo"
}

// xdgPictures reads XDG_PICTURES_DIR from user-dirs.dirs ("" if unset).
func xdgPictures(home string, readFile func(string) ([]byte, error), getenv func(string) string) string {
	cfg := getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = strings.TrimRight(home, "/") + "/.config"
	}
	raw, err := readFile(cfg + "/user-dirs.dirs")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		v, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_PICTURES_DIR=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		v = strings.Replace(strings.Replace(v, "${HOME}", home, 1), "$HOME", home, 1)
		v = strings.TrimRight(v, "/")
		if !strings.HasPrefix(v, "/") || v == strings.TrimRight(home, "/") {
			return "" // relative or "disabled" (set to $HOME)
		}
		return v
	}
	return ""
}
