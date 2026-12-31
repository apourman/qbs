package usecases

import (
	"context"
	"slices"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
	keeping "github.com/apourman/qbs/core/notes/usecases"
	making "github.com/apourman/qbs/core/projects/usecases"
)

// The use cases LookForCopiesUseCase runs.
type (
	// ListRepositories says which repositories the user has on their servers.
	ListRepositories interface{ Execute() []making.Shelved }
	// ListSavedNotes says which notes there are.
	ListSavedNotes interface {
		Execute(ctx context.Context, repository string) ([]keeping.SavedPlaceThere, error)
	}
)

// CopiesThere is what can be brought back.
type CopiesThere struct {
	Servers []making.Shelved
	Notes   []keeping.SavedPlaceThere
	// Projects are those with code or notes there. The one without a name is of notes that belong
	// to no project.
	Projects []ProjectThere
}

// ProjectThere is one of them.
type ProjectThere struct {
	Name string
	// Server has its code, at Address, or both are "".
	Server, Address string
	// Here says that this computer has the project.
	Here bool
	// Notes are its notes, the latest first: each computer that saved them has its own.
	Notes []NotesOfProject
}

// NotesOfProject is one branch of saved notes.
type NotesOfProject struct {
	Place      notes.SavingPlace
	Repository string
	keeping.SavedNotesThere
}

// LookForCopiesUseCase says what of the user's work has a copy on their servers.
type LookForCopiesUseCase struct {
	listRepositories ListRepositories
	listSavedNotes   ListSavedNotes
}

// NewLookForCopiesUseCase returns the use case over the two it runs.
func NewLookForCopiesUseCase(listRepositories ListRepositories, listSavedNotes ListSavedNotes) LookForCopiesUseCase {
	return LookForCopiesUseCase{listRepositories, listSavedNotes}
}

// Execute puts code and notes of one project together by its name. Repository is where the notes
// are, or "" for the usual one.
func (u LookForCopiesUseCase) Execute(ctx context.Context, repository string) (CopiesThere, error) {
	there := CopiesThere{Servers: u.listRepositories.Execute()}
	var err error
	if there.Notes, err = u.listSavedNotes.Execute(ctx, repository); err != nil {
		return there, err
	}
	holdsNotes := func(name string) bool {
		return slices.ContainsFunc(there.Notes, func(p keeping.SavedPlaceThere) bool { return strings.EqualFold(p.Repository, name) })
	}
	for _, server := range there.Servers {
		for _, one := range server.Repositories {
			// The first server that has it is its home, and the others have copies.
			known := slices.ContainsFunc(there.Projects, func(p ProjectThere) bool { return strings.EqualFold(p.Name, one.Project) })
			if !known && !holdsNotes(one.Name) {
				there.Projects = append(there.Projects, ProjectThere{Name: one.Project, Server: server.Server, Address: one.Address, Here: one.Here})
			}
		}
	}
	for _, place := range there.Notes {
		for _, branch := range place.Branches {
			at := slices.IndexFunc(there.Projects, func(p ProjectThere) bool {
				if branch.Start == notes.Loose {
					return p.Name == ""
				}
				return p.Name != "" && notes.SavedAs(p.Name, branch.Start)
			})
			if at < 0 {
				name := branch.Start
				if name == notes.Loose {
					name = ""
				}
				at = len(there.Projects)
				there.Projects = append(there.Projects, ProjectThere{Name: name})
			}
			p := &there.Projects[at]
			p.Here = p.Here || p.Name == "" || branch.Here
			p.Notes = append(p.Notes, NotesOfProject{place.Place, place.Repository, branch})
		}
	}
	for _, p := range there.Projects {
		slices.SortStableFunc(p.Notes, func(a, b NotesOfProject) int { return b.At.Compare(a.At) })
	}
	return there, nil
}
