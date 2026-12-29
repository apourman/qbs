package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ReadNoteInput names a note in a project, with Path as in overview.Note.
type ReadNoteInput struct{ Project, Path string }

// ReadNoteUseCase returns one note with its text.
type ReadNoteUseCase struct{ store overview.Store }

// NewReadNoteUseCase returns the use case over store.
func NewReadNoteUseCase(store overview.Store) ReadNoteUseCase { return ReadNoteUseCase{store} }

// Execute returns the note, or an error matching fs.ErrNotExist.
func (u ReadNoteUseCase) Execute(input ReadNoteInput) (overview.Note, error) {
	projects, err := u.store.Projects()
	if err != nil {
		return overview.Note{}, err
	}
	project, err := overview.Find(projects, input.Project)
	if err != nil {
		return overview.Note{}, err
	}
	return u.store.Note(project, input.Path)
}
