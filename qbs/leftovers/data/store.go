// Package data finds, measures and removes what sessions left in a Git
// repository's worktrees.
package data

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	leftovers "github.com/apourman/qbs/qbs/leftovers/domain"
)

// Store implements leftovers.Store for one repository.
type Store struct {
	primary string
	// linked holds the repository's other worktrees by path.
	linked map[string]worktree
}

// Open reads the worktrees of the repository holding dir.
func Open(dir string) (Store, error) {
	// ponytail: Linux and WSL only; use lsof for macOS when someone needs it.
	if _, err := os.Readlink("/proc/self/cwd"); err != nil {
		return Store{}, errors.New("cannot see which folders running processes work in; this command needs Linux or WSL")
	}
	trees, err := worktrees(dir)
	if err != nil {
		return Store{}, err
	}
	store := Store{linked: map[string]worktree{}}
	if store.primary, err = filepath.EvalSymlinks(trees[0].path); err != nil {
		return Store{}, err
	}
	for _, tree := range trees[1:] {
		tree.path, err = filepath.EvalSymlinks(tree.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // the folder is gone already
		}
		if err != nil {
			return Store{}, err
		}
		store.linked[tree.path] = tree
	}
	return store, nil
}

// Folders implements leftovers.Store.
func (s Store) Folders() ([]string, error) {
	var paths []string
	for path := range s.linked {
		paths = append(paths, path)
	}
	dir := filepath.Join(s.primary, ".claude", "worktrees")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		if path := filepath.Join(dir, entry.Name()); entry.IsDir() && !s.holdsWorktree(path) {
			paths = append(paths, path)
		}
	}
	return paths, nil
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
	folder := leftovers.Folder{
		Path:     path,
		Name:     filepath.Base(path),
		Outside:  !inside(s.primary, path),
		Unlisted: !listed,
		Locked:   tree.locked,
	}
	var err error
	if listed {
		err = s.inspectWorktree(&folder, tree)
	} else {
		err = s.inspectUnlisted(&folder)
	}
	// Read last, so a session that started meanwhile still counts.
	if err == nil {
		folder.InUse, err = inUse(path)
	}
	if err != nil {
		folder.Unread = err.Error()
	}
	return folder
}

func (s Store) inspectWorktree(folder *leftovers.Folder, tree worktree) error {
	var err error
	if folder.OnBranch, err = tree.onBranch(); err != nil {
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
	untracked := map[string]bool{}
	for _, file := range changes {
		untracked[file] = true
	}
	err = s.scan(folder, tree.path, idx, func(file, rel string, info fs.FileInfo) {
		watched, tracked := idx.files[rel]
		switch {
		case rel == ".git" || watched || untracked[rel]:
		case tracked:
			folder.Uncommitted = rel // Git was told not to look, so nobody knows
		case info.Mode()&fs.ModeSymlink != 0:
		case folder.Unique == "" && !s.copied(file, rel, info, folder.Path):
			folder.Unique = rel
		}
	})
	for _, file := range changes {
		if buildAt(folder.Build, filepath.Join(folder.Path, file)) < 0 {
			folder.Uncommitted = file
			break
		}
	}
	return err
}

// inspectUnlisted looks at a folder Git knows nothing about any more. The
// primary checkout says what would be ignored or tracked at the same path.
func (s Store) inspectUnlisted(folder *leftovers.Folder) error {
	if alive(filepath.Join(folder.Path, ".git")) {
		folder.Nested = ".git"
	}
	idx, err := tracked(s.primary)
	if err != nil {
		return err
	}
	return s.scan(folder, s.primary, idx, func(_, rel string, _ fs.FileInfo) {
		if rel != ".git" && folder.Unique == "" {
			folder.Unique = rel
		}
	})
}

// scan measures the folder and finds its build output, asking Git about the
// checkout at base. It calls visit for every file outside build output and
// nested repositories.
func (s Store) scan(folder *leftovers.Folder, base string, idx index, visit func(file, rel string, info fs.FileInfo)) error {
	seen := map[fileID]bool{}
	nested := ""
	if folder.Nested != "" {
		nested = folder.Path
	}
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
		size := usage(info, seen)
		if i := buildAt(folder.Build, path); i >= 0 {
			folder.Build[i].Size += size
			return nil
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, folder.Path), string(filepath.Separator))
		switch {
		case rel == "" || nested != "" && inside(nested, path):
		case !entry.IsDir():
			visit(path, rel, info)
		case exists(filepath.Join(path, ".git")):
			nested, folder.Nested = path, filepath.Join(rel, ".git")
		case !s.holdsWorktree(path):
			build, err := leftovers.Directory{
				Name:    entry.Name(),
				Tracked: idx.dirs[rel],
				Tagged:  exists(filepath.Join(path, "CACHEDIR.TAG")),
				Ignored: func() (bool, error) { return ignored(base, rel) },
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

// buildAt returns which build output path is in, or -1.
func buildAt(build []leftovers.Build, path string) int {
	return slices.IndexFunc(build, func(b leftovers.Build) bool { return inside(b.Path, path) })
}

// copied reports whether the primary checkout has the same file at rel, and
// not as a link back into folder.
func (s Store) copied(file, rel string, info fs.FileInfo, folder string) bool {
	original, err := filepath.EvalSymlinks(filepath.Join(s.primary, rel))
	if err != nil || inside(folder, original) || !info.Mode().IsRegular() {
		return false
	}
	other, err := os.Stat(original)
	return err == nil && other.Mode().IsRegular() && other.Size() == info.Size() && sameContent(file, original)
}

func sameContent(a, b string) bool {
	left, err := os.Open(a)
	if err != nil {
		return false
	}
	defer left.Close()
	right, err := os.Open(b)
	if err != nil {
		return false
	}
	defer right.Close()
	x, y := make([]byte, 1<<16), make([]byte, 1<<16)
	for {
		n, errX := io.ReadFull(left, x)
		m, errY := io.ReadFull(right, y)
		if !bytes.Equal(x[:n], y[:m]) {
			return false
		}
		if errX != nil || errY != nil {
			return ended(errX) && ended(errY)
		}
	}
}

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
	data, err := os.ReadFile(path)
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if err != nil || !ok {
		return true
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return exists(target)
}

// exists reports whether path is there, or might be.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func inside(dir, path string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// inUse reports whether a running process has its working directory in dir.
// Linux hides those of other users' processes, which do not count.
func inUse(dir string) (bool, error) {
	links, err := filepath.Glob("/proc/[0-9]*/cwd")
	if err != nil || len(links) == 0 {
		return false, fmt.Errorf("list running processes: %w", errors.Join(err, fs.ErrNotExist))
	}
	for _, link := range links {
		if cwd, err := os.Readlink(link); err == nil && inside(dir, cwd) {
			return true, nil
		}
	}
	return false, nil
}

// RemoveDirectory implements leftovers.Store.
func (s Store) RemoveDirectory(path string) error { return os.RemoveAll(path) }

// RemoveWorktree implements leftovers.Store.
func (s Store) RemoveWorktree(path string) error {
	_, err := git(s.primary, "worktree", "remove", "--", path)
	return err
}

// WSL reports whether this Linux runs inside Windows, whose disk gets freed
// space back only once the WSL disk is compacted.
func WSL() bool {
	release, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return strings.Contains(strings.ToLower(string(release)), "microsoft")
}
