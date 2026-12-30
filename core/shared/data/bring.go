package data

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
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
	// Files counts the files.
	Files int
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
	// kept are files that were here before and are newer than there, so they are someone's.
	have, kept := map[string]Entry{}, map[string]bool{}
	for range tries {
		found, err := list()
		if err != nil {
			return done, err
		}
		want, links := map[string]Entry{}, []Entry(nil)
		for _, entry := range found {
			switch to := b.name(entry.Path); {
			case to == "":
			case !canName(to):
				return done, fmt.Errorf("%q cannot be a name on this computer.", entry.Path)
			case entry.Closed:
				return done, fmt.Errorf("You may not read the folder %s, so qbs cannot copy it.", b.From.Join(b.Dir, entry.Path))
			case entry.Dir:
				if err := root.MkdirAll(filepath.FromSlash(to), 0o755); err != nil {
					return done, err
				}
			case entry.Link != "":
				links = append(links, entry)
			case kept[entry.Path]:
			case have[entry.Path].Path == "" && newerHere(root, to, entry):
				kept[entry.Path] = true
			default:
				want[entry.Path] = entry
			}
		}
		for at := range have {
			if _, still := want[at]; !still {
				delete(have, at)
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
			done.Files = len(have) + len(kept)
			done.Links, err = b.link(root, links)
			return done, err
		}
		slices.Sort(missing)
		err = b.From.Send(b.Dir, missing, func(at string, content io.Reader) error {
			entry, asked := want[at]
			if !asked {
				return fmt.Errorf("%q was not asked for", at)
			}
			size, err := b.put(root, entry, content)
			if err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
			if size != entry.Size {
				return nil // it changed since it was listed
			}
			have[at] = entry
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

// canName reports whether path, with slashes, can name a file in a folder of this computer. On
// Windows a name from Linux can have a sign that leads elsewhere.
func canName(path string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	_, err := filepath.Localize(path)
	return err == nil
}

// newerHere reports whether the file at name was written after the one that entry is there.
func newerHere(root *os.Root, name string, entry Entry) bool {
	info, err := root.Lstat(filepath.FromSlash(name))
	return err == nil && info.Mode().IsRegular() && info.ModTime().After(entry.Changed)
}

// put writes one file with its date and the right to run it, and returns how much was read. The
// file gets its name only once it is written, so one that was cut off never looks newer.
func (b Bringing) put(root *os.Root, entry Entry, content io.Reader) (size int64, err error) {
	name := filepath.FromSlash(b.name(entry.Path))
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return 0, err
	}
	part := filepath.Join(filepath.Dir(name), ".qbs-part")
	_ = root.Remove(part) // an earlier try may have left one
	file, err := root.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	if b.Changes != nil && b.Changes(entry.Path) {
		var text []byte
		if text, err = io.ReadAll(content); err == nil {
			size = int64(len(text))
			_, err = file.Write(b.Change(entry.Path, text))
		}
	} else {
		size, err = io.Copy(file, content)
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return size, err
	}
	if err := root.Chtimes(part, entry.Changed, entry.Changed); err != nil {
		return size, err
	}
	// Some file systems keep no mode.
	_ = root.Chmod(part, entry.Mode|0o600)
	_ = root.Remove(name) // Windows does not rename over one that may only be read
	return size, untilFree(func() error { return root.Rename(part, name) })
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
