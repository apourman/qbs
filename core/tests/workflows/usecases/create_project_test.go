package usecases_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	tracking "github.com/apourman/qbs/core/backlog/usecases"
	keeping "github.com/apourman/qbs/core/notes/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// features stands in for every use case the workflow runs, and notes the order.
type features struct {
	did    []string
	refuse string
	fails  string
	no     string // why the memories stay where they are
	ours   bool   // whether Forgejo is the one that comes with qbs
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
	begins struct{ *features }
	keeps  struct{ *features }
)

func (s begins) Execute(_ context.Context, in workflows.StartForgejoInput) (string, error) {
	if !in.KeepSignIn {
		return "it would sign qbs in anew", nil
	}
	in.Report("Starting")
	return s.refuse, s.do("start")
}
func (k keeps) Execute(string) (keeping.KeptMemories, error) {
	return keeping.KeptMemories{Refusal: k.no}, k.do("memories")
}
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
	return projects.Repository{Name: "me/box", WithQbs: h.ours}, h.do("host")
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
	onGitHub, bare, withQbs := full, full, full
	onGitHub.Code, bare.Code, withQbs.Code = projects.OnGitHub, projects.OnlyHere, projects.WithQbs
	unnamed := withQbs
	unnamed.Name = ""
	for name, c := range map[string]struct {
		p     projects.NewProject
		f     features
		did   string
		last  workflows.Step
		named string
	}{
		"everything":           {full, features{}, "home code init list memories host copy item item", workflows.Step{Name: "work", State: workflows.Done, Text: "2 items"}, "box"},
		"in the one with qbs":  {withQbs, features{}, "start home code init list memories host copy item item", workflows.Step{Name: "work", State: workflows.Done, Text: "2 items"}, "box"},
		"that does not start":  {withQbs, features{fails: "start"}, "start", workflows.Step{Name: "server", State: workflows.Failed, Text: "start is broken"}, ""},
		"on GitHub":            {onGitHub, features{}, "home code init list memories github item item", workflows.Step{Name: "work", State: workflows.Done, Text: "2 items"}, "box"},
		"GitHub refuses":       {onGitHub, features{fails: "github"}, "home code init list memories github", workflows.Step{Name: "github", State: workflows.Failed, Text: "github is broken"}, ""},
		"only here":            {bare, features{}, "home code init list memories item item", workflows.Step{Name: "work", State: workflows.Done, Text: "2 items"}, "box"},
		"refused":              {full, features{refuse: "taken"}, "home", workflows.Step{}, ""},
		"stops where it fails": {full, features{fails: "host"}, "home code init list memories host", workflows.Step{Name: "forgejo", State: workflows.Failed, Text: "host is broken"}, ""},
		"memories left":        {full, features{no: "in Git"}, "home code init list memories", workflows.Step{Name: "memories", State: workflows.Failed, Text: "in Git"}, ""},
		"init fails the code":  {full, features{fails: "init"}, "home code init", workflows.Step{Name: "code", State: workflows.Failed, Text: "init is broken"}, ""},
	} {
		f, last := &c.f, workflows.Step{}
		create := workflows.NewCreateProjectUseCase(begins{f}, home{f}, code{f}, hosted{f}, github{f}, copied{f}, inits{f}, keeps{f}, lets{f}, finds{f}, func(string) workflows.ListItems { return lists{f} }, func(string) workflows.CreateItem { return adds{f} })
		made := create.Execute(t.Context(), workflows.CreateProjectInput{Project: c.p, Report: func(s workflows.Step) { last = s }})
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
		create.Execute(t.Context(), workflows.CreateProjectInput{Project: c.p, Report: func(workflows.Step) {}})
		if len(f.items) != len(before) {
			t.Errorf("%s: %d items after running again, want %d", name, len(f.items), len(before))
		}
	}
}

func TestCreateProjectAsksForNoWorkflowInTheForgejoThatComesWithQbs(t *testing.T) {
	for _, ours := range []bool{false, true} {
		f := &features{ours: ours}
		create := workflows.NewCreateProjectUseCase(begins{f}, home{f}, code{f}, hosted{f}, github{f}, copied{f}, inits{f}, keeps{f}, lets{f}, finds{f}, func(string) workflows.ListItems { return lists{f} }, func(string) workflows.CreateItem { return adds{f} })
		create.Execute(t.Context(), workflows.CreateProjectInput{Project: projects.NewProject{Name: "Box", About: "A box.", Code: projects.OnServer}, Report: func(workflows.Step) {}})
		if len(f.items) != 1 || strings.Contains(f.items[0]["body"], "workflows/") == ours {
			t.Errorf("with qbs %v: items %v", ours, f.items)
		}
	}
}
