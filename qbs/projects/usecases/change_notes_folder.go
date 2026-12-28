package usecases

import (
	"path/filepath"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// ChangeNotesFolderUseCase changes where the notes of new projects go. Those that are
// there stay where they are.
type ChangeNotesFolderUseCase struct {
	disk     projects.Disk
	settings projects.SettingsStore
}

// NewChangeNotesFolderUseCase returns the use case over disk and settings.
func NewChangeNotesFolderUseCase(disk projects.Disk, settings projects.SettingsStore) ChangeNotesFolderUseCase {
	return ChangeNotesFolderUseCase{disk, settings}
}

// Execute makes the folder path unless it is there. It returns why path was refused,
// or "".
func (u ChangeNotesFolderUseCase) Execute(path string) (refusal string, err error) {
	places, err := u.disk.Places()
	if err != nil {
		return "", err
	}
	if refusal := projects.NotesRefusal(path, places.Folder); refusal != "" {
		return refusal, nil
	}
	settings, err := u.settings.Settings()
	if err != nil {
		return "", err
	}
	settings.Notes = filepath.Clean(path)
	if err := u.disk.MakeNotes(settings.Notes); err != nil {
		return err.Error(), nil // the user can choose another folder
	}
	return "", u.settings.Save(settings)
}
