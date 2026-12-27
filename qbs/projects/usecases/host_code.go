package usecases

import (
	"errors"
	"io/fs"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// HostCodeInput names the project and its code folder.
type HostCodeInput struct {
	Project projects.NewProject
	Dir     string
}

// HostCodeUseCase puts a project's code on the user's Forgejo.
type HostCodeUseCase struct {
	checkout projects.Checkout
	forgejo  projects.Forgejo
}

// NewHostCodeUseCase returns the use case over checkout and forgejo.
func NewHostCodeUseCase(checkout projects.Checkout, forgejo projects.Forgejo) HostCodeUseCase {
	return HostCodeUseCase{checkout, forgejo}
}

// Execute returns the repository, which holds the code as main and next.
func (u HostCodeUseCase) Execute(in HostCodeInput) (projects.Repository, error) {
	origin, err := u.checkout.Remote(in.Dir, "origin")
	if err != nil {
		return projects.Repository{}, err
	}
	repository, err := claim(u.forgejo, "Forgejo", in.Project, func(found projects.Repository) (bool, error) {
		return found.Address == origin, nil
	})
	if err != nil {
		return repository, err
	}
	if origin == "" {
		if err := u.checkout.AddRemote(in.Dir, "origin", repository.Address); err != nil {
			return repository, err
		}
	}
	// An earlier try may have connected a copy the user has since switched off.
	// It goes before the code does.
	if !in.Project.GitHub && !repository.Empty {
		if err := u.forgejo.Uncopy(repository); err != nil {
			return repository, err
		}
	}
	if err := u.forgejo.Push(in.Dir, repository); err != nil {
		return repository, err
	}
	return repository, u.checkout.DeclineCopy(in.Dir, !in.Project.GitHub)
}

// claim returns p's repository on host, made when missing. It refuses one that
// was there before, unless it is empty or ours says an earlier run filled it.
func claim(host projects.Host, hostName string, p projects.NewProject, ours func(projects.Repository) (bool, error)) (projects.Repository, error) {
	repository, err := host.Repository(p.Slug())
	if errors.Is(err, fs.ErrNotExist) {
		return host.Create(p.Slug(), p.About)
	}
	if err != nil {
		return repository, err
	}
	mine, err := ours(repository)
	if err != nil {
		return repository, err
	}
	if refusal := repository.Refusal(hostName, mine); refusal != "" {
		return repository, errors.New(refusal)
	}
	return repository, nil
}
