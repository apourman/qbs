package usecases

import (
	"errors"
	"fmt"

	keeping "github.com/apourman/qbs/core/notes/usecases"
	making "github.com/apourman/qbs/core/projects/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// The use cases BringInProjectUseCase runs, besides LookAtCode and RestoreProject.
type (
	// BringCode copies the code with its history.
	BringCode interface {
		Execute(making.BringCodeInput) (making.BroughtCode, error)
	}
	// BringFiles copies what the user picked of what Git leaves out.
	BringFiles interface {
		Execute(making.BringFilesInput) (making.BroughtFiles, error)
	}
	// BringNotes copies the notes.
	BringNotes interface {
		Execute(keeping.BringNotesInput) (keeping.BroughtIn, error)
	}
	// KeepMemories has Claude keep what it remembers with the notes.
	KeepMemories interface {
		Execute(project string) (keeping.KeptMemories, error)
	}
	// FinishBringing says that the project is whole.
	FinishBringing interface{ Execute(name string) error }
)

// BringInProjectInput is what to bring in.
type BringInProjectInput struct {
	making.LookAtOriginalInput
	// Paths are what comes along of what Git leaves out.
	Paths []string
	// Folders are those outside the project that the user saw and said yes to as its notes.
	Folders []string
	// Report hears of each step, code, files, notes and memories, as it starts, goes on and ends.
	Report func(Step)
	// Then is what else belongs to it, or nil. Until that returns true the project is not
	// finished, so running this again goes on there.
	Then func(name, dir string) bool
}

// BroughtInProject is what came of it.
type BroughtInProject struct {
	// Name is the project's folder name, once every step is done.
	Name string
	// Refusal says what to change before anything can be copied, or is "".
	Refusal string
	Code    making.BroughtCode
	// Left are links that were not made here.
	Left []string
	// Stayed are folders outside the project that its own files lead to, which were not taken as
	// its notes.
	Stayed []string
}

// BringInProjectUseCase makes a project that exists elsewhere one of the projects here. What was
// done stays when a step fails, so it can be run again.
type BringInProjectUseCase struct {
	lookAtCode     LookAtCode
	bringCode      BringCode
	bringFiles     BringFiles
	bringNotes     BringNotes
	keepMemories   KeepMemories
	restoreProject RestoreProject
	finishBringing FinishBringing
}

// NewBringInProjectUseCase returns the use case over the use cases it runs.
func NewBringInProjectUseCase(lookAtCode LookAtCode, bringCode BringCode, bringFiles BringFiles, bringNotes BringNotes, keepMemories KeepMemories, restoreProject RestoreProject, finishBringing FinishBringing) BringInProjectUseCase {
	return BringInProjectUseCase{lookAtCode, bringCode, bringFiles, bringNotes, keepMemories, restoreProject, finishBringing}
}

// Execute stops at the first step that fails, which it reports.
func (u BringInProjectUseCase) Execute(in BringInProjectInput) BroughtInProject {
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
	// more says how far the step called name is, but not for each file.
	more := func(name string) func(int) {
		return func(done int) {
			if done%100 == 0 {
				in.Report(Step{name, Doing, fmt.Sprintf("%d files so far", done)})
			}
		}
	}
	var done BroughtInProject
	in.Report(Step{Name: "code", State: Doing})
	looked, err := u.lookAtCode.Execute(in.LookAtOriginalInput)
	if err != nil {
		in.Report(Step{"code", Failed, err.Error()})
	}
	if done.Refusal = looked.Refusal; err != nil || done.Refusal != "" {
		return done
	}
	source, name := looked.Source, looked.Name
	steps := []struct {
		name string
		on   bool
		run  func() (string, error)
	}{
		{"code", true, func() (string, error) {
			var err error
			if done.Code, err = u.bringCode.Execute(making.BringCodeInput{Source: source, Name: name}); err != nil {
				return "", err
			}
			// The user may have removed an earlier one of this name.
			return done.Code.Dir, u.restoreProject.Execute(name)
		}},
		{"files", len(in.Paths) > 0, func() (string, error) {
			files, err := u.bringFiles.Execute(making.BringFilesInput{Source: source, Name: name, Paths: in.Paths, Report: more("files")})
			done.Left = append(done.Left, files.Left...)
			if files.Files == 1 {
				return "1 file", err
			}
			return fmt.Sprintf("%d files", files.Files), err
		}},
		{"notes", true, func() (string, error) {
			from := source.Place
			if source.Address != "" { // the only notes that it can have are with its code
				from = shared.Place{Folder: done.Code.Dir}
			}
			brought, err := u.bringNotes.Execute(keeping.BringNotesInput{From: from, Name: name, Project: done.Code.Dir, Take: in.Folders, Report: more("notes")})
			done.Left = append(done.Left, brought.Left...)
			done.Stayed = brought.Stayed
			return brought.Home, err
		}},
		{"memories", true, func() (string, error) {
			kept, err := u.keepMemories.Execute(done.Code.Dir)
			if err == nil && kept.Refusal != "" {
				err = errors.New(kept.Refusal)
			}
			if err != nil {
				return "", err
			}
			return kept.Home, nil
		}},
	}
	for _, s := range steps {
		if s.on && !step(s.name, s.run) {
			return done
		}
	}
	if in.Then != nil && !in.Then(name, done.Code.Dir) {
		return done
	}
	if err := u.finishBringing.Execute(name); err != nil {
		in.Report(Step{"memories", Failed, err.Error()})
		return done
	}
	done.Name = name
	return done
}
