package usecases_test

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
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

// bundled is the Forgejo that comes with qbs.
type bundled struct {
	address  string
	possible bool
}

func (b bundled) Address() string { return b.address }
func (b bundled) Possible() bool  { return b.possible }

// git has the user's own settings in author, and in folder those made for the code
// folder of the fake disk.
type git struct{ author, folder projects.Author }

func (g *git) Author(folder string) (projects.Author, error) {
	author := g.author
	if folder == machine.Rooted("/repos") {
		author.Name, author.Email = cmp.Or(g.folder.Name, author.Name), cmp.Or(g.folder.Email, author.Email)
	}
	return author, nil
}
func (g *git) FolderAuthor(folder string) (projects.Author, error) {
	if folder == machine.Rooted("/repos") {
		return g.folder, nil
	}
	return projects.Author{}, nil
}
func (g *git) SetAuthor(a projects.Author) error {
	g.author.Name, g.author.Email = cmp.Or(a.Name, g.author.Name), cmp.Or(a.Email, g.author.Email)
	return nil
}

func TestShowSetupGuessesWhereTheCodeLives(t *testing.T) {
	missing, broken := projects.NotConnected("none"), errors.New("no answer")
	own := "http://127.0.0.1:25000"
	for name, c := range map[string]struct {
		chosen projects.CodeHome
		forge  host
		qbs    bundled
		want   projects.CodeHome
		broken bool
	}{
		"nothing connected":                      {"", host{away: missing}, bundled{possible: true}, projects.WithQbs, false},
		"a computer that cannot run qbs's":       {"", host{away: missing}, bundled{}, projects.OnGitHub, false},
		"a server":                               {"", host{address: "https://forge"}, bundled{possible: true}, projects.OnServer, false},
		"a server without token":                 {"", host{away: missing, address: "https://forge"}, bundled{possible: true}, projects.OnServer, false},
		"a server that went away":                {"", host{away: broken}, bundled{possible: true}, projects.OnServer, true},
		"the one with qbs, connected":            {"", host{address: own}, bundled{own, true}, projects.WithQbs, false},
		"the one with qbs, turned off":           {"", host{away: missing, address: own}, bundled{own, true}, projects.WithQbs, false},
		"the one with qbs, which does not start": {"", host{away: broken, address: own}, bundled{own, true}, projects.WithQbs, true},
		"what the user chose":                    {projects.OnlyHere, host{address: "https://forge"}, bundled{possible: true}, projects.OnlyHere, false},
	} {
		got := making.NewShowSetupUseCase(&disk{}, &settings{now: projects.Settings{Code: c.chosen}}, &git{}, &c.forge, &host{}, c.qbs, noOwnGit{}).Execute()
		connected := c.qbs.address != "" && c.forge.away == nil
		if got.Code != c.want || got.Chosen != (c.chosen != "") || got.Forgejo.Broken != c.broken || got.Bundled != (making.Bundled{Possible: c.qbs.possible, Connected: connected}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestSetupKeepsWhatWasThereWhenItRefuses(t *testing.T) {
	was := projects.Settings{Code: projects.OnServer, Notes: machine.Rooted("/notes")}
	kept := &settings{now: was}
	choose, changeNotesFolder := making.NewChooseCodeHomeUseCase(kept), making.NewChangeNotesFolderUseCase(&disk{}, kept)
	if refusal, err := choose.Execute("elsewhere"); refusal == "" || err != nil || !reflect.DeepEqual(kept.now, was) {
		t.Errorf("an unknown place: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := changeNotesFolder.Execute(machine.Rooted("/repos/")); refusal == "" || err != nil || !reflect.DeepEqual(kept.now, was) {
		t.Errorf("the code folder: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := changeNotesFolder.Execute(machine.Rooted("/locked")); refusal == "" || err != nil || !reflect.DeepEqual(kept.now, was) {
		t.Errorf("a folder qbs cannot write in: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := changeNotesFolder.Execute(machine.Rooted("/new/")); refusal != "" || err != nil || !reflect.DeepEqual(kept.now, projects.Settings{Code: projects.OnServer, Notes: machine.Rooted("/new"), EarlierNotes: []string{machine.Rooted("/notes")}}) {
		t.Errorf("another folder: %q, %v, %+v", refusal, err, kept.now)
	}
	if refusal, err := choose.Execute(projects.OnlyHere); refusal != "" || err != nil || !reflect.DeepEqual(kept.now, projects.Settings{Code: projects.OnlyHere, Notes: machine.Rooted("/new"), EarlierNotes: []string{machine.Rooted("/notes")}}) {
		t.Errorf("another place: %q, %v, %+v", refusal, err, kept.now)
	}

	kept.broken = errors.New("half a file")
	if _, err := choose.Execute(projects.OnServer); err == nil || kept.now.Code != projects.OnlyHere {
		t.Error("it wrote over choices it could not read")
	}

	names := &git{author: projects.Author{Name: "Sam", Email: "a@b"}}
	if refusal, err := making.NewNameAuthorUseCase(&disk{}, names).Execute(projects.Author{Name: "Kim"}); refusal == "" || err != nil || names.author.Name != "Sam" {
		t.Errorf("a name without email: %q, %v, %+v", refusal, err, names.author)
	}
}

func TestSetupLeavesWhatTheCodeFolderHasOfItsOwn(t *testing.T) {
	own := &git{folder: projects.Author{Name: "Sam At Work"}}
	setup := making.NewShowSetupUseCase(&disk{}, &settings{}, own, &host{}, &host{}, bundled{}, noOwnGit{}).Execute()
	if setup.Author.Name != "Sam At Work" {
		t.Errorf("the name of a new project: %+v", setup.Author)
	}
	nameAuthor := making.NewNameAuthorUseCase(&disk{}, own)
	if refusal, err := nameAuthor.Execute(projects.Author{Name: "Kim", Email: "a@b"}); refusal == "" || err != nil || own.author != (projects.Author{}) {
		t.Errorf("another name than the folder's: %q, %v, %+v", refusal, err, own.author)
	}
	if refusal, err := nameAuthor.Execute(projects.Author{Name: "Sam At Work", Email: "a@b"}); refusal != "" || err != nil || own.author != (projects.Author{Email: "a@b"}) {
		t.Errorf("the folder's name and an email: %q, %v, %+v", refusal, err, own.author)
	}
	if refusal, err := nameAuthor.Execute(projects.Author{Name: "Sam At Work", Email: "c@d"}); refusal != "" || err != nil || own.author != (projects.Author{Email: "c@d"}) {
		t.Errorf("another email of the user's own: %q, %v, %+v", refusal, err, own.author)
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
		got := making.NewShowSetupUseCase(&disk{}, &settings{}, &git{}, &host{away: c.away}, &host{}, bundled{}, noOwnGit{}).Execute()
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
	away    error // why nobody is signed in
	refuses error
}

func (g *gitHub) SignedIn() (string, error) { return "me", g.away }
func (g *gitHub) SignIn(_ context.Context, show func(string)) error {
	show("CODE")
	return g.refuses
}

func TestConnectGitHubAsksOnlyWhoIsNotSignedIn(t *testing.T) {
	off := projects.Settings{Code: projects.OnServer, Notes: "/notes", NoGitHub: true}
	nobody, ended, busy := projects.NotConnected("nobody"), projects.NeedsToken("ended"), errors.New("busy")
	for name, c := range map[string]struct {
		github          gitHub
		refusal, showed string
		off             bool
	}{
		"signed in":            {gitHub{}, "", "", false},
		"not signed in":        {gitHub{away: nobody}, "", "CODE", false},
		"no longer accepted":   {gitHub{away: ended}, "", "CODE", false},
		"who says no":          {gitHub{away: nobody, refuses: errors.New("no")}, "no", "CODE", true},
		"when GitHub is busy":  {gitHub{away: busy}, "busy", "", true},
		"without its own tool": {gitHub{away: projects.NotInstalled("")}, projects.NotInstalled("").Error(), "", true},
	} {
		kept, showed := &settings{now: off}, ""
		refusal, err := making.NewConnectGitHubUseCase(&c.github, kept, &sync.Mutex{}).Execute(making.ConnectGitHubInput{
			Waiting: t.Context(), ShowCode: func(code string) { showed = code },
		})
		want := off
		want.NoGitHub = c.off
		if refusal != c.refusal || err != nil || showed != c.showed || !reflect.DeepEqual(kept.now, want) {
			t.Errorf("%s: refusal %q, %v, showed %q, %+v", name, refusal, err, showed, kept.now)
		}
	}
}

func TestConnectGitHubStopsForWhoGaveUp(t *testing.T) {
	was := projects.Settings{NoGitHub: true}
	kept := &settings{now: was}
	waiting, giveUp := context.WithCancel(t.Context())
	giveUp()
	refusal, err := making.NewConnectGitHubUseCase(&gitHub{}, kept, &sync.Mutex{}).Execute(making.ConnectGitHubInput{Waiting: waiting})
	if refusal == "" || err != nil || !reflect.DeepEqual(kept.now, was) {
		t.Errorf("it connected all the same: %q, %v, %+v", refusal, err, kept.now)
	}
}

func TestDisconnectGitHubKeepsTheOtherChoices(t *testing.T) {
	was := projects.Settings{Code: projects.OnServer, Notes: "/notes"}
	kept := &settings{now: was, broken: errors.New("half a file")}
	disconnectGitHub := making.NewDisconnectGitHubUseCase(kept)
	if err := disconnectGitHub.Execute(); err == nil || !reflect.DeepEqual(kept.now, was) {
		t.Error("it wrote over choices it could not read")
	}
	kept.broken = nil
	if err := disconnectGitHub.Execute(); err != nil || !reflect.DeepEqual(kept.now, projects.Settings{Code: projects.OnServer, Notes: "/notes", NoGitHub: true}) {
		t.Errorf("%v, %+v", err, kept.now)
	}
}

// noOwnGit is a computer on which the user has Git.
type noOwnGit struct{}

func (noOwnGit) State() shared.GitState      { return shared.GitState{} }
func (noOwnGit) Bring(context.Context) error { return nil }

func TestTheFirstStartKeepsTheOtherChoices(t *testing.T) {
	s := &settings{now: projects.Settings{Code: projects.WithQbs, NoGitHub: true}}
	keep := making.NewKeepFirstStartUseCase(s)
	if refusal, err := keep.Execute("tomorrow"); refusal == "" || err != nil || s.now.FirstStart != "" {
		t.Errorf("another word: %q, %v, %+v", refusal, err, s.now)
	}
	if refusal, err := keep.Execute(projects.Begun); refusal != "" || err != nil || !reflect.DeepEqual(s.now, projects.Settings{Code: projects.WithQbs, NoGitHub: true, FirstStart: projects.Begun}) {
		t.Errorf("begun: %q, %v, %+v", refusal, err, s.now)
	}
}
