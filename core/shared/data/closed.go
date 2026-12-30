package data

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Closed are the folders of this computer that no sandbox gets, by whatever name.
type Closed struct {
	// Home is not shared whole, and neither is a folder around it, such as the whole disk.
	Home string
	// Own are qbs's own, with settings, tokens and what belongs to every project. Nothing in
	// them is shared either.
	Own []string
}

// open returns folders with the real path of each, which is what the sandbox then gets, so a
// link that is changed meanwhile leads nowhere else. It fails when one of them is closed.
func (c Closed) open(folders []shared.SharedFolder) ([]shared.SharedFolder, error) {
	opened := make([]shared.SharedFolder, len(folders))
	for i, folder := range folders {
		refused := func(why string) error {
			return fmt.Errorf("a sandbox cannot be given the folder %s: %s", folder.Here, why)
		}
		here, err := realPath(folder.Here)
		if err != nil {
			return nil, refused(err.Error())
		}
		if filepath.Dir(here) == here {
			return nil, refused("it is a whole disk")
		}
		home, err := realPlace(c.Home)
		if err != nil {
			return nil, refused(err.Error())
		}
		if within(home, here) {
			return nil, refused("your home folder is in it")
		}
		for _, own := range c.Own {
			if own, err = realPlace(own); err != nil {
				return nil, refused(err.Error())
			}
			if within(own, here) || within(here, own) {
				return nil, refused("it holds qbs's own files")
			}
		}
		folder.Here = here
		opened[i] = folder
	}
	return opened, nil
}

// within reports whether path is folder or in it. Both are real.
func within(path, folder string) bool {
	rel, err := filepath.Rel(folder, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// realPlace is realPath, also for a folder that is not there yet.
func realPlace(path string) (string, error) {
	real, err := realPath(path)
	if parent := filepath.Dir(path); errors.Is(err, fs.ErrNotExist) && parent != path {
		real, err = realPlace(parent)
		return filepath.Join(real, filepath.Base(path)), err
	}
	return real, err
}
