package data_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	skillfiles "github.com/apourman/qbs/core/skills/data"
	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// dirs stands in for the directories the environment names.
type dirs struct {
	catalog string
	targets []string
}

func (d dirs) Dirs() (string, []string, error) { return d.catalog, d.targets, nil }

func importSkills(d dirs, source string, force bool, confirm skills.ConfirmReplacement) ([]string, error) {
	return app.NewImportSkillsUseCase(d, skillfiles.Store{}).Execute(app.ImportSkillsInput{Source: source, Force: force, Confirm: confirm})
}

func syncSkills(d dirs, shipped fs.FS, confirm skills.ConfirmReplacement) (app.SyncSkillsResult, error) {
	return app.NewSyncSkillsUseCase(d, skillfiles.Store{}, shipped).Execute(confirm)
}

func managed(path string) bool {
	marker, err := os.ReadFile(filepath.Join(path, ".qbs-managed"))
	return err == nil && string(marker) == "managed by qbs\n"
}

func TestImportCollectionSyncUpdateAndRemove(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	writeSkill(t, source, "alpha", "alpha v1\n")
	writeSkill(t, source, "beta", "beta v1\n")
	targetOne := filepath.Join(root, "codex")
	targetTwo := filepath.Join(root, "claude")
	d := dirs{filepath.Join(root, "catalog"), []string{targetOne, targetTwo}}

	names, err := importSkills(d, source, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names, ","); got != "alpha,beta" {
		t.Fatalf("imported names = %q", got)
	}
	for _, target := range d.targets {
		for _, name := range names {
			assertFile(t, filepath.Join(target, name, "SKILL.md"))
			assertFile(t, filepath.Join(target, name, ".qbs-managed"))
		}
	}

	if _, err := importSkills(d, source, false, nil); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("duplicate import error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(source, "alpha", "SKILL.md"), []byte("alpha v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := importSkills(d, filepath.Join(source, "alpha"), true, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(targetTwo, "alpha", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "alpha v2\n" {
		t.Fatalf("synchronized content = %q", data)
	}

	if err := app.NewRemoveSkillUseCase(d, skillfiles.Store{}).Execute("alpha"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(d.catalog, "alpha"),
		filepath.Join(targetOne, "alpha"),
		filepath.Join(targetTwo, "alpha"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("removed skill remains at %s: %v", path, err)
		}
	}
}

func TestImportNormalizesModelInvocation(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	contents := "---\nname: alpha\ndisable-model-invocation: true\n---\n\n# Alpha\n"
	writeSkill(t, source, "alpha", contents)
	d := dirs{filepath.Join(root, "catalog"), []string{filepath.Join(root, "claude")}}

	if _, err := importSkills(d, source, false, nil); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(d.catalog, "alpha", "SKILL.md"),
		filepath.Join(d.targets[0], "alpha", "SKILL.md"),
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "disable-model-invocation:") {
			t.Fatalf("normalized skill still disables model invocation: %s", path)
		}
	}
	data, err := os.ReadFile(filepath.Join(source, "alpha", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != contents {
		t.Fatalf("source skill was modified: %q", data)
	}
}

func TestImportPreservesUnmanagedTargetBeforeChangingCatalog(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	writeSkill(t, source, "alpha", "catalog copy\n")
	target := filepath.Join(root, "target")
	writeSkill(t, target, "alpha", "unmanaged copy\n")
	d := dirs{filepath.Join(root, "catalog"), []string{target}}

	_, err := importSkills(d, source, false, nil)
	if err == nil || !strings.Contains(err.Error(), "preserving unmanaged skill") {
		t.Fatalf("import error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(d.catalog, "alpha")); !os.IsNotExist(err) {
		t.Fatalf("failed import changed catalog: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(target, "alpha", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "unmanaged copy\n" {
		t.Fatalf("unmanaged skill changed: %q", data)
	}
}

func TestSyncAsksBeforeReplacingUnmanagedTarget(t *testing.T) {
	root := t.TempDir()
	d := dirs{filepath.Join(root, "catalog"), []string{filepath.Join(root, "target")}}
	writeSkill(t, d.catalog, "alpha", "qbs copy\n")
	writeSkill(t, d.targets[0], "alpha", "personal copy\n")

	var asked string
	synced, err := syncSkills(d, fstest.MapFS{}, func(name, target string) (bool, error) {
		asked = name + "@" + target
		return false, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if synced != (app.SyncSkillsResult{Skipped: 1, Targets: 1}) || asked == "" {
		t.Fatalf("synced = %#v, asked = %q", synced, asked)
	}
	data, err := os.ReadFile(filepath.Join(d.targets[0], "alpha", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "personal copy\n" {
		t.Fatalf("declined replacement changed skill: %q", data)
	}

	if _, err := syncSkills(d, fstest.MapFS{}, func(string, string) (bool, error) { return true, nil }); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(d.targets[0], "alpha", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "qbs copy\n" || !managed(filepath.Join(d.targets[0], "alpha")) {
		t.Fatalf("accepted replacement did not install managed skill: %q", data)
	}
}

func TestImportDoesNotPromptForNewTarget(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	writeSkill(t, source, "alpha", "new skill\n")
	d := dirs{filepath.Join(root, "catalog"), []string{filepath.Join(root, "target")}}

	_, err := importSkills(d, source, false, func(string, string) (bool, error) {
		t.Fatal("asked to replace a skill at an empty target")
		return false, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	assertFile(t, filepath.Join(d.targets[0], "alpha", "SKILL.md"))
}

func TestDirsUsesOverrides(t *testing.T) {
	root := t.TempDir()
	targetOne := filepath.Join(root, "one")
	targetTwo := filepath.Join(root, "two")
	t.Setenv("QBS_HOME", filepath.Join(root, "home"))
	t.Setenv("QBS_SKILL_TARGETS", strings.Join([]string{targetOne, targetTwo}, string(os.PathListSeparator)))

	catalog, targets, err := skillfiles.SkillDirs{}.Dirs()
	if err != nil {
		t.Fatal(err)
	}
	if catalog != filepath.Join(root, "home", "skills") {
		t.Fatalf("catalog = %s", catalog)
	}
	if len(targets) != 2 || targets[0] != targetOne || targets[1] != targetTwo {
		t.Fatalf("targets = %#v", targets)
	}
}

func TestDirsUsesSharedAgentSkillsDirectory(t *testing.T) {
	home := t.TempDir()
	machine.Home(t, home)
	t.Setenv("QBS_HOME", "")
	t.Setenv("QBS_SKILL_TARGETS", "")
	chdirForTest(t, home)

	_, targets, err := skillfiles.SkillDirs{}.Dirs()
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".config", "opencode", "skills"),
	}
	if len(targets) != len(want) {
		t.Fatalf("skill targets = %#v, want %#v", targets, want)
	}
	for i := range want {
		if targets[i] != want[i] {
			t.Fatalf("skill targets = %#v, want %#v", targets, want)
		}
	}
}

func TestDirsExcludesProjectAgentSkillsDirectory(t *testing.T) {
	home := t.TempDir()
	project := filepath.Join(home, "project")
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(project, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	machine.Home(t, home)
	t.Setenv("QBS_HOME", "")
	t.Setenv("QBS_SKILL_TARGETS", "")
	chdirForTest(t, filepath.Join(project, "nested"))

	_, targets, err := skillfiles.SkillDirs{}.Dirs()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".config", "opencode", "skills"),
	}
	if len(targets) != len(want) {
		t.Fatalf("skill targets = %#v, want %#v", targets, want)
	}
	for i := range want {
		if targets[i] != want[i] {
			t.Fatalf("skill targets = %#v, want %#v", targets, want)
		}
	}
}

func writeSkill(t *testing.T, parent, name, contents string) {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func chdirForTest(t *testing.T, directory string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(directory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})
}

func assertFile(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected file %s: %v", path, err)
	}
}

func TestInstallBuiltinsRetiresDroppedBuiltins(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "claude")
	d := dirs{filepath.Join(root, "catalog"), []string{target}}
	shipped := fstest.MapFS{
		"alpha/SKILL.md": {Data: []byte("alpha\n")},
		"beta/SKILL.md":  {Data: []byte("beta\n")},
	}
	if _, err := syncSkills(d, shipped, nil); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source")
	writeSkill(t, source, "user", "user\n")
	if _, err := importSkills(d, source, false, nil); err != nil {
		t.Fatal(err)
	}
	delete(shipped, "beta/SKILL.md")
	if _, err := syncSkills(d, shipped, nil); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(d.catalog, "beta"), filepath.Join(target, "beta")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("retired builtin remains at %s: %v", path, err)
		}
	}
	for _, name := range []string{"alpha", "user"} {
		assertFile(t, filepath.Join(d.catalog, name, "SKILL.md"))
		assertFile(t, filepath.Join(target, name, "SKILL.md"))
	}
}

// TestInstallBuiltinsRefreshesUnchangedPreMarkerCopies imports grill-me as
// qbs v1 shipped it, the way catalogs were filled before qbs marked its
// bundled skills: an unchanged copy is refreshed, an edited one stays.
func TestInstallBuiltinsRefreshesUnchangedPreMarkerCopies(t *testing.T) {
	v1 := map[string]string{
		"SKILL.md":           "---\nname: grill-me\ndescription: A relentless interview to sharpen a plan or design.\ndisable-model-invocation: true\n---\n\nInvoke the `grilling` skill.\n",
		"agents/openai.yaml": "interface:\n  display_name: \"Grill Me\"\n  short_description: \"Sharpen a plan through interview\"\npolicy:\n  allow_implicit_invocation: false\n",
	}
	shipped := fstest.MapFS{"grill-me/SKILL.md": {Data: []byte("shipped\n")}}
	for _, c := range []struct {
		name   string
		edit   string
		wantMD string
	}{
		{name: "unchanged", wantMD: "shipped\n"},
		{name: "edited", edit: "my note\n", wantMD: v1["SKILL.md"] + "my note\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "source", "grill-me")
			for name, body := range v1 {
				if name == "SKILL.md" {
					body += c.edit
				}
				path := filepath.Join(source, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			d := dirs{catalog: filepath.Join(root, "catalog")}
			if _, err := importSkills(d, source, false, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := syncSkills(d, shipped, nil); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(d.catalog, "grill-me", "SKILL.md"))
			if err != nil {
				t.Fatal(err)
			}
			want := string(skills.Normalize([]byte(c.wantMD)))
			if string(got) != want {
				t.Errorf("catalog SKILL.md = %q, want %q", got, want)
			}
		})
	}
}
