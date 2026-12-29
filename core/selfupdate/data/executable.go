// Package data reaches the installed executable.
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
	"runtime"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
)

// Executable implements domain.Executable with the file Path returns, which
// may be a link to it. qbs passes os.Executable; a test passes its own file.
type Executable struct{ Path func() (string, error) }

// Platform is what the running qbs was built for.
func (Executable) Platform() selfupdate.Platform {
	return selfupdate.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
}

// Replace writes the new qbs beside the installed one, then renames it over it,
// so a failure on the way leaves the installed one whole.
func (e Executable) Replace(archive []byte) error {
	path, err := e.Path()
	if err != nil {
		return fmt.Errorf("find qbs executable: %w", err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("resolve qbs executable: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("read qbs permissions: %w", err)
	}
	binary, err := binaryIn(archive)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".qbs-update-")
	if err != nil {
		return fmt.Errorf("create updated qbs: %w", err)
	}
	defer os.Remove(file.Name()) // finds nothing once it is renamed
	defer file.Close()
	if _, err := io.Copy(file, binary); err != nil {
		return fmt.Errorf("write updated qbs: %w", err)
	}
	if err := file.Chmod(info.Mode().Perm()); err != nil {
		return fmt.Errorf("set updated qbs permissions: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write updated qbs: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("replace qbs executable: %w", err)
	}
	return nil
}

// binaryIn returns a reader of the qbs executable in a release archive.
func binaryIn(archive []byte) (io.Reader, error) {
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("open release archive: %w", err)
	}
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("qbs executable not found in release archive")
		}
		if err != nil {
			return nil, fmt.Errorf("read release archive: %w", err)
		}
		if header.Name == "qbs" && header.Typeflag == tar.TypeReg {
			return reader, nil
		}
	}
}
