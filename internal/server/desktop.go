package server

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

func showInFileManager(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("/usr/bin/open", "-R", path).Run()
	case "windows":
		// Explorer exits with 1 even when it worked.
		return exec.Command("explorer.exe", "/select,", path).Start()
	}
	return exec.Command("xdg-open", filepath.Dir(path)).Start()
}

// OpenBrowser shows url in the default browser.
func OpenBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("/usr/bin/open", url).Run()
	case "windows":
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
