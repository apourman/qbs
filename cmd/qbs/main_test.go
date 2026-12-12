package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunSkillsLifecycle(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source", "review")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QBS_HOME", filepath.Join(root, "qbs-home"))
	t.Setenv("QBS_SKILL_TARGETS", filepath.Join(root, "target"))

	var out bytes.Buffer
	if err := run([]string{"skills", "import", source}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "review") {
		t.Fatalf("import output = %q", out.String())
	}
	out.Reset()
	if err := run([]string{"skills", "list"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "review") {
		t.Fatalf("list output = %q", out.String())
	}
	if err := run([]string{"skills", "remove", "review"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

func TestRunSkillsImportPromptsForExistingTarget(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source", "review")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("qbs review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "target")
	if err := os.MkdirAll(filepath.Join(target, "review"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "review", "SKILL.md"), []byte("existing review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QBS_HOME", filepath.Join(root, "qbs-home"))
	t.Setenv("QBS_SKILL_TARGETS", target)

	var out bytes.Buffer
	if err := commands().Run([]string{"skills", "import", source}, strings.NewReader("y\n"), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Replace it?") {
		t.Fatalf("prompt output = %q", out.String())
	}
	data, err := os.ReadFile(filepath.Join(target, "review", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "qbs review\n" {
		t.Fatalf("replacement content = %q", data)
	}
}

func TestRunSyncPreservesImportedSameNameSkill(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("QBS_HOME", filepath.Join(root, "qbs-home"))
	target := filepath.Join(root, "managed-skills")
	t.Setenv("QBS_SKILL_TARGETS", target)

	source := filepath.Join(root, "source", "goal-ticket")
	if err := os.MkdirAll(filepath.Join(source, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("custom goal-ticket\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "references", "custom.md"), []byte("custom supporting file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"skills", "import", source}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("import custom skill: %v", err)
	}

	var stderr bytes.Buffer
	if err := run([]string{"sync"}, &bytes.Buffer{}, &stderr); err != nil {
		t.Fatalf("qbs sync failed: %v\nstderr: %s", err, stderr.String())
	}

	for _, destination := range []string{
		filepath.Join(root, "qbs-home", "skills", "goal-ticket"),
		filepath.Join(target, "goal-ticket"),
	} {
		assertDirectoryFilesMatch(t, source, destination)
	}
}

func TestRunSyncCountsSkippedSkillsAndInstallsGlobalAgents(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("QBS_HOME", filepath.Join(root, "qbs-home"))
	source := filepath.Join(root, "source", "review")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("catalog skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QBS_SKILL_TARGETS", filepath.Join(root, "managed-skills"))
	if err := run([]string{"skills", "import", source}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "unmanaged-skills", "review")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("existing skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QBS_SKILL_TARGETS", filepath.Dir(target))
	var out bytes.Buffer
	if err := commands().Run([]string{"sync"}, strings.NewReader("n\n"), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Synchronized ") || !strings.Contains(out.String(), " (1 skipped) and ") || !strings.Contains(out.String(), " agent(s) globally") {
		t.Fatalf("sync output = %q", out.String())
	}
	data, err := os.ReadFile(filepath.Join(target, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "existing skill\n" {
		t.Fatalf("unmanaged skill changed: %q", data)
	}
	agent, err := os.ReadFile(filepath.Join(root, ".claude", "agents", "review-spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agent), "Re-run qbs sync to refresh.") {
		t.Fatalf("generated agent has stale refresh command: %q", agent)
	}
}

func TestRunInitOutsideGitRepository(t *testing.T) {
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	if err := run([]string{"init"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "not inside a Git repository") {
		t.Fatalf("error = %v", err)
	}
}

func TestRunBacklogNewNumbersItemsInThePrimaryCheckout(t *testing.T) {
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	if err := os.Mkdir(filepath.Join(repo, ".backlog"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runInDirectory(repo, []string{"backlog", "new", "Fix the thing"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(out.String())
	if filepath.Base(path) != "001-fix-the-thing.md" {
		t.Fatalf("new item path = %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "title: Fix the thing") {
		t.Fatalf("new item = %q", data)
	}
}

// run runs qbs with the adapters main wires and no interactive input.
func run(args []string, stdout, stderr io.Writer) error {
	return commands().Run(args, strings.NewReader(""), stdout, stderr)
}
