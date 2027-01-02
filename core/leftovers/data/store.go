// Package data finds, measures and removes what sessions left in a Git
// repository's worktrees and in their temp folders.
package data

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	leftovers "github.com/apourman/qbs/core/leftovers/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Store implements leftovers.Store for one repository.
type Store struct {
	primary string
	// linked holds the repository's other worktrees by path.
	linked map[string]worktree
	// sessions holds the temp folders of the repository's sessions.
	sessions []string
	// notes is where the project's notes are.
	notes shared.Notes
}

// Open reads the worktrees of the repository holding dir, and finds its
// sessions' folders in temp, where Claude Code keeps those of every project. findNotes
// says where its notes are.
func Open(dir, temp string, findNotes leftovers.FindNotes) (Store, error) {
	if err := seesPrograms(); err != nil {
		return Store{}, err
	}
	trees, err := worktrees(dir)
	if err != nil {
		return Store{}, err
	}
	store := Store{linked: map[string]worktree{}}
	if store.primary, err = resolve(trees[0].path); err != nil {
		return Store{}, err
	}
	// When the notes folder cannot be read, a note in a worktree counts as the only copy.
	store.notes, _ = findNotes.Execute(store.primary)
	for _, tree := range trees[1:] {
		tree.path, err = resolve(tree.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // the folder is gone already
		}
		if err != nil {
			return Store{}, err
		}
		store.linked[tree.path] = tree
	}
	// Windows may name the user's temp folder by a short name.
	if runtime.GOOS == "windows" && filepath.IsAbs(temp) {
		if parent, err := resolve(filepath.Dir(temp)); err == nil {
			temp = filepath.Join(parent, filepath.Base(temp))
		}
	}
	projects, err := folders(temp)
	if err != nil {
		return Store{}, err
	}
	for _, project := range projects {
		if !leftovers.HoldsSessions(fold(store.primary), fold(filepath.Base(project))) {
			continue
		}
		found, err := folders(project)
		if err != nil {
			return Store{}, err
		}
		for _, path := range found {
			if _, linked := store.linked[path]; !linked && leftovers.IsSession(filepath.Base(path)) {
				store.sessions = append(store.sessions, path)
			}
		}
	}
	return store, nil
}

// folders returns the folders in dir. There are none when dir does not exist,
// or is a relative path or reached through a link: its entries could then be
// anywhere, and no process would seem to work in them.
func folders(dir string) ([]string, error) {
	real, err := resolve(dir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && (fold(real) != fold(dir) || !filepath.IsAbs(dir)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(real)
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() {
			paths = append(paths, filepath.Join(real, entry.Name()))
		}
	}
	return paths, err
}

// Folders implements leftovers.Store.
func (s Store) Folders() ([]string, error) {
	paths := slices.Clone(s.sessions)
	for path := range s.linked {
		if !s.inSession(path) {
			paths = append(paths, path)
		}
	}
	found, err := folders(filepath.Join(s.primary, ".claude", "worktrees"))
	if err != nil || len(found) == 0 {
		return paths, err
	}
	idx, err := tracked(s.primary)
	if err != nil {
		return nil, err
	}
	for _, path := range found {
		// A folder with a file the primary checkout tracks is part of it.
		if !s.holdsWorktree(path) && !idx.dirs[fold(".claude/worktrees/"+filepath.Base(path))] {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// inSession reports whether path is in a temp folder of the repository's
// sessions.
func (s Store) inSession(path string) bool {
	return slices.ContainsFunc(s.sessions, func(session string) bool { return inside(session, path) })
}

// holdsWorktree reports whether path is, or has inside it, a listed worktree.
func (s Store) holdsWorktree(path string) bool {
	for linked := range s.linked {
		if inside(path, linked) {
			return true
		}
	}
	return inside(path, s.primary)
}

// Inspect implements leftovers.Store.
func (s Store) Inspect(path string) leftovers.Folder {
	tree, listed := s.linked[path]
	session := slices.Contains(s.sessions, path)
	folder := leftovers.Folder{
		Path:     path,
		Name:     filepath.Base(path),
		Outside:  !inside(s.primary, path) && !s.inSession(path),
		Session:  session,
		Unlisted: !listed && !session,
		Locked:   tree.locked,
	}
	var err error
	switch {
	case listed:
		err = s.inspectWorktree(&folder, tree)
	case folder.Session:
		err = s.inspectSession(&folder)
	default:
		err = s.inspectUnlisted(&folder)
	}
	// Read last, so a session that started meanwhile still counts.
	if err == nil {
		folder.InUse, err = inUse(folder)
	}
	if err != nil {
		folder.Unread = err.Error()
	}
	return folder
}

func (s Store) inspectWorktree(folder *leftovers.Folder, tree worktree) error {
	// Without its .git file, Git would answer for the checkout around it.
	top, err := git(tree.path, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if top, err = resolve(strings.TrimSuffix(top, "\n")); err != nil {
		return err
	}
	if top != tree.path {
		return errors.New("Git sees no worktree here")
	}
	if folder.OnBranch, err = tree.onBranch(); err != nil {
		return err
	}
	if folder.UnderWay, err = underWay(tree.path); err != nil {
		return err
	}
	idx, err := tracked(tree.path)
	if err != nil {
		return err
	}
	changes, err := uncommitted(tree.path)
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for _, file := range changes {
		changed[fold(file)] = true
	}
	if len(changes) > 0 {
		folder.Uncommitted = changes[0]
	}
	dirs := parents(changes)
	untracked := func(rel string) (bool, error) { return dirs[fold(rel)], nil }
	return s.scan(folder, tree.path, idx, untracked, func(file, rel string, info fs.FileInfo) {
		watched, inIndex := idx.files[fold(rel)]
		folder.See(leftovers.File{
			Path:    rel,
			Tracked: inIndex,
			Watched: watched,
			Changed: changed[fold(rel)],
			Link:    isLink(file, info),
			Copied:  func() bool { return s.copied(file, rel, info, folder.Path) },
		})
	})
}

// inspectUnlisted looks at a folder Git knows nothing about any more. The
// primary checkout says what would be ignored or tracked at the same path.
func (s Store) inspectUnlisted(folder *leftovers.Folder) error {
	if alive(filepath.Join(folder.Path, ".git")) {
		folder.Nested = ".git"
	}
	var err error
	if folder.Moved, err = s.stillListed(folder.Path); err != nil {
		return err
	}
	idx, err := tracked(s.primary)
	if err != nil {
		return err
	}
	// Without an index of its own, every file in it that Git does not ignore
	// counts as untracked.
	untracked := func(rel string) (bool, error) {
		return unignored(s.primary, filepath.Join(folder.Path, rel), rel)
	}
	return s.scan(folder, s.primary, idx, untracked, func(_, rel string, _ fs.FileInfo) {
		folder.SeeUnlisted(rel)
	})
}

// stillListed reports whether the .git file in the folder at path names a
// worktree the repository still has, as after the repository or the worktree
// was moved.
func (s Store) stillListed(path string) (bool, error) {
	target := pointer(filepath.Join(path, ".git"))
	if target == "" {
		return false, nil // alive reports one that cannot be read
	}
	common, err := git(s.primary, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return false, err
	}
	return exists(filepath.Join(strings.TrimSuffix(common, "\n"), "worktrees", filepath.Base(target))), nil
}

// inspectSession looks at a session's temp folder. The repository's worktrees
// in it are folders of their own, so their size is theirs.
func (s Store) inspectSession(folder *leftovers.Folder) error {
	for _, path := range slices.Sorted(maps.Keys(s.linked)) {
		if inside(folder.Path, path) {
			folder.Worktrees = append(folder.Worktrees, s.Inspect(path))
		}
	}
	return walk(folder, func(path string, info fs.FileInfo, size int64) error {
		if slices.ContainsFunc(folder.Worktrees, func(w leftovers.Folder) bool { return inside(w.Path, path) }) {
			return nil
		}
		folder.Size += size
		// A worktree and its repository go together or not at all: each may hold
		// work the other needs. A repository that is gone may only have moved.
		switch {
		case info.Name() == ".git" && info.Mode().IsRegular():
			if !inside(folder.Path, pointer(path)) {
				folder.Nested = filepath.Dir(path)
			}
		case info.Name() == "gitdir" && filepath.Base(filepath.Dir(filepath.Dir(path))) == "worktrees":
			// A copy of a repository names worktrees that lead back to the
			// original, so only one that leads here counts, or one that nobody
			// should look at.
			tree := path
			if !foreign(path, path) {
				tree = backlink(path)
			}
			if foreign(path, tree) || !inside(folder.Path, tree) && inside(folder.Path, pointer(tree)) {
				folder.Backs = filepath.Dir(tree)
			}
		}
		return nil
	})
}

// walk calls visit for the folder and everything in it, with the space
// each takes, and records when any of it last changed.
func walk(folder *leftovers.Folder, visit func(path string, info fs.FileInfo, size int64) error) error {
	seen := map[fileID]bool{}
	return filepath.WalkDir(folder.Path, func(path string, entry fs.DirEntry, err error) error {
		var info fs.FileInfo
		if err == nil {
			info, err = entry.Info()
		}
		if errors.Is(err, fs.ErrNotExist) {
			folder.Changed = time.Now() // it vanished while we looked
			return nil
		}
		if err != nil {
			return err
		}
		if info.ModTime().After(folder.Changed) {
			folder.Changed = info.ModTime()
		}
		return visit(path, info, usage(path, info, seen))
	})
}

// scan measures the folder and finds its build output, asking Git about the
// checkout at base. It calls visit for every file outside build output and
// nested repositories. untracked reports whether a directory holds a file that
// Git neither tracks nor ignores.
func (s Store) scan(folder *leftovers.Folder, base string, idx index, untracked func(rel string) (bool, error), visit func(file, rel string, info fs.FileInfo)) error {
	nested := ""
	if folder.Nested != "" {
		nested = folder.Path
	}
	return walk(folder, func(path string, info fs.FileInfo, size int64) error {
		rel := filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(path, folder.Path), string(filepath.Separator)))
		if i := buildAt(folder.Build, path); i >= 0 {
			folder.Build[i].Size += size
			if info.Name() == ".git" && alive(path) {
				folder.Build[i].Nested, folder.Nested = rel, rel
			}
			return nil
		}
		switch {
		case rel == "" || nested != "" && inside(nested, path):
		case !info.IsDir():
			visit(path, rel, info)
		case exists(filepath.Join(path, ".git")):
			nested, folder.Nested = path, rel+"/.git"
		case !s.holdsWorktree(path):
			build, err := leftovers.Directory{
				Name:      info.Name(),
				Tracked:   idx.dirs[fold(rel)],
				Untracked: func() (bool, error) { return untracked(rel) },
				Tagged:    exists(filepath.Join(path, "CACHEDIR.TAG")),
				Ignored:   func() (bool, error) { return ignored(base, strings.TrimSuffix(rel, leftovers.Removing)) },
			}.IsBuildOutput()
			if err != nil {
				return err
			}
			if build {
				folder.Build = append(folder.Build, leftovers.Build{Path: path, Size: size})
				return nil
			}
		}
		folder.Size += size
		return nil
	})
}

// isLink reports whether the file at path is a symbolic link or, on Windows, a junction,
// which Go only calls irregular.
func isLink(path string, info fs.FileInfo) bool {
	if info.Mode()&fs.ModeIrregular != 0 {
		_, err := os.Readlink(path)
		return err == nil
	}
	return info.Mode()&fs.ModeSymlink != 0
}

// buildAt returns which build output path is in, or -1.
func buildAt(build []leftovers.Build, path string) int {
	return slices.IndexFunc(build, func(b leftovers.Build) bool { return inside(b.Path, path) })
}

// original returns where the project itself keeps its file at rel: a note where its notes
// are, and all else in the primary checkout.
func (s Store) original(rel string) string {
	top, rest, _ := strings.Cut(rel, "/")
	if name, dotted := strings.CutPrefix(top, "."); dotted && slices.Contains(shared.NoteFolders, name) {
		return filepath.Join(s.notes.Folders[name].Path, rest)
	}
	return filepath.Join(s.primary, rel)
}

// copied reports whether the project itself has the same file at rel, and not as a link
// back into folder.
func (s Store) copied(file, rel string, info fs.FileInfo, folder string) bool {
	original, err := resolve(s.original(rel))
	if err != nil || inside(folder, original) || !info.Mode().IsRegular() {
		return false
	}
	other, err := os.Stat(original)
	return err == nil && other.Mode().IsRegular() && other.Size() == info.Size() && sameContent(file, original)
}

// sameContent compares the files a chunk at a time and stops at the first
// difference, so even one that does not end is read at most a chunk past the
// other's end.
func sameContent(a, b string) bool {
	x, err := os.Open(a)
	if err != nil {
		return false
	}
	defer x.Close()
	y, err := os.Open(b)
	if err != nil {
		return false
	}
	defer y.Close()
	p, q := make([]byte, 32<<10), make([]byte, 32<<10)
	for {
		n, errX := io.ReadFull(x, p)
		m, errY := io.ReadFull(y, q)
		if !bytes.Equal(p[:n], q[:m]) {
			return false
		}
		// Only the last chunk comes up short, and then it must for both.
		if errX != nil || errY != nil {
			return ended(errX) && ended(errY)
		}
	}
}

// ended reports whether io.ReadFull stopped because the file did.
func ended(err error) bool { return err == io.EOF || err == io.ErrUnexpectedEOF }

// alive reports whether the .git at path still leads to a repository. A
// worktree Git no longer lists keeps a .git file that points nowhere.
func alive(path string) bool {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil || !info.Mode().IsRegular() {
		return true
	}
	target := pointer(path)
	return target == "" || exists(target)
}

// pointer returns where the .git file at path leads, or "" when it leads
// nowhere, somewhere foreign, or cannot be read.
func pointer(path string) string {
	target, ok := strings.CutPrefix(readPath(path), "gitdir: ")
	if !ok {
		return ""
	}
	if target = named(path, target); foreign(path, target) {
		return ""
	}
	if real, err := resolve(target); err == nil {
		return real
	}
	return target
}

// backlink returns the .git file that a repository's gitdir file at path names.
func backlink(path string) string { return named(path, readPath(path)) }

// named returns the path that the file at path names as target, which may be a link.
func named(path, target string) string {
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	if foreign(path, target) {
		return target
	}
	if parent, err := resolve(filepath.Dir(target)); err == nil {
		return filepath.Join(parent, filepath.Base(target))
	}
	return filepath.Clean(target)
}

// foreign reports whether target may be on another computer than path, or a device. Windows
// signs the user in to any computer that a path names, so a repository someone else wrote
// does not get to choose one, nor to lead there through a link.
func foreign(path, target string) bool {
	volume := filepath.VolumeName(target)
	if volume == "" {
		return false // not on Windows
	}
	if !(len(volume) == 2 && volume[1] == ':') && !strings.EqualFold(volume, filepath.VolumeName(path)) {
		return true
	}
	target = filepath.Clean(target)
	for i := len(volume) + 1; i <= len(target); i++ {
		if i < len(target) && !os.IsPathSeparator(target[i]) {
			continue
		}
		if _, err := os.Readlink(target[:i]); err == nil {
			return true
		}
	}
	return false
}

// readPath returns what the small file at path holds, in which Git keeps a path.
// A repository someone else wrote can put anything there, or name anything as
// the next one to read, so only an ordinary file is read, and only its start:
// some under /proc say they are empty and go on for gigabytes.
func readPath(path string) string {
	if foreign(path, path) {
		return ""
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	data, _ := io.ReadAll(io.LimitReader(file, 64<<10))
	return strings.TrimSpace(string(data))
}

// exists reports whether path is there, or might be.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func inside(dir, path string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// WSL reports whether this Linux runs inside Windows, whose disk gets freed
// space back only once the WSL disk is compacted.
func WSL() bool {
	release, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return strings.Contains(strings.ToLower(string(release)), "microsoft")
}
