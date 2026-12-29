package usecases_test

import (
	"reflect"
	"testing"

	shared "github.com/apourman/qbs/core/shared/domain"
	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
)

// importMine leaves the skill mine as qbs skills import does.
func importMine(s store) {
	s.put("catalog", "mine", skills.User)
	for _, tool := range []string{"claude", "codex"} {
		s.put(tool, "mine", skills.Managed)
	}
}

func TestCompareSkills(t *testing.T) {
	current := shared.Part{Installed: true}
	behind := shared.Part{Installed: true, Behind: true}
	// Each starts with alpha and beta as qbs sync leaves them.
	for name, c := range map[string]struct {
		change func(store)
		edited []string
		newer  bool // qbs ships newer ones
		want   shared.Part
	}{
		"as installed": {want: current},
		"older":        {newer: true, want: behind},
		"never installed": {change: func(s store) {
			clear(s)
			s.put("catalog", "mine", skills.User)
			s.put("claude", "mine", skills.Managed)
		}, want: shared.Part{}},
		"one the user imported alone": {change: func(s store) {
			clear(s)
			s.put("catalog", "alpha", skills.User)
			s.put("claude", "alpha", skills.Managed)
		}, newer: true, want: shared.Part{}},
		"missing from the catalog": {change: func(s store) { delete(s["catalog"], "beta") }, want: behind},
		"missing from a tool":      {change: func(s store) { delete(s["codex"], "beta") }, want: behind},
		"one to retire":            {change: func(s store) { s.put("catalog", "retired", skills.Builtin) }, want: behind},
		"one to retire, changed in a tool": {change: func(s store) {
			s.put("catalog", "retired", skills.Builtin)
			s.put("claude", "retired", skills.Managed)
		}, edited: []string{"claude/retired"}, want: shared.Part{Installed: true, Behind: true, Changed: []string{"retired"}}},
		"changed in a tool": {edited: []string{"codex/beta"}, want: shared.Part{Installed: true, Changed: []string{"beta"}}},
		"changed in both tools": {edited: []string{"claude/beta", "codex/beta"}, newer: true,
			want: shared.Part{Installed: true, Behind: true, Changed: []string{"beta"}}},
		"all changed in the catalog": {edited: []string{"catalog/alpha", "catalog/beta"}, newer: true,
			want: shared.Part{Installed: true, Changed: []string{"alpha", "beta"}}},
		"the user's own in a tool": {change: func(s store) { s.put("codex", "beta", skills.User) }, want: current},
		// qbs sync put a copy of each in the tools' folders, so a change there is named. The one
		// in the catalog is the user's own.
		"the user's own imported": {change: func(s store) {
			s.put("catalog", "beta", skills.User)
			delete(s["codex"], "beta")
		}, edited: []string{"catalog/beta", "claude/beta"}, want: shared.Part{Installed: true, Changed: []string{"beta"}}},
		// It came from a tool's folder, and still has the mark of a copy there.
		"a copy imported again": {change: func(s store) { s.put("catalog", "beta", skills.Managed) }, edited: []string{"claude/beta"},
			want: shared.Part{Installed: true, Changed: []string{"beta"}}},
		"an imported one changed in both tools": {change: importMine, edited: []string{"claude/mine", "codex/mine"}, newer: true,
			want: shared.Part{Installed: true, Behind: true, Changed: []string{"mine"}}},
		"an imported one changed, and no other": {change: func(s store) {
			clear(s)
			importMine(s)
		}, edited: []string{"claude/mine"}, newer: true, want: shared.Part{Changed: []string{"mine"}}},
	} {
		t.Run(name, func(t *testing.T) {
			files := store{}
			for dir, owner := range map[string]skills.Owner{"catalog": skills.Builtin, "claude": skills.Managed, "codex": skills.Managed} {
				for _, name := range []string{"alpha", "beta"} {
					files.put(dir, name, owner)
					if err := files.Record(dir, name); err != nil {
						t.Fatal(err)
					}
				}
			}
			if c.change != nil {
				c.change(files)
			}
			kept := skills.Store(edited{files, c.edited})
			if c.newer {
				kept = newer{edited{files, c.edited}}
			}
			got, err := app.NewCompareSkillsUseCase(skillDirs{}, kept, shipped("alpha", "beta")).Execute()
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, %v, want %+v", got, err, c.want)
			}
		})
	}
}
