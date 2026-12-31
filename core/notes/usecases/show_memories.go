package usecases

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShownMemories is where Claude keeps what it remembers about a project, and what keeping it with
// the project's notes, or going back, is about.
type ShownMemories struct {
	State notes.MemoryState
	// Now is the folder they are in, and Home the one with the project's notes, there or not.
	Now, Home string
	// ForAll says that Now is one folder for all of the user's projects.
	ForAll bool
	// Unseen says that Now is not where they are: Refusal says which folder qbs leaves alone.
	Unseen bool
	// Others are other folders of code whose memories can be in the folder that they are or were
	// in, so that qbs copies it and never deletes it.
	Others []string
	// Linked says that Now leads to Home by a link, so there is nothing to copy.
	Linked bool
	// Old is the folder that they were copied from, while it is still there, or "".
	Old string
	// CanDelete says that qbs deletes Old when asked: no other folder of code has it.
	CanDelete bool
	// Files and Bytes count what is in Now or, once they are with the notes, in Old.
	Files int
	Bytes int64
	// Changed are the memories that something wrote in Old since they were copied. Missing are
	// those that are not in Home any more.
	Changed, Missing []string
	// Settings are the lines that Claude's settings need.
	Settings []notes.Setting
	// Back says that qbs can put the settings back.
	Back bool
	// Working says that a session may work in the project now. Last is when it last wrote.
	Working bool
	Last    time.Time
	// Refusal says why nothing can be done, or "".
	Refusal string
}

// ShowMemoriesUseCase looks at where Claude keeps a project's memories. It changes nothing.
type ShowMemoriesUseCase struct {
	disk   notes.Disk
	moves  notes.Moves
	claude notes.ClaudeSettings
	now    func() time.Time
}

// NewShowMemoriesUseCase returns the use case over disk, claude and moves, which are those of
// memories, at the time now returns.
func NewShowMemoriesUseCase(disk notes.Disk, moves notes.Moves, claude notes.ClaudeSettings, now func() time.Time) ShowMemoriesUseCase {
	return ShowMemoriesUseCase{disk, moves, claude, now}
}

// Execute looks at the project whose code is in the folder project.
func (u ShowMemoriesUseCase) Execute(project string) (ShownMemories, error) {
	plan, err := planMemories(u.disk, u.moves, u.claude, project)
	shown := ShownMemories{
		State: plan.state, Now: plan.now.Dir, ForAll: plan.now.ForAll, Unseen: plan.now.Unseen, Home: plan.home, Linked: plan.linked,
		Settings: plan.settings, Back: plan.back, Refusal: plan.refusal, Others: plan.others,
	}
	if err != nil || plan.state == notes.NoPlace {
		return shown, err
	}
	shown.Last = u.moves.Worked(project)
	if from := plan.move.Beside[shared.Memory]; from != "" {
		old, err := u.moves.List(plan.move.Way("", false), true)
		if refusal, err := refused(err); refusal != "" || err != nil {
			shown.Refusal = refusal
			return shown, err
		}
		shown.Files = len(old.Files)
		for path, file := range old.Files {
			shown.Bytes += file.Size
			if file.Changed.After(shown.Last) {
				shown.Last = file.Changed
			}
			if plan.state == notes.WithNotes && file.Sum != plan.move.Files[path].Old {
				shown.Changed = append(shown.Changed, path)
			}
		}
		slices.Sort(shown.Changed)
		if plan.state == notes.WithNotes && u.disk.HasNotes(from, project) {
			now, err := u.moves.List(notes.Way{From: notes.Folders{shared.Memory: plan.home}}, false)
			if err != nil {
				return shown, err
			}
			shown.Old, shown.Missing = from, notes.MissingNotes(old.Files, now.Files, plan.move.Files)
			shown.CanDelete = len(plan.others) == 0
		}
	}
	shown.Working = notes.Working(shown.Last, u.now())
	return shown, nil
}

// memoryPlan is where Claude keeps a project's memories and where they belong.
type memoryPlan struct {
	state    notes.MemoryState
	now, own notes.Kept
	// home is the folder for them with the project's notes.
	home string
	// back says that Claude would keep them elsewhere without what qbs changed.
	back bool
	// move is from the folder that they come or came from, if there is one apart from that of
	// the notes. known says that qbs remembers it.
	move   notes.Move
	known  bool
	linked bool
	// others is who else can have memories in the folder that move is from.
	others   []string
	settings []notes.Setting
	refusal  string
}

// planMemories looks where the memories of project are, and where they would go.
func planMemories(disk notes.Disk, moves notes.Moves, claude notes.ClaudeSettings, project string) (memoryPlan, error) {
	plan := memoryPlan{state: notes.NoPlace, now: claude.Keeps(project), own: claude.Own(project)}
	withCode := slices.ContainsFunc(shared.NoteFolders, func(kind string) bool { return notes.BesideCode(disk, project, kind).There })
	home, err := notes.InNotesFolder(disk, project, withCode)
	if err == nil && home == "" && plan.now.Dir != plan.own.Dir {
		home = filepath.Dir(plan.now.Dir) // the notes went back beside the code, and these did not
	}
	if err != nil || !disk.Same(home, home) { // the folder may be gone, or on a disk that is
		return plan, err
	}
	home = claude.Real(home)
	plan.move.Home, plan.home, plan.state = home, filepath.Join(home, shared.Memory), notes.InOwnFolder
	from := plan.now
	if plan.now.Dir == plan.home {
		plan.state, plan.back, from = notes.WithNotes, plan.own.Dir != plan.now.Dir, plan.own
		if from.ForAll { // the other projects still use it
			from.Dir = plan.home
		}
	}
	plan.linked = plan.state == notes.InOwnFolder && disk.Same(from.Dir, plan.home)
	if moves.Linked(plan.home) {
		plan.refusal = plan.home + " is a link, and qbs puts notes only in a folder of its own. Remove the link first."
		return plan, nil
	}
	if from.Dir != plan.home && !disk.Same(from.Dir, plan.home) {
		plan.move.Beside = notes.Folders{shared.Memory: from.Dir}
		plan.others = from.Others
		plan.move.Leads = map[string]string{"": moves.Leads(home)}
		if at := moves.Leads(from.Dir); at != "" {
			plan.move.Leads[shared.Memory] = at
		}
		was, known, err := moves.Remember(project)
		if err != nil {
			return plan, err
		}
		plan.known = known && samePlace(was, plan.move)
		plan.move.Files = map[string]notes.Copied{}
		if plan.known {
			plan.move.Files = was.Files
		}
		plan.refusal = overlap(moves, plan.move)
	}
	plan.settings, err = claude.Missing(project, plan.home)
	if refusal, problem := refused(err); refusal != "" || problem != nil {
		plan.refusal = strings.TrimSpace(plan.refusal + " " + refusal)
		return plan, problem
	}
	return plan, nil
}
