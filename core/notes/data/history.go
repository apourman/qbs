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
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	notes "github.com/apourman/qbs/core/notes/domain"
	environment "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// History keeps the versions of one project's notes in a Git repository of qbs's own, which
// has no files checked out (docs/adr/0004-note-versions.md). Several qbs may add to one.
type History struct {
	// repository is its folder, which the first version makes.
	repository string
	// find says where the notes are now.
	find func() (map[string]shared.NoteFolder, error)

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
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir", h.repository, "--literal-pathspecs"}, args...)...)
	// Git for Windows knows /dev/null too. GitHub takes no other hash than sha1.
	cmd.Env = append(environment.GitEnviron(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_COUNT=0",
		"GIT_CONFIG_PARAMETERS=", "GIT_DEFAULT_HASH=sha1", "GIT_DEFAULT_REF_FORMAT=files", "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = time.Second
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
	head, err := h.latest()
	if err != nil || h.kept != nil && head == h.head {
		return err
	}
	kept := map[string]string{}
	if head != "" {
		list, err := h.git(nil, "ls-tree", "-r", "-z", head)
		if err != nil {
			return err
		}
		for _, entry := range strings.Split(string(list), "\x00") {
			if about, path, ok := strings.Cut(entry, "\t"); ok {
				kept[path] = about[strings.LastIndex(about, " ")+1:]
			}
		}
	}
	h.head, h.kept = head, kept
	return nil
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
	folders, err := h.find()
	now := there{map[string]*os.Root{}, map[string]fs.FileInfo{}, nil}
	if err != nil {
		return now, err
	}
	for folder, at := range folders {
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
			case !notes.Keepable(entry.Name()):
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
		if root == nil || !fs.ValidPath(path) || slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool { return !notes.Keepable(part) }) {
			continue
		}
		info, err := root.Lstat(filepath.FromSlash(name))
		if err == nil && info.Mode().IsRegular() {
			now.files[path] = info
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			now.unread = append(now.unread, path)
		}
	}
	return now, nil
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
	for path, was := range h.seen {
		if info := now.files[path]; now.gone(path) {
			delete(h.seen, path)
		} else if info != nil && was.id == "" {
			large = append(large, notes.Large{Path: path, Size: info.Size()})
		}
	}
	slices.SortFunc(large, func(a, b notes.Large) int { return cmp.Compare(a.Path, b.Path) })
	return large, more, nil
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
		if paths == nil {
			return slices.DeleteFunc(slices.Sorted(maps.Keys(h.kept)), func(path string) bool { return !now.gone(path) })
		}
		return slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return h.kept[path] == "" || !now.gone(path) })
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
		if err = h.learn(); err != nil {
			return false, err
		}
		if more, err = h.add(now, gone()); err == nil {
			return more, nil
		}
		// Another qbs that added something first is no reason to give up.
	}
	return false, err
}

// settled is how old a change must be before its time tells it from the next one.
const settled = 2 * time.Second

// add makes one version in which the files at gone are not there, and those of now are as
// they are, up to a batch of them.
func (h *History) add(now there, gone []string) (more bool, err error) {
	var version *version
	defer func() { version.drop() }()
	kept, used, read := maps.Clone(h.kept), int64(-1), 0
	for _, path := range gone {
		version = h.begin(version)
		version.delete(path)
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
		if used < 0 {
			if used, err = h.used(); err != nil {
				return false, err
			}
		}
		content, err := now.read(path)
		if err != nil {
			continue // it is gone or locked, and the next look finds out
		}
		file := seen{size: info.Size(), id: notes.PastID(content)}
		if time.Since(info.ModTime()) > settled {
			file.at = info.ModTime()
		}
		if !notes.Keeps(max(info.Size(), int64(len(content))), utf8.Valid(content), used) {
			file.id = ""
		}
		h.seen[path] = file
		read += len(content)
		if file.id == "" || file.id == kept[path] {
			continue
		}
		version = h.begin(version)
		version.write(path, content)
		kept[path] = file.id
		used += int64(len(content))
	}
	if version == nil {
		return more, nil
	}
	head, err := version.finish()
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

// version is one that is being written, by git fast-import: it makes a version without
// files of its own beside the notes. Only its last step makes the version count, and it
// refuses when another program added one since head.
type version struct {
	pipe *io.PipeWriter
	done chan struct{}
	out  []byte
	err  error
}

// begin returns v, or starts one when there is none yet.
func (h *History) begin(v *version) *version {
	if v != nil {
		return v
	}
	reader, writer := io.Pipe()
	v = &version{pipe: writer, done: make(chan struct{})}
	go func() {
		defer close(v.done)
		v.out, v.err = h.git(reader, "fast-import", "--quiet", "--done")
		reader.CloseWithError(cmp.Or(v.err, io.ErrClosedPipe))
	}()
	// No name or address of the user is in it, since the versions may go online.
	fmt.Fprintf(v.pipe, "commit %s\nmark :1\ncommitter qbs <qbs@localhost> %d +0000\ndata 0\n", main, time.Now().Unix())
	if h.head != "" {
		fmt.Fprintf(v.pipe, "from %s\n", h.head)
	}
	return v
}

var quoted = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func (v *version) delete(path string) { fmt.Fprintf(v.pipe, "D \"%s\"\n", quoted.Replace(path)) }

func (v *version) write(path string, content []byte) {
	fmt.Fprintf(v.pipe, "M 100644 inline \"%s\"\ndata %d\n", quoted.Replace(path), len(content))
	_, _ = v.pipe.Write(content)
	fmt.Fprintln(v.pipe)
}

// finish makes the version count, and returns the name of its commit.
func (v *version) finish() (string, error) {
	fmt.Fprint(v.pipe, "\nget-mark :1\ndone\n")
	v.pipe.Close()
	<-v.done
	return strings.TrimSpace(string(v.out)), v.err
}

// drop leaves the version unmade, unless it is finished or there is none.
func (v *version) drop() {
	if v != nil {
		v.pipe.Close() // without "done", it changes nothing
		<-v.done
	}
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
	out, err := h.git(nil, slices.Concat([]string{"log", head, "--raw", "--no-abbrev", "-z", "--format=%x02%ct"}, args)...)
	if err != nil {
		return nil, err
	}
	var records []record
	var at time.Time
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		if seconds, ok := strings.CutPrefix(fields[i], "\x02"); ok {
			n, _ := strconv.ParseInt(seconds, 10, 64)
			at = time.Unix(n, 0)
			continue
		}
		about := strings.Fields(fields[i]) // :100644 100644 was is M
		if len(about) != 5 || i+1 == len(fields) {
			continue
		}
		i++
		line := record{at: at, did: about[4][0], was: about[2], is: about[3], from: fields[i], now: fields[i]}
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
