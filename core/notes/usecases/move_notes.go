package usecases

import (
	"errors"
	"fmt"
	"slices"
	"strings"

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
	if refusal != "" || err != nil {
		return MovedNotes{Refusal: refusal}, err
	}
	if len(plan.move.Files) == 0 {
		if err := u.moves.Begin(project, plan.move); err != nil {
			return MovedNotes{}, err
		}
	}
	old, err := bring(u.moves, project, way, plan.move.Files, false, true)
	if err != nil {
		return MovedNotes{}, err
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
	if err != nil {
		return MovedNotes{}, err
	}
	moved.Here, moved.Relinked = here, moved.Relinked+relinked
	if err := u.moves.PutHere(plan.move.Home, project, true); err != nil {
		return MovedNotes{}, err
	}
	// What was written while the card was, comes too. What this misses, and anything later,
	// comes when the old folder goes.
	_, _ = bring(u.moves, project, way, plan.move.Files, false, false)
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
	return fmt.Sprintf("The notes folder has other versions of these notes already: %s. Rename or remove those first.", some(taken)), nil
}

// relink changes the links in notes that stay where they are.
func (u MoveNotesUseCase) relink(way notes.Way) (files, relinked int, err error) {
	list, err := u.moves.List(way, true)
	for path, file := range list.Files {
		if err == nil && !file.Link && file.Sum != file.After {
			relinked++
			err = u.moves.Copy(way, notes.Step{Path: path, File: file, To: path, Over: file.Sum})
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
// more to copy, and returns what that look found where the notes come from. It keeps was, what
// is remembered of project, up to date.
func bring(moves notes.Moves, project string, way notes.Way, was map[string]notes.Copied, back, whole bool) (notes.Listing, error) {
	keep := func(copied ...notes.Copied) error {
		for _, one := range copied {
			was[one.Path] = one
		}
		return moves.Keep(project, copied...)
	}
	var left, copied []string
	for range tries {
		from, to, err := both(moves, way)
		if err != nil {
			return from, err
		}
		if whole && !back {
			if err := settle(moves, way, from, to, was, keep); err != nil {
				return from, err
			}
		}
		steps, agree := notes.Bring(from.Files, to.Files, was, back, whole)
		if len(agree) > 0 {
			if err := keep(agree...); err != nil {
				return from, err
			}
		}
		if len(steps) == 0 {
			return from, moves.Flush(way.To, copied)
		}
		left = nil
		for _, step := range steps {
			left = append(left, step.Path)
			coming := was[step.To]
			coming.Path, coming.Coming = step.To, step.File.After
			if err := keep(coming); err != nil {
				return from, err
			}
			err := moves.Copy(way, step)
			if errors.Is(err, notes.ErrMoving) {
				continue // the next look finds what it is now
			}
			if err != nil {
				return from, fmt.Errorf("%s: %w", step.Path, err)
			}
			arrived := step.File
			arrived.Sum = arrived.After
			copied = append(copied, step.To)
			now := []notes.Copied{notes.NewCopied(step.To, step.File, arrived, back)}
			if step.To != step.Path { // both versions are there now
				now = append(now, notes.NewCopied(step.Path, step.File, to.Files[step.Path], back))
			}
			if err := keep(now...); err != nil {
				return from, err
			}
		}
	}
	return notes.Listing{}, fmt.Errorf("after %d tries these notes were still not the same in both places: %s. Nothing was switched or deleted; try again once nothing writes in them", tries, some(left))
}

// settle takes away what an earlier try copied of notes that are gone since, and remembers
// which notes were at the end of way before.
func settle(moves notes.Moves, way notes.Way, from, to notes.Listing, was map[string]notes.Copied, keep func(...notes.Copied) error) error {
	gone := map[string]notes.File{}
	var kept []notes.Copied
	for path, file := range to.Files {
		if _, still := from.Files[path]; still {
			continue
		}
		copied := was[path]
		switch {
		case copied.Old != "" && file.Sum == copied.New, copied.Coming != "" && file.Sum == copied.Coming:
			gone[path] = file
			kept = append(kept, notes.Copied{Path: path})
		case copied.New != file.Sum:
			kept = append(kept, notes.Copied{Path: path, New: file.Sum})
		}
	}
	if len(kept) == 0 {
		return nil
	}
	if len(gone) > 0 {
		if _, err := moves.Remove(way.To, gone); err != nil {
			return err
		}
	}
	return keep(kept...)
}

// some names a few of paths, and how many more there are.
func some(paths []string) string {
	const few = 3
	slices.Sort(paths)
	if len(paths) <= few {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:few], ", "), len(paths)-few)
}
