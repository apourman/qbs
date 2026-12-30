package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	leftovers "github.com/apourman/qbs/core/leftovers/domain"
)

var (
	finalPathName        = syscall.NewLazyDLL("kernel32.dll").NewProc("GetFinalPathNameByHandleW")
	queryInformationFile = syscall.NewLazyDLL("ntdll.dll").NewProc("NtQueryInformationFile")
)

const (
	readData       = 0x1     // FILE_READ_DATA
	writeData      = 0x2     // FILE_WRITE_DATA
	readAttributes = 0x80    // FILE_READ_ATTRIBUTES
	deleteAccess   = 0x10000 // DELETE

	shareAll = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | 0x4 // FILE_SHARE_DELETE

	sharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
)

// open opens the file or directory at path. A link at its end is opened itself,
// unless follow is set.
func open(path string, access, share uint32, follow bool) (syscall.Handle, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	flags := uint32(syscall.FILE_FLAG_BACKUP_SEMANTICS) // which directories need
	if !follow {
		flags |= syscall.FILE_FLAG_OPEN_REPARSE_POINT
	}
	handle, err := syscall.CreateFile(name, access, share, nil, syscall.OPEN_EXISTING, flags, 0)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return handle, nil
}

// fileID identifies a file whatever its name.
type fileID struct{ volume, high, low uint32 }

// usage returns the size of a file, counting a file with several names once:
// Cargo hard-links much of its build output.
func usage(path string, info fs.FileInfo, seen map[fileID]bool) int64 {
	if !info.Mode().IsRegular() {
		return 0
	}
	handle, err := open(path, 0, shareAll, false)
	if err != nil {
		return info.Size()
	}
	defer syscall.CloseHandle(handle)
	var about syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(handle, &about); err != nil || about.NumberOfLinks < 2 {
		return info.Size()
	}
	id := fileID{about.VolumeSerialNumber, about.FileIndexHigh, about.FileIndexLow}
	if seen[id] {
		return 0
	}
	seen[id] = true
	return info.Size()
}

// resolve returns the one path of what is at path, without links, junctions, short
// names or drives that stand for a folder. filepath.EvalSymlinks leaves junctions in.
func resolve(path string) (string, error) {
	handle, err := open(path, 0, shareAll, true)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(handle)
	name := make([]uint16, 1<<15) // as long as a path gets
	if n, _, err := finalPathName.Call(uintptr(handle), uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)), 0); n == 0 || int(n) > len(name) {
		return "", &fs.PathError{Op: "resolve", Path: path, Err: err}
	}
	real := syscall.UTF16ToString(name)
	if share, ok := strings.CutPrefix(real, `\\?\UNC\`); ok {
		return `\\` + share, nil
	}
	return strings.TrimPrefix(real, `\\?\`), nil
}

// fold returns what the names of one file have in common: Git may have it in other case
// than the disk.
func fold(name string) string { return strings.ToLower(name) }

// seesPrograms says why inUse would not work here, if so.
func seesPrograms() error { return nil }

// inUse reports whether a running program, of any user or in WSL, works in the folder or
// has anything in it open. Windows does not say which folder a program works in, but the
// program holds it open, so nobody else can then have it to themselves.
//
// Having something to oneself is in the way of a program that starts to use it just then,
// so a folder that stays anyway is left alone, now and while the rest is looked at.
//
// ponytail: one file at a time, about 10 seconds for 30,000; ask about several at once if
// people wait for it.
func inUse(folder leftovers.Folder) (bool, error) {
	if folder.KeepAll(time.Now().Add(time.Hour)) != "" {
		return false, nil
	}
	used := false
	err := filepath.WalkDir(folder.Path, func(path string, entry fs.DirEntry, err error) error {
		if err == nil {
			err = soon(func() error { return free(path, entry) })
		}
		switch {
		case errors.Is(err, sharingViolation):
			used = true
			return fs.SkipAll
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return fmt.Errorf("cannot tell whether a program works in it: %w", err)
		}
		return nil
	})
	return used, err
}

// free returns nil when no program uses what is at path, and sharingViolation when one does.
func free(path string, entry fs.DirEntry) error {
	access := uint32(deleteAccess)
	if entry.Type().IsRegular() {
		access |= writeData // which Windows refuses for a program that runs
	}
	handle, err := open(path, access, 0, false)
	if err == nil {
		return syscall.CloseHandle(handle)
	}
	if access == deleteAccess || !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return err
	}
	// Nobody may write to a read-only file.
	if handle, err = open(path, deleteAccess|readData, 0, false); err != nil {
		return err
	}
	var start [2]byte
	_, err = syscall.Read(handle, start[:])
	if err = errors.Join(err, syscall.CloseHandle(handle)); err != nil || string(start[:]) != "MZ" {
		return err
	}
	return notRunning(path)
}

// notRunning returns sharingViolation when the program or library at path runs. It takes
// too long to ask this about every file.
func notRunning(path string) error {
	handle, err := open(path, readAttributes, shareAll, false)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)
	const processIDsUsingFile, moreThanFits = 47, 0xC0000004 // FileProcessIdsUsingFileInformation, STATUS_INFO_LENGTH_MISMATCH
	var status [2]uintptr
	var users struct {
		count uint32
		ids   [64]uintptr
	}
	result, _, _ := queryInformationFile.Call(uintptr(handle), uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&users)), unsafe.Sizeof(users), processIDsUsingFile)
	switch {
	case uint32(result) == moreThanFits || result == 0 && users.count > 0:
		return sharingViolation
	case result != 0:
		return fmt.Errorf("ask Windows which programs use %s: status %#x", path, uint32(result))
	}
	return nil
}

// soon tries again for a second while Windows says that a program is in the way: a virus
// scanner or the search index looks at a file for a moment only.
func soon(try func() error) error {
	for range 10 {
		err := try()
		if !errors.Is(err, sharingViolation) && !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return try()
}

// RemoveDirectory implements leftovers.Store. It gives the directory another name before it
// removes it. Windows does that only while no program has anything in it open, so all of it
// goes or nothing does, and what a removal that stops half-way leaves is not taken for the
// directory it was.
func (s Store) RemoveDirectory(path string) error {
	if strings.HasSuffix(path, leftovers.Removing) {
		return removeAside(path)
	}
	aside, err := setAside(path)
	if err != nil {
		return err
	}
	return removeAside(aside)
}

// RemoveWorktree implements leftovers.Store. It does what git worktree remove does, which on
// Windows leaves the folder of a worktree with a junction in it there, forgets the worktree
// all the same, and says nothing.
func (s Store) RemoveWorktree(path string) error {
	gitDir, err := git(path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	gitDir = strings.TrimSuffix(gitDir, "\n")
	// Git checks for these itself, but only while the folder is where it was.
	if exists(filepath.Join(gitDir, "modules")) {
		return errors.New("it had submodules, whose repositories would go with it")
	}
	aside, err := setAside(path)
	if err != nil {
		return err
	}
	// No program can write to it by its name any more. Git gets told where it is, or it
	// would list the worktree at its other name.
	files, err := uncommitted(aside, "--git-dir="+gitDir, "--work-tree="+aside)
	if err == nil && len(files) > 0 {
		err = errors.New("uncommitted or untracked file: " + files[0])
	}
	if err == nil {
		_, err = git(s.primary, "worktree", "remove", "--", path)
	}
	if err != nil {
		return errors.Join(err, soon(func() error { return os.Rename(aside, path) }))
	}
	return removeAside(aside)
}

func setAside(path string) (string, error) {
	aside := path + leftovers.Removing
	if exists(aside) {
		return "", fmt.Errorf("all of it is still there: %s from an earlier time is in the way", aside)
	}
	err := soon(func() error { return os.Rename(path, aside) })
	var link *os.LinkError
	if errors.As(err, &link) {
		err = fmt.Errorf("all of it is still there, as a program may have something in it open: %w", link.Err)
	}
	return aside, err
}

func removeAside(aside string) error {
	if err := soon(func() error { return os.RemoveAll(aside) }); err != nil {
		return fmt.Errorf("only a part is gone, and the rest is now in %s: %w", aside, err)
	}
	return nil
}
