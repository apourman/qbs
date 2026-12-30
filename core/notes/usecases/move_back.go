package usecases

import notes "github.com/apourman/qbs/core/notes/domain"

// MovedBack is how going back to the old folder went.
type MovedBack struct {
	// Brought counts the notes written since the move that came along.
	Brought int
	// Left are the notes that changed meanwhile, so that they are still in the notes folder.
	Left []string
	// Refusal says why nothing was done, or "".
	Refusal string
}

// MoveBackUseCase has a project use its old folder of notes again.
type MoveBackUseCase struct {
	disk  notes.Disk
	moves notes.Moves
}

// NewMoveBackUseCase returns the use case over disk and moves.
func NewMoveBackUseCase(disk notes.Disk, moves notes.Moves) MoveBackUseCase {
	return MoveBackUseCase{disk, moves}
}

// Execute goes back for the project whose code is in the folder project. What was written in
// the notes folder since the move is copied to the old folder first. Only then the card no
// longer says that the notes are there, and the copies go.
func (u MoveBackUseCase) Execute(project string) (MovedBack, error) {
	plan, err := planned(u.disk, u.moves, project)
	if err != nil {
		return MovedBack{}, err
	}
	if plan.state != notes.OldKept {
		return MovedBack{Refusal: "There is no old folder to go back to."}, nil
	}
	way := plan.move.Way(project, true)
	before := map[string]string{}
	for path, copied := range plan.move.Files {
		before[path] = copied.New
	}
	list, err := bring(u.moves, project, way, plan.move.Files, true, true)
	if err != nil {
		return MovedBack{}, err
	}
	if err := u.moves.PutHere(plan.move.Home, project, false); err != nil {
		return MovedBack{}, err
	}
	var back MovedBack
	for path, file := range list.Files {
		if file.Sum != before[path] {
			back.Brought++
		}
		if plan.move.Files[path].Old == "" { // it was there before the move
			delete(list.Files, path)
		}
	}
	left, err := u.moves.Remove(way.From, list.Files)
	if err != nil {
		return back, err
	}
	for _, path := range left {
		if plan.move.Files[path].Old != "" || plan.move.Files[path].New == "" {
			back.Left = append(back.Left, path)
		}
	}
	return back, u.moves.Forget(project)
}
