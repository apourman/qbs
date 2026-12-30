package usecases

import (
	"errors"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// BringCodeInput is a project that LookAtOriginalUseCase looked at.
type BringCodeInput struct {
	Source projects.Source
	Name   string
}

// BroughtCode is what came of it.
type BroughtCode struct {
	// Dir is the code folder.
	Dir string
	// Branch is the one that its files are of.
	Branch string
	// Updated are the branches that the lane has from the code server, since the folder was
	// behind, and Apart those of which both had commits that the other lacks: the lane has the
	// folder's, and the server's beside them as origin's.
	Updated, Apart []projects.Branch
	// Server names the code server that the project is connected to, or is "" for none.
	Server string
	// Texts counts the links among the files that are only small text files here.
	Texts int
	// Problem says why the server did not answer, or "". The project is here all the same.
	Problem string
}

// BringCodeUseCase copies a project's code with its whole history.
type BringCodeUseCase struct {
	servers projects.CodeServers
	copies  projects.Copies
}

// NewBringCodeUseCase returns the use case over servers and copies.
func NewBringCodeUseCase(servers projects.CodeServers, copies projects.Copies) BringCodeUseCase {
	return BringCodeUseCase{servers, copies}
}

// Execute puts the code among the projects only once it is whole. When an earlier try did that, it
// leaves it as it is.
func (u BringCodeUseCase) Execute(in BringCodeInput) (BroughtCode, error) {
	from := in.Source.String()
	if dir, there := u.copies.CodeHere(in.Name); there {
		if u.copies.Unfinished(in.Name) != from {
			return BroughtCode{}, errors.New("There is already a project of this name.")
		}
		return BroughtCode{Dir: dir}, nil
	}
	dir, err := u.copies.Begin(in.Name, from)
	if err != nil {
		return BroughtCode{}, err
	}
	address, branch := in.Source.Address, ""
	var done BroughtCode
	if address != "" {
		if branch, err = u.fromServer(dir, address); err != nil {
			return done, err
		}
	} else if address, branch, err = u.copies.History(in.Source.Place, dir); err != nil {
		return done, err
	} else {
		if address != "" {
			if err := u.servers.Fetch(dir, address); err != nil {
				done.Problem = err.Error()
			}
		}
		if branch, err = u.branches(dir, branch, &done); err != nil {
			return done, err
		}
	}
	if address != "" {
		if done.Server, err = u.servers.Connect(dir, address); err != nil {
			done.Problem = err.Error()
		}
	}
	done.Branch = branch
	if done.Texts, err = u.copies.CheckOut(dir, done.Branch); err != nil {
		return done, err
	}
	if err := u.copies.Settle(in.Name); err != nil {
		return done, err
	}
	done.Dir, _ = u.copies.CodeHere(in.Name)
	return done, nil
}

// fromServer has the repository in dir hold what is at address, and returns the branch to show.
func (u BringCodeUseCase) fromServer(dir, address string) (string, error) {
	heads, err := u.servers.Heads(address)
	if err != nil {
		return "", err
	}
	if err := u.servers.Fetch(dir, address); err != nil {
		return "", err
	}
	var branches []projects.Branch
	for name := range heads.Commits {
		branches = append(branches, projects.Branch{Name: name})
	}
	branch := projects.Shown(heads.Usual, branches)
	return branch, u.copies.Take(dir, branch)
}

// branches moves each branch in dir on to the server's where that has more, and returns the one to
// show, for a folder that is on the branch on.
func (u BringCodeUseCase) branches(dir, on string, done *BroughtCode) (string, error) {
	branches, err := u.copies.Compare(dir)
	if err != nil {
		return "", err
	}
	for _, branch := range branches {
		switch {
		case branch.FromServer():
			if err := u.copies.Take(dir, branch.Name); err != nil {
				return "", err
			}
			done.Updated = append(done.Updated, branch)
		case branch.Apart():
			done.Apart = append(done.Apart, branch)
		}
	}
	return projects.Shown(on, branches), nil
}
