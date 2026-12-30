// Package data finds and changes projects' notes on this computer.
package data

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Disk is this computer's, for the user whose home directory is Home.
type Disk struct {
	Home string
	// NotesFolders returns the folder that new projects' notes go to, and then those the
	// user has moved from.
	NotesFolders func() ([]string, error)
}

// HasNotes implements notes.Disk. Stat follows a link, so a linked folder counts too.
func (Disk) HasNotes(path, project string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir() && !around(info, project)
}

// secondName is where WSL shows its whole disk again.
const secondName = "/mnt/wslg/distro"

// around reports whether folder holds the project at dir, as only a link inside dir can.
// One that came with a project would open everything around it to its pages. The folders
// are compared, not their names, since one can have several.
func around(folder os.FileInfo, dir string) bool {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return true
	}
	for _, at := range []string{dir, secondName + dir} {
		for last := ""; at != last; at = filepath.Dir(at) {
			if info, err := os.Stat(at); err == nil && os.SameFile(info, folder) {
				return true
			}
			last = at
		}
	}
	return false
}

// IsRepository implements notes.Disk.
func (Disk) IsRepository(project string) bool {
	_, err := os.Lstat(filepath.Join(project, ".git"))
	return err == nil
}

// Parent implements notes.Disk.
func (Disk) Parent(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return filepath.Dir(path)
}

// Homes implements notes.Disk.
func (d Disk) Homes(name string) ([]notes.Home, error) {
	folders, err := d.NotesFolders()
	var homes []notes.Home
	for _, folder := range folders {
		home := filepath.Join(folder, name)
		if code, ok := d.card(filepath.Join(home, shared.NotesCard)); ok {
			homes = append(homes, notes.Home{Dir: home, Code: code})
		}
	}
	return homes, err
}

var codeField = regexp.MustCompile(`(?m)^code:[ \t]*(.+?)[ \t\r]*$`)

// card returns the folder of code that the card at path names, or "", and whether there is
// a card.
func (d Disk) card(path string) (code string, ok bool) {
	// Reading anything but a file, such as a pipe, could take forever.
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	if field := codeField.FindSubmatch(text); field != nil {
		code = value(string(field[1]))
		if rest, inHome := strings.CutPrefix(code, "~/"); inHome {
			code = filepath.Join(d.Home, filepath.FromSlash(rest))
		}
	}
	return code, true
}

var (
	singleQuoted = regexp.MustCompile(`^'((?:[^']|'')*)'`)
	comment      = regexp.MustCompile(`(^|[ \t]+)#.*$`)
)

// value returns what a field of a card says, which a person may have written in any of
// YAML's ways on one line: in quotes of either kind, or with a comment after it.
func value(field string) string {
	if quoted, err := strconv.QuotedPrefix(field); err == nil && quoted[0] == '"' {
		if text, err := strconv.Unquote(quoted); err == nil {
			return text
		}
	}
	if quoted := singleQuoted.FindStringSubmatch(field); quoted != nil {
		return strings.ReplaceAll(quoted[1], "''", "'")
	}
	return comment.ReplaceAllString(field, "")
}

// Another implements notes.Disk.
func (Disk) Another(path, project string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	own, err := os.Stat(project)
	return err != nil || !os.SameFile(info, own)
}

// special matches what Claude replaces with a dash when it names a project's
// directory after the project's path.
var special = regexp.MustCompile(`[^a-zA-Z0-9]`)

// ClaudeMemory implements notes.Disk.
func (d Disk) ClaudeMemory(project string) string {
	return filepath.Join(d.Home, ".claude", "projects", special.ReplaceAllString(project, "-"), "memory")
}
