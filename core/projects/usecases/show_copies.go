package usecases

import (
	"errors"
	"io/fs"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// Where says where a project's code is saved.
type Where string

const (
	// NoRepository is a folder that Git does not keep.
	NoRepository Where = ""
	// NowhereElse is code that is only in its folder.
	NowhereElse Where = "here"
	// InForgejo is the Forgejo that qbs works with.
	InForgejo Where = "forgejo"
	// InQbsOff is the Forgejo that comes with qbs, which qbs does not work with now.
	InQbsOff Where = "off"
	// Elsewhere is anywhere else, such as GitHub.
	Elsewhere Where = "elsewhere"
)

// ShownCopy is the copy on GitHub of what is in Forgejo.
type ShownCopy struct {
	On bool
	// To is its owner and name on GitHub.
	To string
	// Failed says why GitHub did not get the last one, or is "".
	Failed string
	// Behind says that GitHub lacks some of what Forgejo has, and Public that everyone can see
	// it there.
	Behind, Public bool
	// NoLarge counts the project's large files when Forgejo does not send those there.
	NoLarge int
	// Unchecked says why GitHub could not be asked, or is "".
	Unchecked string
}

// ShownCopies is how a project's code is saved.
type ShownCopies struct {
	In Where
	// Qbs says that the Forgejo is the one that comes with qbs.
	Qbs bool
	// Doing says how it is being saved now, or is "". Nothing else was asked meanwhile.
	Doing string
	// Unsent counts the changes on this computer that Forgejo lacks.
	Unsent int
	// Problem says why Forgejo does not have them, or could not be asked, or is "".
	Problem string
	// Left are the large files that Forgejo lacks.
	Left projects.LargeLeft
	// Unreachable says why Forgejo could not be asked about the copy and the large files, or is "".
	// Copy and Left say nothing then.
	Unreachable string
	Copy        ShownCopy
}

// ShowCopiesUseCase says where a project's code is saved, and how its copies are.
type ShowCopiesUseCase struct {
	checkout projects.Checkout
	forgejo  projects.Forgejo
	github   projects.GitHub
	bundled  projects.Bundled
	reports  projects.Reports
}

// NewShowCopiesUseCase returns the use case over checkout, the two hosts, bundled and
// reports.
func NewShowCopiesUseCase(checkout projects.Checkout, forgejo projects.Forgejo, github projects.GitHub, bundled projects.Bundled, reports projects.Reports) ShowCopiesUseCase {
	return ShowCopiesUseCase{checkout, forgejo, github, bundled, reports}
}

// Execute changes nothing. It asks GitHub only for a project whose copy is on.
func (u ShowCopiesUseCase) Execute(dir string) (ShownCopies, error) {
	branches, byDefault, err := u.checkout.Branches(dir)
	if err != nil {
		return ShownCopies{}, nil
	}
	origin, err := u.checkout.Remote(dir, "origin")
	if err != nil {
		return ShownCopies{}, err
	}
	doing := u.reports.Doing(dir)
	if origin == "" {
		return ShownCopies{In: NowhereElse, Doing: doing}, nil
	}
	own := u.bundled.Address()
	repository, ours := u.forgejo.Named(origin)
	if !ours {
		if own != "" && strings.HasPrefix(origin, own+"/") {
			return ShownCopies{In: InQbsOff}, nil
		}
		return ShownCopies{In: Elsewhere}, nil
	}
	shown := ShownCopies{In: InForgejo, Qbs: own != "" && u.forgejo.Address() == own, Doing: doing}
	if doing != "" {
		return shown, nil
	}
	for _, branch := range projects.Watched(branches, byDefault) {
		unsent, err := u.checkout.Unsent(dir, branch, "")
		if err != nil {
			return shown, err
		}
		shown.Unsent = max(shown.Unsent, unsent.Count)
	}
	if shown.Unsent > 0 {
		shown.Problem = u.reports.Why(dir)
	}
	copies, err := u.forgejo.Copies(repository)
	if err == nil {
		shown.Left, err = u.forgejo.Left(dir, repository)
	}
	if err != nil {
		shown.Unreachable = err.Error()
		return shown, nil
	}
	shown.Left.From = u.checkout.CameFrom(dir)
	if len(copies) > 0 {
		shown.Copy = u.copy(repository, copies)
		if projects.Shown(copies).Key != "" { // Forgejo sends no large files where it signs in with a key
			shown.Copy.NoLarge = shown.Left.All
		}
	}
	return shown, nil
}

func (u ShowCopiesUseCase) copy(repository projects.Repository, copies []projects.Copy) ShownCopy {
	one := projects.Shown(copies)
	shown := ShownCopy{On: true, To: one.To, Failed: one.Problem}
	there, err := u.github.Look(shown.To)
	if errors.Is(err, fs.ErrNotExist) {
		shown.Unchecked = "GitHub has no repository " + shown.To + " any more, or this sign-in cannot see it."
		return shown
	}
	var on, from map[string]string
	if err == nil {
		shown.Public = !there.Private
		if on, err = u.github.Branches(there); err == nil {
			from, err = u.forgejo.Branches(repository)
		}
	}
	if err != nil {
		shown.Unchecked = err.Error()
		return shown
	}
	shown.Behind = !projects.Complete(on, from)
	return shown
}
