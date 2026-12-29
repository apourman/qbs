// Package domain holds what the window shows and what may be asked for it.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// Place is where the qbs to show runs: a WSL distribution, the path of qbs in it,
// and the folder of projects.
type Place struct{ Distribution, Program, Folder string }

// distribution is what WSL allows as a name, less a leading dash, which is an option.
var distribution = regexp.MustCompile(`^[\pL\pN._][\pL\pN._-]*$`)

// Refusal says why place cannot be shown; "" when it can.
func (p Place) Refusal() string {
	switch {
	case !distribution.MatchString(p.Distribution):
		return "The window needs the name of a WSL distribution, the path of qbs in it, and a folder."
	case !strings.HasPrefix(p.Program, "/"):
		return "The path of qbs has to start with a slash."
	case !strings.HasPrefix(p.Folder, "/"):
		return "The path of the folder has to start with a slash."
	case strings.ContainsAny(p.Program+p.Folder, "\x00\r\n"):
		return "The window cannot open a path with a line break in it."
	}
	return ""
}

// ID is the same for every start that shows the same folder, so that they share one
// window. An update that moves qbs does not change it.
func (p Place) ID() string {
	sum := sha256.Sum256([]byte(p.Distribution + "\x00" + p.Folder))
	return "qbs-window-" + hex.EncodeToString(sum[:8])
}
