package main

import (
	"os/exec"
	"path"
	"runtime"
)

// openFolderCmd is the command that shows a file in the system file
// manager: Finder selects it, Explorer selects it, and on Linux and the
// BSDs the folder opens (xdg-open can't select a file).
func openFolderCmd(goos, file string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{"-R", file}
	case "windows":
		return "explorer", []string{"/select,", file}
	default:
		return "xdg-open", []string{path.Dir(file)}
	}
}

// openFolder starts the file manager and doesn't wait for it (Explorer
// exits with 1 even when it worked).
func openFolder(file string) error {
	name, args := openFolderCmd(runtime.GOOS, file)
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reap it
	return nil
}
