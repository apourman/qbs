package qbs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// long is a file further down than the 260 characters that Windows programs get to by
// themselves.
var long = strings.Repeat("a-folder-in-a-folder/", 13) + "file.txt"

// Of every kind of leftover, what may go goes, with all that is in it and nothing that a
// link in it leads to, and what someone still needs stays.
func TestCleanEveryKindOfLeftover(t *testing.T) {
	t.Parallel()
	// path is the leftover, and in a folder in it whose files may go. unsaved puts work in it
	// that is nowhere else, and why is the reason that qbs then gives.
	type leftover struct {
		path, in string
		unsaved  func(t *testing.T)
		why      string
	}
	kinds := map[string]func(t *testing.T, repo string) leftover{
		"worktree": func(t *testing.T, repo string) leftover {
			path := addWorktree(t, repo, "old")
			writeFiles(t, path, map[string]string{"src/" + long: "saved\n"})
			machine.Git(t, path, "add", ".")
			machine.Git(t, path, "commit", "-qm", "long")
			return leftover{path, filepath.Join(path, "target"), func(t *testing.T) {
				writeFiles(t, path, map[string]string{"notes/" + long: "mine\n"})
			}, "uncommitted or untracked file: notes/" + long}
		},
		"folder Git no longer lists": func(t *testing.T, repo string) leftover {
			path := filepath.Join(repo, ".claude", "worktrees", "lost")
			writeFiles(t, path, map[string]string{"target/out": "built\n"})
			return leftover{path, filepath.Join(path, "target"), func(t *testing.T) {
				writeFiles(t, path, map[string]string{"notes/" + long: "mine\n"})
			}, "Git no longer lists it, and it holds other files: notes/" + long}
		},
		"build output": func(t *testing.T, repo string) leftover {
			tree := addWorktree(t, repo, "locked")
			machine.Git(t, repo, "worktree", "lock", tree)
			target := filepath.Join(tree, "target")
			return leftover{target, target, func(t *testing.T) {
				machine.Git(t, tree, "clone", "-q", repo, filepath.Join(target, "pages"))
			}, "holds another Git repository: target/pages/.git"}
		},
		"session's temp folder": func(t *testing.T, repo string) leftover {
			path := addSession(t, repo, sessionA)
			tree := filepath.Join(path, "scratchpad", "tree")
			return leftover{path, filepath.Join(path, "scratchpad"), func(t *testing.T) {
				machine.Git(t, repo, "worktree", "add", "-q", "--detach", tree)
				writeFiles(t, tree, map[string]string{long: "mine\n"})
			}, "holds a worktree that stays: " + tree}
		},
	}
	for name, kind := range kinds {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start := func(t *testing.T) (repo, elsewhere string, left leftover) {
				repo = cleanRepo(t)
				elsewhere = filepath.Join(filepath.Dir(repo), "elsewhere")
				writeFiles(t, elsewhere, map[string]string{"theirs.txt": "theirs\n"})
				left = kind(t, repo)
				writeFiles(t, left.in, map[string]string{long: "old\n"})
				machine.Link(t, elsewhere, filepath.Join(left.in, "way-out"))
				return repo, elsewhere, left
			}
			stays := func(t *testing.T, repo string, left leftover, why string) {
				t.Helper()
				before := filesIn(t, left.path)
				if l := line(t, mustClean(t, repo), left.path); !strings.HasPrefix(l, "keep ") {
					t.Errorf("the preview says %q", l)
				}
				if l := line(t, mustClean(t, repo, "--apply"), left.path); !strings.HasPrefix(l, "kept ") || !strings.HasSuffix(l, "("+why+")") {
					t.Errorf("line = %q, want kept (%s)", l, why)
				}
				// What stays for the work in it may still lose its build output.
				build := filepath.Join(left.path, "target")
				for _, file := range before {
					if (why != left.why || !strings.HasPrefix(file, build)) && !present(file) {
						t.Errorf("%s is gone", file)
					}
				}
			}
			t.Run("goes", func(t *testing.T) {
				t.Parallel()
				repo, elsewhere, left := start(t)
				machine.Age(t, repo)
				machine.Age(t, left.path)
				if l := line(t, mustClean(t, repo), left.path); !strings.HasPrefix(l, "remove ") {
					t.Errorf("line = %q", l)
				}
				out := mustClean(t, repo, "--apply")
				rest, err := filepath.Glob(left.path + "*")
				if err != nil || len(rest) > 0 {
					t.Errorf("still there: %q, %v\n%s", rest, err, out)
				}
				if !present(filepath.Join(elsewhere, "theirs.txt")) {
					t.Error("it emptied the folder that a link in it leads to")
				}
			})
			t.Run("a program works in it", func(t *testing.T) {
				t.Parallel()
				repo, _, left := start(t)
				machine.Age(t, repo)
				machine.Age(t, left.path)
				machine.Wait(t, "", left.in)
				stays(t, repo, left, "a running process works in it")
			})
			t.Run("work that is nowhere else", func(t *testing.T) {
				t.Parallel()
				repo, _, left := start(t)
				left.unsaved(t)
				machine.Age(t, repo)
				machine.Age(t, left.path)
				stays(t, repo, left, left.why)
			})
		})
	}
}

// filesIn returns every file in dir.
func filesIn(t *testing.T, dir string) (files []string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
