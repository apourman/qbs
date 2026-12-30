package data_test

import (
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestReleasesAreTheTagsOfTheProjectItself(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"app/a.txt": "a", "app/inside/b.txt": "b"})
	code := filepath.Join(folder, "app")
	git := func(at string, args ...string) {
		t.Setenv("GIT_COMMITTER_DATE", at)
		machine.Git(t, code, append([]string{"-c", "user.name=Sam", "-c", "user.email=sam@example.com"}, args...)...)
	}
	git("2026-12-01T10:00:00Z", "init", "-q")
	git("2026-12-01T10:00:00Z", "add", "-A")
	git("2026-12-01T10:00:00Z", "commit", "-qm", "Not what went out")
	git("2026-12-01T10:00:00Z", "tag", "v1")
	git("2026-12-05T10:00:00Z", "tag", "-a", "v2", "-m", "Cranes")
	got, err := data.Tags{}.Releases(overview.Project{Name: "app", Dir: code})
	if err != nil || len(got) != 2 || got[0].Name != "v2" || got[0].About != "Cranes" || got[0].At.UTC().Day() != 5 || got[1].Name != "v1" || got[1].About != "" {
		t.Errorf("released %+v, %v", got, err)
	}
	if inside, err := (data.Tags{}).Releases(overview.Project{Dir: filepath.Join(code, "inside")}); err != nil || len(inside) != 0 {
		t.Errorf("a folder without a repository of its own has %+v, %v", inside, err)
	}
	// Your own notes have no folder of code. Git must not answer for the one that qbs runs in.
	t.Chdir(code)
	if none, err := (data.Tags{}).Releases(overview.Project{Name: overview.Loose}); err != nil || len(none) != 0 {
		t.Errorf("notes without code have %+v, %v", none, err)
	}
}
