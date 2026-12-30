package usecases

import (
	"io/fs"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// OpenFileInput names a file in a project's folders, such as a picture in a
// note, with Path as in overview.Note.
type OpenFileInput struct{ Project, Path string }

// OpenFileUseCase opens one file as it is.
type OpenFileUseCase struct{ store overview.Store }

// NewOpenFileUseCase returns the use case over store.
func NewOpenFileUseCase(store overview.Store) OpenFileUseCase { return OpenFileUseCase{store} }

// Execute opens the file, for the caller to close.
func (u OpenFileUseCase) Execute(input OpenFileInput) (fs.File, error) {
	projects, err := u.store.Projects()
	if err != nil {
		return nil, err
	}
	project, err := overview.Find(projects, input.Project)
	if err != nil {
		return nil, err
	}
	return u.store.Open(project, input.Path)
}
