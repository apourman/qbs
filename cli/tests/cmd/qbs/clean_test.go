package qbs_test

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	leftoverfiles "github.com/apourman/qbs/core/leftovers/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// cleanRepo returns a repository whose build output is ignored, with build
// output and local settings of its own.
func cleanRepo(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("qbs clean needs /proc")
	}
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	machine.Git(t, repo, "init", "-q", "-b", "main")
	machine.Git(t, repo, "config", "user.name", "Test")
	machine.Git(t, repo, "config", "user.email", "test@example.com")
	writeFiles(t, repo, map[string]string{
		".gitignore":          "target/\nnode_modules/\nbin/\n.env\n.shared\n.claude/\n",
		"main.rs":             "fn main() {}\n",
		"tools/bin/run.sh":    "tracked\n",
		".env":                "KEY=1\n",
		"target/CACHEDIR.TAG": "",
		"target/primary":      "built\n",
	})
	machine.Git(t, repo, "add", ".")
	machine.Git(t, repo, "add", "-f", "tools/bin/run.sh")
	machine.Git(t, repo, "commit", "-qm", "first")
	return repo
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// addWorktree adds a linked worktree on its own branch, holding build output.
func addWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path := filepath.Join(repo, ".claude", "worktrees", name)
	machine.Git(t, repo, "worktree", "add", "-q", "-b", "work/"+name, path)
	writeFiles(t, path, map[string]string{"target/CACHEDIR.TAG": "", "target/out": "built\n"})
	return path
}

// age makes everything in dir look untouched for four days.
func age(t *testing.T, dir string) {
	t.Helper()
	old := time.Now().Add(-4 * 24 * time.Hour)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type()&fs.ModeSymlink != 0 {
			return err
		}
		return os.Chtimes(path, old, old)
	})
	if err != nil {
		t.Fatal(err)
	}
	// A link keeps its own time, which Go cannot set.
	if out, err := exec.Command("find", dir, "-type", "l", "-exec", "touch", "-h", "-d", old.Format(time.RFC3339), "{}", "+").CombinedOutput(); err != nil {
		t.Fatalf("touch: %v\n%s", err, out)
	}
}

// clean runs the command as if from dir, without changing the directory every
// test in this process shares.
func clean(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := runQbs(dir, append([]string{"clean"}, args...), nil, &out, io.Discard)
	return out.String(), err
}

func mustClean(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := clean(t, dir, args...)
	if err != nil {
		t.Fatalf("qbs clean: %v\n%s", err, out)
	}
	return out
}

func present(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// line returns the line of out about path.
func line(t *testing.T, out, path string) string {
	t.Helper()
	for l := range strings.Lines(out) {
		if l = strings.TrimSpace(l); strings.HasSuffix(l, "  "+path) || strings.Contains(l, "  "+path+" (") {
			return l
		}
	}
	t.Fatalf("no line about %s in:\n%s", path, out)
	return ""
}

func TestCleanListsThenRemovesAnIdleWorktree(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	old := addWorktree(t, repo, "old")
	// A megabyte under two names takes a megabyte.
	writeFiles(t, old, map[string]string{"target/big": strings.Repeat("x", 1<<20), ".env": "KEY=1\n", "web/node_modules/dep.js": ""})
	if err := os.Link(filepath.Join(old, "target/big"), filepath.Join(old, "target/again")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(repo, "target"), filepath.Join(old, ".shared")); err != nil {
		t.Fatal(err)
	}
	age(t, old)

	out := mustClean(t, repo)
	if l := line(t, out, filepath.Join(old, "target")); !strings.HasPrefix(l, "remove ") || !strings.Contains(l, " 1.0 MB ") {
		t.Errorf("target line = %q", l)
	}
	for _, path := range []string{old, filepath.Join(old, "web/node_modules")} {
		if l := line(t, out, path); !strings.HasPrefix(l, "remove ") {
			t.Errorf("line = %q", l)
		}
	}
	if !strings.Contains(out, " can go, ") || strings.Contains(out, "WSL") {
		t.Errorf("preview = %s", out)
	}
	if !present(filepath.Join(old, "target/out")) || !present(filepath.Join(old, "main.rs")) {
		t.Fatal("qbs clean without --apply deleted something")
	}

	// Only inside WSL does the disk need compacting. tests/leftovers/presentation
	// checks the note both ways, whatever this computer is.
	applied := mustClean(t, repo, "--apply")
	if strings.HasSuffix(applied, "only after the WSL disk is compacted.\n") != leftoverfiles.WSL() {
		t.Errorf("--apply ends with the WSL note where WSL is %v:\n%s", leftoverfiles.WSL(), applied)
	}
	if present(old) {
		t.Error("the idle worktree is still there")
	}
	if machine.Git(t, repo, "branch", "--list", "work/old") == "" {
		t.Error("its branch is gone")
	}
	for _, name := range []string{"target/primary", ".env", "main.rs"} {
		if !present(filepath.Join(repo, name)) {
			t.Errorf("the primary checkout lost %s", name)
		}
	}
}

func TestCleanKeepsWorktreeAndSaysWhy(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		name       string
		beforeAge  func(t *testing.T, repo, path string)
		afterAge   func(t *testing.T, repo, path string)
		want       string
		keepsBuild bool
	}{
		"changed within 3 days": {
			afterAge: func(t *testing.T, _, path string) {
				recent := time.Now().Add(-2 * 24 * time.Hour)
				if err := os.Chtimes(filepath.Join(path, "target/out"), recent, recent); err != nil {
					t.Fatal(err)
				}
			},
			want: "changed within 3 days", keepsBuild: true,
		},
		"running process": {
			afterAge: func(t *testing.T, _, path string) {
				cmd := exec.Command("sleep", "60")
				cmd.Dir = filepath.Join(path, "tools")
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
			},
			want: "a running process works in it", keepsBuild: true,
		},
		"uncommitted": {
			beforeAge: func(t *testing.T, _, path string) { writeFiles(t, path, map[string]string{"main.rs": "changed\n"}) },
			want:      "uncommitted or untracked file: main.rs",
		},
		"uncommitted but hidden from git status": {
			beforeAge: func(t *testing.T, _, path string) {
				machine.Git(t, path, "update-index", "--skip-worktree", "main.rs")
				writeFiles(t, path, map[string]string{"main.rs": "changed\n"})
			},
			want: "uncommitted or untracked file: main.rs",
		},
		"untracked": {
			beforeAge: func(t *testing.T, _, path string) {
				machine.Git(t, path, "config", "status.showUntrackedFiles", "no")
				writeFiles(t, path, map[string]string{"notes/idea.md": "mine\n"})
			},
			want: "uncommitted or untracked file: notes/idea.md",
		},
		"commit on no branch": {
			beforeAge: func(t *testing.T, _, path string) {
				machine.Git(t, path, "switch", "-q", "--detach")
				machine.Git(t, path, "commit", "-q", "--allow-empty", "-m", "loose")
			},
			want: "its commit is on no branch",
		},
		"rebase under way": {
			beforeAge: func(t *testing.T, _, path string) {
				machine.Git(t, path, "commit", "-q", "--allow-empty", "-m", "second")
				machine.Git(t, path, "-c", "sequence.editor=sed -i 1s/pick/edit/", "rebase", "-q", "-i", "HEAD~1")
			},
			want: "a rebase is under way",
		},
		"merge under way": {
			beforeAge: func(t *testing.T, _, path string) {
				machine.Git(t, path, "switch", "-q", "-c", "side")
				machine.Git(t, path, "commit", "-q", "--allow-empty", "-m", "side")
				machine.Git(t, path, "switch", "-q", "work/kept")
				machine.Git(t, path, "commit", "-q", "--allow-empty", "-m", "second")
				machine.Git(t, path, "merge", "-q", "--no-ff", "--no-commit", "side")
			},
			want: "a merge is under way",
		},
		"ignored file the primary lacks": {
			beforeAge: func(t *testing.T, repo, path string) {
				if err := os.Remove(filepath.Join(repo, ".env")); err != nil {
					t.Fatal(err)
				}
				writeFiles(t, path, map[string]string{".env": "KEY=1\n"})
			},
			want: "ignored file unlike the primary checkout's: .env",
		},
		"ignored file unlike the primary's": {
			beforeAge: func(t *testing.T, _, path string) { writeFiles(t, path, map[string]string{".env": "KEY=2\n"}) },
			want:      "ignored file unlike the primary checkout's: .env",
		},
		"the primary links to its file": {
			beforeAge: func(t *testing.T, repo, path string) {
				writeFiles(t, path, map[string]string{".env": "KEY=1\n"})
				if err := os.Remove(filepath.Join(repo, ".env")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(path, ".env"), filepath.Join(repo, ".env")); err != nil {
					t.Fatal(err)
				}
			},
			want: "ignored file unlike the primary checkout's: .env",
		},
		"locked": {
			beforeAge: func(t *testing.T, repo, path string) { machine.Git(t, repo, "worktree", "lock", path) },
			want:      "locked",
		},
		"app-made name": {
			name: "ecstatic-elgamal-d1be56",
			want: "made by the Claude app: archive its session",
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := cleanRepo(t)
			if test.name == "" {
				test.name = "kept"
			}
			path := addWorktree(t, repo, test.name)
			if test.beforeAge != nil {
				test.beforeAge(t, repo, path)
			}
			age(t, path)
			if test.afterAge != nil {
				test.afterAge(t, repo, path)
			}
			out := mustClean(t, repo, "--apply")
			if l := line(t, out, path); !strings.HasPrefix(l, "kept ") || !strings.HasSuffix(l, "("+test.want+")") {
				t.Errorf("line = %q, want kept (%s)", l, test.want)
			}
			if !present(filepath.Join(path, "main.rs")) {
				t.Error("the worktree lost its files")
			}
			if got := present(filepath.Join(path, "target")); got != test.keepsBuild {
				t.Errorf("build output present = %v, want %v", got, test.keepsBuild)
			}
		})
	}
}

func TestCleanKeepsWorktreeOutsideTheRepository(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	outside := filepath.Join(filepath.Dir(repo), "codex")
	machine.Git(t, repo, "worktree", "add", "-q", "-b", "codex", outside)
	writeFiles(t, outside, map[string]string{"target/CACHEDIR.TAG": ""})
	age(t, outside)
	if l := line(t, mustClean(t, repo, "--apply"), outside); !strings.HasSuffix(l, "(outside the repository's folder)") {
		t.Errorf("line = %q", l)
	}
	if !present(filepath.Join(outside, "target")) {
		t.Error("its build output is gone")
	}
}

// A worktree nested in another is in an ignored folder of the outer one, where
// its own tracked bin directory looks like build output.
func TestCleanNeverLooksForBuildOutputInAnotherRepository(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	outer := addWorktree(t, repo, "outer")
	inner := filepath.Join(outer, ".claude", "worktrees", "inner")
	machine.Git(t, outer, "worktree", "add", "-q", "--detach", inner)
	writeFiles(t, inner, map[string]string{"tools/bin/run.sh": "changed\n"})
	clone := filepath.Join(repo, ".claude", "worktrees", "clone")
	machine.Git(t, repo, "clone", "-q", repo, clone)
	age(t, outer)
	age(t, clone)

	out := mustClean(t, repo, "--apply")
	if l := line(t, out, outer); !strings.HasSuffix(l, "(holds another Git repository: .claude/worktrees/inner/.git)") {
		t.Errorf("line = %q", l)
	}
	if l := line(t, out, clone); !strings.HasSuffix(l, "(holds another Git repository: .git)") {
		t.Errorf("line = %q", l)
	}
	for _, dir := range []string{inner, clone} {
		if !present(filepath.Join(dir, "tools/bin/run.sh")) {
			t.Errorf("%s lost its tracked bin directory", dir)
		}
	}
}

func TestCleanFoldersGitNoLongerLists(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	worktrees := filepath.Join(repo, ".claude", "worktrees")
	empty := addWorktree(t, repo, "empty")
	notes := addWorktree(t, repo, "notes")
	for _, path := range []string{empty, notes} {
		if err := os.RemoveAll(filepath.Join(repo, ".git", "worktrees", filepath.Base(path))); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".gitignore", "main.rs", "tools"} {
		if err := os.RemoveAll(filepath.Join(empty, name)); err != nil {
			t.Fatal(err)
		}
	}
	writeFiles(t, empty, map[string]string{"web/node_modules/dep.js": ""})
	if err := os.MkdirAll(filepath.Join(empty, "docker", "db"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, worktrees, map[string]string{"a-file.log": "not a folder\n", "recent/target/CACHEDIR.TAG": ""})
	age(t, empty)
	age(t, notes)

	out := mustClean(t, repo, "--apply")
	if present(empty) {
		t.Errorf("the folder with only build output is still there:\n%s", out)
	}
	if present(filepath.Join(notes, "target")) || !present(filepath.Join(notes, "main.rs")) || !present(filepath.Join(notes, "tools/bin/run.sh")) {
		t.Errorf("the folder with other files should lose only its build output:\n%s", out)
	}
	if l := line(t, out, notes); !strings.Contains(l, "(Git no longer lists it, and it holds other files: ") {
		t.Errorf("line = %q", l)
	}
	for _, name := range []string{"a-file.log", "recent/target/CACHEDIR.TAG"} {
		if !present(filepath.Join(worktrees, name)) {
			t.Errorf("%s is gone", name)
		}
	}
}

// A CACHEDIR.TAG marks a cache, but Git not ignoring it means nobody said its
// files may go.
func TestCleanKeepsATaggedFolderGitDoesNotIgnore(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	listed, unlisted := addWorktree(t, repo, "listed"), addWorktree(t, repo, "unlisted")
	for _, path := range []string{listed, unlisted} {
		writeFiles(t, path, map[string]string{"results/CACHEDIR.TAG": "", "results/analysis.txt": "mine\n"})
		age(t, path)
	}
	if err := os.RemoveAll(filepath.Join(repo, ".git", "worktrees", "unlisted")); err != nil {
		t.Fatal(err)
	}

	out := mustClean(t, repo, "--apply")
	if l := line(t, out, listed); !strings.HasSuffix(l, "(uncommitted or untracked file: results/CACHEDIR.TAG)") {
		t.Errorf("line = %q", l)
	}
	for _, path := range []string{listed, unlisted} {
		if !present(filepath.Join(path, "results/analysis.txt")) {
			t.Errorf("%s lost results/analysis.txt:\n%s", path, out)
		}
		if present(filepath.Join(path, "target")) {
			t.Errorf("%s still has its ignored build output", path)
		}
	}
}

func TestCleanFromALinkedWorktree(t *testing.T) {
	repo := cleanRepo(t)
	here, other := addWorktree(t, repo, "here"), addWorktree(t, repo, "other")
	age(t, repo)

	var stdout bytes.Buffer
	if err := runQbs(filepath.Join(here, "tools"), []string{"clean", "--apply"}, nil, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	out := stdout.String()
	if l := line(t, out, here); !strings.HasSuffix(l, "(a running process works in it)") {
		t.Errorf("line = %q", l)
	}
	if present(other) {
		t.Error("the other idle worktree is still there")
	}
	for _, name := range []string{"target/primary", ".env", "main.rs"} {
		if !present(filepath.Join(repo, name)) {
			t.Errorf("the primary checkout lost %s", name)
		}
	}
	if strings.Contains(out, "  "+repo+"\n") || strings.Contains(out, "  "+repo+"/target") {
		t.Errorf("the primary checkout is listed:\n%s", out)
	}
}

func TestCleanReportsAFailedRemovalAndGoesOn(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root can delete anything")
	}
	repo := cleanRepo(t)
	stuck, other := addWorktree(t, repo, "a-stuck"), addWorktree(t, repo, "b-other")
	age(t, stuck)
	age(t, other)
	target := filepath.Join(stuck, "target")
	if err := os.Chmod(target, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(target, 0o755) })

	out, err := clean(t, repo, "--apply")
	if err == nil || err.Error() != "1 could not be removed" {
		t.Errorf("error = %v", err)
	}
	if l := line(t, out, target); !strings.HasPrefix(l, "failed ") || !strings.Contains(l, "permission denied") {
		t.Errorf("line = %q", l)
	}
	if l := line(t, out, stuck); !strings.HasSuffix(l, "(its build output could not be removed)") {
		t.Errorf("line = %q", l)
	}
	if !present(filepath.Join(stuck, "main.rs")) {
		t.Error("the stuck worktree lost its files")
	}
	if present(other) {
		t.Error("the removal after the failed one did not go on")
	}
}

// Through a link, the folders "Git no longer lists" could be anywhere.
func TestCleanDoesNotFollowALinkedWorktreesFolder(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	elsewhere := filepath.Join(filepath.Dir(repo), "elsewhere")
	writeFiles(t, elsewhere, map[string]string{"project/target/CACHEDIR.TAG": ""})
	if err := os.MkdirAll(filepath.Join(repo, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(repo, ".claude", "worktrees")); err != nil {
		t.Fatal(err)
	}
	age(t, elsewhere)
	if out := mustClean(t, repo, "--apply"); !strings.HasPrefix(out, "Nothing to clean.") {
		t.Errorf("out = %s", out)
	}
	if !present(filepath.Join(elsewhere, "project/target/CACHEDIR.TAG")) {
		t.Error("a folder outside the repository was cleaned")
	}
}

func TestCleanKeepsWhatItCannotAccountFor(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	nested := addWorktree(t, repo, "nested")
	writeFiles(t, nested, map[string]string{"web/node_modules/pages/a": ""})
	machine.Git(t, filepath.Join(nested, "web/node_modules/pages"), "init", "-q")
	partial := addWorktree(t, repo, "partial")
	writeFiles(t, partial, map[string]string{".gitignore": "target/\nbin/*\n!bin/deploy.sh\n"})
	machine.Git(t, partial, "commit", "-qam", "partial ignore")
	writeFiles(t, partial, map[string]string{"bin/deploy.sh": "mine\n"})
	lost := addWorktree(t, repo, "lost")
	writeFiles(t, lost, map[string]string{"tools/bin/run.sh": "changed\n"})
	if err := os.Remove(filepath.Join(lost, ".git")); err != nil {
		t.Fatal(err)
	}
	age(t, filepath.Join(repo, ".claude"))

	out := mustClean(t, repo, "--apply")
	for _, path := range []string{filepath.Join(nested, "web/node_modules/pages/.git"), filepath.Join(partial, "bin/deploy.sh"), filepath.Join(lost, "tools/bin/run.sh")} {
		if !present(path) {
			t.Errorf("%s is gone:\n%s", path, out)
		}
	}
	for path, want := range map[string]string{
		nested:  "(holds another Git repository: web/node_modules/pages/.git)",
		partial: "(uncommitted or untracked file: bin/deploy.sh)",
		lost:    "(could not be checked: Git sees no worktree here)",
	} {
		if l := line(t, out, path); !strings.HasSuffix(l, want) {
			t.Errorf("line = %q, want %s", l, want)
		}
	}
}

func TestCleanKeepsAFileExceptedFromAnIgnorePatternInAnUnlistedFolder(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	writeFiles(t, repo, map[string]string{".gitignore": "target/\ndist/*\n!dist/notes.txt\n.claude/\n"})
	path := addWorktree(t, repo, "unlisted")
	writeFiles(t, path, map[string]string{"dist/app.js": "", "dist/notes.txt": "mine\n"})
	if err := os.RemoveAll(filepath.Join(repo, ".git", "worktrees", "unlisted")); err != nil {
		t.Fatal(err)
	}
	age(t, path)
	if out := mustClean(t, repo, "--apply"); !present(filepath.Join(path, "dist/notes.txt")) {
		t.Errorf("the excepted file is gone:\n%s", out)
	}
}

func TestCleanKeepsAWorktreeGitListsAtAnotherPath(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	before := addWorktree(t, repo, "before")
	after := filepath.Join(filepath.Dir(before), "after")
	if err := os.Rename(before, after); err != nil {
		t.Fatal(err)
	}
	age(t, after)
	out := mustClean(t, repo, "--apply")
	if l := line(t, out, after); !strings.HasSuffix(l, "(Git lists it at another path: run git worktree repair)") {
		t.Errorf("line = %q", l)
	}
	if !present(filepath.Join(after, "target/out")) {
		t.Error("its build output is gone")
	}
}

func TestCleanLeavesAFolderThePrimaryCheckoutTracks(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	tool := filepath.Join(repo, ".claude/worktrees/kept/bin/tool")
	writeFiles(t, repo, map[string]string{".claude/worktrees/kept/bin/tool": "tracked\n"})
	machine.Git(t, repo, "add", "-f", ".claude")
	machine.Git(t, repo, "commit", "-qm", "track")
	writeFiles(t, repo, map[string]string{".claude/worktrees/kept/bin/tool": "edited\n"})
	age(t, filepath.Join(repo, ".claude"))
	if out := mustClean(t, repo, "--apply"); !present(tool) {
		t.Errorf("a tracked file of the primary checkout is gone:\n%s", out)
	}
}

func TestCleanRejectsOtherArguments(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--force"}, {"--apply", "--apply"}, {"now"}} {
		if _, err := clean(t, t.TempDir(), args...); err == nil || err.Error() != "clean accepts only --apply" {
			t.Errorf("%v: %v", args, err)
		}
	}
}
