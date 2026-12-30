package usecases

import (
	"errors"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// StopCopyUseCase ends the copy on GitHub of a project's code. GitHub keeps what it has.
type StopCopyUseCase struct {
	checkout projects.Checkout
	forgejo  projects.Forgejo
}

// NewStopCopyUseCase returns the use case over checkout and forgejo.
func NewStopCopyUseCase(checkout projects.Checkout, forgejo projects.Forgejo) StopCopyUseCase {
	return StopCopyUseCase{checkout, forgejo}
}

// Execute ends every sending to GitHub, however it was set up, and forgets the copy in the
// code folder, so that the page no longer counts on it.
func (u StopCopyUseCase) Execute(dir string) error {
	origin, err := u.checkout.Remote(dir, "origin")
	if err != nil {
		return err
	}
	repository, ours := u.forgejo.Named(origin)
	if !ours {
		return errors.New("Its code is not in the Forgejo that qbs works with, so qbs cannot change its copy.")
	}
	copies, err := u.forgejo.Copies(repository)
	if err != nil {
		return err
	}
	for _, one := range copies {
		if err := u.forgejo.StopCopy(repository, one); err != nil {
			return err
		}
	}
	remote, err := u.checkout.Remote(dir, "github")
	if err != nil {
		return err
	}
	if strings.Contains(remote, "github.com") {
		if err := u.checkout.RemoveRemote(dir, "github"); err != nil {
			return err
		}
	}
	return u.checkout.DeclineCopy(dir, true)
}
