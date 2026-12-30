package data

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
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

// PutProgram puts program in path, whose folder is there, once check, which may be nil, takes
// the file it is in. Until then an earlier one stays whole, and what fails or breaks off
// leaves it so.
func PutProgram(program []byte, path string, mode os.FileMode, check func(file string) error) error {
	name, exe := strings.CutSuffix(filepath.Base(path), ".exe")
	ends := ".new"
	if exe {
		ends = ".new.exe" // Windows starts nothing that is named otherwise
	}
	file, err := writeNew(program, filepath.Dir(path), name+"-*"+ends, mode)
	defer os.Remove(file) // finds nothing once it is renamed
	if err != nil {
		return err
	}
	if check != nil {
		if err := check(file); err != nil {
			return err
		}
	}
	if err := swap(file, path, strings.TrimSuffix(file, ends)+".old"); err != nil {
		return err
	}
	ClearReplaced(path)
	return nil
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
const held = 2 * time.Second

// swap renames file over path. Windows refuses that while path runs, unless the program has
// another name too: then path is the earlier one until, in one step, it is the new one. The
// other name, old, stays for as long as it runs.
func swap(file, path, old string) error {
	var err, single error // single says why the program can have no second name
	for since := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if err = os.Rename(file, path); err == nil {
			return nil
		}
		if single = os.Link(path, old); single == nil {
			if err = os.Rename(file, path); err == nil {
				return nil
			}
			_ = os.Remove(old)
		}
		if time.Since(since) > held {
			break
		}
	}
	// ponytail: a disk without second names, such as a memory stick, has no program at path
	// between these two. One that breaks off just there leaves it as old.
	if single == nil || os.Rename(path, old) != nil {
		return err
	}
	if err = os.Rename(file, path); err != nil {
		err = errors.Join(err, os.Rename(old, path))
	}
	return err
}

// leftover is what follows a program's name in the files that PutProgram makes beside it.
var leftover = regexp.MustCompile(`^-\d+\.(old|new)(\.exe)?$`)

// checked is longer than a new program takes from its last byte to its place.
const checked = time.Minute

// ClearReplaced deletes what PutProgram left beside path: earlier programs, but for one that
// still runs, and new ones that never got into place.
func ClearReplaced(path string) {
	name := strings.TrimSuffix(filepath.Base(path), ".exe")
	files, _ := os.ReadDir(filepath.Dir(path))
	for _, file := range files {
		rest, ours := strings.CutPrefix(file.Name(), name)
		kind := leftover.FindStringSubmatch(rest)
		if !ours || kind == nil {
			continue
		}
		if kind[1] == "new" { // another qbs may be putting it there now
			if info, err := file.Info(); err != nil || time.Since(info.ModTime()) < checked {
				continue
			}
		}
		_ = os.Remove(filepath.Join(filepath.Dir(path), file.Name()))
	}
}

// Rename gives the folder at from its place, once no other program, such as a virus scanner, holds
// a file in it. Windows refuses it until then.
func Rename(from, to string) error {
	return untilFree(func() error { return os.Rename(from, to) })
}

// untilFree renames again until no other program holds what is renamed.
func untilFree(rename func() error) error {
	for since := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		err := rename()
		if err == nil || time.Since(since) > 5*held {
			return err
		}
	}
}
