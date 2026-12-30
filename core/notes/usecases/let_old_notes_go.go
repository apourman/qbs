package usecases

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// LetOldNotesGoInput says which old notes may go.
type LetOldNotesGoInput struct {
	// Project is the folder of the project's code.
	Project string
	// Missing are the notes that the user knows are not in the notes folder any more, so that
	// they go for good. With AllMissing, that is every one.
	Missing    []string
	AllMissing bool
}

// LetGo is how deleting the old folder went.
type LetGo struct {
	// Deleted counts the old files, and Brought those of them that were written after the
	// move and came to the notes folder first.
	Deleted, Brought int
	// Missing are the old notes that are not in the notes folder any more. After a refusal they
	// are why, and otherwise they are gone for good.
	Missing []string
	// Refusal says why the old folder is still there, or "".
	Refusal string
}

// LetOldNotesGoUseCase deletes the folder that a project's notes were moved from.
type LetOldNotesGoUseCase struct {
	disk  notes.Disk
	moves notes.Moves
}

// NewLetOldNotesGoUseCase returns the use case over disk and moves.
func NewLetOldNotesGoUseCase(disk notes.Disk, moves notes.Moves) LetOldNotesGoUseCase {
	return LetOldNotesGoUseCase{disk, moves}
}

// Execute deletes the old folder of a project. What
// something still wrote there is copied to the notes folder first. Of a link only the link
// goes.
func (u LetOldNotesGoUseCase) Execute(in LetOldNotesGoInput) (LetGo, error) {
	project := in.Project
	defer u.moves.Hold(project)()
	plan, err := planned(u.disk, u.moves, project)
	if err != nil {
		return LetGo{}, err
	}
	if plan.state != notes.OldKept {
		return LetGo{Refusal: "There is no old folder to delete."}, nil
	}
	if refusal := changed(u.moves, plan.move); refusal != "" {
		return LetGo{Refusal: refusal}, nil
	}
	gone, err := letGo(u.moves, in, plan.move, plan.move.Way(project, false))
	if err != nil || gone.Refusal != "" {
		return gone, err
	}
	for kind, folder := range plan.move.Beside {
		// A link that leads elsewhere now is not one that was there at the move.
		if slices.Contains(plan.move.Linked, kind) && !u.disk.Same(folder, filepath.Join(plan.move.Home, kind)) {
			continue
		}
		if err := u.moves.Unlink(folder); err != nil {
			return LetGo{}, err
		}
	}
	return gone, u.moves.Forget(project)
}

// letGo deletes what is at the start of way, the old folders of move, once what something still
// wrote there is at its end. It leaves links to the caller.
func letGo(moves notes.Moves, in LetOldNotesGoInput, move notes.Move, way notes.Way) (LetGo, error) {
	before := map[string]string{}
	for path, copied := range move.Files {
		before[path] = copied.Old
	}
	list, now, err := bring(moves, in.Project, way, move.Files, false, false)
	if refusal, err := refused(err); refusal != "" || err != nil {
		return LetGo{Refusal: refusal}, err
	}
	gone := LetGo{Missing: notes.MissingNotes(list.Files, now.Files, move.Files)}
	for _, path := range gone.Missing {
		if !in.AllMissing && !slices.Contains(in.Missing, path) {
			gone.Refusal = fmt.Sprintf("Nothing was deleted, since these notes are not in the notes folder any more and would be gone for good: %s.", notes.Some(gone.Missing))
			return gone, nil
		}
	}
	folders := notes.Folders{}
	for kind, folder := range way.From {
		if !moves.Linked(folder) {
			folders[kind] = folder
		}
	}
	for path, file := range list.Files {
		if kind, _, _ := strings.Cut(path, "/"); folders[kind] != "" {
			gone.Deleted++
		}
		if file.Sum != before[path] {
			gone.Brought++
		}
	}
	left, err := moves.Remove(folders, list.Files)
	if err != nil {
		return LetGo{}, err
	}
	if len(left) > 0 {
		return LetGo{Refusal: fmt.Sprintf("Something wrote in the old folder just now, so what it wrote is still there: %s. Try again once nothing works in this project.", notes.Some(left))}, nil
	}
	return gone, nil
}
