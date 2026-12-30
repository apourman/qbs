package usecases

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// MovedNotes is how moving a project's notes went.
type MovedNotes struct {
	// Home is where they are now.
	Home string
	// Compared counts the files that were compared, each the same as its old one but for
	// links in Relinked of them.
	Compared, Relinked int
	// Here counts the files that were there already.
	Here int
	// Refusal says why nothing was moved, or "".
	Refusal string
}

// MoveNotesUseCase moves a project's notes from beside its code to the notes folder.
type MoveNotesUseCase struct {
	disk  notes.Disk
	moves notes.Moves
}

// NewMoveNotesUseCase returns the use case over disk and moves.
func NewMoveNotesUseCase(disk notes.Disk, moves notes.Moves) MoveNotesUseCase {
	return MoveNotesUseCase{disk, moves}
}

// Execute moves the notes of the project whose code is in the folder project. It copies them,
// compares every file, and only then has the card say where they are, so that until its last
// step the old notes are the ones in use. The old folder stays.
func (u MoveNotesUseCase) Execute(project string) (MovedNotes, error) {
	defer u.moves.Hold(project)()
	plan, err := planned(u.disk, u.moves, project)
	if err != nil {
		return MovedNotes{}, err
	}
	if plan.refusal == "" && plan.state != notes.WithCode {
		plan.refusal = "This project has no notes beside its code to move."
	}
	if plan.refusal != "" {
		return MovedNotes{Refusal: plan.refusal}, nil
	}
	way := plan.move.Way(project, false)
	refusal, err := u.clash(way, plan.move.Files)
	if refusal == "" {
		refusal, err = refused(err)
	}
	if refusal != "" || err != nil {
		return MovedNotes{Refusal: refusal}, err
	}
	if len(plan.move.Files) == 0 {
		if err := u.moves.Begin(project, plan.move); err != nil {
			return MovedNotes{}, err
		}
	}
	old, _, err := bring(u.moves, project, way, plan.move.Files, false, true)
	if refusal, err := refused(err); refusal != "" || err != nil {
		return MovedNotes{Refusal: refusal}, err
	}
	if err := u.moves.MakeFolders(way.To, old.Folders); err != nil {
		return MovedNotes{}, err
	}
	moved := MovedNotes{Home: plan.move.Home, Compared: len(old.Files)}
	for _, file := range old.Files {
		if file.Sum != file.After {
			moved.Relinked++
		}
	}
	here, relinked, err := u.relink(inPlace(plan.move))
	if refusal, err := refused(err); refusal != "" || err != nil {
		return MovedNotes{Refusal: refusal}, err
	}
	moved.Here, moved.Relinked = here, moved.Relinked+relinked
	if err := u.moves.PutHere(plan.move.Home, project, true); err != nil {
		return MovedNotes{}, err
	}
	// What was written while the card was, comes too. What this misses, and anything later,
	// comes when the old folder goes.
	_, _, _ = bring(u.moves, project, way, plan.move.Files, false, false)
	return moved, nil
}

// clash says which files are in the way of the notes, or "".
func (u MoveNotesUseCase) clash(way notes.Way, was map[string]notes.Copied) (string, error) {
	from, to, err := both(u.moves, way)
	if err != nil {
		return "", err
	}
	steps, _ := notes.Bring(from.Files, to.Files, was, false, true)
	var taken []string
	for _, step := range steps {
		if step.To != step.Path {
			taken = append(taken, step.Path)
		}
	}
	if len(taken) == 0 {
		return "", nil
	}
	return fmt.Sprintf("The notes folder has other versions of these notes already: %s. Rename or remove those first.", notes.Some(taken)), nil
}

// relink changes the links in notes that stay where they are.
func (u MoveNotesUseCase) relink(way notes.Way) (files, relinked int, err error) {
	list, err := u.moves.List(way, true)
	for path, file := range list.Files {
		if err == nil && !file.Link && file.Sum != file.After {
			relinked++
			err = u.moves.Copy(way, notes.Step{Path: path, File: file, To: path, Over: file.Sum})
			if errors.Is(err, notes.ErrMoving) {
				err = notes.Restless(path)
			}
		}
	}
	return len(list.Files), relinked, err
}

// both lists what is at both ends of way.
func both(moves notes.Moves, way notes.Way) (from, to notes.Listing, err error) {
	if from, err = moves.List(way, true); err != nil {
		return from, to, err
	}
	to, err = moves.List(notes.Way{From: way.To, To: way.From, Links: way.Links.Back()}, true)
	return from, to, err
}

// tries is how often qbs starts over for files that change while it copies them.
const tries = 5

// bring copies what notes.Bring says until a look at every file in both places finds nothing
// more to copy, and returns what that look found in either. It keeps was, what is remembered of
// project, up to date.
func bring(moves notes.Moves, project string, way notes.Way, was map[string]notes.Copied, back, whole bool) (from, to notes.Listing, err error) {
	keep := func(copied ...notes.Copied) error {
		for i, one := range copied {
			copied[i].Before = one.Before || was[one.Path].Before
			was[one.Path] = copied[i]
		}
		return moves.Keep(project, copied...)
	}
	var left []string
	for range tries {
		if from, to, err = both(moves, way); err != nil {
			return from, to, err
		}
		if whole && !back {
			var before []notes.Copied
			for path, file := range to.Files {
				if _, known := was[path]; !known {
					before = append(before, notes.Copied{Path: path, New: file.Sum, Before: true})
				}
			}
			if len(before) > 0 {
				if err := keep(before...); err != nil {
					return from, to, err
				}
			}
		}
		steps, agree := notes.Bring(from.Files, to.Files, was, back, whole)
		if len(agree) > 0 {
			if err := keep(agree...); err != nil {
				return from, to, err
			}
		}
		if len(steps) == 0 {
			// Second versions are remembered under names of their own.
			return from, to, moves.Flush(way.To, slices.Collect(maps.Keys(was)))
		}
		left = nil
		for _, step := range steps {
			left = append(left, step.Path)
			coming := was[step.To]
			coming.Path, coming.Coming, coming.Back = step.To, step.File.After, back
			if err := keep(coming); err != nil {
				return from, to, err
			}
			var err error
			if !step.Done {
				err = moves.Copy(way, step)
			}
			if errors.Is(err, notes.ErrMoving) {
				continue // the next look finds what it is now
			}
			if err != nil {
				return from, to, fmt.Errorf("%s: %w", step.Path, err)
			}
			arrived := step.File
			arrived.Sum = arrived.After
			now := []notes.Copied{notes.NewCopied(step.To, step.File, arrived, back)}
			if step.To != step.Path { // both versions are there now
				two := notes.NewCopied(step.Path, step.File, to.Files[step.Path], back)
				two.Aside = notes.Towards(back)
				now = append(now, two)
			}
			if err := keep(now...); err != nil {
				return from, to, err
			}
		}
	}
	return from, to, notes.Restless(left...)
}

// refused takes out of err what the user can do something about.
func refused(err error) (string, error) {
	var why notes.Refused
	if errors.As(err, &why) {
		return why.Error(), nil
	}
	return "", err
}
