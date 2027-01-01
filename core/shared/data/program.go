package data

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// FromTar returns the program called name in a release archive for Linux or macOS.
func FromTar(archive []byte, name string) ([]byte, error) {
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	for reader := tar.NewReader(compressed); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("there is no %s in it", name)
		}
		if err != nil {
			return nil, err
		}
		if header.Name == name && header.Typeflag == tar.TypeReg {
			return io.ReadAll(reader)
		}
	}
}

// PutProgram puts program in path, whose folder is there, once check takes the file it is in,
// and asks check again for path. Check may be nil, which takes what can be read. An earlier
// program stays whole until the new one is there in one step, and comes back when that one
// does not last, so what fails or breaks off leaves one of the two. The error is a
// shared.TakenForVirus where a virus scanner is why.
func PutProgram(program []byte, path string, mode os.FileMode, check func(file string) error) error {
	name, exe := strings.CutSuffix(filepath.Base(path), ".exe")
	ends := ".new"
	if exe {
		ends = ".new.exe" // Windows starts nothing that is named otherwise
	}
	if check == nil {
		check = reads
	}
	file, err := writeNew(program, filepath.Dir(path), name+"-*"+ends, mode)
	defer os.Remove(file) // finds nothing once it is renamed
	if err == nil {
		err = check(file)
	}
	old := strings.TrimSuffix(file, ends) + ".old"
	if err == nil {
		err = swap(file, path, old, mode)
	}
	if err != nil {
		return taken(file, err)
	}
	if err := check(path); err != nil {
		err = taken(path, err)
		if gone(old) {
			return err // there was no earlier one
		}
		if back := untilFree(func() error { return over(old, path) }); back != nil {
			return fmt.Errorf("%v; the earlier one is still at %s: %w", err, old, back)
		}
		return err
	}
	ClearReplaced(path)
	return nil
}

// reads opens file, which is when a virus scanner looks at it.
func reads(file string) error {
	program, err := os.Open(file)
	if err != nil {
		return err
	}
	defer program.Close()
	if _, err = program.Read(make([]byte, 1)); errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// taken makes err a shared.TakenForVirus where Windows says so, or where file is gone just after
// it was put there, as a scanner of Windows leaves it.
func taken(file string, err error) error {
	if refused(err) || runtime.GOOS == "windows" && file != "" && gone(file) {
		return shared.TakenForVirus{Err: err}
	}
	return err
}

// refused reports whether Windows says that a file has a virus or unwanted software in it, or had
// and is deleted for it. No other system has an error of these numbers.
func refused(err error) bool {
	return errors.Is(err, syscall.Errno(225)) || errors.Is(err, syscall.Errno(226))
}

func gone(file string) bool {
	_, err := os.Lstat(file)
	return errors.Is(err, fs.ErrNotExist)
}

// writeNew puts program in a new file in dir, named as pattern says, and returns its path, or ""
// when there is none.
func writeNew(program []byte, dir, pattern string, mode os.FileMode) (string, error) {
	// A program that qbs starts meanwhile, such as Git, would have the file open too for a
	// moment, and Linux starts no program that is open for writing.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	_, err = file.Write(program)
	// WSL can be set to keep Linux's permissions on the files of Windows, and then starts only
	// what may be executed. Without them it may refuse this, and needs it for nothing.
	_ = file.Chmod(mode)
	// Without Sync a computer that loses power can have the new name and not what is in it.
	return file.Name(), errors.Join(err, file.Sync(), file.Close())
}

// held is how long another program, such as a virus scanner, may keep a new file from its place.
const held = 10 * time.Second

// swap renames file over path, and leaves the earlier program as old. Windows replaces a program
// that runs only when it has such a second name.
func swap(file, path, old string, mode os.FileMode) error {
	single := os.Link(path, old) // why the program can have no second name
	if single != nil {
		if earlier, err := os.ReadFile(path); err == nil && os.WriteFile(old, earlier, mode) != nil {
			_ = os.Remove(old) // half a program is none to put back
		}
	}
	err := untilFree(func() error { return over(file, path) })
	if err == nil {
		return nil
	}
	// ponytail: a program that runs from a disk without second names, such as a memory stick,
	// is not at path between these two. An update that breaks off just there leaves it as old.
	if single == nil || os.Rename(path, old) != nil {
		_ = os.Remove(old)
		return err
	}
	if err = over(file, path); err != nil {
		err = errors.Join(err, os.Rename(old, path))
	}
	return err
}

// over renames file to path, in the same folder, in one step that the end of qbs does not cut in
// two. Windows has two ways, and os.Rename takes the one that it refuses while anybody so much as
// looks at path. With both, whoever looks finds nothing at path for up to 0.4 seconds about once
// in 20,000 times on a busy disk (GitHub's machine). qbs cannot keep Windows from that.
func over(file, path string) error {
	folder, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer folder.Close()
	return folder.Rename(filepath.Base(file), filepath.Base(path))
}

// leftover is what follows a program's name in the files that PutProgram makes beside it.
var leftover = regexp.MustCompile(`^-\d+\.(old|new)(\.exe)?$`)

// left returns what PutProgram left beside path: with "old" the earlier programs, and with
// "new" those that never got into place.
func left(path, kind string) (files []fs.FileInfo) {
	name := strings.TrimSuffix(filepath.Base(path), ".exe")
	all, _ := os.ReadDir(filepath.Dir(path))
	for _, file := range all {
		rest, ours := strings.CutPrefix(file.Name(), name)
		if is := leftover.FindStringSubmatch(rest); !ours || is == nil || is[1] != kind {
			continue
		}
		if info, err := file.Info(); err == nil {
			files = append(files, info)
		}
	}
	return files
}

// checked is longer than a new program takes from its last byte to its place.
const checked = time.Minute

// ClearReplaced deletes what PutProgram left beside path, but for an earlier program that still
// runs.
func ClearReplaced(path string) {
	for _, file := range left(path, "old") {
		_ = os.Remove(filepath.Join(filepath.Dir(path), file.Name()))
	}
	for _, file := range left(path, "new") {
		if time.Since(file.ModTime()) >= checked { // or another qbs may be putting it there now
			_ = os.Remove(filepath.Join(filepath.Dir(path), file.Name()))
		}
	}
}

// PutBack puts the program that PutProgram replaced last in path again, where a virus scanner
// took the new one since, and reports whether it did. Only one that still runs can be put back,
// and only Windows keeps the file of that.
func PutBack(path string) bool {
	if !refused(reads(path)) && !gone(path) {
		return false
	}
	earlier := left(path, "old")
	if len(earlier) == 0 {
		return false
	}
	last := slices.MaxFunc(earlier, func(a, b fs.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	return untilFree(func() error { return over(filepath.Join(filepath.Dir(path), last.Name()), path) }) == nil
}

// Rename gives the file or folder at from its place, once nobody holds it or what is there: another
// program, such as a virus scanner, or qbs itself, where one answer reads the file that another
// replaces. Windows refuses it until then.
func Rename(from, to string) error {
	return untilFree(func() error { return os.Rename(from, to) })
}

// ReadFile reads a file that Rename may be replacing now, which Windows lets nobody open meanwhile.
func ReadFile(path string) (content []byte, err error) {
	const inUse = syscall.Errno(32) // on Windows; no other system says this of a file
	_ = untilFree(func() error {
		if content, err = os.ReadFile(path); errors.Is(err, inUse) {
			return err
		}
		return nil
	})
	return content, err
}

// untilFree renames again until no other program holds what is renamed.
func untilFree(rename func() error) error {
	for since := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		err := rename()
		if err == nil || time.Since(since) > held {
			return err
		}
	}
}
