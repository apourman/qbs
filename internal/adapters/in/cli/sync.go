package cli

import (
	"fmt"
	"io"
	"strings"
)

func (c Commands) syncAll(input io.Reader, stdout io.Writer) error {
	catalog, err := c.Skills.Catalog()
	if err != nil {
		return err
	}
	skillCopies, skippedCopies, err := c.Skills.SyncCopies(catalog, input, stdout)
	if err != nil {
		return err
	}
	agentCount, err := c.Agents.Install()
	if err != nil {
		return err
	}
	instructions, err := c.Workspace.SyncInstructions()
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "Synchronized %d skill copy/copies (%d skipped) and %d agent(s) globally\n", skillCopies, skippedCopies, agentCount); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Synchronized shared instructions: %s\n", strings.Join(instructions, ", "))
	return err
}
