package usecases_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	keeping "github.com/apourman/qbs/core/notes/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

type (
	shelved []making.Shelved
	saved   []keeping.SavedPlaceThere
)

func (s shelved) Execute() []making.Shelved { return s }
func (s saved) Execute(context.Context, string) ([]keeping.SavedPlaceThere, error) {
	return s, nil
}

func TestLookingForCopiesPutsCodeAndNotesTogether(t *testing.T) {
	repository := func(name string, here bool) making.RepositoryThere {
		return making.RepositoryThere{Repository: projects.Repository{Name: "me/" + name, Address: "at/" + name}, Project: name, Here: here}
	}
	branch := func(start string, day int, here bool) keeping.SavedNotesThere {
		return keeping.SavedNotesThere{SavedBranch: shared.SavedBranch{Name: start + "-0123456789ab", At: time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC)}, Start: start, Here: here}
	}
	there, err := workflows.NewLookForCopiesUseCase(
		shelved{{Server: "Forgejo", Repositories: []making.RepositoryThere{repository("lamp", true)}},
			{Server: "GitHub", Repositories: []making.RepositoryThere{repository("boat", false), repository("my-notes", false), repository("other", false)}}},
		saved{{Place: notes.OnGitHub, Repository: "me/my-notes", Branches: []keeping.SavedNotesThere{branch("lamp", 3, true), branch("boat", 1, false), branch("boat", 9, false), branch("lost", 2, false), branch(notes.Loose, 4, false)}}},
	).Execute(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range there.Projects {
		line := p.Name + " " + p.Address
		if p.Here {
			line += " here"
		}
		for _, n := range p.Notes {
			line += n.At.Format(" 2")
		}
		got = append(got, line)
	}
	want := []string{"lamp at/lamp here 3", "boat at/boat 9 1", "other at/other", "lost  2", "  here 4"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// coming stands in for what brings a project back, and notes the order.
type coming struct{ bringing }

type (
	bringIn  struct{ *coming }
	newHome  struct{ *coming }
	newCode  struct{ *coming }
	putNotes struct{ *coming }
	saveCode struct{ *coming }
)

func (c bringIn) Execute(in workflows.BringInProjectInput) workflows.BroughtInProject {
	if c.refusal != "" || c.step("bring "+in.From) != nil {
		return workflows.BroughtInProject{Refusal: c.refusal}
	}
	if !in.Then(in.Name, "/"+in.Name) {
		return workflows.BroughtInProject{}
	}
	return workflows.BroughtInProject{Name: in.Name, Code: making.BroughtCode{CodeBrought: projects.CodeBrought{Small: 2}}}
}
func (c newHome) Execute(p projects.NewProject) (making.MadeHome, error) {
	return making.MadeHome{Refusal: c.refusal}, c.step("home")
}
func (c newCode) Execute(p projects.NewProject) (string, error) {
	return "/" + p.Slug(), c.step("code")
}
func (c putNotes) Execute(_ context.Context, in keeping.PutNotesBackInput) (notes.PutBack, error) {
	return notes.PutBack{Files: 2}, c.step("notes of " + in.Project)
}
func (c saveCode) Execute(_ context.Context, in making.SaveProjectInput) (making.SavedProject, error) {
	if !in.Moves {
		return making.SavedProject{}, errors.New("its origin is elsewhere")
	}
	return making.SavedProject{Left: projects.LargeLeft{Away: 3}}, c.step("save " + in.Dir)
}

func TestBringingBackDoesWhatIsNotHereYet(t *testing.T) {
	for name, c := range map[string]struct {
		in             workflows.BringBackInput
		refusal, fails string
		did            []string
		done           bool
	}{
		"code and notes":           {workflows.BringBackInput{Name: "box", Address: "at/box", Branch: "b", Home: true}, "", "", []string{"bring at/box", "notes of box", "save /box"}, true},
		"code that stays there":    {workflows.BringBackInput{Name: "box", Address: "at/box", Branch: "b"}, "", "", []string{"bring at/box", "notes of box"}, true},
		"code without notes":       {workflows.BringBackInput{Name: "box", Address: "at/box"}, "", "", []string{"bring at/box"}, true},
		"notes without code":       {workflows.BringBackInput{Name: "Box", Branch: "b", Home: true}, "", "", []string{"home", "code", "restore", "memories", "notes of box"}, true},
		"notes for what is here":   {workflows.BringBackInput{Name: "box", Address: "at/box", Here: true, Branch: "b", Home: true}, "", "", []string{"notes of box"}, true},
		"the notes of no project":  {workflows.BringBackInput{Branch: "b"}, "", "", []string{"notes of "}, true},
		"a name that is taken":     {workflows.BringBackInput{Name: "box", Address: "at/box", Branch: "b"}, "taken", "", nil, false},
		"code that does not come":  {workflows.BringBackInput{Name: "box", Address: "at/box", Branch: "b"}, "", "bring at/box", []string{"bring at/box"}, false},
		"notes that do not come":   {workflows.BringBackInput{Name: "box", Address: "at/box", Branch: "b", Home: true}, "", "notes of box", []string{"bring at/box", "notes of box"}, false},
		"a Forgejo that is silent": {workflows.BringBackInput{Name: "box", Address: "at/box", Home: true}, "", "save /box", []string{"bring at/box", "save /box"}, false},
	} {
		at := &coming{bringing{refusal: c.refusal, fails: c.fails}}
		c.in.Report = func(workflows.Step) {}
		done := workflows.NewBringBackUseCase(bringIn{at}, newHome{at}, newCode{at}, memory{&at.bringing}, restore{&at.bringing}, putNotes{at}, saveCode{at}).Execute(t.Context(), c.in)
		if !slices.Equal(at.did, c.did) || done.Done != c.done || done.Refusal != c.refusal {
			t.Errorf("%s: did %s, %+v", name, strings.Join(at.did, ", "), done)
		}
		// It says which large files did not come, and which its new home lacks.
		if name == "code and notes" && (done.Small != 2 || done.Left.Away != 3) {
			t.Errorf("%s: of the large files it says %+v", name, done)
		}
	}
}
