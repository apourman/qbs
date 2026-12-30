package qbs_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// clears is a name that would clear the screen, and cleared how qbs prints it.
const clears, cleared = "a\x1b[2Jb", "a?[2Jb"

func TestErrorsNameALinkWithoutItsControlCharacters(t *testing.T) {
	t.Setenv("QBS_HOME", t.TempDir())
	t.Setenv("QBS_SKILL_TARGETS", t.TempDir())
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\nname: s\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("SKILL.md", filepath.Join(source, clears)); err != nil {
		t.Skip("this system makes no such links, as Windows has no control characters in names:", err)
	}
	var out, errs bytes.Buffer
	// run turns the line qbs ends with into the error.
	err := run([]string{"skills", "import", source}, &out, &errs)
	if err == nil || !strings.HasSuffix(err.Error(), cleared) || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("import of a link fails with %q", err)
	}
}

func TestOutputNamesAFolderWithoutItsControlCharacters(t *testing.T) {
	repo := filepath.Join(t.TempDir(), clears+"\nc")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Skip("this system has no such folder names, as Windows has no control characters in them:", err)
	}
	machine.Git(t, repo, "init", "-q")
	t.Chdir(repo)
	var out, errs bytes.Buffer
	if err := run([]string{"init"}, &out, &errs); err != nil {
		t.Fatal(err, errs.String())
	}
	out.Reset()
	if err := run([]string{"backlog", "new", "one"}, &out, &errs); err != nil {
		t.Fatal(err, errs.String())
	}
	// The folder's line break stays on the path's line.
	if said := out.String(); !strings.Contains(said, cleared+"?c") || strings.Contains(said, "\x1b") {
		t.Errorf("backlog new prints %q", said)
	}
}
