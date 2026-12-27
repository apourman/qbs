package usecases

import (
	"errors"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// tries is how often CopyCodeUseCase has the code sent to GitHub, pausing
// between, before it gives up. The first can fail while the key is new.
const tries = 10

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
// calls pause before it tries again to send the code.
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
	if err := u.send(in.Repository, copied, head); err != nil {
		if kept, err := u.forgejo.Copy(in.Repository, address); err == nil && kept.Problem != "" {
			return copied, errors.New("Forgejo could not send the code to GitHub: " + kept.Problem)
		}
		return copied, err
	}
	if known, err := u.checkout.Remote(in.Dir, "github"); err != nil || known != "" {
		return copied, err
	}
	return copied, u.checkout.AddRemote(in.Dir, "github", copied.Address)
}

// send has Forgejo bring copied up to date until it has head on both branches.
func (u CopyCodeUseCase) send(from, copied projects.Repository, head string) error {
	var err error
	for try := range tries {
		if try > 0 {
			u.pause()
		}
		if err = u.forgejo.Update(from); err != nil {
			continue
		}
		main, mainErr := u.github.Head(copied, "main")
		next, nextErr := u.github.Head(copied, "next")
		if err = errors.Join(mainErr, nextErr); err == nil && main == head && next == head {
			return nil
		}
	}
	if err != nil {
		return err
	}
	return errors.New("The code has not reached GitHub yet. Try again in a minute.")
}
