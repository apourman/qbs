package qbs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestDispatchScriptAsksWhereNotesAre runs backlog-dispatch's dispatch.py with the real
// qbs, over a project with its notes beside its code and one with them in the notes folder.
func TestDispatchScriptAsksWhereNotesAre(t *testing.T) {
	home := twoProjects(t)
	script, err := filepath.Abs("../../../../.agents/skills/backlog-dispatch/scripts/dispatch.py")
	if err != nil {
		t.Fatal(err)
	}
	qbs, err := program()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(qbs)+string(os.PathListSeparator)+os.Getenv("PATH"))

	repos := filepath.Join(home, "repos")
	for name, folders := range map[string][2]string{
		"beside": {filepath.Join(repos, "beside", ".backlog"), filepath.Join(repos, "beside", ".specs")},
		"apart":  {filepath.Join(home, "qbs-notes", "apart", "backlog"), filepath.Join(home, "qbs-notes", "apart", "specs")},
	} {
		tree := filepath.Join(home, "trees", name)
		dispatch := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("python3", append([]string{"-B", script}, args...)...)
			cmd.Dir = filepath.Join(repos, name)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: dispatch.py %v: %v\n%s", name, args, err, out)
			}
			return string(out)
		}
		writeFiles(t, tree, map[string]string{".closing.md": "=== status 001 done\n=== append specs/one/spec.md\nShipped.\n=== log next\n---\ntitle: Next\nstatus: open\n---\n"})
		writeFiles(t, folders[0], map[string]string{"dispatch/run.md": "| item | outcome |\n| --- | --- |\n| 001 | |\n"})
		if out := dispatch("tracked"); out != "" {
			t.Errorf("%s: the user's own list counts as tracked: %s", name, out)
		}
		dispatch("apply", filepath.Join(tree, ".closing.md"), "001")
		dispatch("row", "run", "001", "outcome", "shipped")
		for path, says := range map[string]string{
			filepath.Join(folders[0], "items", "001-a.md"):    "status: done",
			filepath.Join(folders[0], "items", "002-next.md"): "title: Next",
			filepath.Join(folders[0], "dispatch", "run.md"):   "| 001 | shipped |",
			filepath.Join(folders[1], "one", "spec.md"):       "Shipped.",
		} {
			if text, err := os.ReadFile(path); err != nil || !strings.Contains(string(text), says) {
				t.Errorf("%s: %s lacks %q: %q, %v", name, path, says, text, err)
			}
		}
	}
}
