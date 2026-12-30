package usecases

import (
	"fmt"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// HostCodeOnGitHubInput names the project and its code folder.
type HostCodeOnGitHubInput struct {
	Project projects.NewProject
	Dir     string
}

// HostCodeOnGitHubUseCase puts a project's code on GitHub, for those without a server.
type HostCodeOnGitHubUseCase struct {
	checkout projects.Checkout
	github   projects.GitHub
}

// NewHostCodeOnGitHubUseCase returns the use case over checkout and github.
func NewHostCodeOnGitHubUseCase(checkout projects.Checkout, github projects.GitHub) HostCodeOnGitHubUseCase {
	return HostCodeOnGitHubUseCase{checkout, github}
}

// Execute returns the repository, which holds the code as main and next. Only then does
// the code folder name it as a remote, since the page takes that for a copy.
func (u HostCodeOnGitHubUseCase) Execute(in HostCodeOnGitHubInput) (projects.Repository, error) {
	origin, err := u.checkout.Remote(in.Dir, "origin")
	if err != nil {
		return projects.Repository{}, err
	}
	head, err := u.checkout.Head(in.Dir)
	if err != nil {
		return projects.Repository{}, err
	}
	repository, err := claim(u.github, "GitHub", in.Project, head)
	if err != nil {
		return repository, err
	}
	if err := u.github.Push(in.Dir, repository); err != nil {
		return repository, fmt.Errorf("The repository %s is on GitHub, but the code is not all there yet. %w", repository.Name, err)
	}
	if origin != "" {
		return repository, nil
	}
	return repository, u.checkout.AddRemote(in.Dir, "origin", repository.Address)
}
