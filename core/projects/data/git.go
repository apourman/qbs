package data

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// patience is how long one command may take before it counts as stuck, and sending how long
// one that sends a project's whole history may.
const (
	patience = 2 * time.Minute
	sending  = 15 * time.Minute
)

// run runs a program without a terminal to ask on, and returns what it printed.
// Its error holds the program's own words, and its exit code.
func run(dir string, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeoutCause(context.Background(), patience, fmt.Errorf("%s did not finish within %v", name, patience))
	defer cancel()
	return runUntil(ctx, io.Discard, dir, env, name, args...)
}

// runUntil is run for as long as ctx lasts. Remarks gets what the program says on the way.
func runUntil(ctx context.Context, remarks io.Writer, dir string, env []string, name string, args ...string) (string, error) {
	var out strings.Builder
	err := runTo(ctx, nil, &out, remarks, dir, env, name, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// runTo is runUntil for a program that reads in, and has out get what it prints.
func runTo(ctx context.Context, in io.Reader, out, remarks io.Writer, dir string, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(shared.GitEnvironForServers(), env...)
	// A child that outlives the program could hold its output open.
	cmd.WaitDelay = time.Second
	var problem strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, io.MultiWriter(&problem, remarks)
	err := cmd.Run()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return fmt.Errorf("the program %s is not installed on this computer", name)
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case err != nil:
		if words := strings.TrimSpace(problem.String()); words != "" {
			return said{name + ": " + words, err}
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// said is an error in a program's own words.
type said struct {
	words string
	error
}

func (s said) Error() string { return s.words }
func (s said) Unwrap() error { return s.error }

// git runs Git on what is on this computer.
func git(dir string, env []string, args ...string) (string, error) {
	return run(dir, slices.Concat([]string{"GIT_TERMINAL_PROMPT=0"}, shared.NoServer, env), "git", args...)
}

// publish sends main in dir to address, first as main, which a new repository then shows,
// and then as next. It works as if origin were a remote at known, and settings are what
// else Git needs to know for it.
func publish(dir string, env []string, known, address string, settings ...string) error {
	between, err := standBetween(dir, partial{}) // a new project has all of its files
	if err != nil {
		return err
	}
	defer between.drop()
	env = slices.Concat(env, between.env, []string{"GIT_TERMINAL_PROMPT=0"})
	args := slices.Concat(between.still, asOrigin(known, address, settings...), []string{"push", "-q"})
	if _, err = run(dir, env, "git", append(args, "-u", "origin", "main")...); err == nil {
		_, err = run(dir, env, "git", append(args, "origin", "main:next")...)
	}
	// As with a push of Git's own, the code is there all the same when the project cannot be told now. The
	// next one tells it.
	_ = between.tell()
	return err
}

// asOrigin are the settings with which a push goes to address as if origin were a remote at
// known, and settings are what else Git needs to know for it.
func asOrigin(known, address string, settings ...string) []string {
	var args []string
	for _, setting := range append(settings,
		"remote.origin.url="+known, "remote.origin.pushurl="+address, "remote.origin.fetch=+refs/heads/*:refs/remotes/origin/*",
	) {
		args = append(args, "-c", setting)
	}
	return args
}

// Git is the program on this computer.
type Git struct{}

// Author reads them in a repository it makes in folder and removes again, since the
// user can set them for the repositories in one folder only.
func (Git) Author(folder string) (projects.Author, error) {
	here, err := newProjectAuthor(folder)
	return projects.Author{Name: here["user.name"].value, Email: here["user.email"].value}, err
}

// FolderAuthor compares where Git reads each there and outside any repository, since a
// setting made for the folder can repeat the value of the user's own.
func (Git) FolderAuthor(folder string) (projects.Author, error) {
	here, err := newProjectAuthor(folder)
	if err != nil {
		return projects.Author{}, err
	}
	// The top of the disk is in no repository, wherever qbs was started.
	elsewhere, err := authorSettings(string(filepath.Separator))
	own := func(key string) string {
		if here[key] == elsewhere[key] {
			return ""
		}
		return here[key].value
	}
	return projects.Author{Name: own("user.name"), Email: own("user.email")}, err
}

// setting is one of Git's, and the file or place it reads it from.
type setting struct{ from, value string }

// newProjectAuthor returns authorSettings in a new repository in folder.
func newProjectAuthor(folder string) (map[string]setting, error) {
	dir, err := os.MkdirTemp(folder, ".qbs-author-")
	if err != nil {
		return nil, fmt.Errorf("qbs cannot write in %s: %w", folder, err)
	}
	defer os.RemoveAll(dir)
	if _, err := git(dir, nil, "init", "-q", "-b", "main"); err != nil {
		return nil, err
	}
	return authorSettings(dir)
}

// authorSettings returns the user.name and user.email that Git uses in dir.
func authorSettings(dir string) (map[string]setting, error) {
	out, err := git(dir, nil, "config", "--show-origin", "--get-regexp", `^user\.(name|email)$`)
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, nil // Git has neither
	}
	settings := map[string]setting{}
	for _, line := range strings.Split(out, "\n") {
		from, rest, _ := strings.Cut(line, "\t")
		key, value, _ := strings.Cut(rest, " ")
		settings[key] = setting{from, value}
	}
	return settings, err
}

// SetAuthor writes those that are not "" to the user's own Git settings.
func (Git) SetAuthor(author projects.Author) error {
	for _, setting := range [][2]string{{"user.name", author.Name}, {"user.email", author.Email}} {
		if setting[1] == "" {
			continue
		}
		if _, err := git("", nil, "config", "--global", "--replace-all", setting[0], setting[1]); err != nil {
			return err
		}
	}
	return nil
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

// cameFrom is the setting in a project's own Git settings that says where it was before MoveRemote.
const cameFrom = "qbs.camefrom"

// MoveRemote gives the remote called name another address, and remembers the one it had.
func (c Checkout) MoveRemote(dir, name, address string) error {
	was, err := c.Remote(dir, name)
	if err == nil {
		_, err = git(dir, nil, "config", cameFrom, projects.WithoutPassword(was))
	}
	if err == nil {
		_, err = git(dir, nil, "remote", "set-url", name, address)
	}
	return err
}

// CameFrom returns the address that MoveRemote remembers.
func (Checkout) CameFrom(dir string) string {
	was, _ := git(dir, nil, "config", "--local", "--get", cameFrom)
	return was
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

// RemoveRemote forgets the remote called name.
func (Checkout) RemoveRemote(dir, name string) error {
	// It deletes refs, which runs a hook where one is set, and that can be a file of the
	// project's that a worker changed.
	_, err := git(dir, nil, slices.Concat(shared.Still, []string{"remote", "remove", name})...)
	return err
}

// Branches returns the branches in dir, and its main one.
func (Checkout) Branches(dir string) (names []string, byDefault string, err error) {
	out, err := git(dir, nil, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		return nil, "", err
	}
	names = strings.Fields(out)
	if head, err := git(dir, nil, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		return names, strings.TrimPrefix(head, "origin/"), nil
	}
	for _, name := range []string{"main", "master"} {
		if slices.Contains(names, name) {
			return names, name, nil
		}
	}
	// A detached HEAD has none.
	head, _ := git(dir, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	return names, head, nil
}

// TakeBranches makes a branch of each that only origin has.
func (Checkout) TakeBranches(dir string) error {
	there, err := git(dir, nil, "for-each-ref", "--format=%(refname:lstrip=3)", "refs/remotes/origin")
	if err != nil {
		return err
	}
	here, err := git(dir, nil, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		return err
	}
	for _, branch := range strings.Fields(there) {
		if branch == "HEAD" || slices.Contains(strings.Fields(here), branch) {
			continue
		}
		if err := (Copies{}).Take(dir, branch); err != nil {
			return err
		}
	}
	return nil
}

// Unsent returns what branch has that no branch of origin has.
func (Checkout) Unsent(dir, branch, mark string) (projects.Unsent, error) {
	since := []string{"refs/heads/" + branch, "--not", "--remotes=origin", "--"}
	out, err := git(dir, nil, append([]string{"rev-list", "--count"}, since...)...)
	if err != nil {
		return projects.Unsent{}, err
	}
	var unsent projects.Unsent
	if unsent.Count, err = strconv.Atoi(out); err != nil || unsent.Count == 0 || mark == "" {
		return unsent, err
	}
	out, err = git(dir, nil, append([]string{"rev-list", "-1", "--fixed-strings", "--grep=" + mark}, since...)...)
	unsent.Marked = out != ""
	return unsent, err
}

// Holds reports whether the history of branch has commit in it. One that dir does not know
// is not in it.
func (Checkout) Holds(dir, branch, commit string) (bool, error) {
	_, err := git(dir, nil, "merge-base", "--is-ancestor", commit, "refs/heads/"+branch)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && (exit.ExitCode() == 1 || exit.ExitCode() == 128) {
		return false, nil
	}
	return err == nil, err
}
