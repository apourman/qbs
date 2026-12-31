package usecases_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// there is a server with the notes of another computer, in the repository called has.
type there struct {
	has      string
	branches []string
	fails    error
	asked    []string
}

func (s *there) Where() (string, bool, error) { return "https://example.com", false, nil }
func (s *there) Find(name string) (string, error) {
	s.asked = append(s.asked, name)
	if name != s.has {
		return "", fs.ErrNotExist
	}
	return "me/" + name, nil
}
func (s *there) Branches(context.Context, string, string) (all []shared.SavedBranch, err error) {
	for _, name := range s.branches {
		all = append(all, shared.SavedBranch{Name: name})
	}
	return all, s.fails
}
func (s *there) Bring(context.Context, string, string, string, string) (string, error) {
	return "abc", s.fails
}

// silent is one that is not connected.
type silent struct{ there }

func (*silent) Where() (string, bool, error) { return "", false, nil }

type restores struct{ versions bool }

func (r restores) PutBack(_ string, bring func(string) (string, error)) (notes.PutBack, error) {
	commit, err := bring("/versions")
	return notes.PutBack{Commit: commit, Files: 1, Versions: r.versions}, err
}

const one, other, own = "box-0123456789ab", "loose-0123456789ab", "main"

func TestListSavedNotesFindsThoseOfAnyComputer(t *testing.T) {
	here := &notesCopy{project: "box", sent: map[notes.SavingPlace]notes.Sent{notes.OnGitHub: {Server: "https://example.com", Repository: "me/qbs-notes", Branch: one}}}
	for name, c := range map[string]struct {
		server   *there
		named    string
		found    int
		has      string
		problem  bool
		askedFor string
	}{
		"in the usual repository":   {&there{has: notes.SavedNotes, branches: []string{one, other, own}}, "", 2, "me/qbs-notes", false, notes.SavedNotes},
		"in one that the user says": {&there{has: "mine", branches: []string{one}}, "mine", 1, "me/mine", false, "mine"},
		"in none":                   {&there{has: "mine"}, "", 0, "", false, notes.SavedNotes},
		"that it does not give":     {&there{has: notes.SavedNotes, fails: errors.New("no")}, "", 0, "me/qbs-notes", true, notes.SavedNotes},
	} {
		got, err := app.NewListSavedNotesUseCase(notesCopies{here}, map[notes.SavingPlace]notes.SavedThere{notes.OnGitHub: c.server, notes.InForgejo: &silent{}}, targets{}).Execute(t.Context(), c.named)
		if err != nil || len(got) != 1 || len(got[0].Branches) != c.found || got[0].Repository != c.has || (got[0].Problem != "") != c.problem || c.server.asked[0] != c.askedFor {
			t.Errorf("%s: %+v, %v, asked for %v", name, got, err, c.server.asked)
			continue
		}
		for _, branch := range got[0].Branches {
			if want := branch.Name == one && c.has == "me/qbs-notes"; branch.Here != want {
				t.Errorf("%s: %+v", name, branch)
			}
		}
	}
}

func TestPutNotesBackGoesOnInTheBranchOnlyWithItsVersions(t *testing.T) {
	for name, c := range map[string]struct {
		in       app.PutNotesBackInput
		versions bool
		refusal  notes.Refusal
		branch   string
	}{
		"with its versions":            {app.PutNotesBackInput{Project: "box", Place: notes.OnGitHub, Repository: "me/qbs-notes", Branch: one}, true, "", one},
		"beside those that there were": {app.PutNotesBackInput{Project: "box", Place: notes.OnGitHub, Repository: "me/qbs-notes", Branch: one}, false, "", ""},
		"from a branch of the user's":  {app.PutNotesBackInput{Project: "box", Place: notes.OnGitHub, Repository: "me/qbs-notes", Branch: own}, true, notes.NoSuchBranch, ""},
		"from nowhere":                 {app.PutNotesBackInput{Project: "box", Place: notes.OnGitHub, Repository: "me/other", Branch: one}, true, notes.NoSuchRepository, ""},
	} {
		box := &notesCopy{project: "box"}
		got, err := app.NewPutNotesBackUseCase(restores{c.versions}, notesCopies{box}, map[notes.SavingPlace]notes.SavedThere{notes.OnGitHub: &there{has: notes.SavedNotes}}).Execute(t.Context(), c.in)
		if sent := box.sent[notes.OnGitHub]; err != nil || got.Refusal != c.refusal || sent.Branch != c.branch || c.branch != "" && (sent.Commit != "abc" || sent.Of != "abc") {
			t.Errorf("%s: %+v, %v, then %+v", name, got, err, sent)
		}
	}
}
