package usecases

import (
	"fmt"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// LetOldMemoriesGoInput says which old memories may go. Its fields are those of
// LetOldNotesGoInput, for memories.
type LetOldMemoriesGoInput struct {
	// Project is the folder of the project's code.
	Project string
	// Missing are the memories that the user knows are not with the notes any more, so that
	// they go for good. With AllMissing, that is every one.
	Missing    []string
	AllMissing bool
}

// LetOldMemoriesGoUseCase deletes the folder that a project's memories were copied from.
type LetOldMemoriesGoUseCase struct {
	disk   notes.Disk
	moves  notes.Moves
	claude notes.ClaudeSettings
}

// NewLetOldMemoriesGoUseCase returns the use case over disk, claude and moves, which are those
// of memories.
func NewLetOldMemoriesGoUseCase(disk notes.Disk, moves notes.Moves, claude notes.ClaudeSettings) LetOldMemoriesGoUseCase {
	return LetOldMemoriesGoUseCase{disk, moves, claude}
}

// Execute deletes the old folder of a project's memories. What something still wrote there is
// copied to the notes first. Of a link only the link goes. There is still a way back.
func (u LetOldMemoriesGoUseCase) Execute(in LetOldMemoriesGoInput) (LetGo, error) {
	defer u.moves.Hold(in.Project)()
	plan, err := planMemories(u.disk, u.moves, u.claude, in.Project)
	if err != nil {
		return LetGo{}, err
	}
	old := plan.move.Beside[shared.Memory]
	if plan.state != notes.WithNotes || old == "" || !plan.known || !u.disk.HasNotes(old, in.Project) {
		return LetGo{Refusal: "There is no old folder to delete."}, nil
	}
	if len(plan.others) > 0 {
		return LetGo{Refusal: fmt.Sprintf("Claude has the old folder for %s too, so what is in it can be theirs. qbs does not delete it.", strings.Join(plan.others, ", "))}, nil
	}
	if refusal := changed(u.moves, plan.move); refusal != "" {
		return LetGo{Refusal: refusal}, nil
	}
	gone, err := letGo(u.moves, LetOldNotesGoInput(in), plan.move, plan.move.Way("", false))
	if err != nil || gone.Refusal != "" {
		return gone, err
	}
	return gone, u.moves.Unlink(old)
}
