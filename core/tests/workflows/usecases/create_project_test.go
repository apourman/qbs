package usecases_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	tracking "github.com/apourman/qbs/core/backlog/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// features stands in for every use case the workflow runs, and notes the order.
type features struct {
	did    []string
	refuse string
	fails  string
	items  []backlog.Item
}

func (f *features) do(step string) error {
	f.did = append(f.did, step)
	if step == f.fails {
		return errors.New(step + " is broken")
	}
	return nil
}

type (
	home   struct{ *features }
	code   struct{ *features }
	hosted struct{ *features }
	github struct{ *features }
	copied struct{ *features }
	inits  struct{ *features }
	finds  struct{ *features }
	lists  struct{ *features }
	adds   struct{ *features }
	lets   struct{ *features }
)

func (i inits) Execute(string) (string, []string, error) { return "", nil, i.do("init") }
func (l lets) Execute(string) error                      { return l.do("list") }
func (finds) Execute(string) (string, string, error)     { return "", "items", nil }

func (l lists) Execute() ([]backlog.Item, error) { return l.items, nil }
func (a adds) Execute(i backlog.Item) (tracking.CreateItemResult, error) {
	i["id"] = backlog.ID(len(a.items)+1, i["title"])
	a.items = append(a.items, i)
	return tracking.CreateItemResult{Item: i}, a.do("item")
}

func (h home) Execute(projects.NewProject) (making.MadeHome, error) {
	return making.MadeHome{Refusal: h.refuse}, h.do("home")
}
func (c code) Execute(projects.NewProject) (string, error) { return "/box", c.do("code") }
func (h hosted) Execute(making.HostCodeInput) (projects.Repository, error) {
	return projects.Repository{Name: "me/box"}, h.do("host")
}
func (g github) Execute(making.HostCodeOnGitHubInput) (projects.Repository, error) {
	return projects.Repository{Name: "octo/box"}, g.do("github")
}
func (c copied) Execute(in making.CopyCodeInput) (projects.Repository, error) {
	if in.Repository.Name != "me/box" || in.Dir != "/box" {
		return in.Repository, errors.New("copies something else")
	}
	return in.Repository, c.do("copy")
}

func TestCreateProjectRunsEachStepInOrder(t *testing.T) {
	full := projects.NewProject{Name: "Box", About: "A box.", First: []string{"Open: it"}, Code: projects.OnServer, Copy: true}
	onGitHub, bare := full, full
	onGitHub.Code, bare.Code = projects.OnGitHub, projects.OnlyHere
	for name, c := range map[string]struct {
		p     projects.NewProject
		f     features
		did   string
		last  workflows.Step
		named string
	}{
		"everything":           {full, features{}, "home code init list host copy item item", workflows.Step{Name: "work", State: workflows.Done, Text: "2 items"}, "box"},
		"on GitHub":            {onGitHub, features{}, "home code init list github item item", workflows.Step{Name: "work", State: workflows.Done, Text: "2 items"}, "box"},
		"GitHub refuses":       {onGitHub, features{fails: "github"}, "home code init list github", workflows.Step{Name: "github", State: workflows.Failed, Text: "github is broken"}, ""},
		"only here":            {bare, features{}, "home code init list item item", workflows.Step{Name: "work", State: workflows.Done, Text: "2 items"}, "box"},
		"refused":              {full, features{refuse: "taken"}, "home", workflows.Step{}, ""},
		"stops where it fails": {full, features{fails: "host"}, "home code init list host", workflows.Step{Name: "forgejo", State: workflows.Failed, Text: "host is broken"}, ""},
		"init fails the code":  {full, features{fails: "init"}, "home code init", workflows.Step{Name: "code", State: workflows.Failed, Text: "init is broken"}, ""},
	} {
		f, last := &c.f, workflows.Step{}
		create := workflows.NewCreateProjectUseCase(home{f}, code{f}, hosted{f}, github{f}, copied{f}, inits{f}, lets{f}, finds{f}, func(string) workflows.ListItems { return lists{f} }, func(string) workflows.CreateItem { return adds{f} })
		made := create.Execute(workflows.CreateProjectInput{Project: c.p, Report: func(s workflows.Step) { last = s }})
		if did := strings.Join(f.did, " "); did != c.did || last != c.last || made.Name != c.named || made.Refusal != c.f.refuse {
			t.Errorf("%s: did %s, last %+v, made %+v", name, did, last, made)
		}
		if c.named == "" {
			continue
		}
		if f.items[1]["title"] != `"Open: it"` || f.items[1]["blocked-by"] != "001" || f.items[0]["blocked-by"] != "" {
			t.Errorf("%s: items %v", name, f.items)
		}
		// Running it again adds no item twice.
		before := slices.Clone(f.items)
		create.Execute(workflows.CreateProjectInput{Project: c.p, Report: func(workflows.Step) {}})
		if len(f.items) != len(before) {
			t.Errorf("%s: %d items after running again, want %d", name, len(f.items), len(before))
		}
	}
}
