// Package usecases is qbs's integration layer: it runs several features' use
// cases in the order that keeps their state valid, and holds no rules.
package usecases

import (
	"context"
	"errors"
	"fmt"
	"strings"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	tracking "github.com/apourman/qbs/core/backlog/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
)

// The use cases CreateProjectUseCase runs.
type (
	// StartForgejo has qbs work with the Forgejo that comes with it.
	StartForgejo interface {
		Execute(ctx context.Context, in StartForgejoInput) (refusal string, err error)
	}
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
	// HostCodeOnGitHub puts it on GitHub instead.
	HostCodeOnGitHub interface {
		Execute(making.HostCodeOnGitHubInput) (projects.Repository, error)
	}
	// CopyCode keeps a copy on GitHub of what is on Forgejo.
	CopyCode interface {
		Execute(making.CopyCodeInput) (projects.Repository, error)
	}
	// InitWorkspace prepares a repository for qbs.
	InitWorkspace interface {
		Execute(dir string) (root string, warnings []string, err error)
	}
	// RestoreProject lists a project again that the user had taken off the list.
	RestoreProject interface {
		Execute(name string) error
	}
	// FindBacklog finds a repository's backlog.
	FindBacklog interface {
		Execute(dir string) (root, items string, err error)
	}
	// ListItems reads a project's items.
	ListItems interface {
		Execute() ([]backlog.Item, error)
	}
	// CreateItem adds one.
	CreateItem interface {
		Execute(backlog.Item) (tracking.CreateItemResult, error)
	}
)

// State is how far a step is.
type State string

const (
	Doing  State = "doing"
	Done   State = "done"
	Failed State = "failed"
)

// Step is one step of making a project: server, home, code, memories, forgejo, github or work.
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
	startForgejo     StartForgejo
	makeHome         MakeHome
	makeCode         MakeCode
	hostCode         HostCode
	hostCodeOnGitHub HostCodeOnGitHub
	copyCode         CopyCode
	initWorkspace    InitWorkspace
	keepMemories     KeepMemories
	restoreProject   RestoreProject
	findBacklog      FindBacklog
	listItems        func(items string) ListItems
	createItem       func(items string) CreateItem
}

// NewCreateProjectUseCase returns the use case over the use cases it runs.
// listItems and createItem open theirs for the backlog kept in the directory items.
func NewCreateProjectUseCase(startForgejo StartForgejo, makeHome MakeHome, makeCode MakeCode, hostCode HostCode, hostCodeOnGitHub HostCodeOnGitHub, copyCode CopyCode, initWorkspace InitWorkspace, keepMemories KeepMemories, restoreProject RestoreProject, findBacklog FindBacklog, listItems func(items string) ListItems, createItem func(items string) CreateItem) CreateProjectUseCase {
	return CreateProjectUseCase{startForgejo, makeHome, makeCode, hostCode, hostCodeOnGitHub, copyCode, initWorkspace, keepMemories, restoreProject, findBacklog, listItems, createItem}
}

// Execute stops at the first step that fails, which it reports. Code that is to live in the
// Forgejo that comes with qbs has that one set up and running first, which ctx gives up.
func (u CreateProjectUseCase) Execute(ctx context.Context, in CreateProjectInput) CreatedProject {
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

	if p.Code == projects.WithQbs {
		p.Code = projects.OnServer
		// What can be refused without looking is refused before a long download.
		if refusal := p.Refusal(projects.Found{}); refusal != "" {
			return CreatedProject{Refusal: refusal}
		}
		if !step("server", func() (string, error) {
			refusal, err := u.startForgejo.Execute(ctx, StartForgejoInput{KeepSignIn: true, Report: func(doing string) {
				in.Report(Step{Name: "server", State: Doing, Text: doing})
			}})
			if err == nil && refusal != "" {
				err = errors.New(refusal)
			}
			return "", err
		}) {
			return CreatedProject{}
		}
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
				_, _, err = u.initWorkspace.Execute(dir)
			}
			if err == nil { // the user may have removed an earlier one of this name
				err = u.restoreProject.Execute(p.Slug())
			}
			return dir, err
		}},
		{"memories", true, func() (string, error) {
			// Without this no worker would remember anything in the project.
			kept, err := u.keepMemories.Execute(dir)
			if err == nil && kept.Refusal != "" {
				err = errors.New(kept.Refusal)
			}
			if err == nil && kept.Home == "" {
				return "Nothing to write: its notes are with its code", nil
			}
			return kept.Home, err
		}},
		{"forgejo", p.Code == projects.OnServer, func() (string, error) {
			var err error
			hosted, err = u.hostCode.Execute(making.HostCodeInput{Project: p, Dir: dir})
			return hosted.Name, err
		}},
		{"github", p.Code == projects.OnGitHub, func() (string, error) {
			hosted, err := u.hostCodeOnGitHub.Execute(making.HostCodeOnGitHubInput{Project: p, Dir: dir})
			return hosted.Name, err
		}},
		{"github", p.Copy, func() (string, error) {
			copied, err := u.copyCode.Execute(making.CopyCodeInput{HostCodeInput: making.HostCodeInput{Project: p, Dir: dir}, Repository: hosted})
			return copied.Name, err
		}},
		{"work", true, func() (string, error) { return u.addWork(dir, p.FirstWork(hosted.WithQbs)) }},
	}
	for _, s := range steps {
		if s.on && !step(s.name, s.run) {
			return CreatedProject{}
		}
	}
	return CreatedProject{Name: p.Slug()}
}

// addWork adds each of list that the backlog lacks, and has those that wait
// name the first.
func (u CreateProjectUseCase) addWork(dir string, list []projects.Work) (string, error) {
	_, items, err := u.findBacklog.Execute(dir)
	if err != nil {
		return "", err
	}
	existing, err := u.listItems(items).Execute()
	if err != nil {
		return "", err
	}
	ids := map[string]string{}
	for _, item := range existing {
		ids[item["title"]] = item["id"]
	}
	first := ""
	for i, work := range list {
		title := backlog.QuotedTitle(work.Title)
		if ids[title] == "" {
			item := backlog.Item{"title": title, "kind": work.Kind, "source": work.Source, "body": work.Text}
			if work.Waits {
				item["blocked-by"] = first
			}
			made, err := u.createItem(items).Execute(item)
			if err != nil {
				return "", err
			}
			if made.Refusal != "" {
				return "", errors.New(string(made.Refusal))
			}
			ids[title] = made.Item["id"]
		}
		if i == 0 {
			first, _, _ = strings.Cut(ids[title], "-")
		}
	}
	return fmt.Sprintf("%d items", len(list)), nil
}
