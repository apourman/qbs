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
	// Moves says that the project was brought back from a copy, where its origin still leads. From
	// now on its home is this Forgejo.
	Moves bool
	// Report hears what is done now, in words for the user, or is nil.
	Report func(doing string)
}

// SavedProject is what came of it.
type SavedProject struct {
	Repository projects.Repository
	// Refusal says why it was not saved. Nothing was sent.
	Refusal string
	// Left are the large files that are not saved, though the rest is.
	Left projects.LargeLeft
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
	send, tags := branches, projects.AllTags
	repository, ours := u.forgejo.Named(origin)
	moves := in.Moves && !ours && origin != ""
	if moves {
		if err := u.checkout.TakeBranches(in.Dir); err != nil {
			return saved, err
		}
		if send, _, err = u.checkout.Branches(in.Dir); err != nil {
			return saved, err
		}
	}
	if origin != "" && !moves {
		if !ours {
			return SavedProject{Refusal: "This project's code goes somewhere else already: its Git remote origin is not in the Forgejo that qbs works with."}, nil
		}
		saved.Repository = repository
		send, tags = nil, projects.ReachedTags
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
	defer u.reports.SetDoing(in.Dir, "")
	u.reports.SetDoing(in.Dir, "Saving it")
	saved.Left, err = u.forgejo.Send(in.Dir, saved.Repository, send, tags, telling(u.reports, in.Dir, in.Report))
	u.reports.Report(in.Dir, why(err))
	switch {
	case err != nil:
	case moves:
		err = u.checkout.MoveRemote(in.Dir, "origin", saved.Repository.Address)
	case origin == "":
		err = u.checkout.AddRemote(in.Dir, "origin", saved.Repository.Address)
	}
	saved.Left.From = u.checkout.CameFrom(in.Dir)
	return saved, err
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
		mine, err = projects.Mine(branches, there, func(branch, head string) (bool, error) {
			return u.checkout.Holds(in.Dir, branch, head)
		})
		if err != nil {
			return SavedProject{}, err
		}
	}
	if refusal := repository.Refusal("Forgejo", mine); refusal != "" {
		return SavedProject{Refusal: refusal}, nil
	}
	return SavedProject{Repository: repository}, nil
}

// telling has reports and report, which may be nil, hear how far the large files of the project in dir
// are, once for each percent.
func telling(reports projects.Reports, dir string, report func(string)) func(projects.Sending) bool {
	last := ""
	return func(at projects.Sending) bool {
		if now := at.String(); now != last {
			last = now
			reports.SetDoing(dir, now)
			if report != nil {
				report(now)
			}
		}
		return true
	}
}

// why is err in words for the project's page, or "".
func why(err error) string {
	if err == nil {
		return ""
	}
	return projects.Behind(err.Error())
}
