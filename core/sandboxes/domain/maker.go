// Package domain holds what making sandboxes ready on this computer needs from the outside,
// and what a computer can lack for it.
package domain

import (
	"context"
	"fmt"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Ready says how far a computer is.
type Ready string

const (
	// No says that nothing can be started yet.
	No Ready = ""
	// Older says that sandboxes work, and that this qbs would set up something newer.
	Older Ready = "older"
	// Current says that they work as this qbs sets them up.
	Current Ready = "current"
)

// Maker brings what makes sandboxes to this computer, and takes it away again. Each step
// looks at what is already there, so one that stopped part-way can be repeated.
type Maker interface {
	// Lacks returns what this computer needs before it can run a sandbox, or "".
	Lacks() Lack
	Ready() (Ready, error)
	// Fetch downloads the program that qbs was tested with and checks it. It calls report
	// with how much of it is there, in percent.
	Fetch(ctx context.Context, report func(percent int)) error
	// Prepare makes the starting image. It calls report as Fetch does, with a good guess.
	Prepare(ctx context.Context, report func(percent int)) error
	// Try starts a sandbox from it and, when all that should be in it works, has every new
	// one start from it.
	Try(ctx context.Context) error
	// Remove ends every sandbox and deletes all there is of them. It fails with an Unended when
	// all is deleted and one may still run.
	Remove(ctx context.Context) error
	// Disk returns how many bytes everything takes now, not how many it may.
	Disk() (int64, error)
}

// Unended names the sandboxes that could not be ended when everything about them was deleted.
// It is empty when nobody could tell which there were.
type Unended []string

func (u Unended) Error() string {
	const until = "may go on without its files until you restart the computer."
	if len(u) == 0 {
		return "Everything about sandboxes was deleted, but qbs could not ask which were running. One that was " + until
	}
	return fmt.Sprintf("Everything about sandboxes was deleted, but qbs could not end %s. What still runs %s", strings.Join(u, ", "), until)
}

// Sizes keeps what each new sandbox gets.
type Sizes interface {
	// Size returns the usual size until the user has chosen one.
	Size() (shared.SandboxSize, error)
	Keep(shared.SandboxSize) error
}

// Computer says what this computer has.
type Computer interface {
	Memory() (shared.ComputerMemory, error)
}

// ListSandboxes says which sandboxes there are.
type ListSandboxes interface {
	List(ctx context.Context) ([]shared.MadeSandbox, error)
}
