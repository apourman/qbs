package data_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/leftovers/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// lost returns a repository, and a folder in its .claude/worktrees that Git does not list.
func lost(t *testing.T) (store data.Store, folder string) {
	t.Helper()
	primary, _ := repository(t)
	folder = filepath.Join(primary, ".claude", "worktrees", "lost")
	if err := os.MkdirAll(filepath.Join(folder, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(folder, "src", "main.rs"), 20, "mine")
	return open(t, primary), folder
}

func open(t *testing.T, primary string) data.Store {
	t.Helper()
	store, err := data.Open(primary, t.TempDir(), notesIn{t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// programIn puts a program at path that runs until end is called. It works elsewhere.
func programIn(t *testing.T, path string) (end func()) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, program, 0o755); err != nil {
		t.Fatal(err)
	}
	return machine.Wait(t, path, t.TempDir())
}

func TestInspectSeesWhateverAProgramHasOpen(t *testing.T) {
	for name, use := range map[string]func(t *testing.T, folder string){
		"nothing": func(*testing.T, string) {},
		// As the programs do that watch a folder for changes, this lets all others in.
		"a folder": func(t *testing.T, folder string) { hold(t, filepath.Join(folder, "src")) },
		"a file":   func(t *testing.T, folder string) { hold(t, filepath.Join(folder, "src", "main.rs")) },
		"a program file": func(t *testing.T, folder string) {
			programIn(t, filepath.Join(folder, "tool.exe"))
		},
		"a read-only program file": func(t *testing.T, folder string) {
			programIn(t, filepath.Join(folder, "tool.exe"))
			readOnly(t, filepath.Join(folder, "tool.exe"))
		},
		"nothing, with a read-only program file": func(t *testing.T, folder string) {
			programIn(t, filepath.Join(folder, "tool.exe"))()
			readOnly(t, filepath.Join(folder, "tool.exe"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, folder := lost(t)
			use(t, folder)
			machine.Age(t, folder)
			if got := store.Inspect(folder); got.InUse == strings.HasPrefix(name, "nothing") || got.Unread != "" {
				t.Errorf("in use = %v, unread = %q", got.InUse, got.Unread)
			}
		})
	}
}

func readOnly(t *testing.T, path string) {
	t.Helper()
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
}

// hold keeps the file or folder at path open for the rest of the test.
func hold(t *testing.T, path string) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
}

func TestInspectKeepsAFolderItMayNotLookInto(t *testing.T) {
	store, folder := lost(t)
	machine.Age(t, folder)
	secret := filepath.Join(folder, "src", "main.rs")
	deny := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("icacls", append([]string{secret}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("icacls: %v\n%s", err, out)
		}
	}
	// To delete it, Windows asks the folder around it as well.
	src := filepath.Dir(secret)
	if out, err := exec.Command("icacls", src, "/deny", "*S-1-1-0:(DC)").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("icacls", src, "/remove:d", "*S-1-1-0").Run() })
	deny("/deny", "*S-1-1-0:(DE)")
	t.Cleanup(func() { _ = exec.Command("icacls", secret, "/remove:d", "*S-1-1-0").Run() })
	if got := store.Inspect(folder).KeepAll(time.Now()); !strings.HasPrefix(got, "could not be checked: cannot tell whether a program works in it: ") {
		t.Errorf("it stays because it %q", got)
	}
}

// Something opened it after qbs looked.
func TestARemovalThatCannotStartLeavesAll(t *testing.T) {
	primary, tree := repository(t)
	store := open(t, primary)
	held := filepath.Join(tree, ".gitignore")
	file, err := os.Open(held)
	if err != nil {
		t.Fatal(err)
	}
	for name, remove := range map[string]func(string) error{"directory": store.RemoveDirectory, "worktree": store.RemoveWorktree} {
		if err := remove(tree); err == nil || !strings.HasPrefix(err.Error(), "all of it is still there, ") {
			t.Errorf("%s: %v", name, err)
		}
	}
	file.Close()

	// A file written meanwhile is as good a reason.
	write(t, filepath.Join(tree, "idea.md"), 20, "mine")
	if err := store.RemoveWorktree(tree); err == nil || err.Error() != "uncommitted or untracked file: idea.md" {
		t.Error(err)
	}
	if folder := store.Inspect(tree); folder.Unread != "" || folder.Uncommitted != "idea.md" {
		t.Errorf("the worktree is no longer whole: %+v", folder)
	}
}

// Git keeps the repository of a submodule with the worktree, and it may hold commits that
// are nowhere else.
func TestAWorktreeThatHadSubmodulesStays(t *testing.T) {
	primary, tree := repository(t)
	run := func(args ...string) {
		t.Helper()
		machine.Git(t, tree, append([]string{"-c", "protocol.file.allow=always", "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	}
	run("submodule", "add", "-q", primary, "part")
	run("commit", "-qm", "part")
	run("submodule", "deinit", "-q", "-f", "part")
	store := open(t, primary)
	if folder := store.Inspect(tree); folder.Uncommitted != "" || folder.Nested != "" {
		t.Fatalf("nothing in it shows the submodule any more: %+v", folder)
	}
	if err := store.RemoveWorktree(tree); err == nil || !strings.HasPrefix(err.Error(), "it had submodules, ") {
		t.Error(err)
	}
	if folder := store.Inspect(tree); folder.Unread != "" {
		t.Error(folder.Unread)
	}
	if _, err := os.Stat(filepath.Join(primary, ".git", "worktrees", "tree", "modules", "part", "HEAD")); err != nil {
		t.Error(err)
	}
}

// Windows moves a program that runs, but does not delete it.
func TestARemovalThatStopsHalfwaySaysWhatIsLeft(t *testing.T) {
	store, folder := lost(t)
	end := programIn(t, filepath.Join(folder, "tool.exe"))
	rest := folder + ".qbs-removing"
	if err := store.RemoveDirectory(folder); err == nil || !strings.HasPrefix(err.Error(), "only a part is gone, and the rest is now in "+rest+": ") {
		t.Fatal(err)
	}
	if _, err := os.Lstat(folder); !os.IsNotExist(err) {
		t.Error("something still looks like the whole folder:", err)
	}
	end()

	// Later, qbs clean finds the rest, and it may go.
	machine.Age(t, rest)
	found, err := store.Folders()
	if err != nil || len(found) != 2 || found[1] != rest {
		t.Fatalf("folders = %q, %v", found, err)
	}
	if why := store.Inspect(rest).Keep(time.Now()); why != "" {
		t.Errorf("the rest stays: %s", why)
	}
	if err := store.RemoveDirectory(rest); err != nil {
		t.Error(err)
	}
	if left, err := os.ReadDir(filepath.Dir(folder)); err != nil || len(left) > 0 {
		t.Errorf("left: %v, %v", left, err)
	}
}

// Windows signs in to the computer that a path names, so qbs does not look there.
func TestInspectDoesNotFollowAPathToAnotherComputer(t *testing.T) {
	primary, _ := repository(t)
	temp, id := t.TempDir(), "a680d7bb-5fbb-41da-9a6e-65a595aa2c2e"
	project := strings.NewReplacer(`\`, "-", ":", "-", ".", "-", "_", "-").Replace(primary)
	session := filepath.Join(machine.Resolved(t, temp), "claude", project, id)
	names := filepath.Join(session, "clone", "worktrees", "a", "gitdir")
	if err := os.MkdirAll(filepath.Dir(names), 0o755); err != nil {
		t.Fatal(err)
	}
	// Which computer a link leads to shows only by going there.
	link := filepath.Join(session, "clone", "way-out")
	machine.Link(t, primary, link)
	for _, path := range []string{filepath.Join(link, "tree", ".git"), "../../way-out/tree/.git", `\\127.0.0.1\nothing\tree\.git`, "//127.0.0.1/nothing/tree/.git", `\\.\pipe\tree\.git`} {
		if err := os.WriteFile(names, []byte(path+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		machine.Age(t, session)
		store, err := data.Open(primary, filepath.Join(temp, "claude"), notesIn{t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if got := store.Inspect(session).Keep(time.Now()); !strings.HasPrefix(got, `holds the repository of a worktree elsewhere: `) {
			t.Errorf("%s: it stays because it %q", path, got)
		}
	}
}
