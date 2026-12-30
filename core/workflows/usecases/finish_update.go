package usecases

import (
	shared "github.com/apourman/qbs/core/shared/domain"
	skills "github.com/apourman/qbs/core/skills/domain"
	syncing "github.com/apourman/qbs/core/skills/usecases"
)

// The use cases FinishUpdateUseCase runs.
type (
	// UpdateWindow replaces an older Windows window, and says what it found. It calls begin
	// before it replaces one.
	UpdateWindow interface {
		Execute(begin func()) (shared.Part, error)
	}
	// ComparePart compares a part that qbs installed with what this qbs ships.
	ComparePart interface {
		Execute() (shared.Part, error)
	}
	// SyncSkills installs the shipped skills.
	SyncSkills interface {
		Execute(skills.ConfirmReplacement) (syncing.SyncSkillsResult, error)
	}
	// InstallAgents installs the built-in agents.
	InstallAgents interface {
		Execute() (int, error)
	}
	// SyncInstructions installs the shared instructions.
	SyncInstructions interface {
		Execute() ([]string, error)
	}
)

// FinishedPart is what an update did to a part that is installed.
type FinishedPart struct {
	Name string
	// Updated is false for one that was up to date already.
	Updated bool
	// Changed names what the user changed, which stays as it is.
	Changed []string
	// Err is why it could not be updated, or nil.
	Err error
}

// FinishUpdateUseCase brings what qbs installed beside itself up to date with the qbs that
// runs. It can be run again after a failure.
type FinishUpdateUseCase struct {
	updateWindow UpdateWindow

	compareSkills, compareAgents, compareInstructions ComparePart

	syncSkills       SyncSkills
	installAgents    InstallAgents
	syncInstructions SyncInstructions
}

// NewFinishUpdateUseCase returns the use case over the use cases it runs: that of the
// window, and a pair for each other part.
func NewFinishUpdateUseCase(updateWindow UpdateWindow, compareSkills ComparePart, syncSkills SyncSkills, compareAgents ComparePart, installAgents InstallAgents, compareInstructions ComparePart, syncInstructions SyncInstructions) FinishUpdateUseCase {
	return FinishUpdateUseCase{updateWindow, compareSkills, compareAgents, compareInstructions, syncSkills, installAgents, syncInstructions}
}

// Execute updates each part in turn, and goes on when one fails. It asks nothing, and leaves
// out a part that was never installed. Report hears the name of a part before it is updated.
func (u FinishUpdateUseCase) Execute(report func(part string)) (finished []FinishedPart) {
	for _, part := range []struct {
		name string
		// update brings the part up to date, and says what it found. It calls begin before
		// it changes anything.
		update func(begin func()) (shared.Part, error)
	}{
		{"Windows window", u.updateWindow.Execute},
		{"skills", ifBehind(u.compareSkills, func() error {
			_, err := u.syncSkills.Execute(func(string, string) (bool, error) { return false, nil })
			return err
		})},
		{"agents", ifBehind(u.compareAgents, func() error { _, err := u.installAgents.Execute(); return err })},
		{"shared instructions", ifBehind(u.compareInstructions, func() error { _, err := u.syncInstructions.Execute(); return err })},
	} {
		was, err := part.update(func() { report(part.name) })
		if err == nil && !was.Installed {
			continue
		}
		finished = append(finished, FinishedPart{part.name, was.Behind && err == nil, was.Changed, err})
	}
	return finished
}

// ifBehind updates a part when compare says that it is behind.
func ifBehind(compare ComparePart, update func() error) func(begin func()) (shared.Part, error) {
	return func(begin func()) (shared.Part, error) {
		was, err := compare.Execute()
		if err == nil && was.Behind {
			begin()
			err = update()
		}
		return was, err
	}
}
