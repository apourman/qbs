// Package data reaches the installed executable.
package data

import (
	"archive/zip"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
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

// Replace starts the new qbs before it takes the place of the installed one, and once it has, so
// a failure on the way leaves the installed one whole.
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
	unpack := func(archive []byte) ([]byte, error) { return shared.FromTar(archive, "qbs") }
	if runtime.GOOS == "windows" {
		unpack = fromZip
	}
	program, err := unpack(archive)
	if err != nil {
		return fmt.Errorf("read release archive: %w", err)
	}
	err = shared.PutProgram(program, path, info.Mode().Perm(), func(file string) error {
		_, err := shared.VersionOf(file)
		if errors.Is(err, fs.ErrPermission) {
			err = errors.New(err.Error()) // a refusal to start it is no refusal to write here
		}
		if err != nil {
			err = fmt.Errorf("the downloaded qbs does not start: %w", err)
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("replace qbs executable: %w", err)
	}
	return nil
}

// PutBack finds an earlier one only on Windows, which keeps the file of the qbs that runs.
func (e Executable) PutBack() bool {
	path, err := e.Path()
	return err == nil && shared.PutBack(path)
}

// ClearReplaced looks beside the installed qbs, where its window is too on Windows. Elsewhere
// there is no window, and the next update takes away what a cut-off one left.
func (e Executable) ClearReplaced() {
	path, err := e.Path()
	if err != nil || runtime.GOOS != "windows" {
		return
	}
	shared.ClearReplaced(path)
	shared.ClearReplaced(filepath.Join(filepath.Dir(path), "qbs-window.exe"))
}

// fromZip returns the one in an archive for Windows.
func fromZip(archive []byte) ([]byte, error) {
	files, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	file, err := files.Open("qbs.exe")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("there is no qbs in it")
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}
