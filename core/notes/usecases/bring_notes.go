package usecases

import (
	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// BringNotesInput names a project whose code is here already.
type BringNotesInput struct {
	// From is where the project was until now, and Project its code folder here, called Name.
	From          shared.Place
	Name, Project string
	// Report hears how many files are here.
	Report func(done int)
}

// BroughtIn is what came of it.
type BroughtIn struct {
	// Home is the project's folder in the notes folder.
	Home string
	// Files counts the notes, and Relinked those in which links lead to their new place.
	Files, Relinked int
	// Left are links that were not made here.
	Left []string
}

// BringNotesUseCase copies the notes of a project, and what Claude remembers about it, to the
// notes folder.
type BringNotesUseCase struct {
	open    func(shared.Place) notes.There
	brought notes.BroughtNotes
}

// NewBringNotesUseCase returns the use case over brought, with open for the system that a place
// is on.
func NewBringNotesUseCase(open func(shared.Place) notes.There, brought notes.BroughtNotes) BringNotesUseCase {
	return BringNotesUseCase{open, brought}
}

// Execute has the project's card say where its notes are only once all are here, each with the
// name, size and date that it has there. Done again after that, it changes nothing.
func (u BringNotesUseCase) Execute(in BringNotesInput) (BroughtIn, error) {
	home, there, err := u.brought.Home(in.Name, in.Project)
	if err != nil || there {
		return BroughtIn{Home: home}, err
	}
	found, err := findThere(u.open(in.From), in.From)
	if err != nil {
		return BroughtIn{}, err
	}
	building, err := u.brought.Begin(home)
	if err != nil {
		return BroughtIn{}, err
	}
	done := BroughtIn{Home: home}
	for _, part := range found.parts {
		before := done.Files
		files, relinked, left, err := u.brought.Copy(in.From, part, building, found.links, func(now int) { in.Report(before + now) })
		if err != nil {
			return done, err
		}
		done.Files += files
		done.Relinked += relinked
		done.Left = append(done.Left, left...)
	}
	if err := u.brought.Settle(building, home, in.Project, found.card); err != nil {
		return done, err
	}
	return done, u.brought.Unpoint(in.Project)
}
