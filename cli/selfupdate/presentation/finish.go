package presentation

import (
	"errors"
	"fmt"
	"io"
	"strings"

	printed "github.com/apourman/qbs/cli/shared/presentation"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// ErrPartFailed says that qbs is updated and another part is not. The line of that part
// says why.
var ErrPartFailed = errors.New("not everything is updated; run qbs update again to finish")

// Finish runs qbs finish-update args, with which an older qbs has this one finish an update:
// see contracts/finish-update.md.
func (c Commands) Finish(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 {
		return errors.New("finish-update does not accept arguments")
	}
	var failed error
	report := func(part string) { fmt.Fprintf(stderr, "%sthe %s\n", selfupdate.Doing, part) }
	for _, part := range c.FinishUpdate.Execute(report) {
		if part.Err != nil {
			failed = ErrPartFailed
		}
		if _, err := fmt.Fprintln(stdout, printed.Printable(line(part))); err != nil {
			return err
		}
	}
	return failed
}

// line says what happened to part.
func line(part workflows.FinishedPart) string {
	if errors.As(part.Err, new(shared.TakenForVirus)) {
		return fmt.Sprintf("could not update the %s: Windows took the new one for a virus. The earlier one is still there and works. Try again later", part.Name)
	}
	if part.Err != nil {
		return fmt.Sprintf("could not update the %s: %v", part.Name, part.Err)
	}
	were := "was"
	if strings.HasSuffix(part.Name, "s") { // a part of many
		were = "were"
	}
	said := fmt.Sprintf("the %s %s up to date", part.Name, were)
	if part.Updated {
		said = "updated the " + part.Name
	}
	for _, name := range part.Changed {
		said += fmt.Sprintf(". %s was not updated because you changed it", name)
	}
	if len(part.Changed) > 0 {
		said += ". qbs sync asks before it replaces what you changed"
	}
	return said
}
