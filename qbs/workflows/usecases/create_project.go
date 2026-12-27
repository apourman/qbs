// Package usecases is qbs's integration layer: it runs several features' use
// cases in the order that keeps their state valid, and holds no rules.
package usecases

import (
	"fmt"
	"strconv"
	"strings"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	projects "github.com/apourman/qbs/qbs/projects/domain"
	making "github.com/apourman/qbs/qbs/projects/usecases"
)

// The use cases CreateProjectUseCase runs.
type (
	// MakeHome starts a project with a home for its notes.
	MakeHome interface {
		Execute(projects.NewProject) (making.MadeHome, error)
	}
	// MakeCode makes its code folder.
	MakeCode interface {
		Execute(projects.NewProject) (dir string, err error)
	}
	// HostCode puts its code on Forgejo.
	HostCode interface {
		Execute(making.HostCodeInput) (projects.Repository, error)
	}
	// CopyCode keeps a copy of that on GitHub.
	CopyCode interface {
		Execute(making.CopyCodeInput) (projects.Repository, error)
	}
	// Workspace prepares a repository for qbs and finds its backlog.
	Workspace interface {
		Init(dir string) (root string, warnings []string, err error)
		Backlog(dir string) (root, items string, err error)
	}
	// Backlog holds a project's items.
	Backlog interface {
		List() ([]backlog.Item, error)
		Create(backlog.Item) (backlog.Item, error)
	}
)

// State is how far a step is.
type State string

const (
	Doing  State = "doing"
	Done   State = "done"
	Failed State = "failed"
)

// Step is one step of making a project: home, code, forgejo, github or work.
type Step struct {
	Name  string
	State State
	// Text says what a finished step made, or why one failed.
	Text string
}

// CreateProjectInput is what to make.
type CreateProjectInput struct {
	Project projects.NewProject
	// Report hears of each step as it starts and ends.
	Report func(Step)
}

// CreatedProject is what came of it.
type CreatedProject struct {
	// Name is the project's folder name, once every step is done.
	Name string
	// Refusal says what to change before anything can be made, or is "".
	Refusal string
}

// CreateProjectUseCase makes a project with its folders, repositories and first
// work. What is already there stays, so it can be run again after a failure.
type CreateProjectUseCase struct {
	makeHome  MakeHome
	makeCode  MakeCode
	hostCode  HostCode
	copyCode  CopyCode
	workspace Workspace
	backlog   func(items string) Backlog
}

// NewCreateProjectUseCase returns the use case over the use cases it runs.
// openBacklog returns the backlog kept in the directory items.
func NewCreateProjectUseCase(makeHome MakeHome, makeCode MakeCode, hostCode HostCode, copyCode CopyCode, workspace Workspace, openBacklog func(items string) Backlog) CreateProjectUseCase {
	return CreateProjectUseCase{makeHome, makeCode, hostCode, copyCode, workspace, openBacklog}
}

// Execute stops at the first step that fails, which it reports.
func (u CreateProjectUseCase) Execute(in CreateProjectInput) CreatedProject {
	p := projects.Tidy(in.Project)
	step := func(name string, run func() (string, error)) bool {
		in.Report(Step{Name: name, State: Doing})
		text, err := run()
		if err != nil {
			in.Report(Step{name, Failed, err.Error()})
			return false
		}
		in.Report(Step{name, Done, text})
		return true
	}

	home, err := u.makeHome.Execute(p)
	if home.Refusal != "" {
		return CreatedProject{Refusal: home.Refusal}
	}
	if !step("home", func() (string, error) { return home.Dir, err }) {
		return CreatedProject{}
	}
	var dir string
	var hosted projects.Repository
	steps := []struct {
		name string
		on   bool
		run  func() (string, error)
	}{
		{"code", true, func() (string, error) {
			var err error
			if dir, err = u.makeCode.Execute(p); err == nil {
				_, _, err = u.workspace.Init(dir)
			}
			return dir, err
		}},
		{"forgejo", p.Forgejo, func() (string, error) {
			var err error
			hosted, err = u.hostCode.Execute(making.HostCodeInput{Project: p, Dir: dir})
			return hosted.Name, err
		}},
		{"github", p.GitHub, func() (string, error) {
			copied, err := u.copyCode.Execute(making.CopyCodeInput{HostCodeInput: making.HostCodeInput{Project: p, Dir: dir}, Repository: hosted})
			return copied.Name, err
		}},
		{"work", true, func() (string, error) { return u.addWork(dir, p.FirstWork()) }},
	}
	for _, s := range steps {
		if s.on && !step(s.name, s.run) {
			return CreatedProject{}
		}
	}
	return CreatedProject{Name: p.Slug()}
}

// addWork adds each of list that the backlog lacks. All wait for the first.
func (u CreateProjectUseCase) addWork(dir string, list []projects.Work) (string, error) {
	_, items, err := u.workspace.Backlog(dir)
	if err != nil {
		return "", err
	}
	store := u.backlog(items)
	existing, err := store.List()
	if err != nil {
		return "", err
	}
	ids := map[string]string{}
	for _, item := range existing {
		ids[item["title"]] = item["id"]
	}
	first := ""
	for i, work := range list {
		title := quoted(work.Title)
		if ids[title] == "" {
			item := backlog.Item{"title": title, "kind": work.Kind, "source": "qbs, when the project was made", "body": work.Text}
			if i > 0 {
				item["blocked-by"] = first
				item["source"] = "user, when the project was made"
			}
			made, err := store.Create(item)
			if err != nil {
				return "", err
			}
			ids[title] = made["id"]
		}
		if i == 0 {
			first, _, _ = strings.Cut(ids[title], "-")
		}
	}
	return fmt.Sprintf("%d items", len(list)), nil
}

// quoted puts title in the quotes YAML needs around one that would otherwise
// mean something else, as the backlog's own items have them.
func quoted(title string) string {
	if strings.ContainsAny(title, `:#"\`) || strings.ContainsAny(title[:1], "'[]{}&*!|>%@`-?,") {
		return strconv.Quote(title)
	}
	return title
}
