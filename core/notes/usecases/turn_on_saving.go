package usecases

import (
	notes "github.com/apourman/qbs/core/notes/domain"
)

// TurnOnSavingUseCase has qbs save the notes in Forgejo or on GitHub.
type TurnOnSavingUseCase struct {
	copies  notes.Copies
	servers map[notes.SavingPlace]notes.Server
	targets notes.Targets
}

// NewTurnOnSavingUseCase returns the use case over copies, servers and targets.
func NewTurnOnSavingUseCase(copies notes.Copies, servers map[notes.SavingPlace]notes.Server, targets notes.Targets) TurnOnSavingUseCase {
	return TurnOnSavingUseCase{copies, servers, targets}
}

// TurnOnSavingInput is where, and what the user chose about the projects that were shown.
type TurnOnSavingInput struct {
	Place notes.SavingPlace
	// Repository is what it is called there. One that exists is used if it is private, and
	// what is in it stays.
	Repository string
	// Online has a yes or a no for each project, and for "", the notes of none. One that is
	// not in it stays here until the user is asked.
	Online map[string]bool
}

// Execute writes down what stays here before anything can be sent. It sends no notes itself.
func (u TurnOnSavingUseCase) Execute(in TurnOnSavingInput) (notes.Refusal, error) {
	server, ok := u.servers[in.Place]
	if !ok {
		return notes.NoSuchPlace, nil
	}
	if refusal := notes.RepositoryRefusal(in.Repository); refusal != "" {
		return refusal, nil
	}
	address, _, err := server.Where()
	if err != nil {
		return notes.Refusal(err.Error()), nil
	}
	if address == "" {
		return notes.NotConnected, nil
	}
	copies, err := u.copies.Copies()
	if err != nil {
		return "", err
	}
	for _, copy := range copies {
		if online, chosen := in.Online[copy.Project()]; chosen {
			if err := copy.Choose(notes.ChoiceOf(online)); err != nil {
				return "", err
			}
		}
	}
	repository, _, err := server.Make(in.Repository)
	if err != nil {
		return notes.Refusal(err.Error()), nil // the user can do something about it
	}
	return "", u.targets.Change(in.Place, func(was notes.Target) notes.Target {
		is := notes.Target{Server: address, Repository: repository}
		if was.Server == address && was.Repository == repository {
			is.Saved = was.Saved
		}
		return is
	})
}
