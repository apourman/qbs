// Package domain holds what the window shows and what may be asked for it.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// Place is where the qbs to show runs: beside the window in Windows, or in a WSL distribution.
// It has the path of qbs there, and the folder of projects.
type Place struct {
	Beside       bool
	Distribution string // "" beside the window
	Program      string
	Folder       string
}

// distribution is what WSL allows as a name, less a leading dash, which is an option.
var distribution = regexp.MustCompile(`^[\pL\pN._][\pL\pN._-]*$`)

// whole is how a path in Windows starts that is the same in every folder: with a drive, or
// with the two backslashes of a network folder.
var whole = regexp.MustCompile(`^([A-Za-z]:[\\/]|\\\\)`)

// Refusal says why place cannot be shown; "" when it can.
func (p Place) Refusal() string {
	switch {
	case p.Beside && !whole.MatchString(p.Folder):
		return `The path of the folder has to start with a drive, such as C:\code.`
	case p.Beside:
		// Windows itself has no path with a line break.
	case !distribution.MatchString(p.Distribution):
		return "The window needs a folder of projects. For a qbs in WSL it needs the name of a WSL distribution, the path of qbs in it, and a folder."
	case !strings.HasPrefix(p.Program, "/"):
		return "The path of qbs has to start with a slash."
	case !strings.HasPrefix(p.Folder, "/"):
		return "The path of the folder has to start with a slash."
	case strings.ContainsAny(p.Program+p.Folder, "\x00\r\n"):
		return "The window cannot open a path with a line break in it."
	}
	return ""
}

// Qbs is what the window calls the qbs it waits for.
func (p Place) Qbs() string {
	if p.Beside {
		return "qbs"
	}
	return "qbs in " + p.Distribution
}

// ID is the same for every start that shows the same folder, so that they share one
// window. An update that moves qbs does not change it.
func (p Place) ID() string {
	folder := p.Folder
	if p.Beside { // Windows takes these for one folder
		folder = strings.ToLower(strings.TrimRight(strings.ReplaceAll(folder, "/", `\`), `\`))
	}
	sum := sha256.Sum256([]byte(p.Distribution + "\x00" + folder))
	return "qbs-window-" + hex.EncodeToString(sum[:8])
}
