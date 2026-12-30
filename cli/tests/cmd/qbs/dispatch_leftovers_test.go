package qbs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// TestDispatchLeftoversScript runs backlog-dispatch's leftovers.sh, which reads
// what qbs clean prints, over a stand-in qbs that prints the real thing.
func TestDispatchLeftoversScript(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	addWorktree(t, repo, "idle")
	writeFiles(t, repo, map[string]string{".claude/worktrees/lost/notes.txt": "mine\n"})
	machine.Age(t, filepath.Join(repo, ".claude"))
	recent := addWorktree(t, repo, "recent")
	// Git does not list it either, and it is kept for another reason.
	writeFiles(t, repo, map[string]string{".claude/worktrees/new/notes.txt": "mine\n"})
	preview := mustClean(t, repo)

	script, err := filepath.Abs("../../../../.agents/skills/backlog-dispatch/leftovers.sh")
	if err != nil {
		t.Fatal(err)
	}
	// The stand-in is a shell function, which the script sourced after it finds
	// before anything on PATH, so an installed qbs never runs. A stand-in
	// program could be "text file busy" while other tests fork, and sh would
	// then move on to the installed one.
	printed := filepath.Join(t.TempDir(), "preview")
	writeFiles(t, filepath.Dir(printed), map[string]string{"preview": preview})
	leftovers := func(qbs string) (string, error) {
		cmd := exec.Command("sh", "-c", "qbs() {\n"+qbs+"\n}\n. \"$1\"", "sh", script)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "PREVIEW="+printed)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// The build output it also keeps, and all it would remove, are left out.
	lines := strings.Split(strings.TrimSpace(preview), "\n")
	want := strings.Join([]string{
		line(t, preview, filepath.Join(repo, ".claude/worktrees/lost")),
		line(t, preview, filepath.Join(repo, ".claude/worktrees/new")),
		line(t, preview, recent),
		lines[len(lines)-1],
	}, "\n") + "\n"
	if out, err := leftovers(`[ "$*" = clean ] && cat "$PREVIEW"`); err != nil || out != want {
		t.Errorf("leftovers.sh: %v\n%s\nwant:\n%s", err, out, want)
	}

	old := `qbs: unknown command "clean"`
	if out, err := leftovers("printf '%s\\n\\nUsage:\\n' '" + old + "' >&2; exit 1"); err == nil || out != old+"\n" {
		t.Errorf("leftovers.sh with a qbs from before clean: %v\n%s", err, out)
	}
}
