package domain

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ErrMoving says that a file is not what it was when qbs last looked, so it was not copied.
var ErrMoving = errors.New("the file changed while it was copied")

// Folders maps kinds of notes to their folders, there or not.
type Folders map[string]string

// Way is one way to take notes: from beside the code to the notes folder, or back.
type Way struct {
	From, To Folders
	// Links says how links between the notes change on the way.
	Links Links
}

// File is one file of notes. Its path is as people see it: specs/auth/spec.md.
type File struct {
	Size    int64
	Changed time.Time
	// Sum tells its content from another's, and After is the sum it has once its links
	// are changed for the other place. Both are "" when only a quick look was taken.
	Sum, After string
	// Link says that it is a link, and no file of its own.
	Link bool
}

// Listing is what a place holds.
type Listing struct {
	Files map[string]File
	// Folders are the paths of the folders in it, the outer ones first.
	Folders []string
}

// Copied is what qbs remembers of one file it moved: what it was in either place when both
// had the same.
type Copied struct {
	Path string
	// Old and New are the sums beside the code and in the notes folder. Old is "" for a
	// file that was in the notes folder before.
	Old, New string
	// Size and Changed are those of the one beside the code.
	Size    int64
	Changed time.Time
	// Coming is the sum of what is about to be put in the notes folder or, with Back, beside
	// the code. A cut-off may come before or after that.
	Coming string `json:",omitempty"`
	Back   bool   `json:",omitempty"`
	// Before says that the notes folder had this file before the move, so it is not qbs's to
	// take away.
	Before bool `json:",omitempty"`
	// Aside says that Old and New are two versions, of which the one that a file comes from
	// was put beside the other: in the notes folder, or beside the code.
	Aside Place `json:",omitempty"`
	// Going says that the one beside the code was about to be deleted, so that another one
	// there may be a new note of the same name.
	Going bool `json:",omitempty"`
}

// Place is one of the two places of notes.
type Place string

const (
	// AtCode is beside the code.
	AtCode Place = "code"
	// AtHome is the notes folder.
	AtHome Place = "home"
)

// Towards returns the place that notes go to, on the way back or not.
func Towards(back bool) Place {
	if back {
		return AtCode
	}
	return AtHome
}

// Move is what qbs remembers of a project's move until the old folder goes. It is there
// before the first file is copied, so a move that is cut off can be started again.
type Move struct {
	// Home is the project's folder in the notes folder.
	Home string
	// Beside are the folders beside the code. Those in Linked were links to Home already,
	// so nothing in them was copied.
	Beside Folders
	Linked []string
	// Leads says where those of the others that were links led.
	Leads map[string]string
	Files map[string]Copied `json:"-"`
}

// Way returns the way to the notes folder, or the way back, of the notes that were copied.
func (m Move) Way(code string, back bool) Way {
	beside, home := Folders{}, Folders{}
	for kind, folder := range m.Beside {
		if !slices.Contains(m.Linked, kind) {
			beside[kind], home[kind] = folder, filepath.Join(m.Home, kind)
		}
	}
	links := NewLinks(m.Beside, code)
	if back {
		return Way{home, beside, links.Back()}
	}
	return Way{beside, home, links}
}

// near reports whether two dates are the same, on disks that keep them less exactly too.
func near(a, b time.Time) bool { return a.Sub(b).Abs() <= 2*time.Second }

// Same reports whether f is what c says of the file beside the code, at a quick look.
func (f File) Same(c Copied) bool {
	return c.Old != "" && f.Size == c.Size && near(f.Changed, c.Changed)
}

// Step is one file to copy.
type Step struct {
	Path string
	File File
	// To is its path in the other place. It is another than Path when both places have a
	// version of their own, so that neither is lost.
	To string
	// Over is the sum of the file there that it takes the place of, or "".
	Over string
}

// Bring says which files of from to copy to the place that holds to, so that nothing that was
// written in from is missing there. A file that changed in to alone stays. was is what qbs
// remembers.
//
// whole says that from is the place in use, so that files missing in to are copied though
// they are as they were, and dates must be the same too. Otherwise they were deleted in to,
// and stay so. agree are the files that are the same in both and not remembered so.
func Bring(from, to map[string]File, was map[string]Copied, back, whole bool) (steps []Step, agree []Copied) {
	for _, at := range slices.Sorted(maps.Keys(from)) {
		file := from[at]
		other, there := to[at]
		c, known := was[at]
		here, away := c.Old, c.New
		if back {
			here, away = c.New, c.Old
		}
		// What is beside one version is not beside the other.
		known = known && here != "" && (c.Aside == "" || c.Aside == Towards(back))
		old := file
		if back {
			old = other
		}
		known = known && !(c.Going && old.Sum != "" && old.Sum != c.Old)
		comes := c.Coming != "" && c.Back == back && other.Sum == c.Coming
		step := Step{Path: at, File: file, To: at, Over: other.Sum}
		switch {
		case there && other.Sum == file.After:
			if whole && !back && !file.Link && !near(file.Changed, other.Changed) {
				steps = append(steps, step)
			} else if !known || here != file.Sum || away != other.Sum || c.Coming != "" || c.Aside != "" {
				agree = append(agree, NewCopied(at, file, other, back))
			}
		case known && here == file.Sum && !there:
			// Without away, it was only ever here.
			if whole && away != "" {
				steps = append(steps, step)
			}
		case known && here == file.Sum && !whole, known && here == file.Sum && back:
		case !there, known && other.Sum == away && c.Aside == "", comes, other.Sum == file.Sum,
			known && other.Size == 0: // what a power cut can leave of a copy
			steps = append(steps, step)
		default:
			step.To, step.Over = aside(at, back, from, to), ""
			steps = append(steps, step)
		}
	}
	return steps, agree
}

// NewCopied remembers that the file at path is file in one place and other in the other. The
// first is the place that a file on its way comes from.
func NewCopied(path string, file, other File, back bool) Copied {
	if back {
		return Copied{Path: path, Old: other.Sum, New: file.Sum, Size: other.Size, Changed: other.Changed}
	}
	return Copied{Path: path, Old: file.Sum, New: other.Sum, Size: file.Size, Changed: file.Changed}
}

// aside returns a name beside at that is free in both places, for a second version of that file.
func aside(at string, back bool, from, to map[string]File) string {
	origin := "from the old folder"
	if back {
		origin = "from the notes folder"
	}
	stem := strings.TrimSuffix(at, path.Ext(at))
	name := fmt.Sprintf("%s (%s)%s", stem, origin, path.Ext(at))
	for n := 2; ; n++ {
		_, here := from[name]
		_, there := to[name]
		if !here && !there {
			return name
		}
		name = fmt.Sprintf("%s (%s %d)%s", stem, origin, n, path.Ext(at))
	}
}

// OnlyCopy returns a kind of notes of which old, what is beside the code, has all that was
// moved and now, what is in the notes folder, has none, or "". Notes are deleted one by one, and
// all of a kind by mistake.
func OnlyCopy(old, now map[string]File, was map[string]Copied) string {
	gone := map[string]bool{}
	for at := range old {
		if kind, _, _ := strings.Cut(at, "/"); was[at].Old != "" {
			_, there := now[at]
			missing, seen := gone[kind]
			gone[kind] = !there && (missing || !seen)
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(gone)) {
		if gone[kind] {
			return kind
		}
	}
	return ""
}

// Restless says that notes changed whenever they were copied, so nothing was switched or deleted.
type Restless struct{ Paths []string }

func (r Restless) Error() string {
	return fmt.Sprintf("These notes changed each time they were copied: %s. Nothing was switched or deleted. Try again once nothing writes in them.", Some(r.Paths))
}

// Some names a few of paths, and how many more there are.
func Some(paths []string) string {
	const few = 3
	paths = slices.Sorted(slices.Values(paths))
	if len(paths) <= few {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:few], ", "), len(paths)-few)
}

// State is where a project's notes are, and what is left to do about it.
type State string

const (
	// NoNotes says that the project has none.
	NoNotes State = "none"
	// WithCode says that they are beside the code, so they can be moved.
	WithCode State = "beside"
	// OldKept says that they are in the notes folder and what was moved is still beside the
	// code, so there is a way back.
	OldKept State = "moved"
	// InNotes says that they are in the notes folder, and nothing is left to do.
	InNotes State = "settled"
)

// busy is how long after its last sign of life a session still counts as working.
const busy = 10 * time.Minute

// Working reports whether a session may still work in a project that was last written in at
// last.
func Working(last, now time.Time) bool { return now.Sub(last) < busy }

// Moves copies notes, and remembers what it copied. Its paths are as in File.
type Moves interface {
	// Places returns the folder called name in each notes folder, there or not, that of
	// new projects first.
	Places(name string) ([]string, error)
	// Linked reports whether there is a link at path, wherever it leads.
	Linked(path string) bool
	// Leads returns where the link at path leads, or "" when there is none.
	Leads(path string) string
	// Hold waits until nothing else moves the notes of project, and then keeps others waiting
	// until release is called.
	Hold(project string) (release func())
	// Within reports whether path is really in the folder dir, or is that folder. It need not
	// be there yet.
	Within(path, dir string) bool
	// Remember returns what is remembered about the project whose code is in the folder
	// project, and whether there is anything.
	Remember(project string) (Move, bool, error)
	// Begin remembers move, and no file yet.
	Begin(project string, move Move) error
	// Keep adds what copied says, in the place of what was remembered of the same files.
	Keep(project string, copied ...Copied) error
	// Forget forgets the move of project.
	Forget(project string) error
	// List lists the notes in way.From. Without sums it takes a quick look.
	List(way Way, sums bool) (Listing, error)
	// Copy copies one file with its date, or fails with ErrMoving and copies nothing when
	// either place is not as step says.
	Copy(way Way, step Step) error
	// Flush waits until the files at paths below in are on the disk, so that a power cut
	// cannot take them.
	Flush(in Folders, paths []string) error
	// MakeFolders makes the folders at paths below to.
	MakeFolders(to Folders, paths []string) error
	// Remove deletes those of files that are still as they were listed, and the folders
	// that are empty then. It returns the paths of what is left in folders.
	Remove(folders Folders, files map[string]File) (left []string, err error)
	// Unlink removes the link at path, and nothing of what it leads to.
	Unlink(path string) error
	// PutHere has the card in the folder home say that the notes of the project are there,
	// or, without here, no longer say so.
	PutHere(home, project string, here bool) error
	// Tracked counts the files in folders that the project's Git keeps.
	Tracked(project string, folders Folders) int
	// Worked returns when a Claude session last worked in project.
	Worked(project string) time.Time
}
