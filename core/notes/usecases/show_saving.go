package usecases

import (
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// ShowSavingUseCase says where the notes are saved, how that goes, and what is not saved.
type ShowSavingUseCase struct {
	copies  notes.Copies
	servers map[notes.SavingPlace]notes.Server
	targets notes.Targets
}

// NewShowSavingUseCase returns the use case over copies, servers and targets.
func NewShowSavingUseCase(copies notes.Copies, servers map[notes.SavingPlace]notes.Server, targets notes.Targets) ShowSavingUseCase {
	return ShowSavingUseCase{copies, servers, targets}
}

// ShownSaving is all that is known, without asking a server.
type ShownSaving struct {
	Places   []ShownPlace
	Projects []ShownCopy
}

// ShownPlace is how saving in one place goes.
type ShownPlace struct {
	notes.Target
	Place notes.SavingPlace
	// Connected is the server that is, or "", and Here says that it is on this computer.
	Connected string
	Here      bool
	// On says that the notes are saved there, or are to be.
	On bool
	// Attention says that the user should know about Problem.
	Attention bool
}

// ShownCopy is what is saved of one project's notes.
type ShownCopy struct {
	// Project is "" for the notes of no project.
	Project string
	Choice  notes.Choice
	// LeftOut are the files that stay on this computer, once qbs has looked.
	LeftOut []notes.LeftOut
	// Large are too big for qbs to keep versions of, so they are saved nowhere either.
	Large []ShownLarge
	Sent  map[notes.SavingPlace]notes.Sent
}

// ShownLarge is such a file, and Folder where it is.
type ShownLarge struct {
	notes.Large
	Folder string
}

// Execute goes on with what it can read, and returns the rest as an error.
func (u ShowSavingUseCase) Execute() (ShownSaving, error) {
	var all ShownSaving
	targets, err := u.targets.Targets()
	if err != nil {
		return all, err
	}
	for _, place := range notes.SavingPlaces {
		one := ShownPlace{Place: place, Target: targets[place]}
		one.Connected, one.Here, _ = u.servers[place].Where() // the last save said what is wrong
		if !one.Is(one.Connected) {                           // that was about another server
			one.Target = notes.Target{Off: one.Off}
		}
		one.On = one.Target.On(place, one.Connected, one.Here)
		one.Attention = one.On && one.NeedsAttention(time.Now())
		all.Places = append(all.Places, one)
	}
	copies, err := u.copies.Copies()
	if err != nil {
		return all, err
	}
	for _, copy := range copies {
		one := ShownCopy{Project: copy.Project(), LeftOut: copy.LeftOut(), Sent: map[notes.SavingPlace]notes.Sent{}}
		for _, large := range copy.Large() {
			one.Large = append(one.Large, ShownLarge{large, copy.FolderOf(large.Path)})
		}
		if one.Choice, err = copy.Choice(); err != nil {
			return all, err
		}
		for _, place := range all.Places {
			if sent, err := copy.Sent(place.Place); err == nil && sent.Commit != "" && sent.Repository == place.Repository && sent.Server == place.Server {
				one.Sent[place.Place] = sent
			}
		}
		all.Projects = append(all.Projects, one)
	}
	return all, nil
}
