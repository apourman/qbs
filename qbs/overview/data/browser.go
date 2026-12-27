package data

import "os/exec"

// Browse opens url in the user's browser, if this system has a command for it.
// explorer.exe comes before xdg-open so that WSL uses the Windows browser.
func Browse(url string) {
	for _, name := range []string{"wslview", "explorer.exe", "xdg-open", "open"} {
		if path, err := exec.LookPath(name); err == nil {
			_ = exec.Command(path, url).Start()
			return
		}
	}
}
