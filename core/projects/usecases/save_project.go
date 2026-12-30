package usecases

import (
	"cmp"
	"errors"
	"io/fs"
	"path/filepath"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// SaveProjectInput names a project that there is already.
type SaveProjectInput struct {
	Dir string
	// Name is what its repository is called, or "" for the folder's name, and About says what
	// it is.
	Name, About string
}

// SavedProject is what came of it.
type SavedProject struct {
	Repository projects.Repository
	// Refusal says why it was not saved. Nothing was sent.
	Refusal string
}

// SaveProjectUseCase saves a project that there is in the Forgejo that qbs works with: one
// that was only on this computer gets a repository with everything, and one that has one gets
// what its main branches have since.
type SaveProjectUseCase struct {
	checkout projects.Checkout
	forgejo  projects.Forgejo
	reports  projects.Reports
}

// NewSaveProjectUseCase returns the use case over checkout, forgejo and reports.
func NewSaveProjectUseCase(checkout projects.Checkout, forgejo projects.Forgejo, reports projects.Reports) SaveProjectUseCase {
	return SaveProjectUseCase{checkout, forgejo, reports}
}

// Execute overwrites nothing in Forgejo, and can be run again after a failure. Only once the
// code is there does the project name it as origin.
func (u SaveProjectUseCase) Execute(in SaveProjectInput) (SavedProject, error) {
	origin, err := u.checkout.Remote(in.Dir, "origin")
	if err != nil {
		return SavedProject{}, err
	}
	branches, byDefault, err := u.checkout.Branches(in.Dir)
	if err != nil {
		return SavedProject{}, err
	}
	if len(branches) == 0 {
		return SavedProject{Refusal: "There is nothing to save yet. Commit the project's files with Git first."}, nil
	}
	var saved SavedProject
	send := branches
	if origin != "" {
		repository, ours := u.forgejo.Named(origin)
		if !ours {
			return SavedProject{Refusal: "This project's code goes somewhere else already: its Git remote origin is not in the Forgejo that qbs works with."}, nil
		}
		saved.Repository = repository
		send = nil
		for _, branch := range projects.Watched(branches, byDefault) {
			unsent, err := u.checkout.Unsent(in.Dir, branch, "")
			if err != nil {
				return saved, err
			}
			if unsent.Count > 0 {
				send = append(send, branch)
			}
		}
	} else if saved, err = u.repository(in, branches); err != nil || saved.Refusal != "" {
		return saved, err
	}
	err = u.forgejo.Send(in.Dir, saved.Repository, send)
	u.reports.Report(in.Dir, why(err))
	if err != nil || origin != "" {
		return saved, err
	}
	return saved, u.checkout.AddRemote(in.Dir, "origin", saved.Repository.Address)
}

// repository returns the one for the project in in.Dir, made when missing. One that was
// there is taken only when what it has is in this project's history.
func (u SaveProjectUseCase) repository(in SaveProjectInput, branches []string) (SavedProject, error) {
	slug := projects.NewProject{Name: cmp.Or(in.Name, filepath.Base(in.Dir))}.Slug()
	if slug == "" {
		return SavedProject{Refusal: "Its folder needs a name with at least one letter from a to z, or a number."}, nil
	}
	repository, err := u.forgejo.Repository(slug)
	if errors.Is(err, fs.ErrNotExist) {
		repository, err = u.forgejo.Create(slug, in.About)
		return SavedProject{Repository: repository}, err
	}
	if err != nil {
		return SavedProject{}, err
	}
	mine := false
	if !repository.Empty {
		there, err := u.forgejo.Branches(repository)
		if err != nil {
			return SavedProject{}, err
		}
		for _, branch := range branches {
			head, shared := there[branch]
			if !shared {
				continue
			}
			if mine, err = u.checkout.Holds(in.Dir, branch, head); err != nil || !mine {
				return SavedProject{Refusal: repository.Refusal("Forgejo", false)}, err
			}
		}
	}
	if refusal := repository.Refusal("Forgejo", mine); refusal != "" {
		return SavedProject{Refusal: refusal}, nil
	}
	return SavedProject{Repository: repository}, nil
}

// why is err in words for the project's page, or "".
func why(err error) string {
	if err == nil {
		return ""
	}
	return projects.Behind(err.Error())
}
