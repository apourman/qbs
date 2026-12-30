package data

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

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
		asked := folder.Here
		refused := func(why string) error { return fmt.Errorf("a sandbox cannot be given the folder %s: %s", asked, why) }
		here, err := RealPath(folder.Here)
		if err != nil {
			return nil, refused(err.Error())
		}
		home, err := realPlace(c.Home)
		if err != nil {
			return nil, refused(err.Error())
		}
		own := make([]string, len(c.Own))
		for n, one := range c.Own {
			if own[n], err = realPlace(one); err != nil {
				return nil, refused(err.Error())
			}
		}
		folder.Here = here
		if why := folder.Closed(home, own); why != "" {
			return nil, refused(why)
		}
		opened[i] = folder
	}
	return opened, nil
}

// realPlace is realPath, also for a folder that is not there yet.
func realPlace(path string) (string, error) {
	real, err := RealPath(path)
	if parent := filepath.Dir(path); errors.Is(err, fs.ErrNotExist) && parent != path {
		real, err = realPlace(parent)
		return filepath.Join(real, filepath.Base(path)), err
	}
	return real, err
}
