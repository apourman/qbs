package usecases

import (
	"context"
	"errors"
	"fmt"

	notes "github.com/apourman/qbs/core/notes/domain"
	keeping "github.com/apourman/qbs/core/notes/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
)

// The use cases BringBackUseCase runs, besides those that make a project or bring one in.
type (
	// BringInProject brings in a project from its code server.
	BringInProject interface {
		Execute(BringInProjectInput) BroughtInProject
	}
	// PutNotesBack brings back saved notes.
	PutNotesBack interface {
		Execute(context.Context, keeping.PutNotesBackInput) (notes.PutBack, error)
	}
	// SaveInForgejo saves a project in the Forgejo that qbs works with.
	SaveInForgejo interface {
		Execute(context.Context, SaveInForgejoInput) (refusal string, err error)
	}
)

// BringBackInput is one of the CopiesThere to bring back.
type BringBackInput struct {
	// Name is "" for the notes of no project.
	Name string
	// Address is where its code is, or "" when it has no copy, or Here says that it is here.
	Address string
	Here    bool
	// Place, Repository and Branch are where its notes are. Without a Branch it has none there.
	Place              notes.SavingPlace
	Repository, Branch string
	// Home has code that came from a copy saved in the Forgejo that qbs works with from now on.
	Home bool
	// Report hears of each step: those of BringInProjectUseCase, then saved and server.
	Report func(Step)
}

// BroughtBack is what came of it.
type BroughtBack struct {
	// Done says that every step is.
	Done bool
	// Name is the project's folder name here.
	Name string
	// Refusal says what to change before anything can be made, or is "".
	Refusal string
	Notes   notes.PutBack
}

// BringBackUseCase makes a project of what was saved of it online, with its code and its notes.
type BringBackUseCase struct {
	bringIn        BringInProject
	makeHome       MakeHome
	makeCode       MakeCode
	keepMemories   KeepMemories
	restoreProject RestoreProject
	putNotesBack   PutNotesBack
	saveInForgejo  SaveInForgejo
}

// NewBringBackUseCase returns the use case over the use cases it runs.
func NewBringBackUseCase(bringIn BringInProject, makeHome MakeHome, makeCode MakeCode, keepMemories KeepMemories, restoreProject RestoreProject, putNotesBack PutNotesBack, saveInForgejo SaveInForgejo) BringBackUseCase {
	return BringBackUseCase{bringIn, makeHome, makeCode, keepMemories, restoreProject, putNotesBack, saveInForgejo}
}

// Execute stops at the first step that fails, which it reports. Run again with the same input, it
// goes on from there.
func (u BringBackUseCase) Execute(ctx context.Context, in BringBackInput) BroughtBack {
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
	done := BroughtBack{Name: in.Name}
	// rest is what comes after the code.
	rest := func(name, dir string) bool {
		if in.Branch != "" && !step("saved", func() (text string, err error) {
			done.Notes, err = u.putNotesBack.Execute(ctx, keeping.PutNotesBackInput{Project: name, Place: in.Place, Repository: in.Repository, Branch: in.Branch})
			if err == nil && done.Notes.Refusal != "" {
				err = errors.New(string(done.Notes.Refusal))
			}
			if done.Notes.Files == 1 {
				return "1 file", err
			}
			return fmt.Sprintf("%d files", done.Notes.Files), err
		}) {
			return false
		}
		return !in.Home || in.Address == "" || in.Here || step("server", func() (string, error) {
			refusal, err := u.saveInForgejo.Execute(ctx, SaveInForgejoInput{SaveProjectInput: making.SaveProjectInput{Dir: dir, Moves: true},
				Report: func(doing string) { in.Report(Step{Name: "server", State: Doing, Text: doing}) }})
			if err == nil && refusal != "" {
				err = errors.New(refusal)
			}
			return "", err
		})
	}
	if in.Name == "" || in.Here {
		done.Done = rest(in.Name, "")
		return done
	}
	if in.Address != "" {
		brought := u.bringIn.Execute(BringInProjectInput{LookAtOriginalInput: making.LookAtOriginalInput{From: in.Address, Name: in.Name, Back: true}, Report: in.Report, Then: rest})
		done.Refusal, done.Done = brought.Refusal, brought.Name != ""
		return done
	}
	p := projects.Tidy(projects.NewProject{Name: in.Name, About: "Its code had no copy online. This folder was made for its notes.", Code: projects.OnlyHere, SaveOnlineNotOffered: true})
	home, err := u.makeHome.Execute(p)
	if done.Name, done.Refusal = p.Slug(), home.Refusal; done.Refusal != "" {
		return done
	}
	dir := ""
	done.Done = step("code", func() (string, error) {
		if err == nil {
			dir, err = u.makeCode.Execute(p)
		}
		if err == nil {
			err = u.restoreProject.Execute(done.Name)
		}
		return dir, err
	}) && step("memories", func() (string, error) {
		kept, err := u.keepMemories.Execute(dir)
		if err == nil && kept.Refusal != "" {
			err = errors.New(kept.Refusal)
		}
		return kept.Home, err
	}) && rest(done.Name, dir)
	return done
}
