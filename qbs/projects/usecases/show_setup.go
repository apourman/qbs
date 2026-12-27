// Package usecases holds the steps that make a new project. Each looks at what
// is already there, so a run that stopped part-way can be repeated.
package usecases

import projects "github.com/apourman/qbs/qbs/projects/domain"

// Setup is what this computer has for making projects.
type Setup struct {
	// Folder is where code folders go, and Vault where notes go, or "".
	Folder, Vault   string
	Forgejo, GitHub Ready
}

// Ready says whether a host can be used.
type Ready struct {
	// Account is who the user is there, or "" when Problem says why it cannot be
	// used.
	Account, Problem string
}

// ShowSetupUseCase says what a new project can use here.
type ShowSetupUseCase struct {
	disk    projects.Disk
	forgejo projects.Forgejo
	github  projects.GitHub
}

// NewShowSetupUseCase returns the use case over disk and the two hosts.
func NewShowSetupUseCase(disk projects.Disk, forgejo projects.Forgejo, github projects.GitHub) ShowSetupUseCase {
	return ShowSetupUseCase{disk, forgejo, github}
}

// Execute asks both hosts who the user is.
func (u ShowSetupUseCase) Execute() Setup {
	folder, vault := u.disk.Places()
	return Setup{folder, vault, ready(u.forgejo), ready(u.github)}
}

func ready(host projects.Host) Ready {
	account, err := host.Account()
	if err != nil {
		return Ready{Problem: err.Error()}
	}
	return Ready{Account: account}
}
