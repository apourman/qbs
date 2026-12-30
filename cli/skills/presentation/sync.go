package presentation

import (
	"fmt"
	"io"
	"strings"

	shared "github.com/apourman/qbs/cli/shared/presentation"
)

// Sync runs qbs sync: it copies the catalog's skills, the built-in ones
// included, to every harness, then installs the agents and the shared
// instructions.
func (c Commands) Sync(input io.Reader, stdout io.Writer) error {
	synced, err := c.SyncSkills.Execute(replacementPrompt(input, stdout))
	if err != nil {
		return err
	}
	agentCount, err := c.InstallAgents.Execute()
	if err != nil {
		return err
	}
	instructions, err := c.SyncInstructions.Execute()
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "Synchronized %d skill copy/copies (%d skipped) and %d agent(s) globally\n", synced.Copied, synced.Skipped, agentCount); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Synchronized shared instructions: %s\n", shared.Printable(strings.Join(instructions, ", ")))
	return err
}
