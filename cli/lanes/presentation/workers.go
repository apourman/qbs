// Package presentation runs qbs workers.
package presentation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// SignInToAgent lets the user sign in to one agent.
type SignInToAgent interface {
	Execute(ctx context.Context, in usecases.SignInToAgentInput) (signedIn bool, err error)
}

// Agent is one that workers can be.
type Agent struct {
	Name          string
	SignInToAgent SignInToAgent
}

// Commands runs qbs workers.
type Commands struct {
	// Agents has the usual one first, who all chats are too.
	Agents []Agent
	// Terminal is the user's own. The agent's command gets it as it is, so qbs reads nothing
	// of what is typed or answered there.
	Terminal lanes.Terminal
}

// consoleSteps say what to pick at Claude's own prompt for a Console account, which qbs does not drive.
const consoleSteps = `In Claude's program:
1. Pick a look if it asks. Choose Anthropic Console account, then Sign in with your
   Console account. Do not choose Create an API key: that key would not reach your workers.
2. Open the address it shows, sign in there, and paste the code back.
3. When it says that you are signed in, press Ctrl+C twice to leave.
   If it asks how to sign in once more, press Esc first.
`

// Workers runs qbs workers args.
func (c Commands) Workers(args []string, stdout io.Writer) error {
	console := len(args) > 1 && args[len(args)-1] == "--console"
	if console {
		args = args[:len(args)-1]
	}
	if len(args) == 0 || len(args) > 2 || args[0] != "sign-in" {
		return errors.New("workers takes sign-in, and the name of an agent such as codex or --console after it")
	}
	agent := c.Agents[0]
	if len(args) == 2 {
		i := slices.IndexFunc(c.Agents, func(a Agent) bool { return strings.EqualFold(a.Name, args[1]) })
		if i < 0 {
			return fmt.Errorf("qbs knows no agent called %s", args[1])
		}
		agent = c.Agents[i]
	}
	if _, err := fmt.Fprintf(stdout, "Starting a sandbox to sign in to %s in. What you type goes to %s's own command, and qbs does not read it.\n", agent.Name, agent.Name); err != nil {
		return err
	}
	if console && agent.Name == c.Agents[0].Name {
		if _, err := fmt.Fprint(stdout, consoleSteps); err != nil {
			return err
		}
	}
	signedIn, err := agent.SignInToAgent.Execute(context.Background(), usecases.SignInToAgentInput{Terminal: c.Terminal, Console: console})
	if trouble, ok := errors.AsType[lanes.Trouble](err); ok && trouble.Help == lanes.SetUp {
		return errors.New(trouble.Text + " Run: qbs sandboxes setup")
	}
	if err != nil {
		return err
	}
	if !signedIn {
		hint := ""
		if console {
			hint = ", and choose Sign in with your Console account"
		}
		return errors.New("you are not signed in; run it again" + hint)
	}
	who := "workers"
	if agent.Name == c.Agents[0].Name {
		who = "chats and workers"
	}
	if _, err := fmt.Fprintf(stdout, "You are signed in, for the %s of every project.\n", who); err != nil || !console {
		return err
	}
	// Claude does not tell which sign-in it has, so leaving its prompt early looks the same.
	_, err = fmt.Fprintln(stdout, "If you left before signing in there, your earlier sign-in is still the one in use.")
	return err
}
