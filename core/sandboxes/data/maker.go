// Package data makes sandboxes ready with microsandbox, and keeps what each of them gets.
package data

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/apourman/qbs/core/sandboxes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// What a computer gets. A qbs in which one of these differs offers to set sandboxes up again,
// so raising them here is what brings newer agents and fixes to everyone.
const (
	// Version is the release of microsandbox that qbs was tested with.
	Version = "0.8.7"
	// debian is Debian 13 of 18 December 2026, for both processors.
	debian = "docker.io/library/debian@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979"
	// The agents, by the version that the installer of each takes.
	agents = "CLAUDE=2.1.352 CODEX=0.180.0 OPENCODE=1.19.6\n"
)

//go:embed image.sh
var imageScript string

// image makes the starting image. Git on Windows may write its lines with a carriage return,
// which bash does not take.
var image = strings.ReplaceAll(imageScript, "\r\n", "\n")

// Release is a file of a release of microsandbox.
type Release struct{ URL, SHA256 string }

const releases = "https://github.com/superradcompany/microsandbox/releases/download/v" + Version + "/microsandbox-"

// Releases holds the file for each kind of computer. The checksums are those its makers list.
var Releases = map[string]Release{
	"linux/amd64":   {releases + "linux-x86_64.tar.gz", "7a7b6914f58bc0806585b128ce99b26088b2572a42be87531ef4424281b42572"},
	"linux/arm64":   {releases + "linux-aarch64.tar.gz", "32df073f60645ba4be28b10beac30b47b6ea2d1511d42064efc9a49cdf7ead6d"},
	"windows/amd64": {releases + "windows-x86_64.tar.gz", "a8504e2559896920c86908d69eb03c5ebb853cd7ea66cee9dbbec083b595752e"},
	"windows/arm64": {releases + "windows-aarch64.tar.gz", "27e16fb0a6f434d9bd0276e36664c506d5d783709b307105caafd75a065dd4ed"},
}

// Computer implements domain.Computer with this one.
type Computer struct{}

// Memory asks the system.
func (Computer) Memory() (shared.ComputerMemory, error) { return files.MemoryHere() }

// Maker implements domain.Maker with microsandbox. Everything is below Sandboxes.Dir.
type Maker struct {
	Sandboxes files.Microsandbox
	Client    *http.Client
	// Release is what Fetch downloads.
	Release Release
}

// NewMaker returns the Maker for this computer over sandboxes.
func NewMaker(sandboxes files.Microsandbox) Maker {
	return Maker{sandboxes, http.DefaultClient, Releases[runtime.GOOS+"/"+runtime.GOARCH]}
}

// wanted is what this qbs sets up. The image is named for all it is made from.
func wanted() files.InUse {
	made := sha256.Sum256([]byte(Version + debian + agents + image))
	return files.InUse{Program: "program-" + Version, Image: "qbs-" + hex.EncodeToString(made[:6])}
}

// Lacks looks for what the program needs from this computer.
func (m Maker) Lacks() domain.Lack {
	if m.Release.URL == "" {
		return domain.NoSystem
	}
	return lacks()
}

// Ready compares what is in use with what this qbs would set up.
func (m Maker) Ready() (domain.Ready, error) {
	use, err := m.Sandboxes.InUse()
	switch {
	case errors.Is(err, shared.ErrNotSetUp):
		return domain.No, nil
	case err != nil:
		return domain.No, err
	case use != wanted():
		return domain.Older, nil
	}
	return domain.Current, nil
}

// Fetch downloads the program unless it is there. A folder with its name is whole, since it
// got that name last.
func (m Maker) Fetch(ctx context.Context, report func(percent int)) error {
	folder := filepath.Join(m.Sandboxes.Dir, wanted().Program)
	if _, err := os.Stat(folder); err == nil {
		return nil
	}
	if err := os.MkdirAll(m.Sandboxes.Dir, 0o700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(m.Sandboxes.Dir, "new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work) // nothing is there once it is renamed
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	packed := filepath.Join(work, "packed")
	if err := m.download(ctx, packed, report); err != nil {
		return err
	}
	if err := unpack(packed, work); err != nil {
		return err
	}
	if err := os.Remove(packed); err != nil {
		return err
	}
	return os.Rename(work, folder)
}

func (m Maker) download(ctx context.Context, to string, report func(percent int)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.Release.URL, nil)
	if err != nil {
		return err
	}
	resp, err := m.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return shared.TurnedAway(resp.Status)
	}
	file, err := os.Create(to)
	if err != nil {
		return err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, sum, &meter{of: resp.ContentLength, report: report}), resp.Body); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != m.Release.SHA256 {
		return shared.ChecksumError("it is not the file that qbs was tested with, so nothing was installed")
	}
	return file.Close()
}

// meter reports each percent of a download once.
type meter struct {
	of, got int64
	percent int
	report  func(percent int)
}

func (m *meter) Write(data []byte) (int, error) {
	m.got += int64(len(data))
	if m.of > 0 {
		if percent := int(m.got * 100 / m.of); percent != m.percent {
			m.percent = percent
			m.report(percent)
		}
	}
	return len(data), nil
}

// unpack puts the two files of a release where msb looks for them: itself in bin, and the
// library with the kernel of the sandboxes in lib.
func unpack(packed, to string) error {
	file, err := os.Open(packed)
	if err != nil {
		return err
	}
	defer file.Close()
	plain, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	for from := tar.NewReader(plain); ; {
		header, err := from.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		folder := "bin"
		if strings.HasPrefix(header.Name, "libkrunfw") {
			folder = "lib"
		}
		if header.Typeflag != tar.TypeReg || header.Name != filepath.Base(header.Name) {
			return fmt.Errorf("it holds %q, which was not expected", header.Name)
		}
		if err := os.MkdirAll(filepath.Join(to, folder), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(filepath.Join(to, folder, header.Name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, from)
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
		found[folder] = true
	}
	if !found["bin"] || !found["lib"] {
		return errors.New("it does not hold the program and its library")
	}
	return nil
}

// Sandboxes that only live while sandboxes are set up. Two setups at once take these from each
// other, so one of them fails, and pressing again finishes it.
const base, trial = "qbs-image", "qbs-try"

// Prepare makes the image unless it is there.
func (m Maker) Prepare(ctx context.Context) error {
	want := wanted()
	images, err := m.images(ctx)
	if err != nil {
		return err
	}
	if images[want.Image] {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	defer func() { _ = m.Sandboxes.RemoveWith(context.WithoutCancel(ctx), want.Program, base) }()
	// The disk is as small as a sandbox's may be, since it can only grow from here.
	if _, err := m.Sandboxes.Do(ctx, want.Program, "create", "--quiet", "--replace", "--name", base, "--cpus", "4", "--memory", "2G",
		"--root-disk", fmt.Sprintf("%dG", shared.LeastSandboxDisk), "--net", "public", debian); err != nil {
		return err
	}
	var said bytes.Buffer
	err = m.Sandboxes.RunWith(ctx, want.Program, base, shared.SandboxCommand{Args: []string{"bash", "-c", agents + image}, Administrator: true, Folder: "/", Out: &said, Err: &said})
	if err != nil {
		return fmt.Errorf("%w. It last said:\n%s", err, end(said))
	}
	if _, err := m.Sandboxes.Do(ctx, want.Program, "stop", "--quiet", "--timeout", "60", base); err != nil {
		return err
	}
	_, err = m.Sandboxes.Do(ctx, want.Program, "snapshot", "create", "--quiet", "--sandbox", base, "--name", "ready", want.Image)
	return err
}

// end is the end of what a command said.
func end(said bytes.Buffer) string {
	return strings.TrimSpace(strings.ToValidUTF8(string(said.Bytes()[max(0, said.Len()-600):]), ""))
}

// images returns the starting images there are, by name.
func (m Maker) images(ctx context.Context) (map[string]bool, error) {
	said, err := m.Sandboxes.Do(ctx, wanted().Program, "snapshot", "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	return imageNames(said)
}

// check fails unless each command of the image starts and the usual user may become root.
const check = `set -e; for command in claude codex opencode git; do "$command" --version; done; test "$(id -un)" = worker; test "$(sudo -n id -u)" = 0`

// Try starts a sandbox with the memory it needs for this alone.
func (m Maker) Try(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	want := wanted()
	remove := func() { _ = m.Sandboxes.RemoveWith(context.WithoutCancel(ctx), want.Program, trial) }
	remove() // one that a setup left when it was ended
	defer remove()
	if err := m.Sandboxes.StartWith(ctx, want, shared.Sandbox{Name: trial, Size: shared.SandboxSize{Memory: 1, MostMemory: 1, Disk: shared.LeastSandboxDisk}}); err != nil {
		return err
	}
	var said bytes.Buffer
	if err := m.Sandboxes.RunWith(ctx, want.Program, trial, shared.SandboxCommand{Args: []string{"bash", "-c", check}, Out: &said, Err: &said}); err != nil {
		return fmt.Errorf("%w. It last said:\n%s", err, end(said))
	}
	if err := m.Sandboxes.Use(want); err != nil {
		return err
	}
	// Nothing starts from the older ones any more. What cannot go now goes with everything else.
	images, _ := m.images(ctx)
	for older := range images {
		if older != want.Image {
			_, _ = m.Sandboxes.Do(ctx, want.Program, "snapshot", "remove", "--quiet", "--all", older)
		}
	}
	return nil
}

// Remove ends the sandboxes first: one that ran on without its files could not be ended by
// qbs any more. A setup that was cut off has some too, with nothing in use yet. What is broken
// is what somebody may want to remove, so one that cannot be ended is named and stops nothing.
func (m Maker) Remove(ctx context.Context) error {
	program := wanted().Program
	use, unread := m.Sandboxes.InUse()
	if unread == nil {
		program = use.Program
	}
	var left error
	if _, err := os.Stat(filepath.Join(m.Sandboxes.Dir, program)); err == nil {
		names, err := m.Sandboxes.Names(ctx, program)
		if err != nil {
			left = domain.Unended(nil)
		}
		var unended domain.Unended
		for _, name := range names {
			if m.Sandboxes.RemoveWith(ctx, program, name) != nil {
				unended = append(unended, name)
			}
		}
		if len(unended) > 0 {
			left = unended
		}
	} else if unread != nil && !errors.Is(unread, shared.ErrNotSetUp) {
		left = domain.Unended(nil) // nothing says which program to ask
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Windows lets go of the files of a program a moment after it ended.
	var err error
	for range 20 {
		if err = os.RemoveAll(m.Sandboxes.Dir); err == nil {
			return left
		}
		time.Sleep(250 * time.Millisecond)
	}
	if left != nil {
		// Not an Unended, which says that all is deleted.
		who := strings.Join(left.(domain.Unended), ", ")
		if who == "" {
			who = "every sandbox"
		}
		return fmt.Errorf("qbs could not end %s, so not everything could be deleted. Restart the computer, then remove them again: %w", who, err)
	}
	return err
}

// Disk adds up what each file takes. A disk of a sandbox has a size of its own that says
// nothing: most of it was never written.
func (m Maker) Disk() (int64, error) {
	var sum int64
	err := filepath.WalkDir(m.Sandboxes.Dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			var takes int64
			takes, err = files.Taken(path)
			sum += takes
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil // it went meanwhile, or nothing was set up
		}
		return err
	})
	return sum, err
}

func imageNames(said string) (map[string]bool, error) {
	var listed []struct{ Name string }
	if err := json.Unmarshal([]byte(said), &listed); err != nil {
		return nil, fmt.Errorf("read the list of images: %w", err)
	}
	names := map[string]bool{}
	for _, one := range listed {
		names[one.Name] = true
	}
	return names, nil
}
