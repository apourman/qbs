package usecases

import (
	"errors"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// Shelved is what one server has.
type Shelved struct {
	// Server is what it is called: Forgejo or GitHub.
	Server string
	// Connected says that the user connected it, and Problem why it was not looked at.
	Connected    bool
	Problem      string
	Repositories []RepositoryThere
}

// RepositoryThere is one that a project can be brought back from.
type RepositoryThere struct {
	projects.Repository
	// Project is what the project is called here, and Here says that there is one.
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

// Execute asks both servers, Forgejo first, and leaves out what is empty.
func (u ListRepositoriesUseCase) Execute() []Shelved {
	var all []Shelved
	for _, at := range []struct {
		name  string
		shelf projects.Shelf
	}{{"Forgejo", u.forgejo}, {"GitHub", u.github}} {
		there := Shelved{Server: at.name, Connected: true}
		found, err := at.shelf.Repositories()
		if err != nil {
			there.Problem = err.Error()
			there.Connected = !errors.As(err, new(projects.NotConnected)) && !errors.As(err, new(projects.NotInstalled))
		}
		for _, one := range found {
			name := projects.NameFor(one.Name[strings.LastIndex(one.Name, "/")+1:])
			if one.Empty || name == "" {
				continue
			}
			_, here := u.copies.CodeHere(name)
			there.Repositories = append(there.Repositories, RepositoryThere{one, name, here})
		}
		all = append(all, there)
	}
	return all
}
