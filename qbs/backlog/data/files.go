package data

import (
	"io/fs"
	"os"
)

// Files holds the ordinary files in Dir, to be served as they are. Dir may be a link, as
// to a notes vault. A link inside that leads out of it is no file: one that came with a
// project could lead anywhere.
type Files struct{ Dir string }

// Open implements fs.FS. It checks first, because opening a named pipe would wait for a
// writer.
func (f Files) Open(name string) (fs.File, error) {
	root, err := os.OpenRoot(f.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if info, err := fs.Stat(root.FS(), name); err != nil || !info.IsDir() && !info.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return root.FS().Open(name)
}
