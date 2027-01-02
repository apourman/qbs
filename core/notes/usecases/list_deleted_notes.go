package usecases

import notes "github.com/apourman/qbs/core/notes/domain"

// DeletedNotes are the notes of a project that are gone, the latest first, and the files of
// which qbs could not bring back what they are now.
type DeletedNotes struct {
	List  []notes.Deleted
	Large []notes.Large
}

// ListDeletedNotesUseCase lists them.
type ListDeletedNotesUseCase struct{ history notes.History }

// NewListDeletedNotesUseCase returns the use case over history.
func NewListDeletedNotesUseCase(history notes.History) ListDeletedNotesUseCase {
	return ListDeletedNotesUseCase{history}
}

// Execute takes in every note first, so that one deleted this moment is there too.
func (u ListDeletedNotesUseCase) Execute() (DeletedNotes, error) {
	large, err := u.history.KeepAll()
	if err != nil {
		return DeletedNotes{}, err
	}
	list, err := u.history.Deleted()
	return DeletedNotes{list, large}, err
}
