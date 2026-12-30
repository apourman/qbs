// Package data finds and changes projects' notes on this computer.
package data

import (
	"os"
	"path/filepath"
	"regexp"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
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
		if card, ok := shared.ReadCard(filepath.Join(home, names.NotesCard), d.Home); ok {
			homes = append(homes, notes.Home{Dir: home, Code: card.Code, NotesHere: card.NotesHere})
		}
	}
	return homes, err
}

// Same implements notes.Disk.
func (Disk) Same(path, project string) bool { return shared.SameFolder(path, project) }

// Another implements notes.Disk.
func (Disk) Another(path, project string) bool { return shared.OtherFolder(path, project) }

// special matches what Claude replaces with a dash when it names a project's
// directory after the project's path.
var special = regexp.MustCompile(`[^a-zA-Z0-9]`)

// ClaudeMemory implements notes.Disk.
func (d Disk) ClaudeMemory(project string) string {
	return filepath.Join(d.Home, ".claude", "projects", special.ReplaceAllString(project, "-"), "memory")
}
