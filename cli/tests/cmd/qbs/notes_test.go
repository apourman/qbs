package qbs_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// twoProjects is a home directory with two projects in repos: one has its notes beside its
// code, and one in the notes folder, which nothing in its code says.
func twoProjects(t *testing.T) (home string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // the same on Windows
	item := func(title string) string { return "---\ntitle: " + title + "\nstatus: open\n---\n" }
	writeFiles(t, home, map[string]string{
		"repos/beside/src/main.go":                  "package main\n",
		"repos/beside/.gitignore":                   ".*/\n",
		"repos/beside/.backlog/items/001-a.md":      item("Plan beside"),
		"repos/beside/.specs/one/spec.md":           "# Spec beside\n",
		"repos/apart/src/main.go":                   "package main\n",
		"qbs-notes/apart/project.md":                "---\nname: \"Apart\"\ncode: \"~/repos/apart\"\nsave-online: false\n---\n",
		"qbs-notes/apart/backlog/items/001-a.md":    item("Plan apart"),
		"qbs-notes/apart/specs/one/spec.md":         "# Spec apart\n",
		"qbs-notes/apart/memory/MEMORY.md":          "",
		"qbs-notes/no-project/research/one/note.md": "# Lonely\n",
	})
	for _, name := range []string{"beside", "apart"} {
		repo := filepath.Join(home, "repos", name)
		machine.Git(t, repo, "init", "-q", "-b", "main")
		machine.Git(t, repo, "add", "src")
		machine.Git(t, repo, "-c", "user.name=QBS Tests", "-c", "user.email=qbs-tests@example.invalid", "commit", "-qm", "first")
		machine.Git(t, repo, "worktree", "add", "-q", "-b", "side", filepath.Join(home, "trees", name))
	}
	return home
}

func TestNotesPrintsWhereTheyAre(t *testing.T) {
	home := twoProjects(t)
	claude := func(name string) string {
		path := filepath.Join(home, "repos", name)
		dashed := strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return '-'
		}, path)
		return filepath.Join(home, ".claude", "projects", dashed, "memory")
	}
	beside, apart := filepath.Join(home, "repos", "beside"), filepath.Join(home, "qbs-notes", "apart")
	for name, want := range map[string]map[string]string{
		"beside": {"": beside, "backlog": filepath.Join(beside, ".backlog"), "research": filepath.Join(beside, ".research"), "memory": claude("beside")},
		"apart":  {"": apart, "backlog": filepath.Join(apart, "backlog"), "research": filepath.Join(apart, "research"), "memory": filepath.Join(apart, "memory")},
	} {
		for _, dir := range []string{filepath.Join("repos", name), filepath.Join("repos", name, "src"), filepath.Join("trees", name), filepath.Join("trees", name, "src")} {
			for kind, path := range want {
				var out, errs bytes.Buffer
				args := []string{"notes"}
				if kind != "" {
					args = append(args, kind)
				}
				if err := runQbs(filepath.Join(home, dir), args, nil, &out, &errs); err != nil || out.String() != path+"\n" || errs.Len() > 0 {
					t.Errorf("qbs %v in %s: %q, %q, %v; want %s", args, dir, out.String(), errs.String(), err, path)
				}
			}
		}
	}

	empty := filepath.Join(home, "repos", "empty")
	writeFiles(t, empty, map[string]string{"src/main.go": ""})
	fails := func(dir, says string) {
		t.Helper()
		var out bytes.Buffer
		if err := runQbs(dir, []string{"notes", "specs"}, nil, &out, &bytes.Buffer{}); err == nil || err.Error() != says || out.Len() > 0 {
			t.Errorf("without notes: %q and %v, want only %q", out.String(), err, says)
		}
	}
	fails(empty, "not inside a Git repository; run this command from a Git working tree")
	machine.Git(t, empty, "init", "-q")
	fails(filepath.Join(empty, "src"), "no notes for "+empty+"; run qbs init first")
}

func TestProjectsWithNotesInEitherPlaceWorkSideBySide(t *testing.T) {
	home := twoProjects(t)
	repos := filepath.Join(home, "repos")
	apart := filepath.Join(home, "qbs-notes", "apart")

	for name, items := range map[string]string{"beside": filepath.Join(repos, "beside", ".backlog", "items"), "apart": filepath.Join(apart, "backlog", "items")} {
		var out bytes.Buffer
		if err := runQbs(filepath.Join(home, "trees", name), []string{"backlog", "new", "Made by hand"}, nil, &out, &bytes.Buffer{}); err != nil || out.String() != filepath.Join(items, "002-made-by-hand.md")+"\n" {
			t.Errorf("backlog new of %s: %q, %v", name, out.String(), err)
		}
	}

	if err := runQbs(filepath.Join(repos, "apart"), []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if made, _ := filepath.Glob(filepath.Join(repos, "apart", ".[^g]*")); len(made) > 0 {
		t.Errorf("init put %v in the code of a project whose notes are elsewhere", made)
	}
	if info, err := os.Stat(filepath.Join(apart, "artifacts")); err != nil || !info.IsDir() {
		t.Errorf("init made no folder for artifacts with the notes: %v", err)
	}

	b := openBoard(t, filepath.Join(home, "trees", "apart"))
	defer b.stop(t)
	mine := b.Browser()
	if status, page, at := b.Get(mine, b.Opened); status != http.StatusOK || !strings.HasSuffix(at, "/p/apart/") {
		t.Fatalf("the board of apart: %d at %s: %.300s", status, at, page)
	}
	for path, says := range map[string][]string{
		"/p/apart/api/items":  {"Plan apart", "Made by hand"},
		"/p/beside/api/items": {"Plan beside", "Made by hand"},
		"/api/overview":       {"Plan apart", "Plan beside", "Spec apart", "Spec beside", `"notesDir":"~/qbs-notes/apart"`, `"notesDir":"~/repos/beside"`},
		"/api/search?q=spec":  {"Spec apart", "Spec beside"},
	} {
		status, body, _ := b.Get(mine, path)
		for _, text := range says {
			if status != http.StatusOK || !strings.Contains(body, text) {
				t.Errorf("%s lacks %q: %d %.600s", path, text, status, body)
			}
		}
		if strings.Contains(body, "no-project") {
			t.Errorf("%s shows a folder of notes without a project", path)
		}
	}
}
