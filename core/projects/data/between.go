package data

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// goBetween is a repository that qbs has for a moment, from which Git reaches a code server for a
// project. In the project itself Git would go by the project's own settings, and any of many could
// lead a key elsewhere: to a proxy, another address or a program. Here only the user's own count.
// It has the project's branches and tags, and its commits are those of the project.
type goBetween struct {
	project, dir string
	// env has Git work in it, and still has Git run nothing there and leave the commits alone: to
	// its upkeep those that only the project knows would be of no use.
	env, still []string
	// refs are its branches and tags as the project has them.
	refs map[string]string
}

// standBetween makes the one for the project in the folder project, which drop removes.
//
// ponytail: one that is cut off stays in the project's .git, with no more than names and ids in it.
func standBetween(project string) (b *goBetween, err error) {
	// Since 2.54 Git runs hooks that stand in its settings too, wherever core.hooksPath leads.
	hooks, err := shared.Off(context.Background(), project, `^hook\..*\.event$`, "enabled=false")
	if err != nil {
		return nil, err
	}
	where, err := git(project, nil, "rev-parse", "--show-object-format", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	format, at, _ := strings.Cut(where, "\n")
	refs, err := git(project, nil, listRefs...)
	if err != nil {
		return nil, err
	}
	if refs != "" {
		refs += "\n"
	}
	// Without this the history of a project that has only a part of it would seem broken.
	shallow, err := os.ReadFile(filepath.Join(at, "shallow"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	// The user can have settings for the projects in one folder only, so it is in there too.
	dir, err := os.MkdirTemp(at, "qbs-between-")
	if err != nil {
		return nil, err
	}
	b = &goBetween{project: project, dir: dir, still: slices.Concat(shared.Still, hooks), refs: byName(refs),
		env: []string{"GIT_DIR=" + dir, "GIT_OBJECT_DIRECTORY=" + filepath.Join(at, "objects")}}
	err = os.Mkdir(filepath.Join(dir, "refs"), 0o700)
	for name, text := range map[string]string{
		"HEAD":        "ref: refs/heads/main\n",
		"config":      "[core]\n\trepositoryformatversion = 1\n\tbare = true\n\tlongpaths = true\n[extensions]\n\tobjectformat = " + format + "\n",
		"packed-refs": refs,
		"shallow":     string(shallow),
	} {
		if text != "" {
			err = errors.Join(err, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
		}
	}
	if err != nil {
		b.drop()
		return nil, err
	}
	return b, nil
}

func (b *goBetween) drop() { _ = os.RemoveAll(b.dir) }

// listRefs has Git list branches and tags as its file packed-refs has them.
var listRefs = []string{"for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/remotes", "refs/tags"}

// byName returns the commit of each of refs, by its name.
func byName(refs string) map[string]string {
	commits := map[string]string{}
	for line := range strings.Lines(refs) {
		if commit, name, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			commits[name] = commit
		}
	}
	return commits
}

// tell writes in the project what Git wrote here: what the server has, and where its branches go.
func (b *goBetween) tell() error {
	refs, err := git(b.dir, b.env, listRefs...)
	if err != nil {
		return err
	}
	now := byName(refs)
	var changes strings.Builder
	for name, commit := range now {
		if b.refs[name] != commit {
			fmt.Fprintf(&changes, "update %s %s\n", name, commit)
		}
	}
	for name := range b.refs {
		if now[name] == "" {
			fmt.Fprintf(&changes, "delete %s\n", name)
		}
	}
	if changes.Len() > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		if err := runTo(ctx, strings.NewReader(changes.String()), io.Discard, io.Discard, b.project, nil, "git",
			slices.Concat(b.still, []string{"update-ref", "--no-deref", "--stdin"})...); err != nil {
			return err
		}
	}
	settings, err := git(b.dir, b.env, "config", "--file", filepath.Join(b.dir, "config"), "--null", "--list")
	branches := projects.Config{}
	for entry := range strings.SplitSeq(settings, "\x00") {
		if name, value, _ := strings.Cut(entry, "\n"); strings.HasPrefix(name, "branch.") {
			branches[name] = []string{value}
		}
	}
	return errors.Join(err, configure(b.project, branches))
}
