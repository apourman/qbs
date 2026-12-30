package qbs_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/machine"
)

const (
	sessionA = "a680d7bb-5fbb-41da-9a6e-65a595aa2c2e"
	sessionB = "fbb5acec-bd6d-4d06-8ccb-c7eab801b5fa"
)

// sessionTemp is where Claude Code keeps the temp files of its sessions, under the
// temp root of this run.
func sessionTemp() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("CLAUDE_CODE_TMPDIR"), "claude")
	}
	return filepath.Join(os.Getenv("CLAUDE_CODE_TMPDIR"), fmt.Sprintf("claude-%d", os.Getuid()))
}

// addSession adds the temp folder of a session started in dir, holding a file,
// under the temp root TestMain made for this run.
func addSession(t *testing.T, dir, id string) string {
	t.Helper()
	project := filepath.Join(sessionTemp(), regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(dir, "-"))
	t.Cleanup(func() { _ = os.RemoveAll(project) })
	session := filepath.Join(project, id)
	writeFiles(t, session, map[string]string{"scratchpad/notes.txt": "mine\n"})
	return session
}

func TestCleanListsThenRemovesIdleSessionFolders(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	big := addSession(t, repo, sessionA)
	writeFiles(t, big, map[string]string{"scratchpad/copy/big": strings.Repeat("x", 1<<20)})
	// Its worktree is long gone, as after the app archived the session.
	small := addSession(t, filepath.Join(repo, ".claude/worktrees/busy-shtern-fd2a34"), sessionB)
	next := addSession(t, repo+"-next", sessionA)
	inside := addSession(t, repo+"/web", sessionA)
	notes := addSession(t, repo, "shared-notes")
	for _, dir := range []string{big, small, next, inside, notes} {
		machine.Age(t, dir)
	}

	out := mustClean(t, repo)
	if l := line(t, out, big); !strings.HasPrefix(l, "remove ") || !strings.Contains(l, " 1.0 MB ") {
		t.Errorf("line = %q", l)
	}
	if l := line(t, out, small); !strings.HasPrefix(l, "remove ") {
		t.Errorf("line = %q", l)
	}
	if !strings.HasSuffix(out, "\n1.0 MB can go, 0.0 KB stays. Run qbs clean --apply to remove it.\n") {
		t.Errorf("the total does not count them:\n%s", out)
	}
	if strings.Count(out, sessionTemp()) != 2 {
		t.Errorf("another folder is listed:\n%s", out)
	}
	if !present(filepath.Join(big, "scratchpad/notes.txt")) || !present(small) {
		t.Fatal("qbs clean without --apply deleted something")
	}

	mustClean(t, repo, "--apply")
	if present(big) || present(small) {
		t.Error("an idle session folder is still there")
	}
	for _, dir := range []string{next, inside, notes} {
		if !present(filepath.Join(dir, "scratchpad/notes.txt")) {
			t.Errorf("%s is gone", dir)
		}
	}
}

func TestCleanKeepsSessionFoldersInUse(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	recent, running := addSession(t, repo, sessionA), addSession(t, repo, sessionB)
	machine.Age(t, recent)
	machine.Age(t, running)
	changed := time.Now().Add(-2 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(recent, "scratchpad/notes.txt"), changed, changed); err != nil {
		t.Fatal(err)
	}
	machine.Wait(t, "", filepath.Join(running, "scratchpad"))

	out := mustClean(t, repo, "--apply")
	for dir, want := range map[string]string{recent: "(changed within 3 days)", running: "(a running process works in it)"} {
		if l := line(t, out, dir); !strings.HasPrefix(l, "kept ") || !strings.HasSuffix(l, want) {
			t.Errorf("line = %q, want %s", l, want)
		}
		if !present(filepath.Join(dir, "scratchpad/notes.txt")) {
			t.Errorf("%s lost its files", dir)
		}
	}
}

func TestCleanSessionFolderHoldingWorktrees(t *testing.T) {
	t.Parallel()
	repo, other := cleanRepo(t), cleanRepo(t)
	add := func(owner, session, name string) string {
		path := filepath.Join(session, "scratchpad", name)
		machine.Git(t, owner, "worktree", "add", "-q", "-b", "work/"+name, path)
		writeFiles(t, path, map[string]string{"target/CACHEDIR.TAG": "", "target/out": "built\n"})
		return path
	}
	start := func(name string) string {
		return addSession(t, filepath.Join(repo, ".claude/worktrees", name), sessionA)
	}
	goes, stays, foreign, busy := start("goes"), start("stays"), start("foreign"), start("busy")
	clean, dirty, theirs, inBusy := add(repo, goes, "clean"), add(repo, stays, "dirty"), add(other, foreign, "theirs"), add(repo, busy, "in-busy")
	writeFiles(t, dirty, map[string]string{"main.rs": "changed\n"})
	// A clone, and a worktree of that clone, go with the folder they are in.
	machine.Git(t, repo, "clone", "-q", repo, filepath.Join(goes, "scratchpad/clone"))
	machine.Git(t, filepath.Join(goes, "scratchpad/clone"), "worktree", "add", "-q", "--detach", filepath.Join(goes, "scratchpad/clone-wt"))
	// A copy of a repository goes: its worktrees lead back to the original.
	if err := os.CopyFS(filepath.Join(goes, "scratchpad/copy"), os.DirFS(other)); err != nil {
		t.Fatal(err)
	}
	// A clone with a worktree elsewhere stays, and so does a worktree whose
	// repository is gone, which may only have moved.
	backs, orphan := start("backs"), start("orphan")
	clone, outside := filepath.Join(backs, "scratchpad/clone"), filepath.Join(machine.Resolved(t, t.TempDir()), "outside")
	machine.Git(t, repo, "clone", "-q", repo, clone)
	machine.Git(t, clone, "worktree", "add", "-q", "--detach", outside)
	writeFiles(t, orphan, map[string]string{"scratchpad/wt/.git": "gitdir: " + filepath.Join(t.TempDir(), "gone") + "\n"})
	// So does one whose worktree elsewhere reaches it through a linked .git file.
	linked := start("linked")
	clone, outsideLinked := filepath.Join(linked, "scratchpad/clone"), filepath.Join(machine.Resolved(t, t.TempDir()), "outside")
	machine.Git(t, repo, "clone", "-q", repo, clone)
	machine.Git(t, clone, "worktree", "add", "-q", "--detach", outsideLinked)
	gitFile := filepath.Join(t.TempDir(), "git-file")
	if err := os.Rename(filepath.Join(outsideLinked, ".git"), gitFile); err != nil {
		t.Fatal(err)
	}
	machine.Symlink(t, gitFile, filepath.Join(outsideLinked, ".git"))
	for _, dir := range []string{goes, stays, foreign, busy, backs, orphan, linked} {
		machine.Age(t, dir)
	}
	writeFiles(t, busy, map[string]string{"tasks/log": "still writing\n"})

	preview := mustClean(t, repo)
	for _, path := range []string{goes, clean, filepath.Join(clean, "target")} {
		if l := line(t, preview, path); !strings.HasPrefix(l, "remove ") {
			t.Errorf("line = %q", l)
		}
	}
	out := mustClean(t, repo, "--apply")
	if present(goes) {
		t.Errorf("the folder with a clean worktree is still there:\n%s", out)
	}
	if list := machine.Git(t, repo, "worktree", "list"); strings.Contains(list, clean) {
		t.Errorf("Git still lists the worktree:\n%s", list)
	}
	if machine.Git(t, repo, "branch", "--list", "work/clean") == "" {
		t.Error("its branch is gone")
	}
	for path, want := range map[string]string{
		stays:   "(holds a worktree that stays: " + dirty + ")",
		dirty:   "(uncommitted or untracked file: main.rs)",
		foreign: "(holds a worktree of another repository: " + theirs + ")",
		backs:   "(holds the repository of a worktree elsewhere: " + outside + ")",
		linked:  "(holds the repository of a worktree elsewhere: " + outsideLinked + ")",
		orphan:  "(holds a worktree of another repository: " + filepath.Join(orphan, "scratchpad/wt") + ")",
		inBusy:  "(its session's temp folder stays: changed within 3 days)",
	} {
		if l := line(t, out, path); !strings.HasSuffix(l, want) {
			t.Errorf("line = %q, want %s", l, want)
		}
	}
	for _, path := range []string{filepath.Join(dirty, "main.rs"), filepath.Join(theirs, "target/out"), filepath.Join(inBusy, "target/out")} {
		if !present(path) {
			t.Errorf("%s is gone:\n%s", path, out)
		}
	}
	if present(filepath.Join(dirty, "target")) {
		t.Error("the idle worktree that stays still has its build output")
	}
}

// Anyone can put a link in /tmp, and through one the folders could be anywhere.
func TestCleanDoesNotFollowALinkToSessionFolders(t *testing.T) {
	repo := cleanRepo(t)
	session := addSession(t, repo, sessionA)
	machine.Age(t, session)
	temp := t.TempDir()
	machine.Link(t, sessionTemp(), filepath.Join(temp, filepath.Base(sessionTemp())))
	t.Setenv("CLAUDE_CODE_TMPDIR", temp)
	if out := mustClean(t, repo, "--apply"); !strings.HasPrefix(out, "Nothing to clean.") || !present(session) {
		t.Errorf("out = %s", out)
	}
}

// A repository cloned into a session's folder can hold a file that looks like
// Git's own and names, or links to, one that never ends. The pipe stands in for
// it: reading it waits forever, where /dev/zero would take all the memory.
func TestCleanReadsOnlyOrdinaryFilesAsGitPointers(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no pipes in folders; core/tests/leftovers/data names one of its own")
	}
	repo := cleanRepo(t)
	session := addSession(t, repo, sessionA)
	pipe := filepath.Join(t.TempDir(), "pipe")
	if out, err := exec.Command("mkfifo", pipe).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v\n%s", err, out)
	}
	writeFiles(t, session, map[string]string{
		"scratchpad/names/worktrees/a/gitdir": pipe + "\n",
		"scratchpad/links/worktrees/a/HEAD":   "",
	})
	if err := os.Symlink(pipe, filepath.Join(session, "scratchpad/links/worktrees/a/gitdir")); err != nil {
		t.Fatal(err)
	}

	done := make(chan string, 1)
	go func() { out, err := clean(t, repo); done <- fmt.Sprint(out, err) }()
	select {
	case out := <-done:
		if l := line(t, out, session); !strings.HasSuffix(l, "(changed within 3 days)") {
			t.Errorf("line = %q", l)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("qbs clean is still reading the pipe")
	}
}
