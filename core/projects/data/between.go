package data

import (
	"cmp"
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
// project. It has the project's branches and tags, and its commits are those of the project. The
// user's own settings count in it, and none of the project's.
type goBetween struct {
	project, dir string
	// env has Git work in it, and still has Git run nothing there and leave the commits alone: its
	// upkeep would take those that only the project knows for left over.
	env, still []string
	// refs are the project's branches and tags as they were when it was made.
	refs map[string]string
}

// standBetween makes the one for the project in the folder project, which drop removes.
//
// ponytail: one that is cut off stays in the project's .git, with no more than names and ids in it.
func standBetween(project string) (*goBetween, error) {
	// Since 2.54 Git runs hooks that stand in its settings too, wherever core.hooksPath leads.
	hooks, err := shared.Off(context.Background(), project, `^hook\..*\.event$`, "enabled=false")
	if err != nil {
		return nil, err
	}
	where, err := git(project, nil, "rev-parse", "--show-object-format", "--path-format=absolute", "--git-common-dir", "--git-dir")
	if err != nil {
		return nil, err
	}
	format, folders, _ := strings.Cut(where, "\n")
	at, own, _ := strings.Cut(folders, "\n")
	// The user can have settings for one branch only.
	head, err := os.ReadFile(filepath.Join(own, "HEAD"))
	if err != nil {
		return nil, err
	}
	// Without this the history of a project that has only a part of it would seem broken.
	shallow, err := os.ReadFile(filepath.Join(at, "shallow"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	refs, links, err := refsIn(project, nil)
	if err != nil {
		return nil, err
	}
	var packed strings.Builder
	for name, commit := range refs {
		fmt.Fprintf(&packed, "%s %s\n", commit, name)
	}
	files := map[string]string{
		"HEAD":        string(head),
		"config":      "[core]\n\trepositoryformatversion = 1\n\tbare = true\n\tlongpaths = true\n[extensions]\n\tobjectformat = " + format + "\n",
		"packed-refs": packed.String(),
	}
	if shallow != nil {
		files["shallow"] = string(shallow)
	}
	for name, to := range links {
		files[name] = "ref: " + to + "\n"
	}
	// The user can have settings for the projects in one folder only, so it is in there too.
	dir, err := os.MkdirTemp(at, "qbs-between-")
	if err != nil {
		return nil, err
	}
	b := &goBetween{project: project, dir: dir, still: slices.Concat(shared.Still, hooks), refs: refs,
		env: []string{"GIT_DIR=" + dir, "GIT_OBJECT_DIRECTORY=" + filepath.Join(at, "objects")}}
	err = os.Mkdir(filepath.Join(dir, "refs"), 0o700)
	for name, text := range files {
		at := filepath.Join(dir, name)
		err = errors.Join(err, os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(at, []byte(text), 0o600))
	}
	if err != nil {
		b.drop()
		return nil, err
	}
	return b, nil
}

func (b *goBetween) drop() { _ = os.RemoveAll(b.dir) }

// refsIn returns the commit of each branch and tag that Git finds in dir with env, by its name, and
// apart from them what those lead to that only stand for another one, as origin/HEAD does.
func refsIn(dir string, env []string) (refs, links map[string]string, err error) {
	said, err := git(dir, env, "for-each-ref", "--format=%(objectname) %(refname) =%(symref)", "refs/heads", "refs/remotes", "refs/tags")
	refs, links = map[string]string{}, map[string]string{}
	for line := range strings.SplitSeq(said, "\n") {
		if parts := strings.Split(line, " "); len(parts) != 3 {
			continue
		} else if to := parts[2][1:]; to != "" {
			links[parts[1]] = to
		} else {
			refs[parts[1]] = parts[0]
		}
	}
	return refs, links, err
}

// tell writes in the project what Git wrote here: what origin has, tags that are new, and where
// branches go. It touches no branch of the project's own, and what changed there meanwhile stays.
func (b *goBetween) tell() error {
	// Where branches go comes first: while the project does not know what origin has, qbs sends it again.
	//
	// ponytail: Git is asked once for each setting, so hundreds of branches take some seconds the first time.
	settings, err := git("", nil, "config", "--file", filepath.Join(b.dir, "config"), "--null", "--list")
	if err != nil {
		return err
	}
	had, err := git(b.project, nil, "config", "--local", "--null", "--list")
	for entry := range strings.SplitSeq(settings, "\x00") {
		name, value, _ := strings.Cut(entry, "\n")
		if as := "\x00" + name + "\n"; strings.HasPrefix(name, "branch.") && (strings.Count("\x00"+had, as) != 1 || !strings.Contains("\x00"+had, as+value+"\x00")) {
			err = errors.Join(err, configure(b.project, projects.Config{name: {value}}))
		}
	}
	if err != nil {
		return err
	}
	now, _, err := refsIn(b.dir, b.env)
	if err != nil {
		return err
	}
	// Git takes a name out of this file only when it deletes it. Its list lacks what it cannot read too.
	kept, err := os.ReadFile(filepath.Join(b.dir, "packed-refs"))
	if err != nil {
		return err
	}
	here, _, err := refsIn(b.project, nil)
	if err != nil {
		return err
	}
	// Each line says what is there now, and Git changes nothing when that is no longer so.
	var gone, changed strings.Builder
	for name, was := range b.refs {
		if strings.HasPrefix(name, "refs/remotes/origin/") && here[name] == was && now[name] == "" && !strings.Contains(string(kept), " "+name+"\n") {
			fmt.Fprintf(&gone, "delete %s %s\n", name, was)
		}
	}
	for name, commit := range now {
		if was := b.refs[name]; was != commit && here[name] == was && !strings.HasPrefix(name, "refs/heads/") {
			fmt.Fprintf(&changed, "update %s %s %s\n", name, commit, cmp.Or(was, strings.Repeat("0", len(commit))))
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), long) // there can be very many
	defer cancel()
	// Git does both at once only when no branch is now a folder of others.
	for _, changes := range []string{gone.String(), changed.String()} {
		if changes == "" {
			continue
		}
		if err := runTo(ctx, strings.NewReader(changes), io.Discard, io.Discard, b.project, nil, "git",
			slices.Concat(b.still, []string{"update-ref", "--no-deref", "-m", "update by qbs", "--stdin"})...); err != nil {
			return err
		}
	}
	return nil
}
