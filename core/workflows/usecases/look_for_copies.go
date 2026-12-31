package usecases

import (
	"cmp"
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
	Servers []ServerThere
	// Projects are those with code or notes there. The one without a name is of notes that belong
	// to no project.
	Projects []ProjectThere
}

// ServerThere is one of the user's servers.
type ServerThere struct {
	making.Shelved
	// Notes is the repository with the notes, or "".
	Notes string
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
	var there CopiesThere
	saved, err := u.listSavedNotes.Execute(ctx, repository)
	if err != nil {
		return there, err
	}
	servers := map[string]notes.SavingPlace{making.OnForgejo: notes.InForgejo, making.OnGitHub: notes.OnGitHub}
	for _, shelved := range u.listRepositories.Execute() {
		server := ServerThere{Shelved: shelved}
		for _, place := range saved {
			if place.Place == servers[server.Server] {
				server.Notes, server.Problem = place.Repository, cmp.Or(server.Problem, place.Problem)
			}
		}
		there.Servers = append(there.Servers, server)
		for _, one := range server.Repositories {
			if !strings.EqualFold(one.Name, server.Notes) {
				there.Projects = append(there.Projects, ProjectThere{Name: one.Project, Server: server.Server, Address: one.Address, Here: one.Here})
			}
		}
	}
	var names, starts []string
	for _, p := range there.Projects {
		names = append(names, p.Name)
	}
	for _, place := range saved {
		for _, branch := range place.Branches {
			starts = append(starts, branch.Start)
		}
	}
	for _, place := range saved {
		for _, branch := range place.Branches {
			at := notes.OwnerOf(names, starts, branch.Start)
			if at < 0 {
				at = len(names)
				names = append(names, notes.ProjectOf(branch.Start))
				there.Projects = append(there.Projects, ProjectThere{Name: notes.ProjectOf(branch.Start)})
			}
			p := &there.Projects[at]
			p.Here = p.Here || p.Name == "" || p.Address == "" && branch.Here
			p.Notes = append(p.Notes, NotesOfProject{place.Place, place.Repository, branch})
		}
	}
	for _, p := range there.Projects {
		slices.SortStableFunc(p.Notes, func(a, b NotesOfProject) int { return b.At.Compare(a.At) })
	}
	return there, nil
}
