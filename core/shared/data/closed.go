package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Closed are the folders of this computer that no sandbox gets, by whatever name.
type Closed struct {
	// Home is not shared whole, and neither is a folder around it, such as the whole disk.
	Home string
	// Own are qbs's own, with settings, tokens and what belongs to every project. Nothing in
	// them is shared either.
	Own []string
	// Open are the folders in those that a sandbox may get all the same, with what is in them.
	Open []string
}

// ClosedHere are the folders of qbs on this computer, whose home folder is home. Its catalog is
// in the folder catalog, and on Windows it is installed as name. This is the one place that
// names them. All that qbs keeps is in one of these, so a new folder of its own is closed until
// it is named as open here.
func ClosedHere(home, catalog, name string) Closed {
	kept := filepath.Join(home, ".local", "share", "qbs")
	closed := Closed{
		Home: home,
		Own:  []string{filepath.Join(home, ".config", "qbs"), catalog, kept},
		// Agents read the skills and what else is in the kit, and keep their own sign-ins.
		Open: []string{filepath.Join(catalog, "skills"), filepath.Join(kept, "sign-ins"), filepath.Join(kept, "kit")},
	}
	// ponytail: the qbs in WSL does not ask Windows where its window is, so it does not close
	// it. Ask with the call that installs the window, once WSL shares Windows folders.
	if runtime.GOOS == "windows" {
		if local, err := os.UserCacheDir(); err == nil {
			// The window, with what its browser keeps, and the program.
			closed.Own = append(closed.Own, filepath.Join(local, "qbs"), filepath.Join(local, "Programs", name))
		}
	}
	return closed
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
		own, err := realPlaces(c.Own)
		if err != nil {
			return nil, refused(err.Error())
		}
		open, err := realPlaces(c.Open)
		if err != nil {
			return nil, refused(err.Error())
		}
		folder.Here = here
		if why := folder.Closed(home, own, open); why != "" {
			return nil, refused(why)
		}
		opened[i] = folder
	}
	return opened, nil
}

func realPlaces(paths []string) ([]string, error) {
	real := make([]string, len(paths))
	for i, path := range paths {
		var err error
		if real[i], err = realPlace(path); err != nil {
			return nil, err
		}
	}
	return real, nil
}

// realPlace is RealPath, also for a folder that is not there yet.
func realPlace(path string) (string, error) {
	real, err := RealPath(path)
	if parent := filepath.Dir(path); errors.Is(err, fs.ErrNotExist) && parent != path {
		real, err = realPlace(parent)
		return filepath.Join(real, filepath.Base(path)), err
	}
	return real, err
}
