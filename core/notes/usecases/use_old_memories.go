package usecases

import (
	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// OldMemories is how going back to the folder that Claude had for a project's memories went.
type OldMemories struct {
	// Now is the folder that Claude uses again.
	Now string
	// Brought counts the memories written with the notes since, which came along.
	Brought int
	// Left are the memories that changed meanwhile, so that they are still with the notes.
	Left []string
	// Others are the settings files that name another folder by now, so qbs left them alone.
	Others []string
	// Refusal says why nothing was done, or "".
	Refusal string
}

// UseOldMemoriesUseCase puts Claude's settings for a project back as they were.
type UseOldMemoriesUseCase struct {
	disk   notes.Disk
	moves  notes.Moves
	claude notes.ClaudeSettings
}

// NewUseOldMemoriesUseCase returns the use case over disk, claude and moves, which are those of
// memories.
func NewUseOldMemoriesUseCase(disk notes.Disk, moves notes.Moves, claude notes.ClaudeSettings) UseOldMemoriesUseCase {
	return UseOldMemoriesUseCase{disk, moves, claude}
}

// Execute goes back for the project whose code is in the folder project. The memories are copied
// to where Claude keeps them without qbs's change, also when that folder was deleted meanwhile.
// Only then the settings are put back, and the copies go. What was with the notes before stays there.
func (u UseOldMemoriesUseCase) Execute(project string) (OldMemories, error) {
	defer u.moves.Hold(project)()
	plan, err := planMemories(u.disk, u.moves, u.claude, project)
	if err != nil {
		return OldMemories{}, err
	}
	if !plan.back {
		return OldMemories{Refusal: "Claude keeps them where it did before qbs, so there is nothing to put back."}, nil
	}
	back := OldMemories{Now: plan.own.Dir}
	var list notes.Listing
	if plan.move.Beside == nil && !u.disk.Same(plan.own.Dir, plan.home) { // one for all projects
		plan.move.Beside, plan.move.Files = notes.Folders{shared.Memory: plan.own.Dir}, map[string]notes.Copied{}
		// What was with the notes before the move is remembered, and stays there.
		was, known, err := u.moves.Remember(project)
		if err != nil {
			return OldMemories{}, err
		}
		if known && was.Home == plan.move.Home && was.Beside[shared.Memory] == plan.own.Dir {
			plan.move, plan.known = was, true
		}
	}
	way := plan.move.Way("", true)
	if len(way.From) > 0 {
		if refusal := changed(u.moves, plan.move); refusal != "" {
			return OldMemories{Refusal: refusal}, nil
		}
		if !plan.known {
			if err := u.moves.Begin(project, plan.move); err != nil {
				return OldMemories{}, err
			}
		}
		before := map[string]string{}
		for path, copied := range plan.move.Files {
			before[path] = copied.New
		}
		list, _, err = bring(u.moves, project, way, plan.move.Files, true, true)
		if refusal, err := refused(err); refusal != "" || err != nil {
			return OldMemories{Refusal: refusal}, err
		}
		for path, file := range list.Files {
			if file.Sum != before[path] {
				back.Brought++
			}
			if plan.move.Files[path].Before {
				delete(list.Files, path)
			}
		}
	}
	if back.Others, err = u.claude.Restore(project); err != nil || len(way.From) == 0 {
		return back, err
	}
	left, err := u.moves.Remove(way.From, list.Files)
	if err != nil {
		return back, err
	}
	for _, path := range left {
		if !plan.move.Files[path].Before {
			back.Left = append(back.Left, path)
		}
	}
	return back, u.moves.Forget(project)
}
