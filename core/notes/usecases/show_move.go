package usecases

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShownMove is where a project's notes are and what moving them, or letting the old folder go,
// is about.
type ShownMove struct {
	State notes.State
	// Home is the project's folder in the notes folder, there or not.
	Home string
	// Beside are the folders beside the code with notes or a link to them, and Links says
	// where those of them that are links lead.
	Beside []string
	Links  map[string]string
	// Files and Bytes count what is in Beside, without what is at Home already.
	Files int
	Bytes int64
	// Here counts the files that are at Home already, by a link.
	Here int
	// Tracked counts the files that the project's Git keeps.
	Tracked int
	// Working says that a session may work in the project now. Last is when it last wrote.
	Working bool
	Last    time.Time
	// CutOff says that an earlier move, or the way back, was not finished.
	CutOff bool
	// Changed are the notes that something wrote in the old folder after the move.
	Changed []string
	// Missing are the notes in the old folder that are not in the notes folder any more,
	// since someone deleted or renamed them there.
	Missing []string
	// Refusal says why nothing can be done, or "".
	Refusal string
}

// ShowMoveUseCase looks at what moving a project's notes would do. It changes nothing.
type ShowMoveUseCase struct {
	disk  notes.Disk
	moves notes.Moves
	now   func() time.Time
}

// NewShowMoveUseCase returns the use case over disk and moves, at the time now returns.
func NewShowMoveUseCase(disk notes.Disk, moves notes.Moves, now func() time.Time) ShowMoveUseCase {
	return ShowMoveUseCase{disk, moves, now}
}

// Execute looks at the project whose code is in the folder project.
func (u ShowMoveUseCase) Execute(project string) (ShownMove, error) {
	shown, err := u.look(project)
	if refusal, err := refused(err); refusal != "" || err != nil {
		shown.Refusal = refusal
		return shown, err
	}
	return shown, nil
}

func (u ShowMoveUseCase) look(project string) (ShownMove, error) {
	plan, err := planned(u.disk, u.moves, project)
	shown := ShownMove{State: plan.state, Home: plan.move.Home, CutOff: plan.known && plan.state == notes.WithCode, Refusal: plan.refusal, Links: map[string]string{}}
	if err != nil || plan.state == notes.NoNotes || plan.state == notes.InNotes {
		return shown, err
	}
	for _, kind := range shared.NoteFolders {
		if folder := plan.move.Beside[kind]; u.moves.Linked(folder) {
			shown.Beside, shown.Links[folder] = append(shown.Beside, folder), u.moves.Leads(folder)
		} else if u.disk.HasNotes(folder, project) {
			shown.Beside = append(shown.Beside, folder)
		}
	}
	old, err := u.moves.List(plan.move.Way(project, false), false)
	if err != nil {
		return shown, err
	}
	here, err := u.moves.List(inPlace(plan.move), false)
	if err != nil {
		return shown, err
	}
	if plan.state == notes.WithCode {
		way := plan.move.Way(project, false)
		if err := u.moves.Room(way.To, slices.Collect(maps.Keys(old.Files)), old.Folders); err != nil {
			return shown, err
		}
	}
	shown.Files, shown.Here = len(old.Files), len(here.Files)
	shown.Last = u.moves.Worked(project)
	looksChanged := false
	for path, file := range old.Files {
		shown.Bytes += file.Size
		if file.Changed.After(shown.Last) {
			shown.Last = file.Changed
		}
		looksChanged = looksChanged || !file.Same(plan.move.Files[path])
	}
	if plan.state == notes.OldKept {
		way := plan.move.Way(project, false)
		if looksChanged { // reading them takes longer, and says more
			if old, err = u.moves.List(way, true); err != nil {
				return shown, err
			}
		}
		now, err := u.moves.List(notes.Way{From: way.To}, false)
		if err != nil {
			return shown, err
		}
		respell(u.moves, way.From, old.Files, plan.move.Files)
		respell(u.moves, way.To, old.Files, now.Files)
		for path, file := range old.Files {
			copied := plan.move.Files[path]
			if !looksChanged {
				file.Sum = copied.Old
				old.Files[path] = file
			}
			if file.Sum != copied.Old {
				shown.Changed = append(shown.Changed, path)
			}
		}
		shown.Missing = notes.MissingNotes(old.Files, now.Files, plan.move.Files)
	}
	for _, file := range here.Files {
		if file.Changed.After(shown.Last) {
			shown.Last = file.Changed
		}
	}
	slices.Sort(shown.Changed)
	shown.Working = notes.Working(shown.Last, u.now())
	shown.Tracked = u.moves.Tracked(project, plan.move.Way(project, false).From)
	return shown, nil
}

// plan is where a project's notes are and where they belong.
type plan struct {
	state notes.State
	move  notes.Move
	// known says that qbs remembers move.
	known   bool
	refusal string
}

// inPlace is the way of the notes that are in the notes folder already, whose links alone
// change.
func inPlace(move notes.Move) notes.Way {
	at := notes.Folders{}
	for _, kind := range move.Linked {
		at[kind] = filepath.Join(move.Home, kind)
	}
	return notes.Way{From: at, To: at, Links: notes.NewLinks(move.Beside, "")}
}

// planned looks where the notes of project are, and where they would go.
func planned(disk notes.Disk, moves notes.Moves, project string) (plan, error) {
	move, known, err := moves.Remember(project)
	if err != nil {
		return plan{}, err
	}
	homes, err := disk.Homes(filepath.Base(project))
	if err != nil {
		return plan{}, err
	}
	if home := notes.Settled(homes, func(code string) bool { return disk.Same(code, project) }); home != "" {
		found := plan{state: notes.InNotes, move: move, known: known}
		if known && disk.Same(move.Home, home) {
			for _, folder := range move.Beside {
				if moves.Linked(folder) || disk.HasNotes(folder, project) {
					found.state = notes.OldKept
				}
			}
		}
		found.move.Home = home
		return found, nil
	}
	folders := notes.Folders{}
	there := false
	for _, kind := range shared.NoteFolders {
		at := notes.BesideCode(disk, project, kind)
		folders[kind] = at.Path
		there = there || at.There
		if !at.There && moves.Linked(at.Path) {
			return plan{state: notes.WithCode, refusal: fmt.Sprintf("%s is a link that leads to no folder of notes now. Bring back what it leads to, or remove it.", at.Path)}, nil
		}
	}
	places, err := moves.Places(filepath.Base(project))
	if err != nil || !there {
		return plan{state: notes.NoNotes}, err
	}
	// Notes that are in a notes folder already, by links, stay in that one.
	home := places[0]
	if i := slices.IndexFunc(places, func(place string) bool {
		return slices.ContainsFunc(shared.NoteFolders, func(kind string) bool {
			return moves.Linked(folders[kind]) && disk.Same(folders[kind], filepath.Join(place, kind))
		})
	}); i >= 0 {
		home = places[i]
	}
	found := plan{state: notes.WithCode, known: known, move: notes.Move{Home: home, Beside: folders, Leads: map[string]string{"": moves.Leads(home)}, Files: move.Files}}
	for _, kind := range shared.NoteFolders {
		to := filepath.Join(home, kind)
		if moves.Linked(folders[kind]) && disk.Same(folders[kind], to) {
			found.move.Linked = append(found.move.Linked, kind)
			continue
		}
		if at := moves.Leads(folders[kind]); at != "" {
			found.move.Leads[kind] = at
		}
		if moves.Linked(to) {
			found.refusal = fmt.Sprintf("%s is a link, and qbs puts notes only in a folder of its own. Remove the link first.", to)
		}
		if moves.Within(to, project) {
			found.refusal = fmt.Sprintf("%s is inside the project's own folder, so the notes would not leave it. Remove it if it is a link, or choose another notes folder in Setup.", to)
		}
	}
	if !known || !samePlace(move, found.move) {
		found.move.Files = map[string]notes.Copied{}
	}
	if found.refusal == "" {
		found.refusal = overlap(moves, found.move)
	}
	for _, at := range homes {
		if disk.Same(at.Dir, home) && at.Code != "" && !disk.Same(at.Code, project) {
			found.refusal = fmt.Sprintf("The notes in %s are of a project whose code is in %s. If that is this one, change code: in its %s.", home, at.Code, shared.NotesCard)
		}
	}
	if refusal := notes.LooseNamed(project); refusal != "" {
		found.refusal = refusal
	}
	if found.refusal == "" {
		var loose []string
		loose, err = moves.LooseIn(home)
		found.refusal = notes.Hidden(home, loose)
	}
	if found.refusal == "" && err == nil {
		found.refusal, err = renamed(disk, moves, project, found.move)
	}
	return found, err
}

// renamed is what notes.LeftBehind says of the folders of the notes folders, for a move of the
// notes of project.
func renamed(disk notes.Disk, moves notes.Moves, project string, move notes.Move) (string, error) {
	moved, err := moves.Moved()
	if err != nil {
		return "", err
	}
	var names []string
	refusal, err := notes.LeftBehind(disk, project, move.Home, disk.Last(project), moved, func(dir string) (bool, error) {
		if names == nil {
			old, err := moves.List(move.Way(project, false), false)
			if err != nil {
				return false, err
			}
			names = notes.Telling(old.Files)
		}
		folders := notes.Folders{}
		for _, kind := range shared.NoteFolders {
			folders[kind] = filepath.Join(dir, kind)
		}
		return moves.Holds(folders, names), nil
	})
	if err != nil {
		return refused(err)
	}
	return refusal, nil
}

func samePlace(a, b notes.Move) bool {
	for kind, folder := range b.Beside {
		if a.Beside[kind] != folder {
			return false
		}
	}
	return a.Home == b.Home && slices.Equal(a.Linked, b.Linked) && maps.Equal(a.Leads, b.Leads)
}

// overlap says which folder of notes that were copied is inside its copy or the other way round,
// since to delete one would then delete the other, or "".
func overlap(moves notes.Moves, move notes.Move) string {
	way := move.Way("", false)
	for _, from := range way.From {
		for _, to := range way.To {
			if moves.Within(from, to) || moves.Within(to, from) {
				return fmt.Sprintf("%s and %s are not two folders of their own, since one is in the other. Nothing was changed.", from, to)
			}
		}
	}
	return ""
}

// changed says which folder of a move is not what it was then, so that nothing is written or
// deleted where a link that came later leads, or "".
func changed(moves notes.Moves, move notes.Move) string {
	way := move.Way("", false)
	if at := moves.Leads(move.Home); at != move.Leads[""] {
		return fmt.Sprintf("%s does not lead where it led when the notes were moved. Nothing was changed.", move.Home)
	}
	for kind, folder := range way.From {
		if moves.Linked(way.To[kind]) {
			return fmt.Sprintf("%s is a link now. Nothing was changed. Look at what it is, and remove it.", way.To[kind])
		}
		if at := moves.Leads(folder); at != "" && at != move.Leads[kind] {
			return fmt.Sprintf("%s is a link now that leads somewhere else than when the notes were moved. Nothing was changed. Look at what it is, and remove it.", folder)
		}
	}
	for _, kind := range move.Linked {
		if folder := move.Beside[kind]; !moves.Linked(folder) && moves.Within(folder, folder) {
			return fmt.Sprintf("%s was a link to the notes folder when the notes were moved and is a folder of its own now. Nothing was changed. Put what is in it with your notes, and remove it.", folder)
		}
	}
	return overlap(moves, move)
}
