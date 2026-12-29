// Package usecases holds the steps that make a new project, and what the user sets up
// for them. Each step looks at what is already there, so a run that stopped part-way can
// be repeated.
package usecases

import (
	"errors"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// Setup is what this computer has for making projects.
type Setup struct {
	projects.Places
	// Code is what the user chose. Until then it is what fits this computer, and
	// Chosen is false.
	Code            projects.CodeHome
	Chosen          bool
	Forgejo, GitHub Ready
	// Nearby is a Forgejo on this computer the user could connect, or nothing.
	Nearby projects.Server
	Author projects.Author
	// GitProblem says why Git cannot be used, and SettingsProblem why the user's
	// choices cannot be read, or "".
	GitProblem, SettingsProblem string
}

// Ready says whether a host can be used.
type Ready struct {
	// Account is who the user is there, or "" when Problem says why it cannot be
	// used.
	Account, Problem string
	// Broken says that the user connected it and it no longer works.
	Broken bool
	// NewToken says that a new token would make it work again.
	NewToken bool
	// Address is where the user's own server is, or "".
	Address string
	// Missing says that the program it is reached with is not installed, and Install is
	// the command that installs it, or "".
	Missing bool
	Install string
}

// ShowSetupUseCase says what a new project can use here.
type ShowSetupUseCase struct {
	disk     projects.Disk
	settings projects.SettingsStore
	git      projects.Git
	forgejo  projects.Forgejo
	github   projects.GitHub
}

// NewShowSetupUseCase returns the use case over disk, settings, git and the two hosts.
func NewShowSetupUseCase(disk projects.Disk, settings projects.SettingsStore, git projects.Git, forgejo projects.Forgejo, github projects.GitHub) ShowSetupUseCase {
	return ShowSetupUseCase{disk, settings, git, forgejo, github}
}

// Execute asks both hosts who the user is.
func (u ShowSetupUseCase) Execute() Setup {
	setup := Setup{Forgejo: ready(u.forgejo), GitHub: ready(u.github)}
	setup.Forgejo.Address = u.forgejo.Address()
	if setup.Forgejo.Account == "" {
		setup.Nearby = u.forgejo.Nearby()
	}

	var settings projects.Settings
	var err error
	if setup.Places, err = u.disk.Places(); err == nil {
		settings, err = u.settings.Settings()
	}
	if err != nil {
		setup.SettingsProblem = err.Error()
	}
	if setup.Code, setup.Chosen = settings.Code, settings.Code != ""; !setup.Chosen {
		// A server that stopped working is still where the user's code is.
		setup.Code = projects.UsualCodeHome(setup.Forgejo.Broken || setup.Forgejo.Address != "")
	}

	if setup.Author, err = u.git.Author(setup.Folder); err != nil {
		setup.GitProblem = err.Error()
	}
	return setup
}

func ready(host projects.Host) Ready {
	account, err := host.Account()
	if err != nil {
		var absent projects.NotConnected
		var expired projects.NeedsToken
		var program projects.NotInstalled
		missing := errors.As(err, &program)
		return Ready{Problem: err.Error(), Broken: !missing && !errors.As(err, &absent), NewToken: errors.As(err, &expired), Missing: missing, Install: string(program)}
	}
	return Ready{Account: account}
}
