package data

import (
	"bytes"
	"cmp"
	"context"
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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// History keeps the versions of one project's notes, or of those of no project, in a Git
// repository of qbs's own, which has no files checked out (docs/adr/0004-note-versions.md).
// Several qbs may add to one.
type History struct {
	// repository is its folder, which the first version makes.
	repository string
	// owner is what is known of whose they are, and folder is owner.Folder as it was asked
	// for, maybe through a link.
	owner  owner
	folder string
	// find says where the notes are now.
	find func() (shared.Notes, error)
	// own returns the project's other folders, or is nil.
	own func(found shared.Notes) (homes []string, memory string)

	// unsure says that these may be the versions of another project that was at this place.
	// Nothing new is taken into them then, and nothing of them is saved online.
	unsure atomic.Bool

	mu sync.Mutex
	// head is the latest commit that this qbs knows, and kept the ID of each file in it.
	head string
	kept map[string]string
	// seen has the files as they were when they were last read.
	seen map[string]seen
	// untidy says that something was added since Tidy.
	untidy bool
}

// seen is a file whose content is known.
type seen struct {
	size int64
	at   time.Time
	id   string // "" when it was too big to keep
}

// rememberHome remembers the project's folder in the notes folder, and the card in it, for when
// both are gone.
func (h *History) rememberHome(found shared.Notes) {
	dir, name := repositories(filepath.Dir(h.repository)), filepath.Base(h.repository)
	was, ok := dir.owner(name)
	is := was
	if found.Apart {
		card, err := cardIn(found.Dir)
		if err != nil {
			return // it is gone, so what is remembered counts
		}
		is.Home, is.Card = found.Dir, string(card)
	} else if found.Dir != "" {
		is.Home, is.Card = "", ""
	}
	if ok && is != was {
		_ = dir.setOwner(name, is) // or the next look does
	}
}

func cardIn(home string) ([]byte, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return read(root, shared.NotesCard)
}

// putHome makes the project's folder in the notes folder again, with its card, when somebody
// deleted it. It does not make the notes folder, which may be on a disk that is not connected.
func (h *History) putHome() error {
	found, err := h.find()
	if err != nil || !found.Apart {
		return err
	}
	of, _ := repositories(filepath.Dir(h.repository)).owner(filepath.Base(h.repository))
	if of.Home != found.Dir {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(found.Dir, shared.NotesCard)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Mkdir(found.Dir, 0o755); errors.Is(err, fs.ErrNotExist) {
		return notes.ErrNoFolder
	} else if err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	root, err := os.OpenRoot(found.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return put(root, shared.NotesCard, []byte(of.Card), 0o644)
}

// batch is how much is read before others may use the History, such as an editor that saves.
const batch = 32 << 20

// main is the branch that holds the versions. In its tree a note has the path that people
// see: specs/auth/spec.md.
const main = "refs/heads/main"

// errNoGit says why there are no versions.
var errNoGit = errors.New("the program git is not installed on this computer")

// git runs Git on the repository, without any setting of the user's.
func (h *History) git(input io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := h.command(ctx, args...)
	var out, problem bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, &out, &problem
	err := cmd.Run()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil, errNoGit
	case err != nil:
		return nil, fmt.Errorf("versions of notes: git %s: %w: %s", args[0], err, strings.TrimSpace(problem.String()))
	}
	return out.Bytes(), nil
}

// any reports whether there is a version of anything.
func (h *History) any() bool {
	return slices.ContainsFunc([]string{main, "packed-refs"}, func(file string) bool {
		_, err := os.Stat(filepath.Join(h.repository, filepath.FromSlash(file)))
		return err == nil
	})
}

// exists reports whether there is a repository.
func (h *History) exists() bool {
	_, err := os.Stat(filepath.Join(h.repository, "HEAD"))
	return err == nil
}

// latest returns the name of the latest commit, or "" when there is none yet.
func (h *History) latest() (string, error) {
	out, err := h.git(nil, "for-each-ref", "--format=%(objectname)", main)
	return strings.TrimSpace(string(out)), err
}

// learn reads what is kept, which another qbs may have added to.
func (h *History) learn() error {
	if !h.exists() {
		if err := os.MkdirAll(filepath.Dir(h.repository), 0o700); err != nil {
			return err
		}
		if _, err := h.git(nil, "-c", "init.defaultBranch=main", "init", "--quiet", "--bare", "--template="); err != nil {
			return err
		}
		if err := os.Chmod(h.repository, 0o700); err != nil {
			return err
		}
	}
	dir, name := repositories(filepath.Dir(h.repository)), filepath.Base(h.repository)
	if _, owned := dir.owner(name); !owned {
		of := h.owner
		if h.any() { // what was known of these versions is lost, so they may be of anybody's notes
			of.Foreign = strings.Join(append([]string{shared.Memory}, shared.NoteFolders...), " ")
		}
		if err := dir.setOwner(name, of); err != nil {
			return err
		}
		_ = setMark(h.owner.Folder, name) // without it the place decides
	}
	head, err := h.latest()
	if err != nil || h.kept != nil && head == h.head {
		return err
	}
	kept, err := h.tree(head)
	if err != nil {
		return err
	}
	h.head, h.kept = head, kept
	return nil
}

// tree returns the ID of each file in commit, which is "" for none.
func (h *History) tree(commit string) (map[string]string, error) {
	files := map[string]string{}
	if commit == "" {
		return files, nil
	}
	list, err := h.git(nil, "ls-tree", "-r", "-z", commit)
	for _, entry := range strings.Split(string(list), "\x00") {
		if about, path, ok := strings.Cut(entry, "\t"); ok {
			files[path] = about[strings.LastIndex(about, " ")+1:]
		}
	}
	return files, err
}

// aside reports whether the file at path says nothing about whose project it is: what Claude
// remembers, which goes by the name of the folder, and the lists of notes, which many have.
func aside(path string) bool {
	return strings.HasPrefix(path, shared.Memory+"/") || slices.Contains(shared.NoteLists, path)
}

// shares reports whether there are notes now, and whether any of them is one that was kept
// last, or else one that was deleted and is back. Those that are aside do not count.
func (h *History) shares() (has, same, back bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now, err := h.look()
	defer now.close()
	if err != nil {
		return false, false, false, err
	}
	if err := h.learn(); err != nil {
		return false, false, false, err
	}
	deleted, err := h.Deleted()
	if err != nil {
		return false, false, false, err
	}
	for path := range now.files {
		if aside(path) {
			continue
		}
		has = true
		content, err := now.read(path)
		if err != nil {
			continue
		}
		switch id := notes.PastID(content); {
		case h.kept[path] == id:
			return true, true, false, nil
		case slices.ContainsFunc(deleted, func(was notes.Deleted) bool { return was.Path == path && was.ID == id }):
			back = true
		}
	}
	return has, back, back, nil // what is back counts as the same
}

// used is how much room the versions take.
func (h *History) used() (int64, error) {
	out, err := h.git(nil, "count-objects", "-v")
	var used int64
	for _, line := range strings.Split(string(out), "\n") {
		if name, size, _ := strings.Cut(line, ": "); name == "size" || name == "size-pack" {
			n, _ := strconv.ParseInt(strings.TrimSpace(size), 10, 64)
			used += n << 10
		}
	}
	return used, err
}

// there is what is in the note folders.
type there struct {
	// notes says where they are.
	notes shared.Notes
	roots map[string]*os.Root
	files map[string]fs.FileInfo
	// unread are files and folders that could not be looked at, so nothing is known of
	// what is in them.
	unread []string
}

func (t there) close() {
	for _, root := range t.roots {
		root.Close()
	}
}

// gone reports whether nothing is at path.
func (t there) gone(path string) bool {
	return t.files[path] == nil && !slices.ContainsFunc(t.unread, func(at string) bool { return path == at || strings.HasPrefix(path, at+"/") })
}

// look finds the files at paths, or every file when there are none.
func (h *History) look(paths ...string) (there, error) {
	found, err := h.find()
	now := there{found, map[string]*os.Root{}, map[string]fs.FileInfo{}, nil}
	if err != nil {
		return now, err
	}
	for folder, at := range found.Folders {
		if !at.There {
			continue
		}
		root, err := os.OpenRoot(at.Path)
		if err != nil {
			now.unread = append(now.unread, folder)
			continue
		}
		now.roots[folder] = root
		if len(paths) > 0 {
			continue
		}
		_ = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
			path := folder + "/" + name
			switch {
			case err != nil && name == ".":
				now.unread = append(now.unread, folder)
			case err != nil:
				now.unread = append(now.unread, path)
			case name == ".":
			case !shared.Keepable(entry.Name()) || !h.takes(name, entry.IsDir()):
				if entry.IsDir() {
					return fs.SkipDir
				}
			// A link, or anything else that is no file, is not followed.
			case entry.Type().IsRegular():
				if now.files[path], err = entry.Info(); err != nil {
					delete(now.files, path) // it was deleted meanwhile
				}
			}
			return nil
		})
	}
	for _, path := range paths {
		folder, name, _ := strings.Cut(path, "/")
		root := now.roots[folder]
		if root == nil || !fs.ValidPath(path) || !h.mine(path) || slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool { return !shared.Keepable(part) }) {
			continue
		}
		info, err := root.Lstat(filepath.FromSlash(name))
		if err == nil && info.Mode().IsRegular() && spelled(root, name) {
			now.files[path] = info
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			now.unread = append(now.unread, path)
		}
	}
	return now, nil
}

// takes reports whether versions are kept of the file at name below its note folder, or of
// what is in it if it is a folder. Of a project's notes they are of all.
func (h *History) takes(name string, folder bool) bool {
	switch {
	case !h.owner.Loose:
		return true
	case folder:
		return searched(h.folder, name, "")
	}
	return notes.IsLoose(name)
}

// mine reports whether versions are kept of the file at path. Those of a loose note end when
// its folder becomes a project's.
func (h *History) mine(path string) bool {
	_, name, _ := strings.Cut(path, "/")
	top, _, below := strings.Cut(name, "/")
	return h.takes(name, false) && (!below || h.takes(top, true))
}

// stands reports whether there is a file at path now, whatever the look found.
func (t there) stands(path string) bool {
	folder, name, _ := strings.Cut(path, "/")
	root := t.roots[folder]
	if root == nil {
		return false
	}
	info, err := root.Lstat(filepath.FromSlash(name))
	return err == nil && info.Mode().IsRegular() && spelled(root, name)
}

// spelled reports whether what is at name is called exactly that, since some file systems,
// such as those of Windows, find a note under any case. A folder that cannot be listed
// counts as spelled so.
func spelled(root *os.Root, name string) bool {
	in := "."
	for _, part := range strings.Split(name, "/") {
		entries, err := fs.ReadDir(root.FS(), in)
		if err != nil {
			return true
		}
		if !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() == part }) {
			return false
		}
		in = path.Join(in, part)
	}
	return true
}

// known returns the ID of the content of the file at path, which info is about, when it is
// the same file as last time.
func (h *History) known(path string, info fs.FileInfo) (id string, ok bool) {
	was, ok := h.seen[path]
	return was.id, ok && was.size == info.Size() && was.at.Equal(info.ModTime())
}

// done reports whether nothing has to be kept of the file at path.
func (h *History) done(path string, info fs.FileInfo) bool {
	id, ok := h.known(path, info)
	return ok && (id == "" || id == h.kept[path])
}

// KeepAll implements notes.History. Nobody else waits for more than a batch of it.
func (h *History) KeepAll() ([]notes.Large, error) {
	for {
		large, more, err := h.keepBatch()
		if err != nil || !more {
			return large, err
		}
	}
}

func (h *History) keepBatch() (large []notes.Large, more bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now, err := h.look()
	defer now.close()
	if err != nil {
		return nil, false, err
	}
	if more, err = h.keep(now, nil); err != nil {
		return nil, false, err
	}
	h.rememberHome(now.notes)
	maps.DeleteFunc(h.seen, func(path string, _ seen) bool { return now.gone(path) })
	return h.tooLarge(), more, nil
}

// large returns the files that were too big to keep at the last look.
func (h *History) large() []notes.Large {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tooLarge()
}

func (h *History) tooLarge() (large []notes.Large) {
	for path, was := range h.seen {
		if was.id == "" {
			large = append(large, notes.Large{Path: path, Size: was.size})
		}
	}
	slices.SortFunc(large, func(a, b notes.Large) int { return cmp.Compare(a.Path, b.Path) })
	return large
}

// Keep implements notes.History.
func (h *History) Keep(path string) (string, error) { return h.keepAt(path) }

// keepAt keeps the notes at paths in one version, so that a new name shows as one, and
// returns the ID of the first.
func (h *History) keepAt(paths ...string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now, err := h.look(paths...)
	defer now.close()
	if err != nil {
		return "", err
	}
	if _, err := h.keep(now, paths); err != nil {
		return "", err
	}
	h.rememberHome(now.notes)
	was, ok := h.seen[paths[0]]
	switch {
	case now.gone(paths[0]):
		return "", nil
	case !ok || now.files[paths[0]] == nil:
		return "", fmt.Errorf("%s cannot be read", paths[0])
	case was.id == "":
		return "", notes.ErrTooBig
	}
	return was.id, nil
}

// keep makes a version of what is different in now. Of what is gone it looks at paths, or
// at everything when that is nil. It reports whether there is more to do.
func (h *History) keep(now there, paths []string) (more bool, err error) {
	gone := func() []string {
		of := slices.Clone(paths)
		if paths == nil {
			of = slices.Sorted(maps.Keys(h.kept))
		}
		// Another qbs may have kept a note that came after the look.
		return slices.DeleteFunc(of, func(path string) bool { return h.kept[path] == "" || !now.gone(path) || now.stands(path) })
	}
	if len(now.files) == 0 && !h.exists() {
		return false, nil // so nothing is made for a folder without notes
	}
	same := true
	for path, info := range now.files {
		same = same && h.done(path, info)
	}
	if same && h.kept != nil && h.exists() && len(gone()) == 0 {
		return false, nil
	}
	if h.seen == nil {
		h.seen = map[string]seen{}
	}
	for range 3 {
		if err = h.learn(); err == nil {
			err = h.rememberForeign(now.notes)
		}
		if err != nil {
			return false, err
		}
		if more, err = h.add(now, gone(), paths != nil); err == nil {
			return more, nil
		}
		// Another qbs that added something first is no reason to give up.
	}
	return false, err
}

// settled is how old a change must be before its time tells it from the next one.
const settled = 2 * time.Second

// add makes one version in which the files at gone are not there, and those of now are as
// they are, up to a batch of them. asked says that somebody does something with those very files.
func (h *History) add(now there, gone []string, asked bool) (more bool, err error) {
	used, err := h.used()
	if err != nil {
		return false, err
	}
	var changes bytes.Buffer
	kept, read := maps.Clone(h.kept), 0
	for _, path := range gone {
		fmt.Fprintf(&changes, "D \"%s\"\n", quoted.Replace(path))
		delete(kept, path)
	}
	for _, path := range slices.Sorted(maps.Keys(now.files)) {
		info := now.files[path]
		if h.done(path, info) {
			continue
		}
		if read > batch {
			more = true
			break
		}
		content, err := now.read(path)
		if err != nil {
			continue // it is gone or locked, and the next look finds out
		}
		file := seen{size: info.Size(), id: notes.PastID(content)}
		// A time ahead of this computer's clock must count too, or it would never settle.
		if time.Since(info.ModTime()).Abs() > settled {
			file.at = info.ModTime()
		}
		// What is kept already stays so, however little room is left. Of a file over
		// shared.MaxFile nothing was read, so its ID says nothing.
		if (info.Size() > shared.MaxFile || file.id != kept[path]) && !notes.Keeps(max(info.Size(), int64(len(content))), utf8.Valid(content), used) {
			file.id = ""
		}
		h.seen[path] = file
		read += len(content)
		// While unsure, only what somebody may change or delete now is taken in, so that it
		// can come back, and never what would say that this is the project of these versions.
		if file.id == "" || file.id == kept[path] || h.unsure.Load() && !(asked && aside(path)) {
			continue
		}
		fmt.Fprintf(&changes, "M 100644 inline \"%s\"\ndata %d\n%s\n", quoted.Replace(path), len(content), content)
		kept[path] = file.id
		used += int64(len(content))
	}
	if changes.Len() == 0 {
		return more, nil
	}
	head, err := h.commit(&changes)
	if err != nil {
		return false, err
	}
	h.head, h.kept, h.untidy = head, kept, true
	return more, nil
}

// read returns what the file at path holds, or only its beginning when that is too much for
// any version.
func (t there) read(path string) ([]byte, error) {
	folder, name, _ := strings.Cut(path, "/")
	file, err := t.roots[folder].Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if t.files[path].Size() > shared.MaxFile {
		return nil, nil
	}
	return io.ReadAll(io.LimitReader(file, shared.MaxFile+1))
}

var quoted = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// commit makes a version of changes and returns its name. git fast-import needs no files of
// its own beside the notes for that, and refuses when another program added one since head.
func (h *History) commit(changes io.Reader) (string, error) {
	from := ""
	if h.head != "" {
		from = "from " + h.head + "\n"
	}
	// No name or address of the user is in it, since the versions may go online.
	start := fmt.Sprintf("commit %s\nmark :1\ncommitter qbs <qbs@localhost> %d +0000\ndata 0\n%s", main, time.Now().Unix(), from)
	whole := io.MultiReader(strings.NewReader(start), changes, strings.NewReader("\nget-mark :1\ndone\n"))
	out, err := h.git(whole, "fast-import", "--quiet", "--done")
	return strings.TrimSpace(string(out)), err
}

// Tidy implements notes.History. Others may add versions meanwhile.
func (h *History) Tidy() error {
	h.mu.Lock()
	untidy := h.untidy
	h.untidy = false
	h.mu.Unlock()
	if !untidy {
		return nil
	}
	// What fast-import says when it fails has the names of notes in it.
	crashed, _ := filepath.Glob(filepath.Join(h.repository, "fast_import_crash_*"))
	for _, report := range crashed {
		_ = os.Remove(report)
	}
	_, err := h.git(nil, "-c", "gc.auto=1000", "-c", "gc.autoDetach=false", "gc", "--auto", "--quiet")
	return err
}

// record is a line of git log --raw: what one version did to one file.
type record struct {
	// in counts the versions that the log lists, from 1 on.
	in int
	at time.Time
	// did is A, C, D, M or R: added, copied, deleted, changed or renamed.
	did       byte
	was, is   string
	from, now string // the same path, unless did is C or R
}

// log returns what the versions did, the latest first.
func (h *History) log(args ...string) ([]record, error) {
	if !h.exists() {
		return nil, nil
	}
	head, err := h.latest()
	if err != nil || head == "" {
		return nil, err
	}
	return h.logOf(head, args...)
}

// logOf is log up to the commit head.
func (h *History) logOf(head string, args ...string) ([]record, error) {
	out, err := h.git(nil, slices.Concat([]string{"log", head, "--raw", "--no-abbrev", "-z", "--format=%x02%ct"}, args)...)
	if err != nil {
		return nil, err
	}
	var records []record
	var at time.Time
	in := 0
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		if seconds, ok := strings.CutPrefix(fields[i], "\x02"); ok {
			n, _ := strconv.ParseInt(seconds, 10, 64)
			at = time.Unix(n, 0)
			in++
			continue
		}
		about := strings.Fields(fields[i]) // :100644 100644 was is M
		if len(about) != 5 || i+1 == len(fields) {
			continue
		}
		i++
		line := record{in: in, at: at, did: about[4][0], was: about[2], is: about[3], from: fields[i], now: fields[i]}
		if (line.did == 'R' || line.did == 'C') && i+1 < len(fields) {
			i++
			line.now = fields[i]
		}
		records = append(records, line)
	}
	return records, nil
}

// Of implements notes.History.
func (h *History) Of(path string) ([]notes.Past, error) {
	// While unsure, a file that is there is not the one of its name that was, so only what it
	// holds now is its version.
	only := ""
	if h.unsure.Load() {
		h.mu.Lock()
		now, err := h.look(path)
		now.close()
		only = h.seen[path].id
		h.mu.Unlock()
		if err != nil {
			return nil, err
		}
		if now.gone(path) {
			only = ""
		} else if only == "" {
			return nil, nil
		}
	}
	records, err := h.log("--follow", "-M", "--", path)
	var list []notes.Past
	for _, line := range records {
		past := notes.Past{ID: line.is, Path: line.now, At: line.at}
		if line.did == 'D' {
			past.ID = ""
		}
		// A note is its content: with another name only, it is what it was before.
		if last := len(list) - 1; last >= 0 && list[last].ID == past.ID {
			list = list[:last]
		}
		list = append(list, past)
		if line.did == 'C' {
			break // what comes before is another note, which this one was made from
		}
	}
	if only != "" {
		list = slices.DeleteFunc(list[:min(len(list), 1)], func(past notes.Past) bool { return past.ID != only })
	}
	return list, err
}

// Deleted implements notes.History.
func (h *History) Deleted() ([]notes.Deleted, error) {
	// Only a note with the very same content is taken for one with a new name.
	records, err := h.log("-M100%")
	var list []notes.Deleted
	later := map[string]bool{}
	for _, line := range records {
		if line.did == 'D' && !later[line.now] {
			list = append(list, notes.Deleted{ID: line.was, Path: line.now, At: line.at})
		}
		later[line.from], later[line.now] = true, true
	}
	return list, err
}

// Read implements notes.History.
func (h *History) Read(id string) ([]byte, error) {
	if !notes.IsPastID(id) || !h.exists() {
		return nil, fmt.Errorf("version %q: %w", id, fs.ErrNotExist)
	}
	content, err := h.git(nil, "cat-file", "blob", id)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, fmt.Errorf("version %q: %w", id, fs.ErrNotExist)
	}
	return content, err
}

// Compare implements notes.History.
func (h *History) Compare(from, to string) ([]notes.Change, error) {
	if !notes.IsPastID(from) || !notes.IsPastID(to) {
		return nil, fmt.Errorf("versions %q and %q: %w", from, to, fs.ErrNotExist)
	}
	out, err := h.git(nil, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--word-diff=porcelain", from, to)
	if err != nil {
		return nil, err
	}
	var changes []notes.Change
	say := func(kind notes.ChangeKind, text string) {
		if last := len(changes) - 1; last >= 0 && changes[last].Kind == kind {
			changes[last].Text += text
			return
		}
		changes = append(changes, notes.Change{Kind: kind, Text: text})
	}
	kinds := map[byte]notes.ChangeKind{' ': notes.Same, '+': notes.Added, '-': notes.Removed}
	_, body, _ := strings.Cut(string(out), "\n@@")
	// The first line is the rest of where the piece is, as after each @@ below.
	for i, line := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
		switch {
		case i == 0 || strings.HasPrefix(line, "@@"):
			if i > 0 || line != "" && !strings.HasPrefix(line, " -1 ") && !strings.HasPrefix(line, " -1,") {
				say(notes.Skipped, "")
			}
		case line == "~":
			say(notes.Same, "\n")
		case line != "" && kinds[line[0]] != "":
			say(kinds[line[0]], line[1:])
		}
	}
	return changes, nil
}
