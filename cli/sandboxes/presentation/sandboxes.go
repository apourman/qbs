// Package presentation runs qbs sandboxes.
package presentation

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/apourman/qbs/core/sandboxes/domain"
	"github.com/apourman/qbs/core/sandboxes/usecases"
)

// The use cases behind qbs sandboxes.
type (
	// ShowSandboxes says how sandboxes are on this computer.
	ShowSandboxes interface {
		Execute(ctx context.Context) (usecases.ShownSandboxes, error)
	}
	// SetUpSandboxes makes them ready.
	SetUpSandboxes interface {
		Execute(ctx context.Context, input usecases.SetUpSandboxesInput) (refusal string, err error)
	}
	// RemoveSandboxes takes everything about them away.
	RemoveSandboxes interface {
		Execute(ctx context.Context) error
	}
)

// Commands runs qbs sandboxes.
type Commands struct {
	ShowSandboxes   ShowSandboxes
	SetUpSandboxes  SetUpSandboxes
	RemoveSandboxes RemoveSandboxes
}

// Sandboxes runs qbs sandboxes args.
func (c Commands) Sandboxes(args []string, input io.Reader, stdout io.Writer) error {
	ctx := context.Background()
	switch strings.Join(args, " ") {
	case "":
		return c.show(ctx, stdout)
	case "setup":
		return c.setUp(ctx, stdout)
	case "remove":
		return c.remove(ctx, input, stdout)
	}
	return errors.New("sandboxes takes setup or remove, or nothing")
}

func (c Commands) show(ctx context.Context, stdout io.Writer) error {
	shown, err := c.ShowSandboxes.Execute(ctx)
	if err != nil {
		return err
	}
	takes := fmt.Sprintf("Everything about them takes %.1f GB on this computer.", float64(shown.Disk)/(1<<30))
	if shown.Help.What != "" {
		// What was set up before the computer lost what it needs still takes its space.
		if shown.Disk > 0 {
			if _, err := fmt.Fprintln(stdout, takes); err != nil {
				return err
			}
		}
		return lacks(shown.Help, stdout)
	}
	said := []string{"Sandboxes are not ready yet. To make them ready, run: qbs sandboxes setup"}
	if shown.Ready == domain.No && shown.Disk > 0 {
		said = append(said, takes)
	}
	if shown.Ready != domain.No {
		size := shown.Size
		said = []string{"Sandboxes are ready.",
			takes,
			fmt.Sprintf("Running: %d of %d, with %.1f GB of memory.", len(shown.Running), shown.Kept, float64(shown.RunningMB)/1024),
			fmt.Sprintf("A new one gets %d GB of memory, up to %d GB while it runs, and at most %d GB of disk.", size.Memory, size.MostMemory, size.Disk)}
	}
	if shown.Ready == domain.Older {
		said = append(said, "This qbs brings a newer starting image. To get it, run: qbs sandboxes setup")
	}
	_, err = fmt.Fprintln(stdout, strings.Join(said, "\n"))
	return err
}

// lacks says what the user does, and fails, for scripts.
func lacks(help domain.Help, stdout io.Writer) error {
	for i, step := range help.Steps {
		if _, err := fmt.Fprintf(stdout, "%d. %s\n", i+1, step); err != nil {
			return err
		}
	}
	if help.Command != "" {
		if _, err := fmt.Fprintf(stdout, "\nThe command: %s\n\n", help.Command); err != nil {
			return err
		}
	}
	return errors.New(help.What)
}

func (c Commands) setUp(ctx context.Context, stdout io.Writer) error {
	shown, err := c.ShowSandboxes.Execute(ctx)
	if err == nil && shown.Help.What != "" {
		return lacks(shown.Help, stdout)
	}
	step := ""
	refusal, err := c.SetUpSandboxes.Execute(ctx, usecases.SetUpSandboxesInput{Report: func(doing string) {
		// The percents of the download are for a page, which shows them in one place.
		if doing, _, _ = strings.Cut(doing, ","); doing != step {
			step = doing
			_, _ = fmt.Fprintln(stdout, doing+"…")
		}
	}})
	if err != nil {
		return err
	}
	if refusal != "" {
		return errors.New(refusal)
	}
	_, err = fmt.Fprintln(stdout, "Sandboxes are ready.")
	return err
}

func (c Commands) remove(ctx context.Context, input io.Reader, stdout io.Writer) error {
	// What cannot be read is what somebody may want to remove.
	if shown, err := c.ShowSandboxes.Execute(ctx); err != nil || shown.Kept > 0 {
		every := fmt.Sprintf("every sandbox (%d)", shown.Kept)
		if err != nil {
			every = "every sandbox"
		}
		if _, err := fmt.Fprintf(stdout, "This ends and deletes %s with everything in it that was not brought back. Go on? [y/N] ", every); err != nil {
			return err
		}
		answer, _ := bufio.NewReader(input).ReadString('\n')
		if answer = strings.ToLower(strings.TrimSpace(answer)); answer != "y" && answer != "yes" {
			return errors.New("nothing was removed")
		}
	}
	if err := c.RemoveSandboxes.Execute(ctx); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, "Everything about sandboxes is removed.")
	return err
}
