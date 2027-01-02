package qbs_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// Git still has a folder by its first name after someone wrote it in capitals.
func TestCleanKnowsATrackedFolderInOtherCase(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	path := addWorktree(t, repo, "old")
	if err := os.Rename(filepath.Join(path, "tools"), filepath.Join(path, "Tools")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, path, map[string]string{"Tools/bin/run.sh": "changed\n"})
	machine.Age(t, path)
	out := mustClean(t, repo, "--apply")
	if l := line(t, out, path); !strings.HasSuffix(l, "(uncommitted or untracked file: tools/bin/run.sh)") {
		t.Errorf("line = %q", l)
	}
	if !present(filepath.Join(path, "Tools", "bin", "run.sh")) {
		t.Errorf("a changed file is gone:\n%s", out)
	}
}

// Claude Code uses the temp folder of Windows, which names it the short way when the name
// of the user is long.
func TestCleanFindsSessionsInTheUsualTempFolder(t *testing.T) {
	repo := cleanRepo(t)
	temp := filepath.Join(t.TempDir(), "a long name for a folder")
	if err := os.Mkdir(temp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CODE_TMPDIR", temp)
	session := addSession(t, repo, sessionA)
	machine.Age(t, session)
	t.Setenv("CLAUDE_CODE_TMPDIR", "")
	t.Setenv("TEMP", short(t, temp))
	t.Setenv("TMP", short(t, temp))
	mustClean(t, repo, "--apply")
	if present(session) {
		t.Error("the idle session folder is still there")
	}
}

// short returns path by its short name, which is path itself on a disk without such names.
func short(t *testing.T, path string) string {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(machine.Resolved(t, path))
	if err != nil {
		t.Fatal(err)
	}
	made := make([]uint16, syscall.MAX_LONG_PATH)
	n, err := syscall.GetShortPathName(name, &made[0], uint32(len(made)))
	if err != nil {
		t.Fatal(err)
	}
	return syscall.UTF16ToString(made[:n])
}
