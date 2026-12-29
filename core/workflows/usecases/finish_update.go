package usecases

import (
	shared "github.com/apourman/qbs/core/shared/domain"
	skills "github.com/apourman/qbs/core/skills/domain"
	syncing "github.com/apourman/qbs/core/skills/usecases"
)

// The use cases FinishUpdateUseCase runs.
type (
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
	compareSkills, compareAgents, compareInstructions ComparePart

	syncSkills       SyncSkills
	installAgents    InstallAgents
	syncInstructions SyncInstructions
}

// NewFinishUpdateUseCase returns the use case over the use cases it runs, a pair for each
// part.
func NewFinishUpdateUseCase(compareSkills ComparePart, syncSkills SyncSkills, compareAgents ComparePart, installAgents InstallAgents, compareInstructions ComparePart, syncInstructions SyncInstructions) FinishUpdateUseCase {
	return FinishUpdateUseCase{compareSkills, compareAgents, compareInstructions, syncSkills, installAgents, syncInstructions}
}

// Execute updates each part in turn, and goes on when one fails. It asks nothing, and leaves
// out a part that was never installed.
func (u FinishUpdateUseCase) Execute() (finished []FinishedPart) {
	for _, part := range []struct {
		name    string
		compare ComparePart
		update  func() error
	}{
		{"skills", u.compareSkills, func() error {
			_, err := u.syncSkills.Execute(func(string, string) (bool, error) { return false, nil })
			return err
		}},
		{"agents", u.compareAgents, func() error {
			_, err := u.installAgents.Execute()
			return err
		}},
		{"shared instructions", u.compareInstructions, func() error {
			_, err := u.syncInstructions.Execute()
			return err
		}},
	} {
		was, err := part.compare.Execute()
		if err == nil && !was.Installed {
			continue
		}
		if err == nil && was.Behind {
			err = part.update()
		}
		finished = append(finished, FinishedPart{part.name, was.Behind && err == nil, was.Changed, err})
	}
	return finished
}
