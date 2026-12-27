package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestDispatchLeftoversScript runs backlog-dispatch's leftovers.sh, which reads
// what qbs clean prints, over a stand-in qbs that prints the real thing.
func TestDispatchLeftoversScript(t *testing.T) {
	t.Parallel()
	repo := cleanRepo(t)
	addWorktree(t, repo, "idle")
	writeFiles(t, repo, map[string]string{".claude/worktrees/lost/notes.txt": "mine\n"})
	age(t, filepath.Join(repo, ".claude"))
	recent := addWorktree(t, repo, "recent")
	// Git does not list it either, and it is kept for another reason.
	writeFiles(t, repo, map[string]string{".claude/worktrees/new/notes.txt": "mine\n"})
	preview := mustClean(t, repo)

	script, err := filepath.Abs("../../../.agents/skills/backlog-dispatch/leftovers.sh")
	if err != nil {
		t.Fatal(err)
	}
	leftovers := func(qbs string) (string, error) {
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "qbs"), []byte("#!/bin/sh\n"+qbs), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, bin, map[string]string{"preview": preview})
		cmd := exec.Command("sh", script)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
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
	if out, err := leftovers(`[ "$*" = clean ] && cat "${0%/*}/preview"`); err != nil || out != want {
		t.Errorf("leftovers.sh: %v\n%s\nwant:\n%s", err, out, want)
	}

	old := `qbs: unknown command "clean"`
	if out, err := leftovers("printf '%s\\n\\nUsage:\\n' '" + old + "' >&2; exit 1"); err == nil || out != old+"\n" {
		t.Errorf("leftovers.sh with a qbs from before clean: %v\n%s", err, out)
	}
}
