package usecases

import (
	"fmt"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// LetGo is how deleting the old folder went.
type LetGo struct {
	// Deleted counts the old files, and Brought those of them that were written after the
	// move and came to the notes folder first.
	Deleted, Brought int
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

// Execute deletes the old folder of the project whose code is in the folder project. What
// something still wrote there is copied to the notes folder first. Of a link only the link
// goes.
func (u LetOldNotesGoUseCase) Execute(project string) (LetGo, error) {
	plan, err := planned(u.disk, u.moves, project)
	if err != nil {
		return LetGo{}, err
	}
	if plan.state != notes.OldKept {
		return LetGo{Refusal: "There is no old folder to delete."}, nil
	}
	way := plan.move.Way(project, false)
	for kind, folder := range way.To {
		if u.moves.Within(folder, way.From[kind]) {
			return LetGo{Refusal: fmt.Sprintf("%s is inside the old folder %s, so nothing was deleted.", folder, way.From[kind])}, nil
		}
	}
	old, err := u.moves.List(way, false)
	if err != nil {
		return LetGo{}, err
	}
	for path := range old.Files {
		// Notes are deleted one by one, and a whole folder by mistake.
		if kind, _, _ := strings.Cut(path, "/"); !u.disk.HasNotes(way.To[kind], project) {
			return LetGo{Refusal: fmt.Sprintf("%s is gone, so the old folder has the only copy of those notes and nothing was deleted. Go back to the old folder, or put it back.", way.To[kind])}, nil
		}
	}
	before := map[string]string{}
	for path, copied := range plan.move.Files {
		before[path] = copied.Old
	}
	list, err := bring(u.moves, project, way, plan.move.Files, false, false)
	if err != nil {
		return LetGo{}, err
	}
	folders := notes.Folders{}
	for kind, folder := range way.From {
		if !u.moves.Linked(folder) {
			folders[kind] = folder
		}
	}
	var gone LetGo
	for path, file := range list.Files {
		if kind, _, _ := strings.Cut(path, "/"); folders[kind] != "" {
			gone.Deleted++
		}
		if file.Sum != before[path] {
			gone.Brought++
		}
	}
	left, err := u.moves.Remove(folders, list.Files)
	if err != nil {
		return LetGo{}, err
	}
	if len(left) > 0 {
		return LetGo{Refusal: fmt.Sprintf("Something wrote in the old folder just now, so what it wrote is still there: %s. Try again once nothing works in this project.", some(left))}, nil
	}
	for _, folder := range plan.move.Beside {
		if err := u.moves.Unlink(folder); err != nil {
			return LetGo{}, err
		}
	}
	return gone, u.moves.Forget(project)
}
