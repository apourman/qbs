package usecases_test

import (
	"reflect"
	"testing"

	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
)

func TestImportSkillsChangesNothingWhenItMayNotReplace(t *testing.T) {
	for name, held := range map[string]string{
		"a skill in the catalog":    "catalog",
		"a user's copy in a target": "codex",
	} {
		t.Run(name, func(t *testing.T) {
			files := store{"source": {"alpha": skill(skills.User), "beta": skill(skills.User)}}
			files.put(held, "beta", skills.User)
			importSkills := app.NewImportSkillsUseCase(skillDirs{}, files)

			if _, err := importSkills.Execute(app.ImportSkillsInput{Source: "source"}); err == nil {
				t.Fatal("imported over it")
			}
			want := store{"source": files["source"], held: {"beta": skill(skills.User)}}
			if !reflect.DeepEqual(files, want) {
				t.Errorf("files = %v", files)
			}
		})
	}
}

func TestImportSkillsKeepsATargetTheUserDeclinesToReplace(t *testing.T) {
	files := store{"source": {"alpha": skill(skills.User)}}
	files.put("codex", "alpha", skills.User)
	importSkills := app.NewImportSkillsUseCase(skillDirs{}, files)

	names, err := importSkills.Execute(app.ImportSkillsInput{Source: "source", Confirm: func(string, string) (bool, error) { return false, nil }})
	if err != nil || len(names) != 1 {
		t.Fatalf("names = %v, err = %v", names, err)
	}
	for dir, owner := range map[string]skills.Owner{"catalog": skills.User, "claude": skills.Managed, "codex": skills.User} {
		if got := files[dir]["alpha"]; got != skill(owner) {
			t.Errorf("%s holds %+v", dir, got)
		}
	}
}
