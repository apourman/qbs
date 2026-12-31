package usecases

import "github.com/apourman/qbs/core/sandboxes/domain"

// SwitchOnSandboxesUseCase switches on the part of Windows that sandboxes need, once the user
// says so. Windows asks for an administrator for it.
type SwitchOnSandboxesUseCase struct{ windows domain.WindowsPart }

// NewSwitchOnSandboxesUseCase returns the use case over windows.
func NewSwitchOnSandboxesUseCase(windows domain.WindowsPart) SwitchOnSandboxesUseCase {
	return SwitchOnSandboxesUseCase{windows}
}

// SwitchOnSandboxesInput asks the user, once, after what help says.
type SwitchOnSandboxesInput struct{ Ask func(help domain.Help) bool }

// Execute does nothing where the part is on, or where something else is missing, and reports
// whether it switched the part on.
func (u SwitchOnSandboxesUseCase) Execute(in SwitchOnSandboxesInput) (bool, error) {
	lack := u.windows.Lacks()
	if lack != domain.NoHypervisor || !in.Ask(lack.Help()) {
		return false, nil
	}
	return true, u.windows.SwitchOn()
}
