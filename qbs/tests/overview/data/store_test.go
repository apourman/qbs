package data_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/qbs/overview/data"
)

// A project from someone else can hold a link, which Git keeps like any file.
func TestAFolderAroundTheProjectHoldsNoneOfItsNotes(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repos := filepath.Join(home, "repos")
	for _, dir := range []string{"repos/one/.git", "vault/one/specs"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for to, isOne := range map[string]bool{
		"../../vault/one/specs":                      true,
		filepath.Join(home, "vault", "one", "specs"): true,
		".": false, "..": false, "../..": false, "/": false,
		// WSL shows its whole disk a second time, there.
		"/mnt": false, "/mnt/wslg": false, "/mnt/wslg/distro": false, "/mnt/wslg/distro" + repos: false,
	} {
		link := filepath.Join(repos, "one", ".specs")
		_ = os.Remove(link)
		if err := os.Symlink(to, link); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
		projects, err := data.Store{Folder: repos}.Projects()
		if err != nil {
			t.Fatal(err)
		}
		if got := len(projects) == 1; got != isOne {
			t.Errorf("a link to %s counts as the project's notes: %v, want %v", to, got, isOne)
		}
	}
}
