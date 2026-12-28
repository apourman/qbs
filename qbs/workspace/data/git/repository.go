package git

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"

	shared "github.com/apourman/qbs/qbs/shared/data"
	workspace "github.com/apourman/qbs/qbs/workspace/domain"
)

// OriginURL returns the configured origin URL, or an empty string when the
// repository has no origin. Missing remotes are valid for local repositories.
func OriginURL(dir string) (string, error) {
	output, err := command(dir, "config", "--get", "remote.origin.url").Output()
	if err == nil {
		return strings.TrimSpace(string(output)), nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return "", nil
	}
	return "", fmt.Errorf("git config remote.origin.url: %w", err)
}

// IsGitHubURL reports whether remote identifies github.com, including SCP-like
// Git URLs such as git@github.com:owner/repository.git.
func IsGitHubURL(remote string) bool {
	remote = strings.TrimSpace(remote)
	if strings.HasPrefix(remote, "git@github.com:") {
		return true
	}
	parsed, err := url.Parse(remote)
	return err == nil && strings.EqualFold(parsed.Hostname(), "github.com")
}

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
