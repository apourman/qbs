package git

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	shared "github.com/apourman/qbs/qbs/shared/data"
	workspace "github.com/apourman/qbs/qbs/workspace/domain"
)

// CLI asks the git command about repositories.
type CLI struct{}

// Detect finds the repository root and common Git directory from dir. It
// works from both a normal worktree and a linked worktree.
func (CLI) Detect(dir string) (workspace.Repository, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return workspace.Repository{}, errors.New("Git is required; install Git and ensure it is on PATH")
	}
	root, err := gitPath(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return workspace.Repository{}, errors.New("not inside a Git repository; run this command from a Git working tree")
	}
	common, err := gitPath(dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return workspace.Repository{}, fmt.Errorf("could not determine the Git directory: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return workspace.Repository{}, fmt.Errorf("could not resolve repository root: %w", err)
	}
	if !filepath.IsAbs(common) {
		// --git-common-dir is relative to the directory where Git was
		// invoked, which may differ from the repository root in a linked
		// worktree.
		common = filepath.Join(dir, common)
	}
	common, err = filepath.Abs(common)
	if err != nil {
		return workspace.Repository{}, fmt.Errorf("could not resolve Git directory: %w", err)
	}
	return workspace.Repository{Root: root, CommonDir: common}, nil
}

// command is git, to be run on the repository of dir.
func command(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = shared.GitEnviron()
	return cmd
}

func gitPath(dir string, args ...string) (string, error) {
	out, err := command(dir, args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Tracked returns which of paths are already in the index of the repository at
// dir. Git excludes cannot make an indexed path untracked.
func (CLI) Tracked(dir string, paths ...string) ([]string, error) {
	args := append([]string{"ls-files", "--cached", "--"}, paths...)
	output, err := command(dir, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	text := strings.TrimSpace(string(output))
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}
