package usecases

import (
	"errors"
	"path"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// The servers that a repository can be on.
const (
	OnForgejo = "Forgejo"
	OnGitHub  = "GitHub"
)

// Shelved is what one server has.
type Shelved struct {
	// Server is OnForgejo or OnGitHub.
	Server string
	// Connected says that the user connected it, and Problem why it was not looked at.
	Connected    bool
	Problem      string
	Repositories []RepositoryThere
}

// RepositoryThere is one that a project can be brought back from.
type RepositoryThere struct {
	projects.Repository
	// Project is what the project is called here, and Here says that there is one, with all that
	// belongs to it.
	Project string
	Here    bool
}

// ListRepositoriesUseCase says which of the user's repositories there are on the servers that are
// connected.
type ListRepositoriesUseCase struct {
	forgejo, github projects.Shelf
	copies          projects.Copies
}

// NewListRepositoriesUseCase returns the use case over the two servers and copies.
func NewListRepositoriesUseCase(forgejo, github projects.Shelf, copies projects.Copies) ListRepositoriesUseCase {
	return ListRepositoriesUseCase{forgejo, github, copies}
}

// Execute asks both servers and leaves out what is empty. Of two with one name, that in Forgejo is
// the project's home, and that on GitHub its copy.
func (u ListRepositoriesUseCase) Execute() []Shelved {
	var all []Shelved
	listed := map[string]bool{}
	for _, at := range []struct {
		name  string
		shelf projects.Shelf
	}{{OnForgejo, u.forgejo}, {OnGitHub, u.github}} {
		there := Shelved{Server: at.name, Connected: true}
		found, err := at.shelf.Repositories()
		if err != nil {
			there.Problem = err.Error()
			there.Connected = !errors.As(err, new(projects.NotConnected)) && !errors.As(err, new(projects.NotInstalled))
		}
		for _, one := range found {
			name := projects.NameFor(path.Base(one.Name))
			if one.Empty || name == "" || listed[strings.ToLower(name)] {
				continue
			}
			// One that was begun goes on from where it began, also when it is in Forgejo by now.
			if from := u.copies.Unfinished(name); from != "" && from != one.Address {
				continue
			}
			listed[strings.ToLower(name)] = true
			_, here := u.copies.CodeHere(name)
			here = here && u.copies.Unfinished(name) == ""
			there.Repositories = append(there.Repositories, RepositoryThere{one, name, here})
		}
		all = append(all, there)
	}
	return all
}
