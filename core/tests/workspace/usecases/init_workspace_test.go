package usecases_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	workspace "github.com/apourman/qbs/core/workspace/domain"
	app "github.com/apourman/qbs/core/workspace/usecases"
)

func TestInitWorkspaceExcludesAndProvisionsKeepingWhatIsThere(t *testing.T) {
	files := newDisk(map[string]string{
		"/repo/.git/info/exclude":       "mine\n.backlog",
		"/linked/docs/agents/domain.md": "edited\n",
	})
	initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

	root, warnings, err := initWorkspace.Execute("/linked")

	if err != nil || root != "/linked" {
		t.Fatalf("got %q, %v", root, err)
	}
	if want := []string{filepath.FromSlash("preserving existing local file /linked/docs/agents/domain.md")}; !slices.Equal(warnings, want) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
	exclude := files.text("/repo/.git/info/exclude")
	if exclude != "mine\n.backlog\ncontext.md\n.agents/skills/\n.claude/agents/\n.claude/skills/\n.codex/agents/\n"+
		".opencode/agents/\n.opencode/skills/\n.artifacts\n.research\n.specs\ndocs/agents/\n" {
		t.Errorf("excludes = %q", exclude)
	}
	for path, want := range map[string]string{
		"/linked/docs/agents/domain.md":        "edited\n",
		"/linked/docs/agents/issue-tracker.md": "template docs/agents/issue-tracker-local.md\n",
		"/linked/docs/agents/triage.md":        "(none)",
	} {
		if got := files.text(path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	for _, dir := range []string{"/linked/.artifacts", "/linked/.backlog/items", "/linked/.research", "/linked/.specs"} {
		if info, err := files.Stat(dir); err != nil || !info.IsDir() {
			t.Errorf("%s: %v", dir, err)
		}
	}
}

func TestInitWorkspaceDoesNotMakeAMissingNotesFolder(t *testing.T) {
	files := newDisk(nil)
	initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{files, "/notes/repo"})

	if _, _, err := initWorkspace.Execute("/linked"); err == nil {
		t.Error("no error")
	}
	if _, err := files.Stat("/notes"); err == nil {
		t.Error("made the notes folder")
	}
}

func TestInitWorkspaceKeepsNotesInTheNotesFolderOutOfTheCode(t *testing.T) {
	files := newDisk(map[string]string{"/notes/other/project.md": ""})
	initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{files, "/notes/repo"})

	if _, _, err := initWorkspace.Execute("/linked"); err != nil {
		t.Fatal(err)
	}

	for dir, want := range map[string]bool{
		"/notes/repo/artifacts": true, "/notes/repo/backlog/items": true, "/notes/repo/research": true, "/notes/repo/specs": true,
		"/linked/.artifacts": false, "/linked/.backlog": false, "/linked/.research": false, "/linked/.specs": false, "/repo/.backlog": false,
	} {
		if _, err := files.Stat(dir); (err == nil) != want {
			t.Errorf("%s is there: %v, want %v", dir, err == nil, want)
		}
	}
}

func TestInitWorkspaceDescribesTriageWhereItsSkillIsInstalled(t *testing.T) {
	files := newDisk(map[string]string{"/home/claude/triage/SKILL.md": "skill"})
	initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

	if _, _, err := initWorkspace.Execute("/linked"); err != nil {
		t.Fatal(err)
	}
	if got := files.text("/linked/docs/agents/triage.md"); got != "template docs/agents/triage.md\n" {
		t.Errorf("triage.md = %q", got)
	}
}

func TestInitWorkspaceRemovesOnlyExactCopiesOfOldInstructions(t *testing.T) {
	edited := "<!-- qbs-managed-instruction: x -->\nmine\n"
	files := newDisk(map[string]string{
		"/repo/.git/info/exclude": "AGENTS.md\nCLAUDE.md\n",
		"/linked/AGENTS.md":       "template legacy/qbs-agents-v2.md\n",
		"/linked/CLAUDE.md":       edited,
	})
	initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

	_, warnings, err := initWorkspace.Execute("/linked")

	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.HasPrefix(filepath.ToSlash(warnings[0]), "preserving edited QBS file /linked/CLAUDE.md;") {
		t.Errorf("warnings = %q", warnings)
	}
	if got := files.text("/linked/AGENTS.md"); got != "(none)" {
		t.Errorf("AGENTS.md stays: %q", got)
	}
	if got := files.text("/linked/CLAUDE.md"); got != edited {
		t.Errorf("CLAUDE.md = %q", got)
	}
	if exclude := files.text("/repo/.git/info/exclude"); strings.Contains(exclude, "AGENTS.md") || !strings.Contains(exclude, "CLAUDE.md\n") {
		t.Errorf("excludes = %q", exclude)
	}
}

func TestInitWorkspaceChangesNothingWhenGitTracksALocalPath(t *testing.T) {
	files := newDisk(nil)
	initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked, tracked: []string{".backlog"}}, templates{}, skillDirs{}, files, notes{disk: files})

	_, _, err := initWorkspace.Execute("/linked")

	if err == nil || !strings.Contains(filepath.ToSlash(err.Error()), "Git already tracks: .backlog") {
		t.Errorf("err = %v", err)
	}
	if len(files.files) != 0 {
		t.Errorf("wrote %v", files.files)
	}
}

func TestInitWorkspaceFollowsADocsLinkOnlyWithinTheRepository(t *testing.T) {
	for target, inside := range map[string]bool{
		"/linked/documentation": true,
		"/linked-docs":          false,
		"/repo/docs":            false,
	} {
		files := newDisk(nil)
		for _, dir := range []string{"/linked", target} {
			if err := files.MkdirAll(dir); err != nil {
				t.Fatal(err)
			}
		}
		files.links["/linked/docs"] = target
		initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

		_, _, err := initWorkspace.Execute("/linked")

		if inside && err != nil {
			t.Errorf("docs -> %s: %v", target, err)
		}
		if exclude := files.text("/repo/.git/info/exclude"); inside && !strings.HasSuffix(exclude, "\ndocs/agents/\n"+
			"/documentation/agents/backlog.md\n/documentation/agents/domain.md\n"+
			"/documentation/agents/issue-tracker.md\n/documentation/agents/triage.md\n") {
			t.Errorf("docs -> %s: excludes = %q", target, exclude)
		}
		if !inside && (err == nil || !strings.Contains(filepath.ToSlash(err.Error()), "/linked/docs leads out of the repository, to "+target) || len(files.files) != 2) {
			t.Errorf("docs -> %s: err = %v, files = %v", target, err, files.files)
		}
	}
}

func TestInitWorkspaceRefusesADocsLinkThatOpensAnotherFolder(t *testing.T) {
	// The folder Resolve names may be a junction, which init refuses by name.
	for _, junction := range []bool{false, true} {
		files := newDisk(nil)
		for _, dir := range []string{"/linked/documentation", "/elsewhere"} {
			if err := files.MkdirAll(dir); err != nil {
				t.Fatal(err)
			}
		}
		files.links["/linked/docs"] = "/linked/documentation"
		files.opens["/linked/docs"] = "/elsewhere"
		if junction {
			files.junctions["/linked/documentation"] = "/elsewhere"
		}
		initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

		_, _, err := initWorkspace.Execute("/linked")

		if err == nil || !strings.Contains(filepath.ToSlash(err.Error()), "/linked/docs leads out of the repository; make docs a folder") || len(files.files) != 2 {
			t.Errorf("junction = %v: err = %v, files = %v", junction, err, files.files)
		}
	}
}

func TestInitWorkspaceRefusesADocsLinkToAFolderItCannotExclude(t *testing.T) {
	files := newDisk(nil)
	if err := files.MkdirAll("/linked/two\nlines"); err != nil {
		t.Fatal(err)
	}
	files.links["/linked/docs"] = "/linked/two\nlines"
	initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

	_, _, err := initWorkspace.Execute("/linked")

	if err == nil || !strings.Contains(filepath.ToSlash(err.Error()), "line break") || len(files.files) != 1 {
		t.Errorf("err = %v, files = %v", err, files.files)
	}
}

func TestInitWorkspaceTakesAJunctionAsAContextFolderThatLeadsToOne(t *testing.T) {
	for _, dir := range []string{".artifacts", ".backlog", ".backlog/items", ".research", ".specs"} {
		for target, isFolder := range map[string]bool{"/vault": true, "/vault/note": false} {
			files := newDisk(map[string]string{"/vault/note": "note"})
			files.junctions["/linked/"+dir] = target
			initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

			_, _, err := initWorkspace.Execute("/linked")

			if isFolder && err != nil {
				t.Errorf("%s -> %s: %v", dir, target, err)
			}
			if !isFolder && (err == nil || !strings.Contains(filepath.ToSlash(err.Error()), "/linked/"+dir+" links to a file") || len(files.files) != 1) {
				t.Errorf("%s -> %s: err = %v, files = %v", dir, target, err, files.files)
			}
		}
	}
}

func TestInitWorkspaceRefusesAJunctionWhereItWritesOrChecks(t *testing.T) {
	for _, test := range []struct {
		// junction leads to target. docs is a symbolic link to link, if set.
		junction, target, link string
	}{
		{junction: "/linked/docs", target: "/linked/inside"},
		{junction: "/linked/docs", target: "/outside"},
		{junction: "/linked/shared", target: "/outside", link: "/linked/shared"},
		{junction: "/linked/docs/agents", target: "/linked/inside"},
		{junction: "/linked/docs/agents/domain.md", target: "/linked/inside"},
		{junction: "/linked/.claude/agents", target: "/linked/inside"},
		{junction: "/linked/.codex/agents", target: "/linked/inside"},
		{junction: "/linked/.opencode/agents", target: "/linked/inside"},
	} {
		files := newDisk(nil)
		for _, dir := range []string{"/linked", test.target} {
			if err := files.MkdirAll(dir); err != nil {
				t.Fatal(err)
			}
		}
		files.junctions[test.junction] = test.target
		if test.link != "" {
			files.links["/linked/docs"] = test.link
		}
		initWorkspace := app.NewInitWorkspaceUseCase(git{repo: linked}, templates{}, skillDirs{}, files, notes{disk: files})

		_, _, err := initWorkspace.Execute("/linked")

		if err == nil || !strings.Contains(filepath.ToSlash(err.Error()), test.junction+" is not a") || len(files.files) != 2 {
			t.Errorf("%+v: err = %v, files = %v", test, err, files.files)
		}
	}
}

// withSubmodule is git with one more repository, sub, at folder.
type withSubmodule struct {
	git
	folder  string
	sub     workspace.Repository
	tracked []string
}

func (g withSubmodule) Detect(dir string) (workspace.Repository, error) {
	if filepath.ToSlash(dir) == g.folder {
		return g.sub, nil
	}
	return g.git.Detect(dir)
}

func (g withSubmodule) Tracked(root string, paths ...string) ([]string, error) {
	if filepath.ToSlash(root) == g.folder {
		return git{tracked: g.tracked}.Tracked(root, paths...)
	}
	return g.git.Tracked(root, paths...)
}

func TestInitWorkspaceExcludesTheGuidesInASubmoduleOnlyWithinTheRepository(t *testing.T) {
	for gitDir, inside := range map[string]bool{
		"/repo/.git/worktrees/linked/modules/docs": true,
		"/linked/docs/.git":                        true,
		"/repo/modules/docs":                       false,
		"/elsewhere":                               false,
	} {
		for _, tracked := range [][]string{nil, {"agents/domain.md"}} {
			files := newDisk(map[string]string{"/linked/docs/.git": "gitdir\n"})
			for _, dir := range []string{"/linked", "/repo/.git", gitDir} {
				if err := files.MkdirAll(dir); err != nil {
					t.Fatal(err)
				}
			}
			sub := workspace.Repository{Root: "/linked/docs", CommonDir: gitDir}
			initWorkspace := app.NewInitWorkspaceUseCase(withSubmodule{git{repo: linked}, sub.Root, sub, tracked}, templates{}, skillDirs{}, files, notes{disk: files})

			_, _, err := initWorkspace.Execute("/linked")

			stops := inside && tracked != nil
			if stops != (err != nil) || stops && !strings.Contains(filepath.ToSlash(err.Error()), "Git already tracks: docs/agents/domain.md") {
				t.Errorf("%s, tracking %v: err = %v", gitDir, tracked, err)
			}
			want := "(none)"
			if inside && !stops {
				want = "/agents/backlog.md\n/agents/domain.md\n/agents/issue-tracker.md\n/agents/triage.md\n"
			}
			if got := files.text(gitDir + "/info/exclude"); got != want {
				t.Errorf("%s, tracking %v: its excludes = %q", gitDir, tracked, got)
			}
		}
	}
}
