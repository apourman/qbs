package data_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// filesIn returns the notes in dir, which has research and no specs yet, and private.md
// beside them.
func filesIn(t *testing.T) (files data.Files, dir string) {
	t.Helper()
	dir = t.TempDir()
	put(t, filepath.Join(dir, "private.md"), "private")
	put(t, filepath.Join(dir, "research", "a.md"), "one")
	folder := func(name string, there bool) shared.NoteFolder {
		return shared.NoteFolder{Path: filepath.Join(dir, name), There: there}
	}
	return data.Files{Writing: &sync.Mutex{}, Folders: map[string]shared.NoteFolder{"research": folder("research", true), "specs": folder("specs", false)}}, dir
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

// has compares what the folder at dir holds, with nothing left over beside it.
func has(t *testing.T, dir string, want ...string) {
	t.Helper()
	var got []string
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			text, _ := os.ReadFile(path)
			rel, _ := filepath.Rel(dir, path)
			got = append(got, filepath.ToSlash(rel)+"="+string(text))
		}
		return err
	})
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestFilesWriteOnlyWhatIsAsExpected(t *testing.T) {
	files, dir := filesIn(t)
	one := notes.Version([]byte("one"))
	if err := files.Write("research/a.md", []byte("two"), one); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{one, ""} {
		if err := files.Write("research/a.md", []byte("three"), version); !errors.Is(err, notes.ErrChanged) {
			t.Errorf("version %q: %v", version, err)
		}
	}
	if err := files.Write("research/gone.md", []byte("x"), one); !errors.Is(err, notes.ErrChanged) {
		t.Errorf("a note that is gone: %v", err)
	}
	if err := files.Write("specs/auth/spec.md", []byte("new"), ""); err != nil {
		t.Errorf("a note in a folder that is not there yet: %v", err)
	}
	if err := files.Delete("research/a.md", one); !errors.Is(err, notes.ErrChanged) {
		t.Errorf("Delete = %v", err)
	}
	has(t, dir, "private.md=private", "research/a.md=two", "specs/auth/spec.md=new")
}

func TestFilesMoveNothingOverAnother(t *testing.T) {
	files, dir := filesIn(t)
	put(t, filepath.Join(dir, "research", "b.md"), "other")
	if err := files.Move("research/a.md", "research/b.md"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("onto another: %v", err)
	}
	if err := files.Move("research/none.md", "research/c.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("from nowhere: %v", err)
	}
	for _, step := range [][2]string{{"research/a.md", "research/new/A.md"}, {"research/new/A.md", "research/new/a.md"}} {
		if err := files.Move(step[0], step[1]); err != nil {
			t.Errorf("%v: %v", step, err)
		}
	}
	has(t, dir, "private.md=private", "research/b.md=other", "research/new/a.md=one")
}

func TestFilesStayInTheNoteFolders(t *testing.T) {
	files, dir := filesIn(t)
	private := notes.Version([]byte("private"))
	paths := []string{"research/../private.md", "research//private.md", "/private.md", "other/private.md", "research/", "research"}
	if runtime.GOOS == "windows" {
		paths = append(paths, `research/..\private.md`, "research/"+filepath.ToSlash(filepath.Join(dir, "private.md")), "research/a.md:hidden.md", "research/NUL")
	}
	if os.Symlink(filepath.Join(dir, "private.md"), filepath.Join(dir, "research", "link.md")) == nil {
		if err := errors.Join(os.Symlink("..", filepath.Join(dir, "research", "up")), os.Symlink(".", filepath.Join(dir, "specs"))); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, "research/link.md", "research/up/private.md", "specs/private.md")
	}
	for _, path := range paths {
		if text, err := files.Read(path); err == nil {
			t.Errorf("Read(%s) = %q", path, text)
		}
		for _, version := range []string{private, ""} {
			if err := files.Write(path, []byte("spoiled"), version); err == nil {
				t.Errorf("Write(%s) worked", path)
			}
		}
		if err := files.Delete(path, private); err == nil {
			t.Errorf("Delete(%s) worked", path)
		}
		if err := files.Move("research/a.md", path); err == nil {
			t.Errorf("Move to %s worked", path)
		}
	}
	for _, at := range []string{"private.md", "research/a.md"} {
		if text, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(at))); string(text) != map[string]string{"private.md": "private", "research/a.md": "one"}[at] {
			t.Errorf("%s holds %q", at, text)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) > 3 {
		t.Errorf("something was made outside the note folders: %v", entries)
	}
}

func TestFilesLeaveAFileThatMayNotBeWritten(t *testing.T) {
	files, dir := filesIn(t)
	path := filepath.Join(dir, "research", "a.md")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	if file, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		file.Close()
		t.Skip("this user may write to everything")
	}
	if err := files.Write("research/a.md", []byte("two"), notes.Version([]byte("one"))); err == nil {
		t.Error("it was replaced")
	}
	has(t, dir, "private.md=private", "research/a.md=one")
}
