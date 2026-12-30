package data

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

// Moves copies notes on this computer. In Dir it keeps a file for each project that is being
// moved, with a line for each thing it remembers, so that a cut-off loses the last at most.
type Moves struct {
	Disk
	Dir string
}

// half is the file in a folder of notes that is written before it gets its name. No note is
// called this.
const half = ".qbs-moving-5d0f3c61a97e4b28"

// Places implements notes.Moves.
func (m Moves) Places(name string) ([]string, error) {
	folders, err := m.NotesFolders()
	var places []string
	for _, folder := range folders {
		places = append(places, filepath.Join(folder, name))
	}
	return places, err
}

// Linked implements notes.Moves. Go calls a Windows junction irregular.
func (Moves) Linked(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0
}

// Leads implements notes.Moves.
func (m Moves) Leads(path string) string {
	if !m.Linked(path) {
		return ""
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return "nowhere"
}

// Hold implements notes.Moves.
func (m Moves) Hold(project string) (release func()) { return shared.Hold(m.file(project)) }

// Within implements notes.Moves.
func (Moves) Within(path, dir string) bool {
	for last := ""; path != last; path = filepath.Dir(path) {
		if real, err := filepath.EvalSymlinks(path); err == nil { // the rest is not there yet
			path = real
		}
		if shared.SameFolder(path, dir) {
			return true
		}
		last = path
	}
	return false
}

// onDisk is the file or folder at the path at in the folders in.
func onDisk(in notes.Folders, at string) string {
	kind, rest, _ := strings.Cut(at, "/")
	return filepath.Join(in[kind], filepath.FromSlash(rest))
}

// Room implements notes.Moves. The folder of a kind of notes itself may be a link.
func (m Moves) Room(in notes.Folders, files, folders []string) error {
	need := map[string]bool{}
	for _, at := range folders {
		need[at] = true
	}
	for _, at := range files {
		for at = path.Dir(at); at != "."; at = path.Dir(at) {
			need[at] = true
		}
	}
	// The outer ones come first, since what is in a linked folder is elsewhere.
	for _, at := range slices.Sorted(maps.Keys(need)) {
		name := onDisk(in, at)
		info, err := os.Lstat(name)
		if err != nil {
			continue
		}
		if linked := m.Linked(name); linked && strings.Contains(at, "/") || !linked && !info.IsDir() {
			return notes.Refused(fmt.Sprintf("%s is a link or a file, where the notes need a folder. Nothing was changed. Put a folder there with what belongs in it, or remove it.", name))
		}
	}
	for _, at := range slices.Sorted(slices.Values(files)) {
		name := onDisk(in, at)
		if info, err := os.Lstat(name); err == nil && info.IsDir() && !m.Linked(name) {
			return notes.Refused(fmt.Sprintf("%s is a folder, where a note goes. Nothing was changed. Rename the folder or remove it.", name))
		}
	}
	return nil
}

// Holds implements notes.Moves.
func (Moves) Holds(in notes.Folders, paths []string) bool {
	return slices.ContainsFunc(paths, func(at string) bool {
		_, err := os.Lstat(onDisk(in, at))
		return err == nil
	})
}

// OneFile implements notes.Moves.
func (Moves) OneFile(in notes.Folders, path, other string) bool {
	one, err := os.Lstat(onDisk(in, path))
	if err != nil {
		return false
	}
	two, err := os.Lstat(onDisk(in, other))
	return err == nil && os.SameFile(one, two)
}

// LooseIn implements notes.Moves. Loose notes are listed from the folder of new notes alone.
func (m Moves) LooseIn(home string) ([]string, error) {
	folders, err := m.NotesFolders()
	if err != nil || !shared.SameFolder(filepath.Dir(home), folders[0]) || !searched(folders[0], filepath.Base(home), "") {
		return nil, err
	}
	// Nothing is listed from one that is not there, or from a link.
	if info, err := os.Lstat(home); err != nil || !info.IsDir() || m.Linked(home) {
		return nil, nil
	}
	var loose []string
	err = filepath.WalkDir(home, func(at string, entry fs.DirEntry, err error) error {
		if err != nil || at == home {
			return err
		}
		rel, err := filepath.Rel(folders[0], at)
		rel = filepath.ToSlash(rel)
		switch {
		case err != nil:
			return err
		case entry.IsDir():
			if !searched(folders[0], rel, "") {
				return fs.SkipDir
			}
		case notes.IsLoose(rel):
			_, below, _ := strings.Cut(rel, "/")
			loose = append(loose, below)
		}
		return nil
	})
	return loose, err
}

// Moved implements notes.Moves.
func (m Moves) Moved() ([]notes.Home, error) {
	folders, err := m.NotesFolders()
	var homes []notes.Home
	for _, folder := range folders {
		entries, _ := os.ReadDir(folder) // one that is not there has none
		for _, entry := range entries {
			dir := filepath.Join(folder, entry.Name())
			if card, ok := shared.ReadCard(filepath.Join(dir, names.NotesCard), m.Disk.Home); ok && card.NotesHere {
				homes = append(homes, notes.Home{Dir: dir, Code: card.Code, NotesHere: true})
			}
		}
	}
	return homes, err
}

// file is where the move of project is remembered. One folder can have several names.
func (m Moves) file(project string) string {
	if real, err := filepath.EvalSymlinks(project); err == nil {
		project = real
	}
	sum := sha256.Sum256([]byte(project))
	return filepath.Join(m.Dir, hex.EncodeToString(sum[:8])+".jsonl")
}

// Remember implements notes.Moves.
func (m Moves) Remember(project string) (notes.Move, bool, error) {
	move := notes.Move{Files: map[string]notes.Copied{}}
	content, err := os.ReadFile(m.file(project))
	if errors.Is(err, fs.ErrNotExist) {
		return move, false, nil
	}
	if err != nil {
		return move, false, err
	}
	first, rest, _ := bytes.Cut(content, []byte("\n"))
	if err := json.Unmarshal(first, &move); err != nil {
		return move, false, fmt.Errorf("%s: %w", m.file(project), err)
	}
	for line := range bytes.Lines(rest) {
		var copied notes.Copied
		// The last one is not whole after a cut-off.
		if json.Unmarshal(line, &copied) != nil {
			continue
		}
		move.Files[copied.Path] = copied
	}
	return move, true, nil
}

// Begin implements notes.Moves.
func (m Moves) Begin(project string, move notes.Move) error {
	line, err := json.Marshal(move)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return err
	}
	// Whole or not at all, or a cut-off would leave one that cannot be read.
	if err := os.WriteFile(m.file(project)+".new", append(line, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(m.file(project)+".new", m.file(project))
}

// Keep implements notes.Moves.
func (m Moves) Keep(project string, copied ...notes.Copied) error {
	// A line that a cut-off left half written ends first.
	lines := []byte("\n")
	for _, one := range copied {
		line, err := json.Marshal(one)
		if err != nil {
			return err
		}
		lines = append(append(lines, line...), '\n')
	}
	file, err := os.OpenFile(m.file(project), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.Write(lines)
	return errors.Join(err, file.Close())
}

// Forget implements notes.Moves.
func (m Moves) Forget(project string) error {
	if err := os.Remove(m.file(project)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// List implements notes.Moves.
func (m Moves) List(way notes.Way, sums bool) (notes.Listing, error) {
	list := notes.Listing{Files: map[string]notes.File{}}
	for kind, folder := range way.From {
		root, err := os.OpenRoot(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return list, err
		}
		err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
			at := path.Join(kind, name)
			switch {
			case err != nil:
				return err
			case entry.IsDir():
				list.Folders = append(list.Folders, at)
				return nil
			case name == half:
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			file := notes.File{Size: info.Size(), Changed: info.ModTime(), Link: info.Mode()&fs.ModeSymlink != 0}
			if !file.Link && !info.Mode().IsRegular() {
				return fmt.Errorf("%s is no ordinary file, so qbs cannot copy it", filepath.Join(folder, filepath.FromSlash(name)))
			}
			if file.Link {
				to, err := root.Readlink(filepath.FromSlash(name))
				if err != nil {
					return err
				}
				if !inside(name, to) {
					return notes.LeadsOut(filepath.Join(folder, filepath.FromSlash(name)))
				}
			}
			if sums {
				if file.Sum, file.After, err = m.sums(way, root, at, file.Link); err != nil {
					return err
				}
			}
			list.Files[at] = file
			return nil
		})
		root.Close()
		if err != nil {
			return list, err
		}
	}
	slices.Sort(list.Folders)
	return list, nil
}

// sums returns the sums of the file at the path at, whose folder is root, now and at the end
// of the way.
func (m Moves) sums(way notes.Way, root *os.Root, at string, link bool) (sum, after string, err error) {
	_, rest, _ := strings.Cut(at, "/")
	name := filepath.FromSlash(rest)
	if link {
		to, err := root.Readlink(name)
		return "link " + to, "link " + to, err
	}
	file, err := root.Open(name)
	if err != nil {
		return "", "", err
	}
	defer file.Close()
	if !notes.Linking(at) {
		hash := sha256.New()
		_, err := io.Copy(hash, file)
		sum := hex.EncodeToString(hash.Sum(nil))
		return sum, sum, err
	}
	content, err := io.ReadAll(file)
	return sumOf(content), sumOf(way.Links.Change(at, content)), err
}

func sumOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// inside reports whether the link at name, a path in its folder of notes, leads to something in
// that folder, so that it does so too in a copy of the folder.
func inside(name, to string) bool {
	// On Windows \folder and C:folder are not absolute, and lead out all the same.
	if to == "" || os.IsPathSeparator(to[0]) || filepath.VolumeName(to) != "" {
		return false
	}
	// A .. after a folder that is a link itself would lead elsewhere than it seems.
	to = strings.TrimSuffix(to, string(filepath.Separator))
	return filepath.Clean(to) == to && filepath.IsLocal(filepath.Join(filepath.FromSlash(path.Dir(name)), to))
}

// Copy implements notes.Moves.
func (m Moves) Copy(way notes.Way, step notes.Step) error {
	kind, rest, _ := strings.Cut(step.Path, "/")
	_, called, _ := strings.Cut(step.To, "/")
	name, as := filepath.FromSlash(rest), filepath.FromSlash(called)
	from, err := os.OpenRoot(way.From[kind])
	if err != nil {
		return err
	}
	defer from.Close()
	if err := os.MkdirAll(way.To[kind], 0o755); err != nil {
		return err
	}
	to, err := os.OpenRoot(way.To[kind])
	if err != nil {
		return err
	}
	defer to.Close()
	if err := to.MkdirAll(filepath.Dir(as), 0o755); err != nil {
		return err
	}
	if err := to.Remove(half); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	defer to.Remove(half) // which is gone by then, unless something failed
	if step.File.Link {
		err = copyLink(step, from, to, name)
	} else {
		err = m.copyFile(way, step, from, to, name)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return notes.ErrMoving
	}
	if err != nil {
		return err
	}
	// ponytail: another program can still write there between this look and the rename, a
	// moment that no system lets us close.
	over := ""
	if there, err := to.Lstat(as); err == nil {
		over, _, err = m.sums(way, to, step.To, there.Mode()&fs.ModeSymlink != 0)
		if err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if over != step.Over {
		return notes.ErrMoving
	}
	return to.Rename(half, as)
}

func copyLink(step notes.Step, from, to *os.Root, name string) error {
	at, err := from.Readlink(name)
	if err != nil {
		return err
	}
	if "link "+at != step.File.Sum {
		return notes.ErrMoving
	}
	return to.Symlink(at, half)
}

// copyFile copies a file to half, with its date and mode.
func (m Moves) copyFile(way notes.Way, step notes.Step, from, to *os.Root, name string) error {
	source, err := from.Open(name)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	file, err := to.OpenFile(half, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	sum := ""
	if notes.Linking(step.Path) {
		var content []byte
		if content, err = io.ReadAll(source); err == nil {
			sum = sumOf(content)
			_, err = file.Write(way.Links.Change(step.Path, content))
		}
	} else {
		hash := sha256.New()
		_, err = io.Copy(io.MultiWriter(file, hash), source)
		sum = hex.EncodeToString(hash.Sum(nil))
	}
	// Some file systems, such as a Windows disk in WSL, keep no mode.
	_ = file.Chmod(info.Mode().Perm())
	if step.Over != "" { // what it takes the place of may be the only one
		err = errors.Join(err, file.Sync())
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if sum != step.File.Sum {
		return notes.ErrMoving
	}
	return to.Chtimes(half, info.ModTime(), info.ModTime())
}

// Flush implements notes.Moves. Many at once take the disk hardly longer than one.
func (Moves) Flush(in notes.Folders, paths []string) error {
	var group sync.WaitGroup
	problems, turns := make([]error, len(paths)), make(chan struct{}, 32)
	for i, at := range paths {
		turns <- struct{}{}
		group.Go(func() {
			defer func() { <-turns }()
			kind, rest, _ := strings.Cut(at, "/")
			name := filepath.Join(in[kind], filepath.FromSlash(rest))
			if info, err := os.Lstat(name); err != nil || !info.Mode().IsRegular() {
				return // a link, or gone meanwhile
			}
			file, err := os.OpenFile(name, os.O_RDWR, 0) // Windows needs the right to write
			if errors.Is(err, fs.ErrPermission) {
				if file, err = os.Open(name); err == nil {
					_ = file.Sync() // as far as it goes for a file that may only be read
					problems[i] = file.Close()
					return
				}
			}
			if err != nil {
				problems[i] = err
				return
			}
			problems[i] = errors.Join(file.Sync(), file.Close())
		})
	}
	group.Wait()
	return errors.Join(problems...)
}

// MakeFolders implements notes.Moves.
func (Moves) MakeFolders(to notes.Folders, paths []string) error {
	for _, at := range paths {
		kind, rest, _ := strings.Cut(at, "/")
		if err := os.MkdirAll(filepath.Join(to[kind], filepath.FromSlash(rest)), 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Remove implements notes.Moves.
func (m Moves) Remove(folders notes.Folders, files map[string]notes.File) (left []string, err error) {
	for kind, folder := range folders {
		root, err := os.OpenRoot(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return left, err
		}
		_ = root.Remove(half)
		var dirs []string
		err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				dirs = append(dirs, name)
				return nil
			}
			at := path.Join(kind, name)
			info, err := entry.Info()
			listed, known := files[at]
			if err != nil || !known || info.Size() != listed.Size || !info.ModTime().Equal(listed.Changed) {
				left = append(left, at)
				return nil
			}
			return root.Remove(filepath.FromSlash(name))
		})
		for _, dir := range slices.Backward(dirs) { // the inner ones first
			if dir != "." {
				_ = root.Remove(filepath.FromSlash(dir)) // one that still holds something stays
			}
		}
		root.Close()
		if err != nil {
			return left, err
		}
		if !m.Linked(folder) {
			_ = os.Remove(folder)
		}
	}
	slices.Sort(left)
	return left, nil
}

// Unlink implements notes.Moves.
func (m Moves) Unlink(path string) error {
	if !m.Linked(path) {
		return nil
	}
	return os.Remove(path)
}

// PutHere implements notes.Moves.
func (m Moves) PutHere(home, project string, here bool) error {
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	// Someone else may have put a link there, when the folder is one they can write in.
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	text, err := root.ReadFile(names.NotesCard)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	put := shared.PutNotes(string(text), project, m.Home, here)
	if put == string(text) {
		return nil
	}
	defer root.Remove(half) // which is gone by then, unless something failed
	if err := root.WriteFile(half, []byte(put), 0o644); err != nil {
		return err
	}
	return root.Rename(half, names.NotesCard)
}

// Tracked implements notes.Moves.
func (Moves) Tracked(project string, folders notes.Folders) int {
	if len(folders) == 0 { // Git would list everything
		return 0
	}
	args := []string{"-C", project, "ls-files", "-z", "--"}
	for _, folder := range folders {
		args = append(args, filepath.Base(folder))
	}
	cmd := exec.Command("git", args...)
	cmd.Env = shared.GitEnviron()
	out, _ := cmd.Output() // none, without Git
	return bytes.Count(out, []byte{0})
}

// Worked implements notes.Moves. Claude writes down what is said as it goes, for a worktree in
// a folder that is named after its own path. Codex has a folder for each day.
func (m Moves) Worked(project string) time.Time {
	var last time.Time
	note := func(pattern string, here func(log string) bool) {
		logs, _ := filepath.Glob(filepath.Join(pattern, "*.jsonl"))
		for _, log := range logs {
			if info, err := os.Stat(log); err == nil && info.ModTime().After(last) && here(log) {
				last = info.ModTime()
			}
		}
	}
	folder := filepath.Dir(m.ClaudeMemory(project))
	for _, claude := range []string{folder, folder + "--claude-worktrees-*"} {
		note(claude, func(string) bool { return true })
	}
	// ponytail: a session that began more than two days ago is not looked for.
	for days := range 3 {
		day := time.Now().AddDate(0, 0, -days).Format("2006/01/02")
		note(filepath.Join(m.Home, ".codex", "sessions", filepath.FromSlash(day)), func(log string) bool { return m.Within(folderOf(log), project) })
	}
	return last
}

// folderOf returns the folder that the Codex session with this log works in, which its first
// line says.
func folderOf(log string) string {
	file, err := os.Open(log)
	if err != nil {
		return ""
	}
	defer file.Close()
	var line struct{ Payload struct{ Cwd string } }
	_ = json.NewDecoder(io.LimitReader(file, 1<<20)).Decode(&line)
	return line.Payload.Cwd
}
