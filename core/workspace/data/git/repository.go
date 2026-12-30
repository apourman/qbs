package git

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	shared "github.com/apourman/qbs/core/shared/data"
	workspace "github.com/apourman/qbs/core/workspace/domain"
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
	// Asked from the root: from a subdirectory reached through a link, Git
	// answers relative to where the link leads, which dir does not name.
	common, err := gitPath(root, "rev-parse", "--git-common-dir")
	if err != nil {
		return workspace.Repository{}, fmt.Errorf("could not determine the Git directory: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return workspace.Repository{}, fmt.Errorf("could not resolve repository root: %w", err)
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(root, common)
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
// dir, each read as the name of a file or folder, never as a pattern. Git
// excludes cannot make an indexed path untracked.
func (CLI) Tracked(dir string, paths ...string) ([]string, error) {
	args := append([]string{"--literal-pathspecs", "ls-files", "--cached", "--"}, paths...)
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
