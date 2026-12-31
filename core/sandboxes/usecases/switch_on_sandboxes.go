package usecases

import "github.com/apourman/qbs/core/sandboxes/domain"

// SwitchOnSandboxesUseCase switches on the part of Windows that sandboxes need, once the user
// says so. Windows asks for an administrator for it.
type SwitchOnSandboxesUseCase struct{ windows domain.WindowsPart }

// NewSwitchOnSandboxesUseCase returns the use case over windows.
func NewSwitchOnSandboxesUseCase(windows domain.WindowsPart) SwitchOnSandboxesUseCase {
	return SwitchOnSandboxesUseCase{windows}
}

// SwitchOnSandboxesInput is the user's answer, which is no until they were asked.
type SwitchOnSandboxesInput struct{ Yes bool }

// SwitchedOnSandboxes is what was done.
type SwitchedOnSandboxes struct {
	// Asks says that nothing was done: the part is off, and Help says so.
	Asks bool
	Help domain.Help
	// On says that the part was switched on.
	On bool
}

// Execute does nothing where the part is on, or where something else is missing.
func (u SwitchOnSandboxesUseCase) Execute(in SwitchOnSandboxesInput) (SwitchedOnSandboxes, error) {
	lack := u.windows.Lacks()
	switch {
	case lack != domain.NoHypervisor:
		return SwitchedOnSandboxes{}, nil
	case !in.Yes:
		return SwitchedOnSandboxes{Asks: true, Help: lack.Help()}, nil
	}
	err := u.windows.SwitchOn()
	return SwitchedOnSandboxes{On: err == nil}, err
}
