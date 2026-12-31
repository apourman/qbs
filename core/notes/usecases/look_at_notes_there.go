package usecases

import (
	"path"
	"slices"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// NotesThere are the notes of a project to bring in.
type NotesThere struct {
	// Kinds counts the files of each kind, with "" for what else is in the project's folder in the
	// notes folder there.
	Kinds map[string]int
	Files int
	Bytes int64
	// LeadOut are links among them that lead elsewhere, which stay behind.
	LeadOut []string
	// ForAll and Unseen say that Claude's memories of the project stay behind: it keeps one folder
	// for all projects there, or one that the project's shared settings name.
	ForAll, Unseen bool
	// Others are other folders of code there whose memories can be among them.
	Others []string
	// Working says that a session seems to work in the project now.
	Working bool
	// Refusal says why they cannot be brought in, or "".
	Refusal string
	// Pointed are folders outside the project that its own files lead to. They are not counted
	// above, and come along only when the user says so.
	Pointed []PointedFolder
}

// PointedFolder is one of NotesThere.Pointed, with the kinds of notes that qbs would take it
// as, "" for what else is in a project's folder in the notes folder.
type PointedFolder struct {
	Folder string
	Kinds  []string
}

// LookAtNotesThereUseCase says what notes a project to bring in has.
type LookAtNotesThereUseCase struct {
	open func(shared.Place) notes.There
	now  func() time.Time
}

// NewLookAtNotesThereUseCase returns the use case, which opens the system that a place is on.
func NewLookAtNotesThereUseCase(open func(shared.Place) notes.There, now func() time.Time) LookAtNotesThereUseCase {
	return LookAtNotesThereUseCase{open, now}
}

// Execute only reads.
func (u LookAtNotesThereUseCase) Execute(place shared.Place) (NotesThere, error) {
	there := u.open(place)
	found, err := findThere(there, place)
	if err != nil {
		return NotesThere{}, err
	}
	looked := NotesThere{Kinds: map[string]int{}, ForAll: found.kept.ForAll, Unseen: found.kept.Unseen, Others: found.kept.Others}
	looked.Working = notes.Working(there.Worked(place.Folder), u.now())
	for _, part := range found.parts {
		// It is not looked into before the user says yes: it can be a whole disk.
		if part.Pointed {
			i := slices.IndexFunc(looked.Pointed, func(p PointedFolder) bool { return p.Folder == part.Folder })
			if i < 0 {
				i, looked.Pointed = len(looked.Pointed), append(looked.Pointed, PointedFolder{Folder: part.Folder})
			}
			looked.Pointed[i].Kinds = append(looked.Pointed[i].Kinds, part.Kind)
			continue
		}
		holds, err := there.Holds(part)
		if err != nil {
			return looked, err
		}
		looked.Kinds[part.Kind] = holds.Files
		looked.Files += holds.Files
		looked.Bytes += holds.Bytes
		looked.LeadOut = append(looked.LeadOut, holds.LeadOut...)
		switch {
		case looked.Refusal != "":
		case len(holds.Closed) > 0:
			looked.Refusal = "You may not read all of the project's notes: " + notes.Some(holds.Closed) + "."
		case len(holds.Unfit) > 0:
			looked.Refusal = shared.UnfitRefusal(under(part.Kind, holds.Unfit))
		}
	}
	return looked, nil
}

func under(kind string, names []string) []string {
	var all []string
	for _, name := range names {
		all = append(all, path.Join(kind, name))
	}
	return all
}

// thereNotes is where a project to bring in has its notes.
type thereNotes struct {
	parts []notes.Part
	links notes.Links
	card  string
	kept  notes.Kept
}

// findThere finds the notes of the project in place by the rules that count here.
func findThere(there notes.There, place shared.Place) (thereNotes, error) {
	project := there.Real(place.Folder)
	found, err := notes.Find(there, project)
	if err != nil {
		return thereNotes{}, err
	}
	at := thereNotes{kept: there.Memories(project), links: notes.NewLinks(notes.Besides(found), project)}
	homes, err := there.Homes(there.Name(project))
	if err != nil {
		return at, err
	}
	// Links beside the code can lead to the project's folder in the notes folder.
	home, apart := "", ""
	for _, one := range homes {
		if found.Dir != "" && there.Same(one.Dir, found.Dir) {
			home, at.card = one.Dir, there.Card(one.Dir)
			if found.Apart {
				apart = one.Dir
			}
			break
		}
	}
	owned := notes.Owned(homes, apart, func(code string) bool { return there.Same(code, project) })
	at.parts = notes.Parts(found, project, home, owned, at.kept, there.Real)
	return at, nil
}
