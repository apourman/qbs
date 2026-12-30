// Package presentation runs qbs workers.
package presentation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// SignIn lets the user sign in to the agent that workers are.
type SignIn interface {
	Execute(ctx context.Context, terminal lanes.Terminal) (signedIn bool, err error)
}

// Commands runs qbs workers.
type Commands struct {
	SignIn SignIn
	// Terminal is the user's own. The agent's command gets it as it is, so qbs reads nothing
	// of what is typed or answered there.
	Terminal lanes.Terminal
}

// Workers runs qbs workers args.
func (c Commands) Workers(args []string, stdout io.Writer) error {
	if strings.Join(args, " ") != "sign-in" {
		return errors.New("workers takes sign-in")
	}
	if _, err := fmt.Fprintln(stdout, "Starting a sandbox to sign in to Claude in. What you type goes to Claude's own command, and qbs does not read it."); err != nil {
		return err
	}
	signedIn, err := c.SignIn.Execute(context.Background(), c.Terminal)
	if trouble, ok := errors.AsType[lanes.Trouble](err); ok && trouble.Help == lanes.SetUp {
		return errors.New(trouble.Text + " Run: qbs sandboxes setup")
	}
	if err != nil {
		return err
	}
	if !signedIn {
		return errors.New("you are not signed in; run it again")
	}
	_, err = fmt.Fprintln(stdout, "You are signed in, for the workers of every project.")
	return err
}
