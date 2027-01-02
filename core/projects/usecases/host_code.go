package usecases

import (
	"errors"
	"io/fs"

	projects "github.com/apourman/qbs/core/projects/domain"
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
	bundled  projects.Bundled
}

// NewHostCodeUseCase returns the use case over checkout, forgejo and bundled.
func NewHostCodeUseCase(checkout projects.Checkout, forgejo projects.Forgejo, bundled projects.Bundled) HostCodeUseCase {
	return HostCodeUseCase{checkout, forgejo, bundled}
}

// Execute returns the repository, which holds the code as main and next. Only then does
// the code folder name it as a remote, since the page takes that for where the code is.
func (u HostCodeUseCase) Execute(in HostCodeInput) (projects.Repository, error) {
	origin, err := u.checkout.Remote(in.Dir, "origin")
	if err != nil {
		return projects.Repository{}, err
	}
	head, err := u.checkout.Head(in.Dir)
	if err != nil {
		return projects.Repository{}, err
	}
	repository, err := claim(u.forgejo, "Forgejo", in.Project, head)
	if err != nil {
		return repository, err
	}
	repository.WithQbs = u.forgejo.Address() == u.bundled.Address()
	// An earlier try may have connected a copy the user has since switched off.
	// It goes before the code does.
	if !in.Project.Copy && !repository.Empty {
		if err := u.forgejo.Uncopy(repository); err != nil {
			return repository, err
		}
	}
	if err := u.forgejo.Push(in.Dir, repository); err != nil {
		return repository, err
	}
	if origin == "" {
		if err := u.checkout.AddRemote(in.Dir, "origin", repository.Address); err != nil {
			return repository, err
		}
	}
	return repository, u.checkout.DeclineCopy(in.Dir, !in.Project.Copy)
}

// claim returns p's repository on host, made when missing. It refuses one that
// was there before, unless it is empty or an earlier run filled it, which its latest
// commit, head, shows.
func claim(host projects.Host, hostName string, p projects.NewProject, head string) (projects.Repository, error) {
	repository, err := host.Repository(p.Slug())
	if errors.Is(err, fs.ErrNotExist) {
		return host.Create(p.Slug(), p.About)
	}
	if err != nil {
		return repository, err
	}
	there, err := host.Head(repository, "main")
	if err != nil {
		return repository, err
	}
	if refusal := repository.Refusal(hostName, there == head); refusal != "" {
		return repository, errors.New(refusal)
	}
	return repository, nil
}
