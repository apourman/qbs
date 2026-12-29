package data

import "os/exec"

// Browser is the user's web browser.
type Browser struct{}

// Open opens url, if this system has a command for it.
// explorer.exe comes before xdg-open so that WSL uses the Windows browser.
func (Browser) Open(url string) {
	for _, name := range []string{"wslview", "explorer.exe", "xdg-open", "open"} {
		if path, err := exec.LookPath(name); err == nil {
			_ = exec.Command(path, url).Start()
			return
		}
	}
}
