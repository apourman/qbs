package data_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// Whoever can write to the repository that notes are saved in can put anything in a branch of it.
// Only notes come back, each to its own folder and with the date that it was saved with.
func TestOnlyNotesComeBackAndNoneOverAnother(t *testing.T) {
	k := keeps(t)
	k.write("research/here.md", "mine\n")
	there := filepath.Join(t.TempDir(), "there.git")
	machine.Git(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", there)
	input := "commit refs/heads/main\ncommitter qbs <qbs@localhost> 1700000000 +0000\ndata 0\n"
	for path, text := range map[string]string{
		"research/deep/note.md": "a note", "research/here.md": "theirs", "research/.gitattributes": "x", "research/.gitmodules": "x",
		"hooks/run.sh": "rm", "project.md": "a card", "loose/idea.md": "an idea", "memory/a.md": "remembered",
	} {
		input += fmt.Sprintf("M 100644 inline %s\ndata %d\n%s\n", path, len(text), text)
	}
	run := exec.Command("git", "--git-dir", there, "fast-import", "--quiet")
	run.Stdin = strings.NewReader(input)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	done, err := k.open().PutBack("shop", func(dir string) (string, error) {
		k.git(dir, "fetch", "-q", there, "+main:refs/qbs/back")
		return k.git(dir, "rev-parse", "refs/qbs/back"), nil
	})
	if err != nil || done.Files != 2 || !slices.Equal(done.Kept, []string{"research/here.md"}) || !done.Versions {
		t.Errorf("it is %+v, %v", done, err)
	}
	var files []string
	_ = filepath.WalkDir(k.dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && !strings.Contains(entry.Name(), "qbs-versions") {
			text, _ := os.ReadFile(path)
			at, _ := filepath.Rel(k.dir, path)
			files = append(files, filepath.ToSlash(at)+" "+strings.TrimSpace(string(text)))
		}
		return err
	})
	if want := []string{".memory/a.md remembered", ".research/deep/note.md a note", ".research/here.md mine"}; !slices.Equal(files, want) {
		t.Errorf("here are %q", files)
	}
	if info, err := os.Stat(filepath.Join(k.dir, ".research", "deep", "note.md")); err != nil || info.ModTime().Unix() != 1700000000 {
		t.Errorf("the date of a note: %v, %v", info, err)
	}

	// Versions that this computer has already are not given up for those that come back.
	of := k.open()
	if _, err := k.history(of).KeepAll(); err != nil {
		t.Fatal(err)
	}
	again, err := of.PutBack("shop", func(dir string) (string, error) {
		k.git(dir, "fetch", "-q", there, "+main:refs/qbs/back")
		return k.git(dir, "rev-parse", "refs/qbs/back"), nil
	})
	if err != nil || again.Files != 0 || !again.Versions {
		t.Errorf("a second time it is %+v, %v", again, err)
	}
	alone := k.git(there, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit-tree", "-m", "of another computer", "main^{tree}")
	third, err := of.PutBack("shop", func(dir string) (string, error) {
		k.git(dir, "fetch", "-q", there, "+main:refs/qbs/back", alone)
		return alone, nil
	})
	if err != nil || third.Versions {
		t.Errorf("those of another computer: %+v, %v", third, err)
	}
	if past, err := k.history(of).Of("research/here.md"); err != nil || len(past) != 2 {
		t.Errorf("the versions of a note that was here: %v, %v", past, err)
	}
}
