package domain_test

import (
	"reflect"
	"strings"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
)

func TestSlug(t *testing.T) {
	for name, want := range map[string]string{
		"Recipe box": "recipe-box", "--rm -rf ../..": "rm-rf", "C# & .NET 10!": "c-net-10", "Café": "caf", "?!": "",
		strings.Repeat("a", 59) + " bc": strings.Repeat("a", 59),
	} {
		if got := (projects.NewProject{Name: name}).Slug(); got != want {
			t.Errorf("%q = %q, want %q", name, got, want)
		}
	}
}

func TestTidy(t *testing.T) {
	got := projects.Tidy(projects.NewProject{Name: " a\n b ", About: " One.\n\nTwo. ", First: []string{"", " x\ty "}, Code: projects.OnGitHub, Copy: true})
	if want := (projects.NewProject{Name: "a b", About: "One.\n\nTwo.", First: []string{"x y"}, Code: projects.OnGitHub}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAProjectWhoseNotesWereNeverOfferedToABackupKeepsThemHere(t *testing.T) {
	p := projects.Tidy(projects.NewProject{SaveOnline: true, SaveOnlineNotOffered: true})
	if p.SaveOnline || !p.SaveOnlineNotOffered {
		t.Errorf("got %+v", p)
	}
}

func TestRefusal(t *testing.T) {
	p := projects.NewProject{Name: "Recipe box", About: "Recipes.", Code: projects.OnGitHub}
	started := []string{projects.FirstCommit}
	for name, c := range map[string]struct {
		found projects.Found
		ok    bool
	}{
		"nothing there":                {projects.Found{}, true},
		"an unfinished run":            {projects.Found{Folder: "recipe-box", Commits: started, Notes: true}, true},
		"a project with work in it":    {projects.Found{Folder: "recipe-box", Commits: []string{"feat: x", projects.FirstCommit}}, false},
		"a folder without a commit":    {projects.Found{Folder: "recipe-box"}, false},
		"the name in other capitals":   {projects.Found{Folder: "Recipe-Box", Commits: started}, false},
		"notes without a code folder":  {projects.Found{Notes: true}, false},
		"another project's card":       {projects.Found{Folder: "recipe-box", Commits: started, Others: true}, false},
		"on GitHub already":            {projects.Found{Folder: "recipe-box", Commits: started, Code: projects.OnGitHub}, true},
		"on a server already":          {projects.Found{Folder: "recipe-box", Commits: started, Code: projects.OnServer}, false},
		"another project's first step": {projects.Found{Folder: "recipe-box", Commits: []string{"init"}}, false},
	} {
		if got := p.Refusal(c.found); (got == "") != c.ok {
			t.Errorf("%s: refusal %q, want ok=%v", name, got, c.ok)
		}
	}
	p.Code = "elsewhere"
	if p.Refusal(projects.Found{}) == "" {
		t.Error("an unknown place for the code was taken")
	}
}

func TestWhereCodeLivesAndWhichHostsItUses(t *testing.T) {
	for address, want := range map[string]projects.CodeHome{
		"":                                 "",
		"https://github.com/me/box.git":    projects.OnGitHub,
		"http://localhost:3000/me/box.git": projects.OnServer,
	} {
		if got := projects.CodeAt(address); got != want {
			t.Errorf("CodeAt(%q) = %q, want %q", address, got, want)
		}
	}
	forgejo, github := projects.NewProject{Code: projects.OnServer, Copy: true}.Hosts()
	if !forgejo || !github {
		t.Errorf("a server with a copy uses %v, %v", forgejo, github)
	}
}
