package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	notes "github.com/apourman/qbs/core/notes/domain"
	names "github.com/apourman/qbs/core/shared/domain"
)

// Loose implements notes.Shelf with the folder that new projects' notes go to.
//
// ponytail: walks that folder each time; keep what was found if a large one makes the
// pages slow.
func (d Disk) Loose() (names.LooseNotes, error) {
	folders, err := d.NotesFolders()
	if err != nil {
		return names.LooseNotes{}, err
	}
	found := names.LooseNotes{Dir: folders[0]}
	root, err := os.OpenRoot(found.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return found, nil
	}
	if err != nil {
		return found, err
	}
	defer root.Close()
	var problems []error
	_ = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		case path == ".":
		case entry.IsDir():
			if !searched(found.Dir, path, "") {
				if !strings.Contains(path, "/") {
					found.Left = append(found.Left, path)
				}
				return fs.SkipDir
			}
		case notes.IsLoose(path):
			found.Paths = append(found.Paths, path)
		}
		return nil
	})
	return found, errors.Join(problems...)
}

// searched is notes.Searched for the folder at path below folder, which also has what is
// called also.
func searched(folder, path, also string) bool {
	return notes.Searched(path, func(name string) bool {
		_, err := os.Lstat(filepath.Join(folder, filepath.FromSlash(path), name))
		return name == also || err == nil
	})
}

// looseFolder has the notes folder in place of a project's note folders.
func looseFolder(folder string) map[string]names.NoteFolder {
	info, err := os.Stat(folder)
	return map[string]names.NoteFolder{notes.Loose: {Path: folder, There: err == nil && info.IsDir()}}
}

// LooseFiles returns the loose notes to change, whose paths begin with notes.Loose.
func (d Disk) LooseFiles(writing sync.Locker) (Files, error) {
	folders, err := d.NotesFolders()
	if err != nil {
		return Files{}, err
	}
	folder := folders[0]
	return Files{
		Folders: looseFolder(folder),
		Writing: writing,
		// Nor one that would make a folder a project's, where it would be found no more.
		Refuses: func(rest string) bool {
			top, below, in := strings.Cut(rest, "/")
			next, _, _ := strings.Cut(below, "/")
			return in && !searched(folder, top, next)
		},
	}, nil
}
