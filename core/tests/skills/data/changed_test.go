package data_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	skillfiles "github.com/apourman/qbs/core/skills/data"
	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
)

// release is what a qbs ships whose alpha reads body.
func release(body string) fstest.MapFS {
	return fstest.MapFS{
		"alpha/SKILL.md":       {Data: []byte("---\nname: alpha\n---\n" + body + "\n")},
		"alpha/scripts/run.py": {Data: []byte("print()\n")},
	}
}

// installed returns a catalog and one target, both holding alpha from v1.
func installed(t *testing.T) dirs {
	t.Helper()
	root := t.TempDir()
	d := dirs{filepath.Join(root, "catalog"), []string{filepath.Join(root, "claude")}}
	if _, err := syncSkills(d, release("v1"), nil); err != nil {
		t.Fatal(err)
	}
	return d
}

// forget makes the copy of alpha in dir one from before qbs kept fingerprints.
func forget(t *testing.T, dir string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, "alpha", ".qbs-fingerprint")); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// syncAsked syncs with a "no" to every question, and returns the directories
// asked about.
func syncAsked(t *testing.T, d dirs, shipped fstest.MapFS) []string {
	t.Helper()
	var asked []string
	if _, err := syncSkills(d, shipped, func(_, dir string) (bool, error) {
		asked = append(asked, dir)
		return false, nil
	}); err != nil {
		t.Fatal(err)
	}
	return asked
}

func TestSyncKnowsAChangedCopy(t *testing.T) {
	const v1 = "---\nname: alpha\n---\nv1\n"
	for name, c := range map[string]struct {
		change  func(t *testing.T, alpha string)
		changed bool
	}{
		"untouched":  {func(*testing.T, string) {}, false},
		"line added": {func(t *testing.T, alpha string) { write(t, filepath.Join(alpha, "SKILL.md"), v1+"mine\n") }, true},
		// qbs takes this line out of what it copies, so only a user puts it in.
		"model invocation off": {func(t *testing.T, alpha string) {
			write(t, filepath.Join(alpha, "SKILL.md"), "---\nname: alpha\ndisable-model-invocation: true\n---\nv1\n")
		}, true},
		"file added":   {func(t *testing.T, alpha string) { write(t, filepath.Join(alpha, "notes.md"), "mine\n") }, true},
		"file deleted": {func(t *testing.T, alpha string) { os.Remove(filepath.Join(alpha, "scripts", "run.py")) }, true},
		"script run by Python": {func(t *testing.T, alpha string) {
			write(t, filepath.Join(alpha, "scripts", "__pycache__", "run.pyc"), "compiled")
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			for _, before := range []bool{false, true} {
				d := installed(t)
				if before {
					forget(t, d.catalog)
					forget(t, d.targets[0])
				}
				c.change(t, filepath.Join(d.targets[0], "alpha"))
				if asked := syncAsked(t, d, release("v2")); (len(asked) == 1) != c.changed {
					t.Errorf("copy from before fingerprints %v: asked about %v, want changed %v", before, asked, c.changed)
				}
			}
		})
	}
}

func TestSyncKeepsAChangedBuiltinInTheCatalog(t *testing.T) {
	d := installed(t)
	catalogMD, targetMD := filepath.Join(d.catalog, "alpha", "SKILL.md"), filepath.Join(d.targets[0], "alpha", "SKILL.md")
	write(t, catalogMD, "mine\n")

	// The user's version is the catalog's now, so the target gets it.
	if asked := syncAsked(t, d, release("v2")); !slices.Equal(asked, []string{d.catalog}) {
		t.Errorf("asked about %v", asked)
	}
	if read(t, catalogMD) != "mine\n" || read(t, targetMD) != "mine\n" {
		t.Errorf("catalog = %q, target = %q", read(t, catalogMD), read(t, targetMD))
	}

	// From before fingerprints there is nothing to compare it with.
	forget(t, d.catalog)
	if asked := syncAsked(t, d, release("v2")); len(asked) != 0 || read(t, catalogMD) == "mine\n" {
		t.Errorf("asked about %v, catalog = %q", asked, read(t, catalogMD))
	}
}

// cutOff fails to copy anything to a target, as a sync cut off there.
type cutOff struct{ skillfiles.Store }

func (cutOff) Copy(string, string, string, skills.Owner) error { return errors.New("cut off") }

func TestSyncAsksNothingAfterOneThatWasCutOff(t *testing.T) {
	d := installed(t)
	forget(t, d.catalog)
	forget(t, d.targets[0])
	if _, err := app.NewSyncSkillsUseCase(d, cutOff{}, release("v2")).Execute(nil); err == nil {
		t.Fatal("the sync was not cut off")
	}
	if asked := syncAsked(t, d, release("v3")); len(asked) != 0 {
		t.Errorf("asked about %v", asked)
	}
	if got := read(t, filepath.Join(d.targets[0], "alpha", "SKILL.md")); got != "---\nname: alpha\n---\nv3\n" {
		t.Errorf("target = %q", got)
	}
}

func TestSyncLeavesChangedCopiesOfADroppedSkill(t *testing.T) {
	for _, dir := range []string{"catalog", "claude"} {
		d := installed(t)
		mine := filepath.Join(filepath.Dir(d.catalog), dir, "alpha", "SKILL.md")
		write(t, mine, "mine\n")
		if asked := syncAsked(t, d, fstest.MapFS{}); len(asked) != 0 {
			t.Errorf("asked about %v", asked)
		}
		if got := read(t, mine); got != "mine\n" {
			t.Errorf("%s = %q", mine, got)
		}
	}
}

// Versions from before fingerprints know their copies by these exact markers.
func TestCopiesKeepTheMarkersOfOlderVersions(t *testing.T) {
	d := installed(t)
	if got := read(t, filepath.Join(d.catalog, "alpha", ".qbs-builtin")); got != "builtin skill shipped with qbs\n" {
		t.Errorf("builtin marker = %q", got)
	}
	if !managed(filepath.Join(d.targets[0], "alpha")) {
		t.Error("the target's copy is not marked as managed")
	}
}

func TestInspectChangesNoFile(t *testing.T) {
	d := installed(t)
	forget(t, d.targets[0])
	write(t, filepath.Join(d.targets[0], "alpha", "SKILL.md"), "mine\n")
	catalog, err := skills.OpenCatalog(d, skillfiles.Store{})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := catalog.Inspect(d.targets[0], "alpha")
	if err != nil || !entry.Changed || entry.Owner != skills.User {
		t.Errorf("entry = %+v, err = %v", entry, err)
	}
	if _, err := os.Stat(filepath.Join(d.targets[0], "alpha", ".qbs-fingerprint")); !os.IsNotExist(err) {
		t.Errorf("Inspect wrote a fingerprint: %v", err)
	}
}
