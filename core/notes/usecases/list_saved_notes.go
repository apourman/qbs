package usecases

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// SavedPlaceThere is what one server has of the notes that were saved.
type SavedPlaceThere struct {
	Place notes.SavingPlace
	// Repository is its whole name, or "" when there is none.
	Repository string
	Branches   []SavedNotesThere
	// Problem says why it is not known what there is, or is "".
	Problem string
}

// SavedNotesThere are those of one project.
type SavedNotesThere struct {
	shared.SavedBranch
	// Start is how the name of the project begins, as notes.SavedAs has it, or notes.Loose.
	Start string
	// Here says that this computer saves its notes in this branch.
	Here bool
}

// ListSavedNotesUseCase says which notes there are on the servers that are connected, whichever
// computer saved them.
type ListSavedNotesUseCase struct {
	copies  notes.Copies
	servers map[notes.SavingPlace]notes.SavedThere
	targets notes.Targets
}

// NewListSavedNotesUseCase returns the use case over copies, servers and targets.
func NewListSavedNotesUseCase(copies notes.Copies, servers map[notes.SavingPlace]notes.SavedThere, targets notes.Targets) ListSavedNotesUseCase {
	return ListSavedNotesUseCase{copies, servers, targets}
}

// Execute looks in the repository called name, or for "" in the one that this computer uses or
// qbs would make.
func (u ListSavedNotesUseCase) Execute(ctx context.Context, name string) ([]SavedPlaceThere, error) {
	targets, err := u.targets.Targets()
	if err != nil {
		return nil, err
	}
	copies, err := u.copies.Copies()
	if err != nil {
		return nil, err
	}
	var all []SavedPlaceThere
	for _, place := range notes.SavingPlaces {
		server, _, err := u.servers[place].Where()
		if server == "" || err != nil {
			continue // what lists the projects says so
		}
		wanted := cmp.Or(name, notes.SavedNotes)
		if at := targets[place]; name == "" && at.Server == server && at.Repository != "" {
			wanted = path.Base(at.Repository)
		}
		there := SavedPlaceThere{Place: place}
		var branches []shared.SavedBranch
		if there.Repository, err = u.servers[place].Find(wanted); err == nil {
			branches, err = u.servers[place].Branches(ctx, server, there.Repository)
		}
		if errors.Is(err, fs.ErrNotExist) {
			there.Repository = ""
		} else if err != nil {
			there.Problem = err.Error()
		}
		for _, branch := range branches {
			start, ok := notes.SavedOf(branch.Name)
			if !ok {
				continue
			}
			one := SavedNotesThere{SavedBranch: branch, Start: start}
			for _, copy := range copies {
				sent, err := copy.Sent(place)
				one.Here = one.Here || err == nil && sent.Server == server && sent.Repository == there.Repository && sent.Branch == branch.Name
			}
			there.Branches = append(there.Branches, one)
		}
		all = append(all, there)
	}
	return all, nil
}
