package data

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// patience is how long one command may take before it counts as stuck.
const patience = 2 * time.Minute

// run runs a program without a terminal to ask on, and returns what it printed.
// Its error holds the program's own words.
func run(dir string, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	// A child that outlives the program could hold its output open.
	cmd.WaitDelay = time.Second
	var out, problem strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &problem
	err := cmd.Run()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return "", fmt.Errorf("the program %s is not installed on this computer", name)
	case ctx.Err() != nil:
		return "", fmt.Errorf("%s did not finish within %v", name, patience)
	case err != nil:
		if words := strings.TrimSpace(problem.String()); words != "" {
			return "", fmt.Errorf("%s: %s", name, words)
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return strings.TrimSpace(out.String()), nil
}

func git(dir string, env []string, args ...string) (string, error) {
	return run(dir, append([]string{"GIT_TERMINAL_PROMPT=0"}, env...), "git", args...)
}

// Checkout works on a code folder's Git repository.
type Checkout struct{}

// Head returns the latest commit in dir.
func (Checkout) Head(dir string) (string, error) { return git(dir, nil, "rev-parse", "HEAD") }

// Remote returns the address of the remote called name, or "".
func (Checkout) Remote(dir, name string) (string, error) {
	return git(dir, nil, "config", "--local", "--default", "", "--get", "remote."+name+".url")
}

// AddRemote adds the remote called name.
func (Checkout) AddRemote(dir, name, address string) error {
	_, err := git(dir, nil, "remote", "add", name, address)
	return err
}

// DeclineCopy sets forgejo.mirror, which ship-staged reads before it offers a
// copy.
func (Checkout) DeclineCopy(dir string, declined bool) error {
	answer := "yes"
	if declined {
		answer = "no"
	}
	_, err := git(dir, nil, "config", "forgejo.mirror", answer)
	return err
}
