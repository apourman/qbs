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
	// Project is "" for the notes of no project, and Folder where the notes are.
	Project, Folder string
	Choice          notes.Choice
	// LeftOut are the files that stay on this computer, once qbs has looked.
	LeftOut []notes.LeftOut
	// Large are too big for qbs to keep versions of, so they are saved nowhere either.
	Large []notes.Large
	Sent  map[notes.SavingPlace]notes.Sent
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
		if server, here, err := u.servers[place].Where(); err == nil {
			one.Connected, one.Here = server, here
		}
		same := one.Repository != "" && (one.Connected == "" || one.Server == one.Connected)
		if !same { // that was about another server
			one.Target = notes.Target{Off: one.Off}
		}
		one.On = !one.Off && (same && (place == notes.OnGitHub || one.Connected != "") || place == notes.InForgejo && one.Here)
		one.Attention = one.On && one.NeedsAttention(time.Now())
		all.Places = append(all.Places, one)
	}
	copies, err := u.copies.Copies()
	if err != nil {
		return all, err
	}
	for _, copy := range copies {
		one := ShownCopy{Project: copy.Project(), Folder: copy.Folder(), Large: copy.Large(), Sent: map[notes.SavingPlace]notes.Sent{}}
		one.LeftOut, _ = copy.LeftOut()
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
