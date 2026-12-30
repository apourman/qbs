package usecases

import (
	"errors"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// Versions is what a note was, the latest first. When it is there and Refusal is "", the
// first is the note as it is.
type Versions struct {
	List []notes.Past
	// Refusal is why the note as it is now is not among them, or "".
	Refusal notes.Refusal
}

// ListVersionsUseCase lists the versions of a note.
type ListVersionsUseCase struct{ history notes.History }

// NewListVersionsUseCase returns the use case over history.
func NewListVersionsUseCase(history notes.History) ListVersionsUseCase {
	return ListVersionsUseCase{history}
}

// Execute lists them for the note at path, which may be gone. It takes the note in first, so
// that a change of this moment is there too.
func (u ListVersionsUseCase) Execute(path string) (Versions, error) {
	_, err := u.history.Keep(path)
	var versions Versions
	if errors.Is(err, notes.ErrTooBig) {
		versions.Refusal = notes.TooBigToKeep
	} else if err != nil {
		return versions, err
	}
	versions.List, err = u.history.Of(path)
	return versions, err
}
