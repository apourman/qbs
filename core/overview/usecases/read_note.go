package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ReadNoteInput names a note in a project, or in overview.Loose, with Path as in
// overview.Note.
type ReadNoteInput struct{ Project, Path string }

// ReadNoteUseCase returns one note with its text.
type ReadNoteUseCase struct{ store overview.Store }

// NewReadNoteUseCase returns the use case over store.
func NewReadNoteUseCase(store overview.Store) ReadNoteUseCase { return ReadNoteUseCase{store} }

// Execute returns the note, or an error matching fs.ErrNotExist.
func (u ReadNoteUseCase) Execute(input ReadNoteInput) (overview.Note, error) {
	project, err := find(u.store, input.Project)
	if err != nil {
		return overview.Note{}, err
	}
	return u.store.Note(project, input.Path)
}

// find returns the project called name, or what stands for the notes of none.
func find(store overview.Store, name string) (overview.Project, error) {
	if name == overview.Loose {
		return overview.Project{Name: name}, nil
	}
	projects, err := store.Projects()
	if err != nil {
		return overview.Project{}, err
	}
	return overview.Find(projects, name)
}
