package usecases_test

import (
	"testing"

	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
)

func TestRemoveSkillDeletesOnlyTheCopiesQbsManages(t *testing.T) {
	files := store{}
	files.put("catalog", "alpha", skills.User)
	files.put("claude", "alpha", skills.Managed)
	files.put("codex", "alpha", skills.User)
	removeSkill := app.NewRemoveSkillUseCase(skillDirs{}, files)

	if err := removeSkill.Execute("alpha"); err != nil {
		t.Fatal(err)
	}
	if len(files["catalog"]) != 0 || len(files["claude"]) != 0 || len(files["codex"]) != 1 {
		t.Errorf("files = %v", files)
	}
	if err := removeSkill.Execute("alpha"); err == nil {
		t.Error("removed a skill the catalog does not hold")
	}
}
