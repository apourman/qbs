package usecases_test

import (
	"context"
	"errors"
	"testing"

	projects "github.com/apourman/qbs/qbs/projects/domain"
	making "github.com/apourman/qbs/qbs/projects/usecases"
)

type settings struct {
	now    projects.Settings
	broken error
}

func (s *settings) Settings() (projects.Settings, error) { return s.now, s.broken }
func (s *settings) Save(now projects.Settings) error {
	s.now = now
	return nil
}

type git struct{ author projects.Author }

func (g *git) Author() (projects.Author, error) { return g.author, nil }
func (g *git) SetAuthor(a projects.Author) error {
	g.author = a
	return nil
}

func TestShowSetupGuessesWhereTheCodeLives(t *testing.T) {
	missing, broken := projects.NotConnected("none"), errors.New("no answer")
	for name, c := range map[string]struct {
		chosen projects.CodeHome
		forge  host
		want   projects.CodeHome
		broken bool
	}{
		"nothing connected":       {"", host{away: missing}, projects.OnGitHub, false},
		"a server":                {"", host{address: "https://forge"}, projects.OnServer, false},
		"a server without token":  {"", host{away: missing, address: "https://forge"}, projects.OnServer, false},
		"a server that went away": {"", host{away: broken}, projects.OnServer, true},
		"what the user chose":     {projects.OnlyHere, host{address: "https://forge"}, projects.OnlyHere, false},
	} {
		got := making.NewShowSetupUseCase(&disk{}, &settings{now: projects.Settings{Code: c.chosen}}, &git{}, &c.forge, &host{}).Execute()
		if got.Code != c.want || got.Chosen != (c.chosen != "") || got.Forgejo.Broken != c.broken {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestSetupKeepsWhatWasThereWhenItRefuses(t *testing.T) {
	was := projects.Settings{Code: projects.OnServer, Notes: "/notes"}
	kept := &settings{now: was}
	choose, changeNotesFolder := making.NewChooseCodeHomeUseCase(kept), making.NewChangeNotesFolderUseCase(&disk{}, kept)
	if refusal, err := choose.Execute("elsewhere"); refusal == "" || err != nil || kept.now != was {
		t.Errorf("an unknown place: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := changeNotesFolder.Execute("/repos/"); refusal == "" || err != nil || kept.now != was {
		t.Errorf("the code folder: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := changeNotesFolder.Execute("/locked"); refusal == "" || err != nil || kept.now != was {
		t.Errorf("a folder qbs cannot write in: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := changeNotesFolder.Execute("/new/"); refusal != "" || err != nil || kept.now != (projects.Settings{Code: projects.OnServer, Notes: "/new"}) {
		t.Errorf("another folder: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := choose.Execute(projects.OnlyHere); refusal != "" || err != nil || kept.now != (projects.Settings{Code: projects.OnlyHere, Notes: "/new"}) {
		t.Errorf("another place: %q, %v, %+v", refusal, err, kept.now)
	}

	kept.broken = errors.New("half a file")
	if _, err := choose.Execute(projects.OnServer); err == nil || kept.now.Code != projects.OnlyHere {
		t.Error("it wrote over choices it could not read")
	}

	names := &git{author: projects.Author{Name: "Sam", Email: "a@b"}}
	if refusal, err := making.NewNameAuthorUseCase(names).Execute(projects.Author{Name: "Kim"}); refusal == "" || err != nil || names.author.Name != "Sam" {
		t.Errorf("a name without email: %q, %v, %+v", refusal, err, names.author)
	}
}

func TestShowSetupSaysWhatWouldMendForgejo(t *testing.T) {
	for name, c := range map[string]struct {
		away     error
		nearby   string
		newToken bool
	}{
		"connected":         {nil, "", false},
		"not connected":     {projects.NotConnected("none"), "here", false},
		"a token that died": {projects.NeedsToken("refused"), "here", true},
		"no answer":         {errors.New("no answer"), "here", false},
	} {
		got := making.NewShowSetupUseCase(&disk{}, &settings{}, &git{}, &host{away: c.away}, &host{}).Execute()
		if got.Nearby.Address != c.nearby || got.Forgejo.NewToken != c.newToken {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

type signIn struct {
	kept   projects.Login
	refuse error
}

func (s *signIn) Try(projects.Login) error { return s.refuse }
func (s *signIn) Save(login projects.Login) error {
	s.kept = login
	return nil
}
func (s *signIn) Forget() error {
	s.kept.Token = ""
	return nil
}

func TestConnectForgejoKeepsOnlyWhatWorks(t *testing.T) {
	was, now := projects.Login{Address: "https://old", Token: "old"}, projects.Login{Address: " https://new/ ", Token: " new\n"}
	kept := &signIn{kept: was, refuse: errors.New("no such token")}
	connect := making.NewConnectForgejoUseCase(kept)
	if refusal, err := connect.Execute(now); refusal != "no such token" || err != nil || kept.kept != was {
		t.Errorf("a token that does not work: %q, %v, %+v", refusal, err, kept.kept)
	}
	kept.refuse = nil
	if refusal, err := connect.Execute(projects.Login{Address: "http://new", Token: "new"}); refusal == "" || err != nil || kept.kept != was {
		t.Errorf("an address others can listen to: %q, %v, %+v", refusal, err, kept.kept)
	}
	if refusal, err := connect.Execute(now); refusal != "" || err != nil || kept.kept != (projects.Login{Address: "https://new", Token: "new"}) {
		t.Errorf("one that works: %q, %v, %+v", refusal, err, kept.kept)
	}
}

type gitHub struct {
	account string
	refuses error
}

func (g *gitHub) SignedIn() (string, error) {
	if g.account == "" {
		return "", errors.New("nobody")
	}
	return g.account, nil
}
func (g *gitHub) SignIn(_ context.Context, show func(string)) error {
	show("CODE")
	return g.refuses
}

func TestSignInToGitHubAsksOnlyWhoIsNotSignedIn(t *testing.T) {
	for name, c := range map[string]struct {
		github          gitHub
		refusal, showed string
	}{
		"signed in":     {gitHub{account: "me"}, "", ""},
		"not signed in": {gitHub{}, "", "CODE"},
		"who says no":   {gitHub{refuses: errors.New("no")}, "no", "CODE"},
	} {
		showed := ""
		refusal := making.NewSignInToGitHubUseCase(&c.github).Execute(making.SignInToGitHubInput{Waiting: t.Context(), ShowCode: func(code string) { showed = code }})
		if refusal != c.refusal || showed != c.showed {
			t.Errorf("%s: refusal %q, showed %q", name, refusal, showed)
		}
	}
}

func TestUseGitHubKeepsTheOtherChoices(t *testing.T) {
	was := projects.Settings{Code: projects.OnServer, Notes: "/notes"}
	kept := &settings{now: was}
	use := making.NewUseGitHubUseCase(kept)
	if err := use.Execute(false); err != nil || kept.now != (projects.Settings{Code: projects.OnServer, Notes: "/notes", NoGitHub: true}) {
		t.Errorf("disconnected: %v, %+v", err, kept.now)
	}
	if err := use.Execute(true); err != nil || kept.now != was {
		t.Errorf("connected: %v, %+v", err, kept.now)
	}
	kept.broken = errors.New("half a file")
	if err := use.Execute(false); err == nil || kept.now != was {
		t.Error("it wrote over choices it could not read")
	}
}
