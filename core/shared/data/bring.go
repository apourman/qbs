package data

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Bringing copies files of an Original into a folder of this computer.
type Bringing struct {
	From Original
	// Dir is the folder there, and To the one here, which is there already.
	Dir, To string
	// Name returns the path here of the one at path there, or "" to leave it out. Nil keeps it.
	Name func(path string) string
	// Change returns what a file has here, or is nil.
	Change func(path string, content []byte) []byte
	// Changes reports whether Change is asked about the file at path, which is read whole then.
	Changes func(path string) bool
	// Report hears how many files are here, or is nil.
	Report func(done int)
}

// Brought is what came of it.
type Brought struct {
	// Files counts the files, and Changed those that Change made different.
	Files, Changed int
	// Links are links that were not made here, as "path, a link to where".
	Links []string
}

// tries is how often files that change while they are copied are copied again.
const tries = 5

// Bring copies what list names, and looks again with list until each file here has the size and
// the date that it has there. Links come last, so that nothing is written through one.
func (b Bringing) Bring(list func() ([]Entry, error)) (Brought, error) {
	var done Brought
	root, err := os.OpenRoot(b.To)
	if err != nil {
		return done, err
	}
	defer root.Close()
	have, changed := map[string]Entry{}, map[string]bool{}
	for range tries {
		found, err := list()
		if err != nil {
			return done, err
		}
		want, links := map[string]Entry{}, []Entry(nil)
		for _, entry := range found {
			switch to := b.name(entry.Path); {
			case to == "":
			case entry.Closed:
				return done, fmt.Errorf("You may not read the folder %s, so qbs cannot copy it.", b.From.Join(b.Dir, entry.Path))
			case entry.Dir:
				if err := root.MkdirAll(filepath.FromSlash(to), 0o755); err != nil {
					return done, err
				}
			case entry.Link != "":
				links = append(links, entry)
			default:
				want[entry.Path] = entry
			}
		}
		for at := range have {
			if _, still := want[at]; !still {
				delete(have, at)
				delete(changed, at)
				if err := root.Remove(filepath.FromSlash(b.name(at))); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return done, err
				}
			}
		}
		var missing []string
		for at, entry := range want {
			if was, ok := have[at]; !ok || was.Size != entry.Size || !was.Changed.Equal(entry.Changed) {
				missing = append(missing, at)
			}
		}
		if len(missing) == 0 {
			done.Files, done.Changed = len(have), len(changed)
			done.Links, err = b.link(root, links)
			return done, err
		}
		slices.Sort(missing)
		err = b.From.Send(b.Dir, missing, func(at string, content io.Reader) error {
			entry, asked := want[at]
			if !asked {
				return fmt.Errorf("%q was not asked for", at)
			}
			size, other, err := b.put(root, entry, content)
			if err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
			if size != entry.Size {
				return nil // it changed since it was listed
			}
			have[at] = entry
			delete(changed, at)
			if other {
				changed[at] = true
			}
			if b.Report != nil {
				b.Report(len(have))
			}
			return nil
		})
		if err != nil {
			return done, err
		}
	}
	return done, errors.New("Files changed each time they were copied, or cannot be read. Try again once nothing works in the project.")
}

func (b Bringing) name(at string) string {
	if b.Name == nil {
		return at
	}
	return b.Name(at)
}

// put writes one file with its date and the right to run it. It returns how much was read, and
// whether what is here is another content.
func (b Bringing) put(root *os.Root, entry Entry, content io.Reader) (size int64, changed bool, err error) {
	name := filepath.FromSlash(b.name(entry.Path))
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return 0, false, err
	}
	_ = root.Remove(name) // an earlier try may have left one that may only be read
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, false, err
	}
	if b.Changes != nil && b.Changes(entry.Path) {
		var text []byte
		if text, err = io.ReadAll(content); err == nil {
			size = int64(len(text))
			now := b.Change(entry.Path, text)
			changed = string(now) != string(text)
			_, err = file.Write(now)
		}
	} else {
		size, err = io.Copy(file, content)
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return size, changed, err
	}
	if err := root.Chtimes(name, entry.Changed, entry.Changed); err != nil {
		return size, changed, err
	}
	// Some file systems keep no mode.
	_ = root.Chmod(name, entry.Mode|0o600)
	return size, changed, nil
}

// link makes the links that lead to something that came too, and returns the others.
func (b Bringing) link(root *os.Root, links []Entry) (left []string, err error) {
	for _, entry := range links {
		to := b.name(entry.Path)
		if Inside(to, entry.Link) {
			name := filepath.FromSlash(to)
			if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				return left, err
			}
			_ = root.Remove(name)
			// Windows lets only some users make links.
			if root.Symlink(filepath.FromSlash(entry.Link), name) == nil {
				continue
			}
		}
		left = append(left, to+", a link to "+entry.Link)
	}
	slices.Sort(left)
	return left, nil
}

// Inside reports whether the link at name, a path in a folder with slashes, leads to something in
// that folder, so that it does so too in a copy of the folder.
func Inside(name, to string) bool {
	to = strings.ReplaceAll(to, `\`, "/")
	if to == "" || to[0] == '/' || len(to) > 1 && to[1] == ':' {
		return false
	}
	// A .. after a folder that is a link itself would lead elsewhere than it seems.
	to = strings.TrimSuffix(to, "/")
	return path.Clean(to) == to && filepath.IsLocal(filepath.FromSlash(path.Join(path.Dir(name), to)))
}
