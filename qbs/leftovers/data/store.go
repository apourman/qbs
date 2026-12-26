// Package data finds, measures and removes what sessions left in a Git
// repository's worktrees.
package data

import (
	"bytes"
	"errors"
	"fmt"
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
	// Only a real folder of the primary checkout is listed: through a link, its
	// entries could be anywhere, and no process would seem to work in them.
	real, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && real != dir {
		return paths, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	idx, err := tracked(s.primary)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		// A folder with a file the primary checkout tracks is part of it.
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() && !s.holdsWorktree(path) && !idx.dirs[".claude/worktrees/"+entry.Name()] {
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
	// Without its .git file, Git would answer for the checkout around it.
	top, err := git(tree.path, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if top, err = filepath.EvalSymlinks(strings.TrimSuffix(top, "\n")); err != nil {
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
		changed[file] = true
	}
	if len(changes) > 0 {
		folder.Uncommitted = changes[0]
	}
	dirs := parents(changes)
	untracked := func(rel string) (bool, error) { return dirs[rel], nil }
	return s.scan(folder, tree.path, idx, untracked, func(file, rel string, info fs.FileInfo) {
		watched, inIndex := idx.files[rel]
		folder.See(leftovers.File{
			Path:    rel,
			Tracked: inIndex,
			Watched: watched,
			Changed: changed[rel],
			Link:    info.Mode()&fs.ModeSymlink != 0,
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
	data, err := os.ReadFile(filepath.Join(path, ".git"))
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if err != nil || !ok {
		return false, nil // no pointer; alive reports one that cannot be read
	}
	common, err := git(s.primary, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return false, err
	}
	return exists(filepath.Join(strings.TrimSuffix(common, "\n"), "worktrees", filepath.Base(target))), nil
}

// scan measures the folder and finds its build output, asking Git about the
// checkout at base. It calls visit for every file outside build output and
// nested repositories. untracked reports whether a directory holds a file that
// Git neither tracks nor ignores.
func (s Store) scan(folder *leftovers.Folder, base string, idx index, untracked func(rel string) (bool, error), visit func(file, rel string, info fs.FileInfo)) error {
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
		rel := strings.TrimPrefix(strings.TrimPrefix(path, folder.Path), string(filepath.Separator))
		if i := buildAt(folder.Build, path); i >= 0 {
			folder.Build[i].Size += size
			if entry.Name() == ".git" && alive(path) {
				folder.Build[i].Nested, folder.Nested = rel, rel
			}
			return nil
		}
		switch {
		case rel == "" || nested != "" && inside(nested, path):
		case !entry.IsDir():
			visit(path, rel, info)
		case exists(filepath.Join(path, ".git")):
			nested, folder.Nested = path, filepath.Join(rel, ".git")
		case !s.holdsWorktree(path):
			build, err := leftovers.Directory{
				Name:      entry.Name(),
				Tracked:   idx.dirs[rel],
				Untracked: func() (bool, error) { return untracked(rel) },
				Tagged:    exists(filepath.Join(path, "CACHEDIR.TAG")),
				Ignored:   func() (bool, error) { return ignored(base, rel) },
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

// ponytail: reads both files whole; compare in chunks if large copies matter.
func sameContent(a, b string) bool {
	x, errX := os.ReadFile(a)
	y, errY := os.ReadFile(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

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
