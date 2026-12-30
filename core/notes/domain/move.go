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

	shared "github.com/apourman/qbs/core/shared/domain"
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
	// Link says that it is a link to something in the same folder of notes, and no file of its
	// own.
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
	// Leads says where those of the others that were links led and, for "", where Home did.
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
	// version of their own, so that neither is lost. Done says that it is there already.
	To   string
	Done bool
	// Over is the sum of the file there that it takes the place of, or "".
	Over string
}

// Bring says which files of from to copy to the place that holds to, so that no version that
// somebody wrote is only in from. was is what qbs remembers.
//
// whole says that from is the place in use: then it takes the place of what is as qbs knows it in
// to, and dates must be the same too. When to is in use, nothing there is replaced, and a file
// that is as it was in from and gone in to was deleted. In all other cases in which the two differ,
// both are kept. A link never takes the place of a file, nor a file that of a link. agree are the
// files that are the same in both and not remembered so.
func Bring(from, to map[string]File, was map[string]Copied, back, whole bool) (steps []Step, agree []Copied) {
	for _, at := range slices.Sorted(maps.Keys(from)) {
		file := from[at]
		other, there := to[at]
		c := was[at]
		here, away := c.Old, c.New
		if back {
			here, away = c.New, c.Old
		}
		known := here != ""
		kept := c.Aside == Towards(back)
		// Of two versions, one that was put beside the other on the way back is new on this one.
		unchanged := known && here == file.Sum && (c.Aside == "" || kept)
		comes := c.Coming != "" && c.Back == back && other.Sum == c.Coming
		step := Step{Path: at, File: file, To: at, Over: other.Sum}
		switch {
		case !there:
			// Without away, it was only ever here.
			if !unchanged || whole && away != "" {
				steps = append(steps, step)
			}
		case other.Sum == file.After:
			if whole && !back && !file.Link && !near(file.Changed, other.Changed) {
				steps = append(steps, step)
			} else if !known || here != file.Sum || away != other.Sum || c.Coming != "" || c.Aside != "" {
				agree = append(agree, NewCopied(at, file, other, back))
			}
		// Links may be spelled in another way after a way back that nobody needs.
		case unchanged && other.Sum == away && c.Aside == "":
		case unchanged && kept, unchanged && !whole && (file.Link || !other.Link):
		case file.Link == other.Link && (other.Sum == file.Sum ||
			whole && !kept && (known && other.Sum == away || comes) ||
			known && other.Size == 0): // what a power cut can leave of a copy
			steps = append(steps, step)
		default:
			step.To, step.Done = aside(at, file, back, from, to)
			step.Over = ""
			steps = append(steps, step)
		}
	}
	return steps, agree
}

// MissingNotes returns the notes in old that are as they were moved and not in now, what is in the
// notes folder, so that somebody deleted or renamed them there.
func MissingNotes(old, now map[string]File, was map[string]Copied) []string {
	var missing []string
	for at, file := range old {
		if _, there := now[at]; !there && was[at].Old != "" && file.Sum == was[at].Old {
			missing = append(missing, at)
		}
	}
	slices.Sort(missing)
	return missing
}

// NewCopied remembers that the file at path is file in one place and other in the other. The
// first is the place that a file on its way comes from.
func NewCopied(path string, file, other File, back bool) Copied {
	if back {
		return Copied{Path: path, Old: other.Sum, New: file.Sum, Size: other.Size, Changed: other.Changed}
	}
	return Copied{Path: path, Old: file.Sum, New: other.Sum, Size: file.Size, Changed: file.Changed}
}

// aside returns a name beside at for file, a second version of what is there, that is free in
// both places. Or it returns the one that has file already, and true.
func aside(at string, file File, back bool, from, to map[string]File) (name string, done bool) {
	origin := "from the old folder"
	if back {
		origin = "from the notes folder"
	}
	stem := strings.TrimSuffix(at, path.Ext(at))
	name = fmt.Sprintf("%s (%s)%s", stem, origin, path.Ext(at))
	for n := 2; ; n++ {
		_, here := from[name]
		other, there := to[name]
		if there && !here && other.Sum == file.After {
			return name, true
		}
		if !here && !there {
			return name, false
		}
		name = fmt.Sprintf("%s (%s %d)%s", stem, origin, n, path.Ext(at))
	}
}

// Refused says why nothing was switched or deleted, for the user to do something about.
type Refused string

func (r Refused) Error() string { return string(r) }

// Restless refuses for notes that changed whenever they were copied.
func Restless(paths ...string) Refused {
	return Refused(fmt.Sprintf("These notes changed each time they were copied: %s. Nothing was switched or deleted. Try again once nothing writes in them.", Some(paths)))
}

// LeadsOut refuses for a link among the notes that a copy of it could not stand in for.
func LeadsOut(path string) Refused {
	return Refused(fmt.Sprintf("%s is a link that leads out of its folder of notes. Nothing was changed. Put the file or folder itself there, or remove the link.", path))
}

// Late is r as it is true once something was copied, when it is not so any more that nothing
// was changed.
func (r Refused) Late() Refused {
	return Refused(strings.Replace(string(r), "Nothing was changed.", "Nothing was switched or deleted.", 1))
}

// LooseNamed refuses a move of the project whose code is in the folder project when that
// folder is called as the loose place is, which is no project's, or returns "".
func LooseNamed(project string) string {
	name := filepath.Base(project)
	if !strings.EqualFold(name, shared.LooseFolder) {
		return ""
	}
	return fmt.Sprintf("This project's folder is called %q, as the folder for notes of no project is, so its notes cannot go there. Rename the project's folder first. Nothing was changed.", name)
}

// Hidden refuses a move into home when the loose notes there would not be listed any more with
// a project's notes beside them, or returns "".
func Hidden(home string, loose []string) string {
	if len(loose) == 0 {
		return ""
	}
	return fmt.Sprintf("%s has notes of no project: %s. With this project's notes beside them, qbs would list them no more. Move them to another folder, such as %q, first. Nothing was changed.", home, Some(loose), shared.LooseFolder)
}

// Telling returns the names in files that tell one project's notes from another's. Every
// project has lists of the same names.
func Telling(files map[string]File) []string {
	return slices.DeleteFunc(slices.Collect(maps.Keys(files)), func(name string) bool { return slices.Contains(shared.NoteLists, name) })
}

// LeftBehind refuses when a folder of the notes folders has notes that project left there under
// another name, so that what was written there since would be left behind by a move to home,
// or returns "". last is what the versions say of this project, and moved are the folders whose
// cards say that a project's notes are there. Such a folder's card names this code, or code
// that is gone, and then it has notes called as those here are, which holds reports, or the
// versions say that they were there.
func LeftBehind(disk Disk, project, home string, last, moved []Home, holds func(dir string) (bool, error)) (string, error) {
	for i, at := range slices.Concat(last, moved) {
		if !at.NotesHere || at.Code == "" || disk.Same(at.Dir, home) || disk.Another(at.Code, project) {
			continue
		}
		if disk.Same(at.Code, project) {
			return fmt.Sprintf("The %s in %s says that this project's notes are there. Rename that folder to %s, so that qbs finds them. Nothing was changed.", shared.NotesCard, at.Dir, home), nil
		}
		if i >= len(last) {
			held, err := holds(at.Dir)
			if err != nil {
				return "", err
			}
			if !held {
				continue
			}
		}
		return fmt.Sprintf("%s has notes of a project whose code was in %s, which is gone. If that was this project under an old name, rename that folder to %s and put code: %q in its %s, so that what was written there is not left behind. If it is another project, take the code: line out of its %s, and put it back once these notes have moved. Nothing was changed.",
			at.Dir, at.Code, home, project, shared.NotesCard, shared.NotesCard), nil
	}
	return "", nil
}

// Respell gives what m has the spelling that from has, where one says that a disk takes path,
// as m spells it, and as, as from does, for one file. Windows does so with two that differ only
// in capitals, and so does a Windows disk in WSL.
func Respell[T any](from map[string]File, m map[string]T, one func(path, as string) bool) {
	spelled := map[string]string{}
	for path := range from {
		if _, there := m[path]; !there {
			spelled[strings.ToLower(path)] = path
		}
	}
	for path, of := range m {
		as, ok := spelled[strings.ToLower(path)]
		if _, its := from[path]; !ok || its || path == as || !one(path, as) {
			continue
		}
		m[as] = of
		delete(m, path)
	}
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
	// List lists the notes in way.From. Without sums it takes a quick look. It fails with
	// Refused for a link that leads out of its folder.
	List(way Way, sums bool) (Listing, error)
	// Room fails with Refused when the folders in have a link or a file where copies of files
	// or folders need a folder, or a folder where one of files needs to be.
	Room(in Folders, files, folders []string) error
	// Holds reports whether anything is in the folders in at one of paths.
	Holds(in Folders, paths []string) bool
	// OneFile reports whether the folders in have one file that answers to path and to
	// other, two spellings of a path.
	OneFile(in Folders, path, other string) bool
	// LooseIn returns the loose notes in the folder home of the notes folder, by their paths
	// below it. With a project's notes in there too, they would not be listed any more.
	LooseIn(home string) ([]string, error)
	// Moved returns the folders of the notes folders whose cards say that a project's notes
	// are there.
	Moved() ([]Home, error)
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
