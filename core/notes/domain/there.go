package domain

import (
	"slices"
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Part is a folder of the notes that a project to bring in has, and where it goes.
type Part struct {
	// Folder is where it really is there.
	Folder string
	// Kind is the folder of notes here, or "" for what else is in the project's folder in the
	// notes folder.
	Kind string
	// Skip are the paths in Folder that are not of this part.
	Skip []string
	// Pointed says that the project's own files lead to Folder, which is outside the project,
	// so it comes along only when the user says so.
	Pointed bool
}

// Holding is what is in a part.
type Holding struct {
	Files int
	Bytes int64
	// Unfit are names that this computer cannot have, and LeadOut links that lead out of the
	// part, which stay behind.
	Unfit, LeadOut []string
	// Closed are folders that the user may not read.
	Closed []string
}

// There is the system that a project to bring in is on. It is only read. The paths that it takes
// and returns are its own.
type There interface {
	Disk
	// Real returns the folder that path is really, or "".
	Real(path string) string
	// Memories returns where Claude keeps what it remembers about project there.
	Memories(project string) Kept
	// Card returns the text of the card in the folder home there, or "".
	Card(home string) string
	// Holds looks at what is in part.
	Holds(part Part) (Holding, error)
	// Worked returns when an agent last worked in project there.
	Worked(project string) time.Time
	// Name returns what the folder at path is called.
	Name(path string) string
}

// BroughtNotes puts notes that are brought in into the notes folder of this computer, where they
// appear only once all are there.
type BroughtNotes interface {
	// Home returns the folder that the notes of a project called name go to, and whether they
	// are there already, for the project whose code is in the folder project.
	Home(name, project string) (home string, there bool, err error)
	// Begin makes an empty folder for what goes to home, and returns where.
	Begin(home string) (building string, err error)
	// Copy copies part of place to building, with links between the notes changed as links says.
	// It returns how many files are there, and the links on the disk that were not made here.
	Copy(place shared.Place, part Part, building string, links Links, report func(done int)) (files int, left []string, err error)
	// Settle makes the folders that every project has, writes card there so that it names the
	// project's code, and gives building the place home.
	Settle(building, home, project, card string) error
	// Unpoint takes out of project's settings for Claude the folder of memories that they name,
	// since they came from another place.
	Unpoint(project string) error
}

// Parts returns what to copy of the notes that were found of the project whose code is in the
// folder project. home is its folder in the notes folder there, or "", and owned are the folders
// there that are surely this project's. kept is where Claude keeps its memories, and real follows
// links.
func Parts(found shared.Notes, project, home string, owned []string, kept Kept, real func(string) string) []Part {
	// What is in the project, or in its own folder in the notes folder, is its own.
	mine := func(path, folder string) bool {
		return Within(folder, project) || slices.ContainsFunc(owned, func(own string) bool {
			return Within(path, own) || Within(folder, real(own))
		})
	}
	var parts []Part
	for _, kind := range slices.Concat(shared.NoteFolders, []string{shared.Memory}) {
		folder := found.Folders[kind]
		// One folder for the memories of all projects is not this project's.
		if !folder.There || kind == shared.Memory && kept.ForAll && folder.Path == kept.Dir {
			continue
		}
		at := real(folder.Path)
		// The folder that Claude names by itself is not one that the project's files chose.
		chosen := kind != shared.Memory || kept.Named
		parts = append(parts, Part{Folder: at, Kind: kind, Pointed: chosen && !mine(folder.Path, at)})
	}
	if home != "" {
		skip := append(slices.Clone(shared.NoteFolders), shared.Memory, shared.NotesCard)
		parts = append(parts, Part{Folder: real(home), Skip: skip, Pointed: !slices.Contains(owned, home)})
	}
	return parts
}

// Owned returns the folders in homes that are surely the project's: those whose card names its
// code, as same reports, and apart, where its notes are when not beside the code, or "".
func Owned(homes []Home, apart string, same func(code string) bool) []string {
	var owned []string
	for _, home := range homes {
		// A link of the project's can lead to the folder of another one.
		if home.Dir == apart || same(home.Code) {
			owned = append(owned, home.Dir)
		}
	}
	return owned
}

// Stays reports whether p is not copied, since the user did not say yes to it in take.
func (p Part) Stays(take []string) bool { return p.Pointed && !slices.Contains(take, p.Folder) }

// Within reports whether path is the folder dir or in it. Both are written as one system writes
// them.
func Within(path, dir string) bool {
	slashed := func(p string) string { return strings.TrimSuffix(strings.ReplaceAll(p, `\`, "/"), "/") + "/" }
	return path != "" && dir != "" && strings.HasPrefix(slashed(path), slashed(dir))
}

// Besides returns the folders of found that are beside the code, by what they are called there, so
// that links between the notes can be changed.
func Besides(found shared.Notes) Folders {
	beside := Folders{}
	if found.Apart {
		return beside
	}
	for _, kind := range shared.NoteFolders {
		if folder := found.Folders[kind]; folder.There {
			beside[kind] = folder.Path[strings.LastIndexAny(folder.Path, `/\`)+1:]
		}
	}
	return beside
}
