package data_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/apourman/qbs/core/leftovers/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// write puts a file of size zero bytes at path, ending in tail.
func write(t *testing.T, path string, size int64, tail string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteAt([]byte(tail), size-int64(len(tail))); err != nil {
		t.Fatal(err)
	}
}

// repository returns a primary checkout that ignores *.dat, and a worktree of it.
func repository(t *testing.T) (primary, tree string) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("qbs clean cannot tell where programs work here")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	primary, tree = filepath.Join(root, "primary"), filepath.Join(root, "tree")
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", primary)
	if err := os.WriteFile(filepath.Join(primary, ".gitignore"), []byte("*.dat\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("-C", primary, "add", ".gitignore")
	run("-C", primary, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "start")
	run("-C", primary, "worktree", "add", "-q", tree)
	return primary, tree
}

// notesIn is a project whose notes are in the folder called home of the notes folder.
type notesIn struct{ home string }

func (n notesIn) Execute(string) (shared.Notes, error) {
	return shared.Notes{Dir: n.home, Apart: true, Folders: map[string]shared.NoteFolder{"backlog": {Path: filepath.Join(n.home, "backlog"), There: true}}}, nil
}

func unique(t *testing.T, primary, tree string) string {
	t.Helper()
	store, err := data.Open(primary, t.TempDir(), notesIn{filepath.Join(filepath.Dir(primary), "notes")})
	if err != nil {
		t.Fatal(err)
	}
	folder := store.Inspect(tree)
	if folder.Unread != "" {
		t.Fatal(folder.Unread)
	}
	return folder.Unique
}

func TestInspectComparesLargeCopiesWithoutHoldingThem(t *testing.T) {
	primary, tree := repository(t)
	const size = 64<<20 + 1
	write(t, filepath.Join(primary, "big.dat"), size, "same")
	write(t, filepath.Join(tree, "big.dat"), size, "same")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got := unique(t, primary, tree)
	runtime.ReadMemStats(&after)
	if got != "" {
		t.Errorf("same copy reported unique: %q", got)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 16<<20 {
		t.Errorf("allocated %d MiB to compare two %d MiB files", allocated>>20, size>>20)
	}

	write(t, filepath.Join(tree, "big.dat"), size, "salt")
	if got := unique(t, primary, tree); got != "big.dat" {
		t.Errorf("copy differing in its last bytes: unique = %q", got)
	}
}

func TestInspectStopsReadingAFileThatDoesNotEnd(t *testing.T) {
	primary, tree := repository(t)
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has files that do not end")
	}
	// It says it is an empty file, and goes on for far more than memory holds.
	if err := os.Symlink("/proc/self/pagemap", filepath.Join(primary, "endless.dat")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "endless.dat"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := unique(t, primary, tree); got != "endless.dat" {
		t.Errorf("unique = %q, want endless.dat", got)
	}
}

func TestInspectLooksForACopyOfANoteWhereTheNotesAre(t *testing.T) {
	primary, tree := repository(t)
	notes := filepath.Join(filepath.Dir(primary), "notes", "backlog")
	for _, dir := range []string{notes, filepath.Join(tree, ".backlog")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(tree, ".backlog", "plan.dat"), 20, "mine")
	if got := unique(t, primary, tree); got != ".backlog/plan.dat" {
		t.Errorf("a note only the worktree has: unique = %q", got)
	}
	write(t, filepath.Join(notes, "plan.dat"), 20, "mine")
	if got := unique(t, primary, tree); got != "" {
		t.Errorf("a note the notes folder has too: unique = %q", got)
	}
}
