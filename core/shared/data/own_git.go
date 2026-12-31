package data

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// GitRelease is a Git that qbs brings, as its makers released it. Version tells the release
// apart from other builds of the same Git, and Size is that of the download.
type GitRelease struct {
	Version, URL, SHA256 string
	Size                 int64
}

// What qbs brings: Git for Windows' MinGit, and on Linux the Git that GitHub Desktop uses. The
// checksums are those that their releases list.
const (
	forWindows = "https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.2/MinGit-2.56.1.2-"
	forLinux   = "https://github.com/desktop/dugite-native/releases/download/v2.56.1-1/dugite-native-v2.56.1-43cd244-ubuntu-"
)

var gitReleases = map[string]GitRelease{
	"windows/amd64": {"2.56.1.2", forWindows + "64-bit.zip", "e9a9cad9be796c049d2bf709aadb728d85615011675b8e0c67548bda66f30d28", 52686313},
	"windows/arm64": {"2.56.1.2", forWindows + "arm64.zip", "84ae1d8b39131a6ad363004a3681cc9fa7490ce8eb82bc4f956fa047a2701caf", 50605000},
	"linux/amd64":   {"2.56.1", forLinux + "x64.tar.gz", "ec5d29407d0cf0a0cbd00bbd89b79a91a8213c03581893fcc5e3709387c9ca19", 67478414},
	"linux/arm64":   {"2.56.1", forLinux + "arm64.tar.gz", "6b6ee4dd181bc513d4a5b63be9ddfd11c629c870a6bcd4fa5485ab9348f6e8be", 25260990},
}

// gitLicence is Git's own COPYING, which the Git for Linux comes without.
//
//go:embed git-COPYING.txt
var gitLicence []byte

// gitStarts is what stands for git in a Git for Linux, which does not look for its parts beside
// itself.
const gitStarts = `#!/bin/sh
at=${0%/*}/..
GIT_EXEC_PATH="$at/libexec/git-core" GIT_TEMPLATE_DIR="$at/share/git-core/templates" exec "$at/bin/git" "$@"
`

// OwnGit is where qbs finds Git. All of qbs runs "git" by that name, so this one place says
// which Git that is: the user's, or else the one that qbs brought, which it keeps in Dir with a
// folder for each version.
type OwnGit struct {
	Dir     string
	Client  *http.Client
	Release GitRelease
}

// NewOwnGit keeps what it brings in the home folder.
func NewOwnGit(home string) OwnGit {
	return OwnGit{filepath.Join(home, ".qbs", "git"), http.DefaultClient, gitReleases[runtime.GOOS+"/"+runtime.GOARCH]}
}

// Use has this program, and all that it starts, find a Git where the PATH has none of the
// user's: on Windows one that was installed after qbs started, or else the one qbs brought.
func (g OwnGit) Use() {
	found, err := exec.LookPath("git")
	if err == nil && !g.holds(found) {
		return
	}
	var path []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !g.holds(dir) {
			path = append(path, dir)
		}
	}
	for _, dir := range append(installedGit(), g.brought()...) {
		if _, err := exec.LookPath(filepath.Join(dir, "git")); err == nil {
			_ = os.Setenv("PATH", strings.Join(append(path, dir), string(os.PathListSeparator)))
			return
		}
	}
}

// holds reports whether path is in the folder of what qbs brought.
func (g OwnGit) holds(path string) bool {
	rel, err := filepath.Rel(g.Dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// installedGit are the folders that Git's installer for Windows puts it in. It adds them to a
// PATH that a qbs which already runs does not see.
func installedGit() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	var dirs []string
	for _, in := range []string{os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		if filepath.IsAbs(in) {
			dirs = append(dirs, filepath.Join(in, "Git", "cmd"))
		}
	}
	return dirs
}

// brought are the folders with the git of what qbs brought: that of this release first, and
// then whatever another qbs left, the newest first.
func (g OwnGit) brought() []string {
	dirs := []string{filepath.Join(g.Dir, g.Release.Version, "cmd")}
	left, _ := os.ReadDir(g.Dir)
	slices.SortFunc(left, func(a, b os.DirEntry) int {
		if shared.Older(b.Name(), a.Name()) {
			return -1
		}
		return 1
	})
	for _, version := range left {
		if !strings.HasPrefix(version.Name(), "new-") {
			dirs = append(dirs, filepath.Join(g.Dir, version.Name(), "cmd"))
		}
	}
	return dirs
}

// State says which Git is in use.
func (g OwnGit) State() shared.GitState {
	g.Use()
	state := shared.GitState{Download: g.Release.Size}
	found, err := exec.LookPath("git")
	switch {
	case err != nil:
		state.Missing = true
	case g.holds(found):
		state.Brought = filepath.Base(filepath.Dir(filepath.Dir(found)))
		state.Newer = g.Release.URL != "" && shared.Older(state.Brought, g.Release.Version)
	}
	return state
}

// Bring has qbs use a Git of its own of this release, which it fetches unless it is there. With
// a Git of the user's it does nothing.
func (g OwnGit) Bring(ctx context.Context) error {
	if state := g.State(); !state.Missing && !state.Newer {
		return nil
	}
	if g.Release.URL == "" {
		return errors.New("qbs has no Git for this kind of computer, so install Git")
	}
	to := filepath.Join(g.Dir, g.Release.Version)
	if _, err := exec.LookPath(filepath.Join(to, "cmd", "git")); err != nil {
		// What is left of a damaged one is in the way.
		if err := errors.Join(os.RemoveAll(to), g.fetch(ctx, to)); err != nil {
			return fmt.Errorf("qbs could not get Git: %w", err)
		}
	}
	// ponytail: an earlier one stays, since another qbs may still run it.
	g.Use()
	return nil
}

// fetch downloads the release and unpacks it to the folder to, which is whole once it is there.
func (g OwnGit) fetch(ctx context.Context, to string) error {
	if err := os.MkdirAll(g.Dir, 0o700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(g.Dir, "new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	packed, unpacked := filepath.Join(work, "packed"), filepath.Join(work, "git")
	if err := Download(ctx, g.Client, g.Release.URL, g.Release.SHA256, packed, nil); err != nil {
		if _, unanswered := errors.AsType[*url.Error](err); unanswered {
			return errors.New("GitHub did not answer, so check the connection and try again")
		}
		return err
	}
	if err := os.Mkdir(unpacked, 0o755); err != nil {
		return err
	}
	// The system's tar. That of Windows reads a zip too.
	tar, args := "tar", []string{"-xf", packed, "-C", unpacked}
	if runtime.GOOS == "windows" {
		tar = filepath.Join(os.Getenv("SystemRoot"), "System32", "tar.exe")
	} else {
		// Left out: what signs in to other servers and keeps large files, and certificates,
		// since this Git takes those of the computer.
		args = append(args, "--exclude=git-credential-manager", "--exclude=git-lfs", "--exclude=*.so", "--exclude=NOTICE", "--exclude=ssl")
	}
	if said, err := exec.CommandContext(ctx, tar, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("unpacking it: %w %s", err, said)
	}
	if runtime.GOOS != "windows" {
		if err := finishForLinux(ctx, unpacked); err != nil {
			return err
		}
	}
	if said, err := exec.CommandContext(ctx, filepath.Join(unpacked, "cmd", "git"), "--version").CombinedOutput(); err != nil {
		return fmt.Errorf("it does not run here: %w %s", err, said)
	}
	return Rename(unpacked, to)
}

// finishForLinux adds what the Git for Linux comes without, and tries what of it needs a
// library of the computer's: without it no project reaches a code server.
func finishForLinux(ctx context.Context, git string) error {
	if err := os.Mkdir(filepath.Join(git, "cmd"), 0o755); err != nil {
		return err
	}
	if err := errors.Join(
		os.WriteFile(filepath.Join(git, "cmd", "git"), []byte(gitStarts), 0o755),
		os.WriteFile(filepath.Join(git, "COPYING"), gitLicence, 0o644),
	); err != nil {
		return err
	}
	said, err := exec.CommandContext(ctx, filepath.Join(git, "libexec", "git-core", "git-remote-http")).CombinedOutput()
	// Asked nothing, it says how it is used. The loader says 127 when a library is not there.
	if exit, ran := errors.AsType[*exec.ExitError](err); err != nil && (!ran || exit.ExitCode() == 127) {
		return fmt.Errorf("it does not run here, so install Git with your package manager: %w %s", err, strings.TrimSpace(string(said)))
	}
	return nil
}
