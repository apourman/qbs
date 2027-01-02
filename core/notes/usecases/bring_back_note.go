package usecases

import (
	"errors"
	"io/fs"
	"slices"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// BringBackNoteInput says what the note at Path is to be again. Version is the ID of a
// notes.Past, or "" for no note.
type BringBackNoteInput struct{ Path, Version string }

// BroughtBack has what the note was before, or why it is still that.
type BroughtBack struct {
	// Was is the Version that takes it back.
	Was     string
	Refusal notes.Refusal
}

// BringBackNoteUseCase makes a note what it was.
type BringBackNoteUseCase struct {
	files   notes.Files
	history notes.History
}

// NewBringBackNoteUseCase returns the use case over files, whose versions are in history.
func NewBringBackNoteUseCase(files notes.Files, history notes.History) BringBackNoteUseCase {
	return BringBackNoteUseCase{files, history}
}

// Execute brings the version back, to a path where a note had it, so that a request can put
// nothing anywhere else. It replaces only what it has kept, so that it can always be taken
// back.
func (u BringBackNoteUseCase) Execute(input BringBackNoteInput) (BroughtBack, error) {
	refused := func(refusal notes.Refusal) (BroughtBack, error) { return BroughtBack{Refusal: refusal}, nil }
	was, err := u.history.Keep(input.Path)
	if errors.Is(err, notes.ErrTooBig) {
		return refused(notes.NotKeptNow)
	} else if err != nil {
		return BroughtBack{}, err
	}
	if was == input.Version {
		return BroughtBack{Was: was}, nil
	}
	had, err := u.history.Of(input.Path)
	if err != nil {
		return BroughtBack{}, err
	}
	if !slices.ContainsFunc(had, func(past notes.Past) bool { return past.ID == input.Version }) {
		return refused(notes.NoSuchPast)
	}
	now, err := u.files.Read(input.Path)
	there := !errors.Is(err, fs.ErrNotExist)
	switch {
	case errors.Is(err, notes.ErrLinked):
		return refused(notes.Linked)
	case there && err != nil:
		return BroughtBack{}, err
	case there != (was != "") || there && notes.PastID(now) != was:
		return refused(notes.ChangedNow)
	}
	version := ""
	if there {
		version = notes.Version(now)
	}
	if input.Version == "" {
		err = u.files.Delete(input.Path, version)
	} else {
		content, failed := u.history.Read(input.Version)
		if errors.Is(failed, fs.ErrNotExist) {
			return refused(notes.NoSuchPast)
		} else if failed != nil {
			return BroughtBack{}, failed
		}
		err = u.files.Write(input.Path, content, version)
	}
	switch {
	case errors.Is(err, notes.ErrNoFolder):
		return refused(notes.NoFolder)
	case errors.Is(err, notes.ErrInProject):
		return refused(notes.NoWayBack)
	case errors.Is(err, notes.ErrChanged), errors.Is(err, fs.ErrNotExist):
		return refused(notes.ChangedNow)
	}
	return BroughtBack{Was: was}, err
}
