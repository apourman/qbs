package usecases_test

import (
	"errors"
	uc "github.com/apourman/qbs/core/overview/usecases"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
)

type fakeStore struct {
	notes map[string][]overview.Note
	err   error
	// removed holds what the user took off the list.
	removed map[string]bool
	// asked gets the project and path of each note or file that is asked for.
	asked *[]string
}

func (f fakeStore) Projects() ([]overview.Project, error) {
	return []overview.Project{{Name: "a", Removed: f.removed["a"]}, {Name: "b", Removed: f.removed["b"]}, {Name: "empty"}}, nil
}
func (f fakeStore) Remove(name string) error  { f.removed[name] = true; return nil }
func (f fakeStore) Restore(name string) error { delete(f.removed, name); return nil }
func (f fakeStore) Notes(p overview.Project) ([]overview.Note, error) {
	if p.Name == "b" {
		return f.notes["b"], f.err
	}
	return f.notes[p.Name], nil
}
func (f fakeStore) Note(p overview.Project, path string) (overview.Note, error) {
	f.ask(p, path)
	return overview.Note{}, nil
}
func (f fakeStore) Open(p overview.Project, path string) (fs.File, error) {
	f.ask(p, path)
	return nil, nil
}
func (f fakeStore) ask(p overview.Project, path string) {
	if f.asked != nil {
		*f.asked = append(*f.asked, p.Name+"/"+path)
	}
}

func (fakeStore) Profile(p overview.Project) overview.Profile {
	return overview.Profile{About: "about " + p.Name}
}

type fakeSaving []overview.Saved

func (f fakeSaving) Saved() []overview.Saved { return slices.Clone(f) }

type fakeWork map[string][]overview.Item

func (f fakeWork) Items(p overview.Project) ([]overview.Item, error) { return f[p.Name], nil }

// partWork reads item 1 and cannot read the rest.
type partWork struct{}

func (partWork) Items(overview.Project) ([]overview.Item, error) {
	return []overview.Item{{ID: "1"}}, errors.New("2.md is left out")
}

func TestAnItemOpensBesideOneThatCannotBeRead(t *testing.T) {
	readItem := uc.NewReadItemUseCase(fakeStore{}, partWork{})
	if item, err := readItem.Execute(uc.ReadItemInput{Project: "a", ID: "1"}); err != nil || item.ID != "1" {
		t.Errorf("item 1 = %+v, %v", item, err)
	}
	// The one that cannot be read may be the one asked for, so say why.
	if _, err := readItem.Execute(uc.ReadItemInput{Project: "a", ID: "2"}); err == nil || err.Error() != "2.md is left out" {
		t.Errorf("item 2: %v", err)
	}
}

func names(found uc.Found) (items, notes string) {
	var i, n []string
	for _, item := range found.Items {
		i = append(i, item.Project+item.ID)
	}
	for _, note := range found.Notes {
		n = append(n, note.Project+"/"+note.Path)
	}
	return strings.Join(i, " "), strings.Join(n, " ")
}

func TestShowOverviewListsAllProjectsNewestFirst(t *testing.T) {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	store := fakeStore{err: errors.New("b/x.md: denied\nb/y.md: denied"), notes: map[string][]overview.Note{
		"a": {{Project: "a", Path: "old", Changed: day, Text: "secret"}, {Project: "a", Path: "ticket", Kind: overview.Ticket}},
		"b": {{Project: "b", Path: "new", Changed: day.Add(time.Hour)}},
	}}
	work := fakeWork{
		"a": {{Project: "a", ID: "1", Created: "2026-12-01", Text: "Long"}, {Project: "a", ID: "2", Created: "2026-12-03", Status: "doing", Text: "Long"}},
		"b": {{Project: "b", ID: "1", Created: "2026-12-02"}},
	}
	all, err := uc.NewShowOverviewUseCase(store, work, fakeSaving{{Folder: "/notes", At: time.Now().Add(-6 * 24 * time.Hour), Problem: "full"}, {Folder: "/older", At: time.Now().Add(-8 * 24 * time.Hour)}}).Execute()
	if err != nil {
		t.Fatal(err)
	}
	items, notes := names(uc.Found{Items: all.Items, Notes: all.Notes})
	if items != "a2 b1 a1" || notes != "b/new a/old" {
		t.Errorf("got items %q and notes %q", items, notes)
	}
	if all.Items[0].Text != "" || all.Notes[1].Text != "" {
		t.Errorf("text is listed: %+v", all)
	}
	if len(all.Projects) != 2 || all.Projects[1].About != "about b" {
		t.Errorf("projects = %+v, want a and b with their profiles", all.Projects)
	}
	if len(all.Saved) != 2 || all.Saved[0].Problem != "full" || all.Saved[0].Old || !all.Saved[1].Old {
		t.Errorf("Saved = %v", all.Saved)
	}
	if all, _ := uc.NewShowOverviewUseCase(store, work, fakeSaving{}).Execute(); len(all.Saved) != 0 {
		t.Errorf("Saved without an automatic save = %v", all.Saved)
	}
	if all.Problem == nil || all.Problem.Error() != "b: b/x.md: denied\nb: b/y.md: denied" {
		t.Errorf("Problem = %v", all.Problem)
	}
}

// homes has the projects new and gone with an empty home for their notes, and folder without one.
type homes struct{ fakeStore }

func (homes) Projects() ([]overview.Project, error) {
	return []overview.Project{{Name: "folder"}, {Name: "gone", Apart: true, Removed: true}, {Name: "new", Apart: true}}, nil
}

func TestAProjectWithAnEmptyHomeForItsNotesIsListed(t *testing.T) {
	all, err := uc.NewShowOverviewUseCase(homes{}, fakeWork{}, fakeSaving{}).Execute()
	if err != nil || len(all.Projects) != 1 || all.Projects[0].Name != "new" || !all.Projects[0].Empty || all.Projects[0].About != "about new" {
		t.Errorf("%+v, %v, want only new, as an empty one", all, err)
	}
}

func TestARemovedProjectIsOnlyNamedUntilItIsRestored(t *testing.T) {
	store := fakeStore{removed: map[string]bool{}, notes: map[string][]overview.Note{"a": {{Project: "a", Path: "horse"}}, "b": {{Project: "b", Path: "horse"}}}}
	work := fakeWork{"a": {{Project: "a", ID: "1", Title: "horse"}}, "b": {{Project: "b", ID: "1", Title: "horse"}}}
	shows := func(when, listed, removed string) {
		t.Helper()
		all, err := uc.NewShowOverviewUseCase(store, work, fakeSaving{}).Execute()
		if err != nil {
			t.Fatal(err)
		}
		found, err := uc.NewSearchEverythingUseCase(store, work).Execute("horse")
		if err != nil {
			t.Fatal(err)
		}
		var projects []string
		for _, project := range all.Projects {
			projects = append(projects, project.Name)
		}
		on, err := uc.NewListProjectsUseCase(store).Execute()
		named := ""
		for _, p := range on {
			named += p.Name + " "
		}
		if err != nil || named != listed+" empty " {
			t.Errorf("%s: the list has %q, %v", when, named, err)
		}
		items, _ := names(uc.Found{Items: all.Items, Notes: all.Notes})
		matched, _ := names(found)
		if got := strings.Join(projects, " "); got != listed || strings.Join(all.Removed, " ") != removed || strings.ReplaceAll(items, "1", "") != listed || strings.ReplaceAll(matched, "1", "") != listed || len(all.Notes) != len(projects) || len(found.Notes) != len(projects) {
			t.Errorf("%s: %+v, and found %+v", when, all, found)
		}
	}
	removeProject := uc.NewRemoveProjectUseCase(store)
	if err := removeProject.Execute("a"); err != nil {
		t.Fatal(err)
	}
	shows("removed", "b", "a")
	if err := removeProject.Execute("nothing"); !errors.Is(err, fs.ErrNotExist) || store.removed["nothing"] {
		t.Errorf("removing what is not there: %v", err)
	}
	restoreProject := uc.NewRestoreProjectUseCase(store)
	if err := restoreProject.Execute("a"); err != nil {
		t.Fatal(err)
	}
	shows("restored", "a b", "")
}

func TestSearchPutsUnfinishedWorkThenTitlesFirst(t *testing.T) {
	store := fakeStore{notes: map[string][]overview.Note{
		"a": {{Project: "a", Path: "ticket", Title: "horse", Kind: overview.Ticket}, {Project: "a", Path: "body", Text: "a horse"}},
		"b": {{Project: "b", Path: "title", Title: "Horse"}},
	}}
	work := fakeWork{
		"a": {{Project: "a", ID: "1", Title: "horse", Status: "done"}, {Project: "a", ID: "2", Text: "horse", Status: "open"}},
		"b": {{Project: "b", ID: "3", Title: "horse", Status: "open"}, {Project: "b", ID: "4", Title: "cow"}},
	}
	found, err := uc.NewSearchEverythingUseCase(store, work).Execute("horse")
	if err != nil {
		t.Fatal(err)
	}
	if items, notes := names(found); items != "b3 a2 a1" || notes != "b/title a/body a/ticket" {
		t.Errorf("got items %q and notes %q", items, notes)
	}
}

func TestNotesOfNoProjectAreListedApartAndFoundByTheirPath(t *testing.T) {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	store := fakeStore{asked: &[]string{}, notes: map[string][]overview.Note{overview.Loose: {
		{Project: overview.Loose, Path: "Ideas/old.md", Changed: day, Text: "secret"},
		{Project: overview.Loose, Path: "new.md", Changed: day.Add(time.Hour)},
	}}}
	all, err := uc.NewShowOverviewUseCase(store, fakeWork{}, fakeSaving{}).Execute()
	if err != nil {
		t.Fatal(err)
	}
	if _, loose := names(uc.Found{Notes: all.Loose}); loose != ":notes/new.md :notes/Ideas/old.md" || all.Loose[1].Text != "" {
		t.Errorf("loose notes = %+v", all.Loose)
	}
	if len(all.Projects) != 0 || len(all.Notes) != 0 {
		t.Errorf("they are a project's: %+v", all)
	}

	searchEverything := uc.NewSearchEverythingUseCase(store, fakeWork{})
	for query, want := range map[string]string{"ideas": ":notes/Ideas/old.md", "secret": ":notes/Ideas/old.md", "notes": ""} {
		found, err := searchEverything.Execute(query)
		if _, notes := names(found); err != nil || notes != want {
			t.Errorf("%q found %q %v, want %q", query, notes, err, want)
		}
	}

	// No project is called that, and none has to be for them to be read.
	if _, err := uc.NewReadNoteUseCase(store).Execute(uc.ReadNoteInput{Project: overview.Loose, Path: "new.md"}); err != nil {
		t.Error(err)
	}
	if _, err := uc.NewOpenFileUseCase(store).Execute(uc.OpenFileInput{Project: overview.Loose, Path: "pic.png"}); err != nil {
		t.Error(err)
	}
	if got := strings.Join(*store.asked, " "); got != ":notes/new.md :notes/pic.png" {
		t.Errorf("asked for %q", got)
	}
}
