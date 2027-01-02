package usecases

import (
	"errors"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// LookAtOriginalInput is what the user wrote.
type LookAtOriginalInput struct {
	// From is the project's folder or the address of its repository.
	From string
	// Name is what it will be called here, or "" for the name that it has.
	Name string
	// Back says that it was here before, so that notes which are here under its name are its own.
	Back bool
}

// LookedAt is a project to bring in, and what becomes of it.
type LookedAt struct {
	Source projects.Source
	// Original is what there is of it in a folder. Of one on a code server there are only the
	// name, the server and the branch that it shows.
	Original projects.Original
	// Name is what it will be called here, and Folder where its code goes.
	Name, Folder string
	// CarriesOn says that an earlier try to bring in the same project was not finished.
	CarriesOn bool
	// Refusal says why it cannot be brought in, or "". What is known of it is there all the same.
	Refusal string
}

// LookAtOriginalUseCase says what bringing in a project would copy and what would stay behind.
type LookAtOriginalUseCase struct {
	windows   bool
	disk      projects.Disk
	originals projects.Originals
	servers   projects.CodeServers
	copies    projects.Copies
}

// NewLookAtOriginalUseCase returns the use case over disk, originals, servers and copies. windows
// says that this computer runs Windows, where a folder can be in WSL.
func NewLookAtOriginalUseCase(windows bool, disk projects.Disk, originals projects.Originals, servers projects.CodeServers, copies projects.Copies) LookAtOriginalUseCase {
	return LookAtOriginalUseCase{windows, disk, originals, servers, copies}
}

// Execute changes nothing, here or there.
func (u LookAtOriginalUseCase) Execute(in LookAtOriginalInput) (LookedAt, error) {
	source, refusal := projects.SourceAt(in.From, u.windows)
	if refusal != "" {
		return LookedAt{Refusal: refusal}, nil
	}
	looked := LookedAt{Source: source}
	var err error
	if source.Address == "" {
		looked.Original, err = u.originals.Look(source.Place, u.servers.Heads)
	} else {
		looked.Original, err = u.onServer(source.Address)
	}
	if none := projects.NoOriginal(""); errors.As(err, &none) {
		looked.Refusal = none.Error()
		return looked, nil
	}
	if err != nil {
		return looked, err
	}
	if looked.Name = in.Name; looked.Name == "" {
		looked.Name = projects.NameFor(looked.Original.Name)
	}
	looked.Folder, _ = u.copies.CodeHere(looked.Name)
	looked.CarriesOn = u.copies.Unfinished(looked.Name) == source.String()
	found, err := u.disk.Find(looked.Name)
	if err != nil {
		return looked, err
	}
	found.Notes = found.Notes && !in.Back
	looked.Refusal = projects.BringRefusal(looked.Name, found, looked.CarriesOn)
	if looked.Refusal == "" && len(looked.Original.Unfit) > 0 {
		looked.Refusal = shared.UnfitRefusal(looked.Original.Unfit)
	}
	return looked, nil
}

func (u LookAtOriginalUseCase) onServer(address string) (projects.Original, error) {
	_, name := projects.Owned(address)
	heads, err := u.servers.Heads(address)
	if err != nil {
		return projects.Original{}, projects.NoOriginal(err.Error())
	}
	if len(heads.Commits) == 0 {
		return projects.Original{}, projects.NoOriginal("There is nothing in this repository yet.")
	}
	found := projects.Original{Name: name[strings.LastIndex(name, "/")+1:], Branch: heads.Usual, Server: projects.OriginalServer{Address: projects.WithoutPassword(address)}}
	return found, nil
}
