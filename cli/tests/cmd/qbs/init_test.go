package qbs_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/workspace/data/templates"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestInitProvisionsIgnoredAIWorkspaceIdempotently(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	var firstOut, firstErr bytes.Buffer
	if err := run([]string{"init"}, &firstOut, &firstErr); err != nil {
		t.Fatal(err)
	}

	wants := []string{
		".artifacts",
		filepath.Join(".backlog", "items"),
		".research",
		".specs",
		filepath.Join("docs", "agents", "backlog.md"),
		filepath.Join("docs", "agents", "domain.md"),
		filepath.Join("docs", "agents", "issue-tracker.md"),
	}
	for _, name := range wants {
		if _, err := os.Stat(filepath.Join(repo, name)); err != nil {
			t.Errorf("init did not create %s: %v", name, err)
		}
	}
	for _, name := range wants {
		if out := machine.Git(t, repo, "check-ignore", "--", name); strings.TrimSpace(out) == "" {
			t.Errorf("%s is not ignored", name)
		}
	}
	if status := machine.Git(t, repo, "status", "--short"); status != "" {
		t.Fatalf("initialized repository has Git changes: %q", status)
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Errorf("init created per-repository %s: %v", name, err)
		}
	}
	for _, name := range []string{".agents/skills", ".claude/skills", ".opencode/skills"} {
		if _, err := os.Stat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Errorf("init created local skill directory %s: %v", name, err)
		}
	}
	if out := machine.Git(t, repo, "check-ignore", "--", "context.md"); strings.TrimSpace(out) == "" {
		t.Error("context.md is not ignored")
	}

	localSkill := filepath.Join(repo, ".agents", "skills", "local", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(localSkill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localSkill, []byte("local skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	agents := filepath.Join(repo, "AGENTS.md")
	if err := os.WriteFile(agents, []byte("local instructions\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var secondOut, secondErr bytes.Buffer
	if err := run([]string{"init"}, &secondOut, &secondErr); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(agents)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "local instructions\n" {
		t.Fatalf("existing AGENTS.md was overwritten: %q", data)
	}
	if data, err := os.ReadFile(localSkill); err != nil || string(data) != "local skill\n" {
		t.Fatalf("existing local skill was changed: %q, %v", data, err)
	}
	existingAgent := filepath.Join(repo, ".codex", "agents", "existing.toml")
	if err := os.MkdirAll(filepath.Dir(existingAgent), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existingAgent, []byte("existing agent\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"init"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	generatedData, err := os.ReadFile(existingAgent)
	if err != nil {
		t.Fatal(err)
	}
	if string(generatedData) != "existing agent\n" {
		t.Fatalf("init changed existing agent: %q", generatedData)
	}
	unmanaged := filepath.Join(repo, ".opencode", "agents", "implementer.md")
	if err := os.MkdirAll(filepath.Dir(unmanaged), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unmanaged, []byte("---\ndescription: local agent\n---\n\nKeep me.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(repo, ".opencode", "agents", "local-only.md")
	if err := os.WriteFile(unrelated, []byte("local only\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var preserveErr bytes.Buffer
	if err := run([]string{"init"}, &bytes.Buffer{}, &preserveErr); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{unmanaged: "Keep me.", unrelated: "local only"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("init changed unmanaged agent %s: %q", path, data)
		}
	}
	if data, err := os.ReadFile(localSkill); err != nil || string(data) != "local skill\n" {
		t.Fatalf("existing local skill changed after repeated init: %q, %v", data, err)
	}
	if strings.Contains(preserveErr.String(), "local agent") {
		t.Errorf("init unexpectedly wrote agent warnings: %q", preserveErr.String())
	}
	excludeData, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(excludeData), "\n") {
		if line == "AGENTS.md" || line == "CLAUDE.md" {
			t.Errorf("init excluded %s", line)
		}
	}
	for _, entry := range []string{"context.md", ".agents/skills/", ".claude/agents/", ".claude/skills/", ".codex/agents/", ".opencode/agents/", ".opencode/skills/", ".artifacts", ".backlog", ".research", ".specs", "docs/agents/"} {
		if count := strings.Count(string(excludeData), entry); count != 1 {
			t.Errorf("exclude entry %q occurs %d times", entry, count)
		}
	}
}

func TestInitUsesLocalIssueTrackerRegardlessOfRemoteAndPreservesLocalRecords(t *testing.T) {
	const issueContent = "# Existing issue\n\n**Status:** ready-for-agent\n\n## Triage notes\n\nVerified locally.\n\n## Agent brief\n\nImplement from this record.\n"
	var trackerWithoutRemote []byte
	var triageWithoutRemote []byte
	for _, test := range []struct {
		name         string
		githubRemote bool
	}{
		{name: "without remote"},
		{name: "with GitHub remote", githubRemote: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := t.TempDir()
			machine.Git(t, repo, "init", "-q")
			writeSkill(t, filepath.Join(repo, ".agents", "skills"), "triage")
			const remoteURL = "git@github.com:example/project.git"
			if test.githubRemote {
				machine.Git(t, repo, "remote", "add", "origin", remoteURL)
			}

			research := filepath.Join(repo, ".research", "local-first", "background.md")
			spec := filepath.Join(repo, ".specs", "local-first", "spec.md")
			issue := filepath.Join(repo, ".specs", "local-first", "issues", "01-existing.md")
			if err := os.MkdirAll(filepath.Dir(research), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(issue), 0o755); err != nil {
				t.Fatal(err)
			}
			for path, content := range map[string]string{
				research: "existing local research\n",
				spec:     "existing local spec\n",
				issue:    issueContent,
			} {
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			tracker := filepath.Join(repo, "docs", "agents", "issue-tracker.md")
			data, err := os.ReadFile(tracker)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "authoritative tickets") {
				t.Fatalf("tracker template = %q", data)
			}
			triageData, err := os.ReadFile(filepath.Join(repo, "docs", "agents", "triage.md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(triageData), "authoritative Markdown record") ||
				!strings.Contains(string(triageData), "`triage:` frontmatter field") {
				t.Fatalf("triage template = %q", triageData)
			}
			for _, forbidden := range []string{"gh issue ", "This repository uses GitHub Issues"} {
				if strings.Contains(string(data), forbidden) {
					t.Errorf("local tracker template contains hosted instruction %q", forbidden)
				}
			}
			if test.githubRemote {
				if !bytes.Equal(data, trackerWithoutRemote) {
					t.Errorf("GitHub remote changed tracker guidance\nwithout remote:\n%s\nwith remote:\n%s", trackerWithoutRemote, data)
				}
				if !bytes.Equal(triageData, triageWithoutRemote) {
					t.Errorf("GitHub remote changed triage guidance\nwithout remote:\n%s\nwith remote:\n%s", triageWithoutRemote, triageData)
				}
				if got := strings.TrimSpace(machine.Git(t, repo, "remote", "get-url", "origin")); got != remoteURL {
					t.Errorf("init changed origin remote: got %q, want %q", got, remoteURL)
				}
			} else {
				trackerWithoutRemote = append([]byte(nil), data...)
				triageWithoutRemote = append([]byte(nil), triageData...)
			}

			if err := os.WriteFile(tracker, []byte("custom tracker\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			data, err = os.ReadFile(tracker)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != "custom tracker\n" {
				t.Fatalf("existing tracker was overwritten: %q", data)
			}
			for path, want := range map[string]string{
				research: "existing local research\n",
				spec:     "existing local spec\n",
				issue:    issueContent,
			} {
				record, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if string(record) != want {
					t.Fatalf("existing local record %s was overwritten: %q", path, record)
				}
			}
		})
	}
}

func TestInitWithGitHubRemoteDoesNotInvokeHostedTrackerCLI(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	machine.Git(t, repo, "remote", "add", "origin", "git@github.com:example/project.git")

	binDir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "gh-invoked")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fakeGHName := "gh"
	if runtime.GOOS == "windows" {
		fakeGHName += ".exe"
	}
	fakeGH := filepath.Join(binDir, fakeGHName)
	executableData, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeGH, executableData, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QBS_TEST_GH_HELPER_MARKER", marker)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("qbs init invoked the hosted-tracker CLI: %v", err)
	}
}

func TestInitPreservesCustomizedEngineeringGuidance(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	writeSkill(t, filepath.Join(repo, ".agents", "skills"), "triage")
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	custom := map[string][]byte{
		"domain.md":        []byte("custom domain guidance\n"),
		"issue-tracker.md": []byte("custom tracker guidance\n"),
		"triage.md":        []byte("custom triage guidance\n"),
	}
	for name, content := range custom {
		if err := os.WriteFile(filepath.Join(repo, "docs", "agents", name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for name, want := range custom {
		data, err := os.ReadFile(filepath.Join(repo, "docs", "agents", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, want) {
			t.Errorf("custom %s was overwritten: %q", name, data)
		}
	}
}

func TestInitKeepsLocalContextWorktreeLocalAndUsesSharedExcludes(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	machine.Git(t, repo, "config", "user.email", "qbs-tests@example.invalid")
	machine.Git(t, repo, "config", "user.name", "QBS Tests")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("test repository\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, repo, "add", "README.md")
	machine.Git(t, repo, "commit", "-qm", "initialize repository")

	mainResearch := filepath.Join(repo, ".research", "main-only.md")
	mainSpec := filepath.Join(repo, ".specs", "main-only.md")
	if err := os.MkdirAll(filepath.Dir(mainResearch), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(mainSpec), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainResearch, []byte("main research\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainSpec, []byte("main spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	linked := filepath.Join(t.TempDir(), "linked")
	machine.Git(t, repo, "worktree", "add", "-q", "-b", "linked-test", linked)
	if err := runQbs(linked, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{".research", ".specs", filepath.Join("docs", "agents", "issue-tracker.md")} {
		if _, err := os.Stat(filepath.Join(linked, name)); err != nil {
			t.Errorf("linked worktree did not receive %s: %v", name, err)
		}
	}
	for _, path := range []string{mainResearch, mainSpec} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("initializing linked worktree changed main-worktree context %s: %v", path, err)
		}
	}
	for _, path := range []string{
		filepath.Join(linked, ".research", "main-only.md"),
		filepath.Join(linked, ".specs", "main-only.md"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("main-checkout context copied into linked worktree %s: %v", path, err)
		}
	}
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	data, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{".research", ".specs", "docs/agents/"} {
		if count := strings.Count(string(data), entry); count != 1 {
			t.Errorf("shared exclude entry %q occurs %d times", entry, count)
		}
	}
}

func TestInitAcceptsLinkedContextDirectories(t *testing.T) {
	repo, vault := t.TempDir(), t.TempDir()
	machine.Git(t, repo, "init", "-q")
	for _, name := range []string{"artifacts", "backlog", "research", "specs"} {
		if err := os.MkdirAll(filepath.Join(vault, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(vault, name, "note.md"), []byte("note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(vault, name), filepath.Join(repo, "."+name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(vault, "backlog", "items")); err != nil || !info.IsDir() {
		t.Errorf("init made no items directory behind the link: %v", err)
	}
	if status := machine.Git(t, repo, "status", "--porcelain"); status != "" {
		t.Errorf("Git sees the links:\n%s", status)
	}

	if err := os.RemoveAll(filepath.Join(vault, "backlog")); err != nil {
		t.Fatal(err)
	}
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "follow the link") {
		t.Errorf("init with a broken .backlog link = %v, want an error naming the link", err)
	}
}

// docsRepository is a new repository, in a folder of its own, that commits docs
// as a link to target.
// resolved is dir by the name qbs says it by, which on Windows may not be the one it
// has in the environment.
func resolved(t *testing.T, dir string) string {
	t.Helper()
	long, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return long
}

// inside makes the folder that docs is going to link to, since Windows makes a link to
// a folder only when the folder is there.
func inside(t *testing.T, repo, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, target), 0o755); err != nil {
		t.Fatal(err)
	}
}

func docsRepository(t *testing.T, repo, target string) {
	t.Helper()
	machine.Git(t, filepath.Dir(repo), "init", "-q", repo)
	if err := os.Symlink(target, filepath.Join(repo, "docs")); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, repo, "add", "docs")
	machine.Git(t, repo, "-c", "user.name=QBS Tests", "-c", "user.email=qbs-tests@example.invalid", "commit", "-qm", "link docs")
}

func TestInitStopsBeforeChangingAnythingWhenDocsLeadsOutOfTheRepository(t *testing.T) {
	for _, test := range []struct {
		name string
		// target is what docs links to, from a repository beside elsewhere.
		target func(parent string) string
	}{
		{"absolute", func(parent string) string { return filepath.Join(parent, "elsewhere") }},
		{"missing", func(string) string { return filepath.Join("..", "elsewhere", "missing") }},
		{"beside with the same prefix", func(string) string { return filepath.Join("..", "repo-docs") }},
		{"through a link inside", func(string) string { return "hop" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := resolved(t, t.TempDir())
			repo := filepath.Join(parent, "repo")
			outside := []string{filepath.Join(parent, "elsewhere"), filepath.Join(parent, "repo-docs")}
			for _, dir := range outside {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			docsRepository(t, repo, test.target(parent))
			if err := os.Symlink(outside[0], filepath.Join(repo, "hop")); err != nil {
				t.Fatal(err)
			}
			exclude := filepath.Join(repo, ".git", "info", "exclude")
			before, err := os.ReadFile(exclude)
			if err != nil {
				t.Fatal(err)
			}

			err = runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{})

			if err == nil || !strings.Contains(err.Error(), filepath.Join(repo, "docs")) || !strings.Contains(err.Error(), "make docs a folder") {
				t.Errorf("init = %v, want it to name docs and say what to do", err)
			}
			for _, dir := range outside {
				if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
					t.Errorf("init wrote into %s: %v, %v", dir, entries, err)
				}
			}
			if after, err := os.ReadFile(exclude); err != nil || !bytes.Equal(before, after) {
				t.Errorf("init changed Git's exclude file: %q, %v", after, err)
			}
			for _, name := range []string{".artifacts", ".backlog", ".research", ".specs"} {
				if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
					t.Errorf("init created %s: %v", name, err)
				}
			}
		})
	}
}

func TestInitFollowsADocsLinkThatStaysInsideTheRepository(t *testing.T) {
	parent := t.TempDir()
	repo := filepath.Join(parent, "repo")
	inside(t, repo, "documentation")
	docsRepository(t, repo, "documentation")
	worktree := filepath.Join(parent, "worktree")
	machine.Git(t, repo, "worktree", "add", "-q", "-b", "linked", worktree)
	shortcut := filepath.Join(parent, "shortcut")
	if err := os.Symlink(repo, shortcut); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{repo, worktree} {
		inside(t, root, "documentation")
		if runtime.GOOS == "windows" { // Git checked the link out before its folder was there
			docs := filepath.Join(root, "docs")
			if err := errors.Join(os.Remove(docs), os.Symlink("documentation", docs)); err != nil {
				t.Fatal(err)
			}
		}
		if err := runQbs(root, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, "documentation", "agents", "backlog.md")); err != nil {
			t.Error(err)
		}
	}
	// An absolute link may name the repository by another path to it.
	if err := os.Remove(filepath.Join(repo, "docs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(shortcut, "documentation"), filepath.Join(repo, "docs")); err != nil {
		t.Fatal(err)
	}
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Error(err)
	}
}

func TestInitHidesTheGuidesWhereADocsLinkPutsThem(t *testing.T) {
	for _, test := range []struct {
		name string
		// docs is what docs links to, and sibling a folder beside it that the
		// name would also match if Git read it as a pattern.
		docs, sibling string
	}{
		{"a folder", "documentation", "other"},
		{"a name Git could read as a pattern", `d[o]c*s?\z`, "docsXz"},
		{"the root", ".", "other"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.ContainsAny(test.docs, "*?") {
				t.Skip("Windows allows no * or ? in the name of a folder")
			}
			repo := filepath.Join(t.TempDir(), "repo")
			inside(t, repo, test.docs)
			docsRepository(t, repo, test.docs)
			mine := []string{
				filepath.Join(test.docs, "notes.md"),
				filepath.Join(test.docs, "agents", "mine.md"),
				filepath.Join(test.sibling, "agents", "backlog.md"),
			}
			tracked := filepath.Join(test.sibling, "agents", "domain.md")
			for _, name := range append(mine, tracked) {
				path := filepath.Join(repo, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			machine.Git(t, repo, "--literal-pathspecs", "add", tracked)
			machine.Git(t, repo, "-c", "user.name=QBS Tests", "-c", "user.email=qbs-tests@example.invalid", "commit", "-qm", "mine")
			writeSkill(t, filepath.Join(repo, ".agents", "skills"), "triage")
			exclude := filepath.Join(repo, ".git", "info", "exclude")

			var excludes []string
			for range 2 {
				if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(exclude)
				if err != nil {
					t.Fatal(err)
				}
				excludes = append(excludes, string(data))
			}

			if _, err := os.Stat(filepath.Join(repo, test.docs, "agents", "triage.md")); err != nil {
				t.Fatal(err)
			}
			var want string
			slices.Sort(mine)
			for _, name := range mine {
				want += "?? " + filepath.ToSlash(name) + "\x00"
			}
			if status := machine.Git(t, repo, "status", "--porcelain", "-z", "--untracked-files=all"); status != want {
				t.Errorf("Git sees %q, want only the files of the user %q", status, want)
			}
			if excludes[0] != excludes[1] {
				t.Errorf("a second init changed the exclude file: %q then %q", excludes[0], excludes[1])
			}
		})
	}
}

func TestInitStopsWhenGitTracksAGuideWhereADocsLinkPutsIt(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	inside(t, repo, "documentation")
	docsRepository(t, repo, "documentation")
	guide := filepath.Join(repo, "documentation", "agents", "domain.md")
	if err := os.MkdirAll(filepath.Dir(guide), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(guide, []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, repo, "add", "documentation")
	machine.Git(t, repo, "-c", "user.name=QBS Tests", "-c", "user.email=qbs-tests@example.invalid", "commit", "-qm", "track a guide")
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	before, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}

	err = runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{})

	if err == nil || !strings.Contains(err.Error(), "Git already tracks: documentation/agents/domain.md") {
		t.Errorf("init = %v, want it to name the tracked guide", err)
	}
	if after, err := os.ReadFile(exclude); err != nil || !bytes.Equal(before, after) {
		t.Errorf("init changed Git's exclude file: %q, %v", after, err)
	}
}

// commitAll commits everything in the repository at dir.
func commitAll(t *testing.T, dir string) {
	t.Helper()
	machine.Git(t, dir, "add", "-A")
	machine.Git(t, dir, "-c", "user.name=QBS Tests", "-c", "user.email=qbs-tests@example.invalid", "commit", "-qm", "files")
}

// submoduleRepository is a new repository with a submodule at path that holds
// files, by name.
func submoduleRepository(t *testing.T, repo, path string, files ...string) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "source")
	for _, dir := range []string{source, repo} {
		machine.Git(t, filepath.Dir(dir), "init", "-q", dir)
	}
	for _, name := range files {
		file := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("theirs\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commitAll(t, source)
	// Only this command may take a submodule from a folder.
	machine.Git(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "-q", source, path)
	commitAll(t, repo)
}

// excludesOf is the content of the exclude file Git reads for the repository at
// dir.
func excludesOf(t *testing.T, dir string) string {
	t.Helper()
	path := strings.TrimSpace(machine.Git(t, dir, "rev-parse", "--git-path", "info/exclude"))
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// initTwice runs qbs init in repo, twice, and expects Git to show nothing
// afterwards in repo or in inner, and the second run to change no exclude file.
func initTwice(t *testing.T, repo, inner string) {
	t.Helper()
	var excludes []string
	for range 2 {
		if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		excludes = append(excludes, excludesOf(t, repo)+excludesOf(t, inner))
	}
	if _, err := os.Stat(filepath.Join(repo, "docs", "agents", "backlog.md")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, inner} {
		if status := machine.Git(t, dir, "status", "--porcelain", "--untracked-files=all"); status != "" {
			t.Errorf("Git sees %q in %s", status, dir)
		}
	}
	if excludes[0] != excludes[1] {
		t.Errorf("a second init changed an exclude file: %q then %q", excludes[0], excludes[1])
	}
}

func TestInitHidesTheGuidesInTheSubmoduleThatHoldsThem(t *testing.T) {
	for _, test := range []struct {
		// docs is what docs links to, or "" when it is the submodule itself.
		name, submodule, docs string
	}{
		{"docs is a submodule", "docs", ""},
		{"docs links to a submodule", "lib", "lib"},
		{"docs links into a submodule", "lib", filepath.Join("lib", "documentation")},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := filepath.Join(t.TempDir(), "repo")
			submoduleRepository(t, repo, test.submodule, filepath.Join("documentation", "notes.md"))
			if test.docs != "" {
				if err := os.Symlink(test.docs, filepath.Join(repo, "docs")); err != nil {
					t.Fatal(err)
				}
				commitAll(t, repo)
			}

			initTwice(t, repo, filepath.Join(repo, test.submodule))
		})
	}
}

func TestInitHidesTheGuidesInASubmoduleOfALinkedWorktree(t *testing.T) {
	parent := t.TempDir()
	repo, worktree := filepath.Join(parent, "repo"), filepath.Join(parent, "worktree")
	submoduleRepository(t, repo, "docs", "notes.md")
	machine.Git(t, repo, "worktree", "add", "-q", "-b", "linked", worktree)
	machine.Git(t, worktree, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
	before := excludesOf(t, filepath.Join(repo, "docs"))

	initTwice(t, worktree, filepath.Join(worktree, "docs"))

	if after := excludesOf(t, filepath.Join(repo, "docs")); after != before {
		t.Errorf("init in the worktree changed the primary checkout's submodule: %q", after)
	}
}

func TestInitHidesNoRootFileWhenDocsIsAWorktreeOfTheRepository(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	machine.Git(t, filepath.Dir(repo), "init", "-q", repo)
	machine.Git(t, repo, "-c", "user.name=QBS Tests", "-c", "user.email=qbs-tests@example.invalid", "commit", "-qm", "first", "--allow-empty")
	machine.Git(t, repo, "worktree", "add", "-q", "docs", "-b", "pages")

	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	// The worktree shares the repository's exclude file.
	writeFiles(t, repo, map[string]string{"agents/domain.md": "mine\n"})
	if status := machine.Git(t, repo, "status", "--porcelain", "--untracked-files=all"); !strings.Contains(status, "?? agents/domain.md\n") {
		t.Errorf("Git sees %q, want the user's agents/domain.md", status)
	}
	// The guides are in the worktree, where Git sees them.
	docs := filepath.Join(repo, "docs")
	if status := machine.Git(t, docs, "status", "--porcelain", "--untracked-files=all"); !strings.Contains(status, "?? agents/domain.md\n") {
		t.Errorf("Git sees %q in docs, want the guide agents/domain.md", status)
	}
}

func TestInitStopsWhenASubmoduleTracksAGuide(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	submoduleRepository(t, repo, "docs", filepath.Join("agents", "domain.md"))
	before := excludesOf(t, repo) + excludesOf(t, filepath.Join(repo, "docs"))

	err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{})

	if err == nil || !strings.Contains(err.Error(), "Git already tracks: docs/agents/domain.md") {
		t.Errorf("init = %v, want it to name the tracked guide", err)
	}
	if after := excludesOf(t, repo) + excludesOf(t, filepath.Join(repo, "docs")); after != before {
		t.Errorf("init changed an exclude file: %q", after)
	}
	for _, name := range []string{".artifacts", ".backlog", ".research", ".specs", filepath.Join("docs", "agents", "backlog.md")} {
		if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Errorf("init created %s: %v", name, err)
		}
	}
}

func TestInitWritesNoExcludeOutsideTheRepository(t *testing.T) {
	for _, test := range []struct {
		name string
		// outside moves part of the Git directory of the repository at docs to
		// elsewhere, and returns the exclude file that is then outside.
		outside func(t *testing.T, docs, elsewhere string) string
	}{
		{"the Git directory", func(t *testing.T, docs, elsewhere string) string {
			machine.Git(t, docs, "init", "-q", "--separate-git-dir", filepath.Join(elsewhere, "git"))
			return filepath.Join(elsewhere, "git", "info", "exclude")
		}},
		{"a link to the exclude file", func(t *testing.T, docs, elsewhere string) string {
			machine.Git(t, docs, "init", "-q")
			exclude, target := filepath.Join(docs, ".git", "info", "exclude"), filepath.Join(elsewhere, "exclude")
			if err := os.Rename(exclude, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, exclude); err != nil {
				t.Fatal(err)
			}
			return target
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := t.TempDir()
			repo, elsewhere := filepath.Join(parent, "repo"), filepath.Join(parent, "elsewhere")
			docs := filepath.Join(repo, "docs")
			for _, dir := range []string{docs, elsewhere} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			machine.Git(t, repo, "init", "-q")
			exclude := test.outside(t, docs, elsewhere)
			before, err := os.ReadFile(exclude)
			if err != nil {
				t.Fatal(err)
			}

			if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}

			if after, err := os.ReadFile(exclude); err != nil || !bytes.Equal(before, after) {
				t.Errorf("init changed an exclude file outside the repository: %q, %v", after, err)
			}
		})
	}
}

func TestInitTakesNoFolderWithoutDotGitForARepository(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	machine.Git(t, filepath.Dir(repo), "init", "-q", repo)
	docs := filepath.Join(repo, "docs")
	for _, dir := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(docs, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"HEAD":   "ref: refs/heads/main\n",
		"config": "[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tworktree = .\n",
	} {
		if err := os.WriteFile(filepath.Join(docs, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(docs, "info")); !os.IsNotExist(err) {
		t.Errorf("init wrote excludes into docs: %v", err)
	}
}

func TestInitThroughALinkIntoTheRepositoryWritesItsOwnExcludes(t *testing.T) {
	parent := t.TempDir()
	repo := filepath.Join(parent, "repo")
	machine.Git(t, parent, "init", "-q", repo)
	deep := filepath.Join(repo, "one", "two")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	shortcut := filepath.Join(parent, "shortcut")
	if err := os.Symlink(deep, shortcut); err != nil {
		t.Fatal(err)
	}
	// As a shell does, this leaves PWD naming the link.
	t.Chdir(shortcut)

	if err := run([]string{"init"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil || !strings.Contains(string(data), "docs/agents/") {
		t.Errorf("the repository's excludes = %q, %v", data, err)
	}
	// Where ../../.git leads from the link rather than from what it links to.
	if _, err := os.Stat(filepath.Join(filepath.Dir(parent), ".git")); !os.IsNotExist(err) {
		t.Errorf("init wrote a .git outside the repository: %v", err)
	}
}

func TestInitProvisionsLocalTriageStatusesWhenLocalTriageSkillExists(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	skill := filepath.Join(repo, ".agents", "skills", "triage")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("triage\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, "docs", "agents", "triage.md"))
	if err != nil {
		t.Fatal(err)
	}
	for state, definition := range map[string]string{
		"needs-triage":    "`needs-triage`: the issue has not been assessed.",
		"needs-info":      "`needs-info`: more information is required before the issue can proceed.",
		"ready-for-agent": "`ready-for-agent`: the issue is sufficiently specified for implementation.",
		"ready-for-human": "`ready-for-human`: the issue needs a maintainer decision or action.",
		"wontfix":         "`wontfix`: the issue will not be pursued.",
	} {
		if !strings.Contains(string(data), definition) {
			t.Errorf("local triage guidance is missing %q and its meaning", state)
		}
	}
	for _, want := range []string{
		"authoritative Markdown record",
		"`triage:` frontmatter field",
		"`## Triage notes`",
		"`## Agent brief`",
		"Do not create or manage hosted labels, comments, or tickets",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("local triage guidance is missing %q", want)
		}
	}
}

func TestInitProvisionsLocalTriageGuidanceFromGlobalSkillLocations(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, qbsHome string)
	}{
		{
			name: "catalog",
			setup: func(t *testing.T, qbsHome string) {
				t.Setenv("QBS_SKILL_TARGETS", filepath.Join(t.TempDir(), "empty-target"))
				writeSkill(t, filepath.Join(qbsHome, "skills"), "triage")
			},
		},
		{
			name: "configured global target",
			setup: func(t *testing.T, qbsHome string) {
				target := filepath.Join(t.TempDir(), "global-skills")
				t.Setenv("QBS_SKILL_TARGETS", target)
				writeSkill(t, target, "triage")
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := t.TempDir()
			qbsHome := t.TempDir()
			t.Setenv("QBS_HOME", qbsHome)
			test.setup(t, qbsHome)
			machine.Git(t, repo, "init", "-q")
			if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(repo, "docs", "agents", "triage.md")); err != nil {
				t.Fatalf("global triage skill did not provision local guidance: %v", err)
			}
		})
	}
}

func TestInitRemovesUnchangedLegacyInstructionsAndTheirExcludes(t *testing.T) {
	for _, legacy := range []map[string]string{
		{"AGENTS.md": "legacy/qbs-agents-v1.md", "CLAUDE.md": "legacy/qbs-claude-v1.md"},
		{"AGENTS.md": "legacy/qbs-agents-v2.md", "CLAUDE.md": "legacy/qbs-claude-v2.md"},
	} {
		repo := t.TempDir()
		machine.Git(t, repo, "init", "-q")
		exclude := filepath.Join(repo, ".git", "info", "exclude")
		if err := os.WriteFile(exclude, []byte("# user rule\nAGENTS.md\nCLAUDE.md\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for name, template := range legacy {
			data, err := templates.Canonical{}.Read(template)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		for name, template := range legacy {
			if _, err := os.Stat(filepath.Join(repo, name)); !os.IsNotExist(err) {
				t.Errorf("unchanged %s from %s was not removed: %v", name, template, err)
			}
		}
		data, err := os.ReadFile(exclude)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), "# user rule\n") || strings.Contains(string(data), "AGENTS.md") || strings.Contains(string(data), "CLAUDE.md") {
			t.Errorf("exclude was not cleaned: %q", data)
		}
	}
}

func TestInitPreservesEditedAndTrackedInstructions(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	machine.Git(t, repo, "config", "user.email", "qbs-tests@example.invalid")
	machine.Git(t, repo, "config", "user.name", "QBS Tests")
	tracked, err := templates.Canonical{}.Read("legacy/qbs-agents-v2.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), tracked, 0o644); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, repo, "add", "AGENTS.md")
	machine.Git(t, repo, "commit", "-qm", "track agent instructions")
	edited := []byte("<!-- qbs-managed-instruction: v2 -->\n\nMy edits.\n")
	if err := os.WriteFile(filepath.Join(repo, "CLAUDE.md"), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	if err := os.WriteFile(exclude, []byte("CLAUDE.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &stderr); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]byte{"AGENTS.md": tracked, "CLAUDE.md": edited} {
		data, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, want) {
			t.Errorf("%s was changed: %q", name, data)
		}
	}
	if !strings.Contains(stderr.String(), "preserving edited QBS file") {
		t.Errorf("no warning for edited CLAUDE.md: %q", stderr.String())
	}
	if out := machine.Git(t, repo, "check-ignore", "--", "CLAUDE.md"); strings.TrimSpace(out) == "" {
		t.Error("exclude for preserved CLAUDE.md was removed")
	}
}

func TestInitLocalIssueTrackerTemplateDescribesFilesystemWorkflow(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	if err := runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, "docs", "agents", "issue-tracker.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Backlog items in `<backlog>/items/` are the authoritative tickets",
		"filtering items on its `area`",
		"qbs backlog new",
		"Update the item",
		"separate, explicit request",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("local tracker template is missing %q", want)
		}
	}
}

func TestInitPreflightsFilesystemConflictsBeforeChangingExcludes(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	before, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".research"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	err = runQbs(repo, []string{"init"}, nil, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "not a directory, but a directory is required") {
		t.Fatalf("conflict error = %v", err)
	}
	after, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("init changed excludes despite preflight failure")
	}
}

func TestInitRejectsTrackedAIFileBeforeChangingExcludes(t *testing.T) {
	repo := t.TempDir()
	machine.Git(t, repo, "init", "-q")
	machine.Git(t, repo, "config", "user.email", "qbs-tests@example.invalid")
	machine.Git(t, repo, "config", "user.name", "QBS Tests")
	if err := os.MkdirAll(filepath.Join(repo, ".specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".specs", "spec.md"), []byte("tracked spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, repo, "add", ".specs/spec.md")
	machine.Git(t, repo, "commit", "-qm", "track spec")
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	before, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}

	err = runQbs(repo, []string{"init"}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "tracked") || !strings.Contains(err.Error(), ".specs/spec.md") {
		t.Fatalf("error = %v", err)
	}
	after, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("init changed excludes despite tracked AI file")
	}
}

func writeSkill(t *testing.T, root, name string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("triage\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
