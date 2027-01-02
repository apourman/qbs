package usecases_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// copies stands in for the projects that are brought in, and server for their code server.
type copies struct {
	projects.Copies
	here, unfinished string
	brought          projects.CodeBrought
	compared         []projects.Branch
	took             []string
}

func (c *copies) CodeHere(name string) (string, bool) { return "/repos/" + name, c.here == name }
func (c *copies) Unfinished(name string) string {
	if c.here != "" && !strings.EqualFold(name, c.here) {
		return ""
	}
	return c.unfinished
}
func (c *copies) Brought(string) projects.CodeBrought  { return c.brought }
func (c *copies) Begin(string, string) (string, error) { return "/building", nil }
func (c *copies) Compare(string) ([]projects.Branch, error) {
	return c.compared, nil
}
func (c *copies) History(shared.Place, string) (string, string, error) {
	return "https://example.com/me/box", "main", nil
}
func (c *copies) Take(_, branch string) error                   { c.took = append(c.took, branch); return nil }
func (c *copies) CheckOut(string, string) (int, int, error)     { return 1, 2, nil }
func (c *copies) Settle(_ string, b projects.CodeBrought) error { c.brought = b; return nil }

type server struct {
	projects.CodeServers
	away error
}

func (s server) Fetch(string, string, bool) error       { return s.away }
func (s server) Connect(string, string) (string, error) { return "example.com", nil }

var folder = projects.Source{Place: shared.Place{Folder: "/old/box"}}

func TestAServerThatDoesNotAnswerMovesNoBranch(t *testing.T) {
	behind := []projects.Branch{{Name: "main", Behind: 2}}
	for name, c := range map[string]struct {
		away error
		took []string
	}{"answers": {nil, []string{"main"}}, "is silent": {errors.New("no answer"), nil}} {
		here := &copies{compared: behind}
		done, err := making.NewBringCodeUseCase(server{away: c.away}, here).Execute(making.BringCodeInput{Source: folder, Name: "box"})
		if err != nil || !slices.Equal(here.took, c.took) || done.Branch != "main" || here.brought.Branch != "main" || here.brought.Texts != 1 || here.brought.Small != 2 {
			t.Errorf("%s: took %v, %+v, %v", name, here.took, done, err)
		}
	}
}

func TestOnlyTheSameProjectGoesOnAndItsEndIsRemembered(t *testing.T) {
	here := &copies{here: "box", unfinished: folder.String(), brought: projects.CodeBrought{Problem: "no answer"}}
	bring := making.NewBringCodeUseCase(server{}, here)
	done, err := bring.Execute(making.BringCodeInput{Source: folder, Name: "box"})
	if err != nil || done.Dir != "/repos/box" || done.Problem != "no answer" {
		t.Errorf("%+v, %v", done, err)
	}
	here.unfinished = ""
	if _, err := bring.Execute(making.BringCodeInput{Source: folder, Name: "box"}); err == nil || !strings.Contains(err.Error(), "already a project") {
		t.Errorf("another project of this name: %v", err)
	}
}

// originals stands in for reading where a project is, and nobody for what is here.
type originals struct{ found projects.Original }

func (o originals) Look(shared.Place, func(string) (projects.Heads, error)) (projects.Original, error) {
	return o.found, nil
}

type nobody struct {
	projects.Disk
	found projects.Found
}

func (n nobody) Find(string) (projects.Found, error) { return n.found, nil }

func TestWhatStandsInTheWayOfBringingIn(t *testing.T) {
	for name, c := range map[string]struct {
		original projects.Original
		found    projects.Found
		want     string
	}{
		"nothing":     {projects.Original{Name: "box"}, projects.Found{}, ""},
		"a name":      {projects.Original{Name: "box"}, projects.Found{Folder: "box"}, "already a project called box"},
		"unfit names": {projects.Original{Name: "box", Unfit: []string{"a:b"}}, projects.Found{}, "a:b"},
	} {
		look := making.NewLookAtOriginalUseCase(false, nobody{found: c.found}, originals{c.original}, server{}, &copies{})
		looked, err := look.Execute(making.LookAtOriginalInput{From: machine.Rooted("/old/box")})
		if err != nil || (c.want == "") != (looked.Refusal == "") || !strings.Contains(looked.Refusal, c.want) {
			t.Errorf("%s: %q, %v", name, looked.Refusal, err)
		}
	}
}

// online is a server with repositories of the user's.
type online struct {
	has   []projects.Repository
	fails error
}

func (o online) Account() (string, error)                     { return "me", o.fails }
func (o online) Repositories() ([]projects.Repository, error) { return o.has, o.fails }

func TestListRepositoriesNamesEachProjectOnce(t *testing.T) {
	at := func(server string, names ...string) (o online) {
		for _, name := range names {
			o.has = append(o.has, projects.Repository{Name: "me/" + name, Address: server + "/" + name})
		}
		return o
	}
	github := at("github", "Lamp", "boat")
	github.has = append(github.has, projects.Repository{Name: "me/nothing", Empty: true})
	for name, c := range map[string]struct {
		forgejo   projects.Shelf
		copies    copies
		want      string
		connected bool
	}{
		"its home and its copy":      {at("forgejo", "lamp"), copies{here: "lamp"}, "lamp here, boat", true},
		"one that began at its home": {at("forgejo", "lamp"), copies{here: "lamp", unfinished: "forgejo/lamp"}, "lamp, boat", true},
		"one that began at its copy": {at("forgejo", "lamp"), copies{here: "lamp", unfinished: "github/Lamp"}, "Lamp, boat", true},
		"a server that is off":       {online{fails: errors.New("Forgejo does not answer")}, copies{}, "Lamp, boat", true},
		"one that is not theirs":     {online{fails: projects.NotConnected("no")}, copies{}, "Lamp, boat", false},
	} {
		var got []string
		all := making.NewListRepositoriesUseCase(c.forgejo, github, &c.copies).Execute()
		for _, server := range all {
			for _, one := range server.Repositories {
				line := one.Project
				if one.Here {
					line += " here"
				}
				got = append(got, line)
			}
		}
		if strings.Join(got, ", ") != c.want || all[0].Connected != c.connected {
			t.Errorf("%s: %q, %+v", name, got, all[0])
		}
	}
}
