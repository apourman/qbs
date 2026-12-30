// Package presentation runs qbs notes.
package presentation

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	domain "github.com/apourman/qbs/core/shared/domain"
)

// FindProject is the workspace feature's use case this command calls.
type FindProject interface {
	Execute(dir string) (root string, err error)
}

// FindNotes is the use case behind qbs notes.
type FindNotes interface {
	Execute(project string) (domain.Notes, error)
}

// Commands runs qbs notes.
type Commands struct {
	FindProject FindProject
	FindNotes   FindNotes
	// These run qbs notes move.
	ShowMove      ShowMove
	MoveNotes     MoveNotes
	MoveNotesBack MoveNotesBack
	LetOldNotesGo LetOldNotesGo
	Memories      Memories
}

// Notes runs qbs notes args from the directory cwd returns. It prints one line, for
// scripts: the folder of the project's notes, or that of the kind args names, which need
// not be there yet. With move it moves them instead.
func (c Commands) Notes(args []string, cwd func() (string, error), stdout io.Writer) error {
	if len(args) > 0 && args[0] == "move" {
		return c.move(args[1:], cwd, stdout)
	}
	switch {
	case len(args) > 1:
		return errors.New("notes takes one kind of note at most: " + kinds("or"))
	case len(args) == 1 && args[0] != domain.Memory && !slices.Contains(domain.NoteFolders, args[0]):
		return fmt.Errorf("notes knows no %q, only %s", args[0], kinds("and"))
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	root, err := c.FindProject.Execute(dir)
	if err != nil {
		return err
	}
	found, err := c.FindNotes.Execute(root)
	if err != nil {
		return err
	}
	if found.Dir == "" {
		return fmt.Errorf("no notes for %s; run qbs init first", root)
	}
	path := found.Dir
	if len(args) == 1 {
		path = found.Folders[args[0]].Path
	}
	_, err = fmt.Fprintln(stdout, shared.Printable(path))
	return err
}

// kinds lists the kinds of note there are.
func kinds(last string) string {
	return strings.Join(domain.NoteFolders, ", ") + " " + last + " " + domain.Memory
}
