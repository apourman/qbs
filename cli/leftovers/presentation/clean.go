// Package presentation runs qbs clean.
package presentation

import (
	"errors"
	"fmt"
	"io"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	leftovers "github.com/apourman/qbs/core/leftovers/usecases"
)

// CleanLeftovers is the use case this command calls.
type CleanLeftovers interface {
	Execute(leftovers.CleanLeftoversInput) ([]leftovers.Leftover, error)
}

// Commands runs qbs clean.
type Commands struct {
	// CleanLeftovers opens the use case for the repository holding dir.
	CleanLeftovers func(dir string) (CleanLeftovers, error)
	// WSL means this runs inside Windows.
	WSL bool
}

// Clean runs qbs clean args from the directory cwd returns: it prints what
// old sessions left there and, with --apply, removes what may go.
func (c Commands) Clean(args []string, cwd func() (string, error), stdout io.Writer) error {
	apply := len(args) == 1 && args[0] == "--apply"
	if len(args) > 0 && !apply {
		return errors.New("clean accepts only --apply")
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	cleanLeftovers, err := c.CleanLeftovers(dir)
	if err != nil {
		return err
	}
	found, err := cleanLeftovers.Execute(leftovers.CleanLeftoversInput{Apply: apply})
	if err != nil {
		return err
	}
	return c.report(found, apply, stdout)
}

func (c Commands) report(found []leftovers.Leftover, apply bool, stdout io.Writer) error {
	gone, stay, total := "remove", "keep", "%s can go, %s stays. Run qbs clean --apply to remove it.\n"
	if apply {
		gone, stay, total = "removed", "kept", "%s removed, %s stays.\n"
	}
	var freed, left int64
	failed := 0
	for _, item := range found {
		action, reason := gone, ""
		switch {
		case item.Err != nil:
			action, reason = "failed", " ("+item.Err.Error()+")"
			failed++
			left += item.Size
		case item.Kept != "":
			action, reason = stay, " ("+item.Kept+")"
			left += item.Size
		default:
			freed += item.Size
		}
		if _, err := fmt.Fprintf(stdout, "%-7s %9s  %s%s\n", action, size(item.Size), shared.Printable(item.Path), shared.Printable(reason)); err != nil {
			return err
		}
	}
	if len(found) == 0 {
		if _, err := fmt.Fprintln(stdout, "Nothing to clean."); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(stdout, "\n"+total, size(freed), size(left)); err != nil {
		return err
	}
	if apply && c.WSL {
		if _, err := fmt.Fprintln(stdout, "Windows gets this space back on C: only after the WSL disk is compacted."); err != nil {
			return err
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d could not be removed", failed)
	}
	return nil
}

// size writes bytes the way du -h does, in powers of 1024.
func size(bytes int64) string {
	units := []string{"KB", "MB", "GB"}
	value := float64(bytes) / 1024
	for len(units) > 1 && value >= 1024 {
		value /= 1024
		units = units[1:]
	}
	return fmt.Sprintf("%.1f %s", value, units[0])
}
