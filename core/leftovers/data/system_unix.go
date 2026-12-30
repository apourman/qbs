//go:build unix

package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	leftovers "github.com/apourman/qbs/core/leftovers/domain"
)

// fileID identifies a file whatever its name.
type fileID struct{ device, inode uint64 }

// usage returns the disk space a file takes, counting a file with several
// names once: Cargo hard-links much of its build output.
func usage(_ string, info fs.FileInfo, seen map[fileID]bool) int64 {
	stat := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() && stat.Nlink > 1 {
		id := fileID{uint64(stat.Dev), uint64(stat.Ino)}
		if seen[id] {
			return 0
		}
		seen[id] = true
	}
	return int64(stat.Blocks) * 512
}

// resolve returns the one path of what is at path, without links.
func resolve(path string) (string, error) { return filepath.EvalSymlinks(path) }

// fold returns what the names of one file have in common.
func fold(name string) string { return name }

// seesPrograms says why inUse would not work here, if so.
//
// ponytail: Linux and WSL only; use lsof for macOS when someone needs it.
func seesPrograms() error {
	if _, err := os.Readlink("/proc/self/cwd"); err != nil {
		return errors.New("cannot see which folders running processes work in; this command needs Windows, Linux or WSL")
	}
	return nil
}

// inUse reports whether a running process has its working directory in the folder.
// Linux hides those of other users' processes, which do not count.
func inUse(folder leftovers.Folder) (bool, error) {
	links, err := filepath.Glob("/proc/[0-9]*/cwd")
	if err != nil || len(links) == 0 {
		return false, fmt.Errorf("list running processes: %w", errors.Join(err, fs.ErrNotExist))
	}
	for _, link := range links {
		if cwd, err := os.Readlink(link); err == nil && inside(folder.Path, cwd) {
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
