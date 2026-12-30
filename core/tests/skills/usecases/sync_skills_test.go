package usecases_test

import (
	"slices"
	"testing"

	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
)

func TestSyncSkillsAsksAboutTheCopiesTheUserChanged(t *testing.T) {
	for _, c := range []struct {
		name    string
		replace bool
		want    app.SyncSkillsResult
		alpha   string // what the catalog's alpha still is
	}{
		{"no", false, app.SyncSkillsResult{Copied: 3, Skipped: 2, Targets: 2}, asInstalled},
		{"yes", true, app.SyncSkillsResult{Copied: 4, Targets: 2}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := edited{store{}, []string{"catalog/alpha", "codex/beta"}}
			for dir, owner := range map[string]skills.Owner{"catalog": skills.Builtin, "claude": skills.Managed, "codex": skills.Managed} {
				for _, name := range []string{"alpha", "beta"} {
					files.put(dir, name, owner)
					if err := files.Record(dir, name); err != nil {
						t.Fatal(err)
					}
				}
			}
			var asked []string
			result, err := app.NewSyncSkillsUseCase(skillDirs{}, files, shipped("alpha", "beta")).Execute(func(name, target string) (bool, error) {
				asked = append(asked, target+"/"+name)
				return c.replace, nil
			})
			if err != nil || result != c.want {
				t.Errorf("result = %+v, err = %v, want %+v", result, err, c.want)
			}
			if !slices.Equal(asked, files.paths) {
				t.Errorf("asked about %v, want %v", asked, files.paths)
			}
			// The fake's put leaves no fingerprint, so one that has it was kept.
			if got := files.store["catalog"]["alpha"].Installed; got != c.alpha {
				t.Errorf("the catalog's alpha is from %q, want %q", got, c.alpha)
			}
		})
	}
}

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
