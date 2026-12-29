package usecases_test

import (
	"slices"
	"testing"

	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
)

func TestSyncSkillsInstallsBuiltinsThenCopiesTheCatalog(t *testing.T) {
	files := store{}
	files.put("catalog", "mine", skills.User) // imported under a shipped name
	files.put("catalog", "retired", skills.Builtin)
	files.put("claude", "retired", skills.Managed)
	files.put("codex", "retired", skills.User)
	files.put("codex", "mine", skills.User)
	syncSkills := app.NewSyncSkillsUseCase(skillDirs{}, files, shipped("mine", "new"))

	result, err := syncSkills.Execute(func(string, string) (bool, error) { return false, nil })
	if err != nil {
		t.Fatal(err)
	}
	if want := (app.SyncSkillsResult{Copied: 3, Skipped: 1, Targets: 2}); result != want {
		t.Errorf("result = %+v, want %+v", result, want)
	}
	for dir, want := range map[string][]string{
		"catalog": {"mine", "new"},
		"claude":  {"mine", "new"},
		"codex":   {"mine", "new", "retired"}, // the user's copy stays
	} {
		if got, _ := files.List(dir); !slices.Equal(got, want) {
			t.Errorf("%s holds %v, want %v", dir, got, want)
		}
	}
	if files["catalog"]["mine"] != skill(skills.User) || files["codex"]["mine"] != skill(skills.User) {
		t.Errorf("replaced the user's skill: %v", files)
	}
}
