// Package usecases makes sandboxes ready on this computer, says how they are, and takes them
// away again.
package usecases

import (
	"context"
	"slices"

	"github.com/apourman/qbs/core/sandboxes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShownSandboxes is how sandboxes are on this computer.
type ShownSandboxes struct {
	// Help says what the computer lacks. It is empty when it can run sandboxes.
	Help  domain.Help
	Ready domain.Ready
	// Kept counts the sandboxes there are, and Running holds those that run.
	Kept    int
	Running []shared.MadeSandbox
	// RunningMB is what those have together.
	RunningMB int
	// Disk is how many bytes everything takes now.
	Disk int64
	// Size is what each new one gets.
	Size shared.SandboxSize
}

// ShowSandboxesUseCase says how sandboxes are on this computer.
type ShowSandboxesUseCase struct {
	maker     domain.Maker
	sandboxes domain.ListSandboxes
	sizes     domain.Sizes
}

// NewShowSandboxesUseCase returns the use case over maker, sandboxes and sizes.
func NewShowSandboxesUseCase(maker domain.Maker, sandboxes domain.ListSandboxes, sizes domain.Sizes) ShowSandboxesUseCase {
	return ShowSandboxesUseCase{maker, sandboxes, sizes}
}

// Execute changes nothing.
func (u ShowSandboxesUseCase) Execute(ctx context.Context) (ShownSandboxes, error) {
	shown := ShownSandboxes{Help: u.maker.Lacks().Help()}
	var err error
	if shown.Size, err = u.sizes.Size(); err != nil {
		return shown, err
	}
	// What was set up before the computer lost what it needs still takes its space.
	if shown.Disk, err = u.maker.Disk(); err != nil {
		return shown, err
	}
	if shown.Ready, err = u.maker.Ready(); err != nil || shown.Ready == domain.No {
		return shown, err
	}
	made, err := u.sandboxes.List(ctx)
	shown.Kept = len(made)
	shown.Running = slices.DeleteFunc(made, func(s shared.MadeSandbox) bool { return !s.Running })
	for _, sandbox := range shown.Running {
		shown.RunningMB += sandbox.MemoryMB
	}
	return shown, err
}
