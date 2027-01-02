//go:build !windows

package machine

import (
	"os/exec"
	"time"
)

// touchLink sets when a link itself last changed, which os.Chtimes does for what it leads to.
func touchLink(path string, when time.Time) error {
	return exec.Command("touch", "-h", "-d", when.Format(time.RFC3339), path).Run()
}
