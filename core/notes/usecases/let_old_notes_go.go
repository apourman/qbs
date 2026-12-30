package usecases

import (
	"fmt"
	"slices"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// LetGo is how deleting the old folder went.
type LetGo struct {
	// Deleted counts the old files, and Brought those of them that were written after the
	// move and came to the notes folder first.
	Deleted, Brought int
	// Missing are the notes among the old ones that were not in the notes folder any more, so
	// they are gone for good.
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

// Execute deletes the old folder of the project whose code is in the folder project. What
// something still wrote there is copied to the notes folder first. Of a link only the link
// goes.
func (u LetOldNotesGoUseCase) Execute(project string) (LetGo, error) {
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
	way := plan.move.Way(project, false)
	old, now, err := both(u.moves, way)
	if err != nil {
		return LetGo{}, err
	}
	if kind := notes.OnlyCopy(old.Files, now.Files, plan.move.Files); kind != "" {
		return LetGo{Refusal: fmt.Sprintf("None of the notes from %s are in %s any more, so the old folder has the only copy and nothing was deleted. Go back to the old folder, or delete them there too if you meant to.", way.From[kind], way.To[kind])}, nil
	}
	var gone LetGo
	for path := range old.Files {
		if _, there := now.Files[path]; !there && plan.move.Files[path].Old != "" {
			gone.Missing = append(gone.Missing, path)
		}
	}
	slices.Sort(gone.Missing)
	before := map[string]string{}
	for path, copied := range plan.move.Files {
		before[path] = copied.Old
	}
	list, err := bring(u.moves, project, way, plan.move.Files, false, false)
	if refusal, err := refused(err); refusal != "" || err != nil {
		return LetGo{Refusal: refusal}, err
	}
	folders := notes.Folders{}
	for kind, folder := range way.From {
		if !u.moves.Linked(folder) {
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
	var going []notes.Copied
	for path := range list.Files {
		if copied, known := plan.move.Files[path]; known {
			copied.Going = true
			going = append(going, copied)
		}
	}
	if err := u.moves.Keep(project, going...); err != nil {
		return LetGo{}, err
	}
	left, err := u.moves.Remove(folders, list.Files)
	if err != nil {
		return LetGo{}, err
	}
	if len(left) > 0 {
		return LetGo{Refusal: fmt.Sprintf("Something wrote in the old folder just now, so what it wrote is still there: %s. Try again once nothing works in this project.", notes.Some(left))}, nil
	}
	for _, folder := range plan.move.Beside {
		if err := u.moves.Unlink(folder); err != nil {
			return LetGo{}, err
		}
	}
	return gone, u.moves.Forget(project)
}
