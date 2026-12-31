package usecases

import (
	"maps"
	"slices"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// KeptMemories is how keeping a project's memories with its notes went.
type KeptMemories struct {
	// Home is the folder they are in now.
	Home string
	// Compared counts the files that are the same in both places.
	Compared int
	// Settings are the lines that were put in Claude's settings.
	Settings []notes.Setting
	// Others are other folders of code whose memories can be among them.
	Others []string
	// Refusal says why nothing was changed, or "".
	Refusal string
}

// KeepMemoriesUseCase has Claude keep what it remembers about a project with the project's
// notes.
type KeepMemoriesUseCase struct {
	disk   notes.Disk
	moves  notes.Moves
	claude notes.ClaudeSettings
	// unasked says that nobody is shown what is copied.
	unasked bool
	// fresh says that the project was only just made, so that nothing is its yet.
	fresh bool
}

// NewKeepMemoriesUseCase returns the use case over disk, claude and moves, which are those of
// memories. unasked says that nobody is shown what it copies, as where it is one step of more: it
// then copies nothing from a folder that can hold another project's memories, and only has Claude
// keep them with the notes from now on.
func NewKeepMemoriesUseCase(disk notes.Disk, moves notes.Moves, claude notes.ClaudeSettings, unasked bool) KeepMemoriesUseCase {
	return KeepMemoriesUseCase{disk: disk, moves: moves, claude: claude, unasked: unasked}
}

// NewKeepMemoriesOfNewProjectUseCase returns the use case for a project that was only just made.
// It has nothing yet: what Claude's own folder holds for its path is another's, such as that of a
// deleted project that was there, so none of it is copied. Claude only keeps what it remembers
// with the notes from now on.
func NewKeepMemoriesOfNewProjectUseCase(disk notes.Disk, moves notes.Moves, claude notes.ClaudeSettings) KeepMemoriesUseCase {
	return KeepMemoriesUseCase{disk: disk, moves: moves, claude: claude, unasked: true, fresh: true}
}

// Execute copies the memories of the project whose code is in the folder project, compares them,
// and only then has Claude's settings name the new folder, so that one that is cut off leaves the
// old place in use. The old folder stays. Done again, it brings what a session that ran meanwhile
// still wrote there, and changes the settings of worktrees that came later.
func (u KeepMemoriesUseCase) Execute(project string) (KeptMemories, error) {
	defer u.moves.Hold(project)()
	plan, err := planMemories(u.disk, u.moves, u.claude, project)
	if err != nil || plan.refusal != "" {
		return KeptMemories{Refusal: plan.refusal}, err
	}
	if plan.state == notes.NoPlace {
		if u.fresh { // an earlier try left the notes with the code, where they can stay
			return KeptMemories{}, nil
		}
		return KeptMemories{Refusal: "The project's notes are with its code. Move them to the notes folder first."}, nil
	}
	kept := KeptMemories{Home: plan.home, Settings: plan.settings, Others: plan.others}
	first := plan.state == notes.InOwnFolder
	way := plan.move.Way("", false)
	apart := u.fresh || u.unasked && len(plan.others) > 0
	copies := len(way.From) > 0 && !apart
	if apart && first && !plan.known && len(way.From) > 0 {
		err := u.leave(project, plan.move)
		if refusal, err := refused(err); refusal != "" || err != nil {
			return KeptMemories{Refusal: refusal}, err
		}
	}
	if copies {
		if first {
			refusal, err := MoveNotesUseCase{u.disk, u.moves}.clash(way, plan.move.Files)
			if why, err := refused(err); refusal+why != "" || err != nil {
				return KeptMemories{Refusal: refusal + why}, err
			}
		}
		if !plan.known {
			if err := u.moves.Begin(project, plan.move); err != nil {
				return KeptMemories{}, err
			}
		}
		old, _, err := bring(u.moves, project, way, plan.move.Files, false, first)
		if refusal, err := refused(err); refusal != "" || err != nil {
			return KeptMemories{Refusal: refusal}, err
		}
		kept.Compared = len(old.Files)
		if err := u.moves.MakeFolders(way.To, old.Folders); err != nil {
			return KeptMemories{}, err
		}
	}
	if err := u.moves.MakeFolders(notes.Folders{shared.Memory: plan.home}, []string{shared.Memory}); err != nil {
		return KeptMemories{}, err
	}
	err = u.claude.Point(project, plan.home)
	if refusal, err := refused(err); refusal != "" || err != nil {
		return KeptMemories{Refusal: refusal}, err
	}
	if copies && first {
		// What was written while the settings were, comes too. What this misses, and anything
		// later, comes when the old folder goes.
		_, _, _ = bring(u.moves, project, way, plan.move.Files, false, false)
	}
	return kept, nil
}

// leave remembers, of a folder that nothing is copied from, what is in it and what is with the
// notes now. Only what is written there later then counts as new, and going back takes none of
// these notes there.
func (u KeepMemoriesUseCase) leave(project string, move notes.Move) error {
	old, with, err := both(u.moves, move.Way("", false), move.Files)
	if err != nil {
		return err
	}
	left := map[string]notes.Copied{}
	for path, file := range old.Files {
		left[path] = notes.Copied{Path: path, Old: file.Sum, Size: file.Size, Changed: file.Changed}
	}
	for path, file := range with.Files {
		one := left[path]
		one.Path, one.New, one.Before = path, file.Sum, true
		left[path] = one
	}
	if err := u.moves.Begin(project, move); err != nil {
		return err
	}
	return u.moves.Keep(project, slices.Collect(maps.Values(left))...)
}
