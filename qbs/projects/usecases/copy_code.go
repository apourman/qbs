package usecases

import (
	"errors"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// looks is how often CopyCodeUseCase looks for the code on GitHub, pausing
// between, before it gives up.
const looks = 30

// CopyCodeInput names the project, its code folder and its repository on
// Forgejo.
type CopyCodeInput struct {
	HostCodeInput
	Repository projects.Repository
}

// CopyCodeUseCase makes Forgejo keep a private copy of a project's code on
// GitHub. Forgejo signs in with a key of its own that opens only that copy.
type CopyCodeUseCase struct {
	checkout projects.Checkout
	forgejo  projects.Forgejo
	github   projects.GitHub
	pause    func()
}

// NewCopyCodeUseCase returns the use case over checkout and the two hosts. It
// calls pause between looks at whether the code has arrived.
func NewCopyCodeUseCase(checkout projects.Checkout, forgejo projects.Forgejo, github projects.GitHub, pause func()) CopyCodeUseCase {
	return CopyCodeUseCase{checkout, forgejo, github, pause}
}

// Execute returns the copy once it holds the same code. Only then does the code
// folder name it as a remote, since the page takes that for a copy.
func (u CopyCodeUseCase) Execute(in CopyCodeInput) (projects.Repository, error) {
	head, err := u.checkout.Head(in.Dir)
	if err != nil {
		return projects.Repository{}, err
	}
	copied, err := claim(u.github, "GitHub", in.Project, func(found projects.Repository) (bool, error) {
		main, err := u.github.Head(found, "main")
		return main == head, err
	})
	if err != nil {
		return copied, err
	}
	address := "git@github.com:" + copied.Name + ".git"
	kept, err := u.forgejo.Copy(in.Repository, address)
	if err != nil {
		return copied, err
	}
	if err := u.github.Allow(copied, kept.Key); err != nil {
		return copied, err
	}
	if err := u.forgejo.Update(in.Repository); err != nil {
		return copied, err
	}
	if !u.arrived(copied, head) {
		if kept, err := u.forgejo.Copy(in.Repository, address); err == nil && kept.Problem != "" {
			return copied, errors.New("Forgejo could not send the code to GitHub: " + kept.Problem)
		}
		return copied, errors.New("The code has not reached GitHub yet. Try again in a minute.")
	}
	if known, err := u.checkout.Remote(in.Dir, "github"); err != nil || known != "" {
		return copied, err
	}
	return copied, u.checkout.AddRemote(in.Dir, "github", copied.Address)
}

// arrived waits until copied has head on both branches.
func (u CopyCodeUseCase) arrived(copied projects.Repository, head string) bool {
	for look := range looks {
		if look > 0 {
			u.pause()
		}
		main, mainErr := u.github.Head(copied, "main")
		next, nextErr := u.github.Head(copied, "next")
		if mainErr == nil && nextErr == nil && main == head && next == head {
			return true
		}
	}
	return false
}
