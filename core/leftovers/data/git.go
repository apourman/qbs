package data

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	shared "github.com/apourman/qbs/core/shared/data"
)

// worktree is one entry of git worktree list.
type worktree struct {
	path string
	head string
	// branch is empty when the worktree is on a detached HEAD.
	branch string
	locked bool
}

// git runs a Git command in dir. It never takes the locks that would refresh
// an index, nor starts the program that watches a worktree for changes, so
// looking changes nothing. Windows wants to be asked for paths past 260 characters.
func git(dir string, args ...string) (string, error) {
	return gitWith(nil, dir, args...)
}

// gitWith runs git with stdin as its input.
func gitWith(stdin io.Reader, dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir, "--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.longpaths=true"}, args...)...)
	cmd.Env = shared.GitEnviron()
	cmd.Stdin = stdin
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = fmt.Errorf("%s (%w)", strings.TrimSpace(string(exit.Stderr)), err)
	}
	return string(out), err
}

// worktrees lists the repository's worktrees, the primary checkout first.
func worktrees(dir string) ([]worktree, error) {
	out, err := git(dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var trees []worktree
	for line := range strings.SplitSeq(out, "\x00") {
		key, value, _ := strings.Cut(line, " ")
		if key == "worktree" {
			trees = append(trees, worktree{path: value})
			continue
		}
		if len(trees) == 0 {
			continue
		}
		tree := &trees[len(trees)-1]
		switch key {
		case "HEAD":
			tree.head = value
		case "branch":
			tree.branch = value
		case "locked":
			tree.locked = true
		}
	}
	if len(trees) == 0 {
		return nil, errors.New("Git lists no worktree")
	}
	return trees, nil
}

// onBranch reports whether a local branch holds the worktree's commit. Remote
// branches do not count: a fetch can prune them.
func (w worktree) onBranch() (bool, error) {
	if strings.Trim(w.head, "0") == "" {
		return false, nil // no commit yet
	}
	if w.branch != "" {
		return true, nil
	}
	out, err := git(w.path, "for-each-ref", "--count=1", "--contains", w.head, "refs/heads")
	return out != "", err
}

// operations maps the files Git keeps while an operation waits to be finished
// to its name.
var operations = [][2]string{
	{"rebase-merge", "rebase"},
	{"rebase-apply", "rebase"},
	{"MERGE_HEAD", "merge"},
	{"CHERRY_PICK_HEAD", "cherry-pick"},
	{"REVERT_HEAD", "revert"},
	{"sequencer", "cherry-pick or revert"},
	{"BISECT_LOG", "bisect"},
}

// underWay names the operation not finished in the worktree at dir, if any.
func underWay(dir string) (string, error) {
	gitDir, err := git(dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	for _, operation := range operations {
		if exists(filepath.Join(strings.TrimSuffix(gitDir, "\n"), operation[0])) {
			return operation[1], nil
		}
	}
	return "", nil
}

// uncommitted lists the uncommitted and untracked files in the worktree at dir. options
// tell Git where that is, when it cannot find out by itself.
func uncommitted(dir string, options ...string) ([]string, error) {
	out, err := git(dir, append(options, "status", "--porcelain", "-z", "--untracked-files=all", "--ignore-submodules=none", "--no-renames")...)
	if err != nil {
		return nil, err
	}
	var files []string
	for line := range strings.SplitSeq(out, "\x00") {
		if len(line) > 3 {
			files = append(files, line[3:])
		}
	}
	return files, nil
}

// parents returns every directory that holds one of the files, folded.
func parents(files []string) map[string]bool {
	dirs := map[string]bool{}
	for _, file := range files {
		file = fold(file)
		for i := strings.LastIndexByte(file, '/'); i > 0 && !dirs[file[:i]]; i = strings.LastIndexByte(file[:i], '/') {
			dirs[file[:i]] = true
		}
	}
	return dirs
}

// index is what Git tracks in a checkout.
type index struct {
	// files maps each tracked file, folded, to whether git status watches it. It skips
	// files marked assume-unchanged or skip-worktree.
	files map[string]bool
	// dirs holds every directory, folded, with a tracked file in it.
	dirs map[string]bool
}

func tracked(dir string) (index, error) {
	idx := index{files: map[string]bool{}}
	out, err := git(dir, "ls-files", "-v", "-z", "--full-name")
	if err != nil {
		return idx, err
	}
	for line := range strings.SplitSeq(out, "\x00") {
		flag, file, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		idx.files[fold(file)] = flag == "H"
	}
	idx.dirs = parents(slices.Collect(maps.Keys(idx.files)))
	return idx, nil
}

// ignored reports whether Git ignores the directory rel of the checkout at
// dir, which need not exist there.
func ignored(dir, rel string) (bool, error) {
	_, err := git(dir, "check-ignore", "-q", "--", "./"+rel+"/")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// unignored reports whether the directory at path holds a file that the
// checkout at dir would not ignore at rel. Ignoring the directory is not
// enough: a pattern such as dist/* does so and can still except a file.
func unignored(dir, path, rel string) (bool, error) {
	var names strings.Builder
	files := 0
	err := filepath.WalkDir(path, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, err := filepath.Rel(path, file)
		fmt.Fprintf(&names, "./%s/%s\x00", rel, filepath.ToSlash(name))
		files++
		return err
	})
	if err != nil || files == 0 {
		return false, err
	}
	// It prints back the names it ignores, and exits 1 when there are none.
	out, err := gitWith(strings.NewReader(names.String()), dir, "check-ignore", "-z", "--stdin")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil
	}
	return strings.Count(out, "\x00") < files, err
}
