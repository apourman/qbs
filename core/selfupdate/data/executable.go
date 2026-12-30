// Package data reaches the installed executable.
package data

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// Executable implements domain.Executable with the file Path returns, which
// may be a link to it. qbs passes os.Executable; a test passes its own file.
type Executable struct{ Path func() (string, error) }

// Platform is what the running qbs was built for.
func (Executable) Platform() selfupdate.Platform {
	return selfupdate.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
}

// BySudo reads who runs this process, and for whom.
func (Executable) BySudo() bool { return selfupdate.BySudo(os.Geteuid(), os.Getenv("SUDO_UID")) }

// Installed starts the installed qbs for the version it prints.
func (e Executable) Installed() (string, error) {
	path, err := e.Path()
	if err != nil {
		return "", err
	}
	return shared.VersionOf(path)
}

// Replaceable looks at the folder, since a new file takes the place of the installed one.
func (e Executable) Replaceable() bool {
	path, err := e.Path()
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	return err == nil && writable(filepath.Dir(path))
}

// Finish runs the installed qbs as contracts/finish-update.md describes. The status is -1 for
// one that does not start.
func (e Executable) Finish(report func(doing string)) (lines string, status int) {
	path, err := e.Path()
	if err != nil {
		return "", -1
	}
	cmd := exec.Command(path, selfupdate.FinishCommand)
	var said strings.Builder
	cmd.Stdout = &said
	doing, err := cmd.StderrPipe()
	if err != nil {
		return "", -1
	}
	if err := cmd.Start(); err != nil {
		return "", -1
	}
	for reader := bufio.NewReader(doing); ; {
		line, err := reader.ReadString('\n')
		if strings.HasPrefix(line, selfupdate.Doing) {
			report(strings.TrimRight(line, "\r\n"))
		}
		if err != nil {
			break
		}
	}
	_ = cmd.Wait() // the status says what an error would
	return said.String(), cmd.ProcessState.ExitCode()
}

// Replace writes the new qbs beside the installed one, starts it once, and then renames it
// over it, so a failure on the way leaves the installed one whole.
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
	if _, err := shared.VersionOf(file.Name()); err != nil {
		// Not wrapped: a refusal to start it is no refusal to write here.
		return fmt.Errorf("the downloaded qbs does not start: %v", err)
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
