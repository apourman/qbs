// Package presentation runs qbs save, and qbs bring, which brings in a project from elsewhere.
package presentation

import (
	"errors"
	"fmt"
	"io"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	making "github.com/apourman/qbs/core/projects/usecases"
)

// FindProject is the workspace feature's use case these commands call.
type FindProject interface {
	Execute(dir string) (root string, err error)
}

// SaveProject is the use case behind it.
type SaveProject interface {
	Execute(in making.SaveProjectInput) (making.SavedProject, error)
}

// Commands runs qbs save and qbs bring.
type Commands struct {
	FindProject FindProject
	SaveProject SaveProject
	// Bringing returns what brings projects in to folder.
	Bringing func(folder string) (LookAtOriginal, BringInProject)
}

// Save saves the project of the directory cwd returns in the Forgejo that qbs works with,
// under the name args gives or else that of its folder.
func (c Commands) Save(args []string, cwd func() (string, error), stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("save takes a name for the repository at most")
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	root, err := c.FindProject.Execute(dir)
	if err != nil {
		return err
	}
	in := making.SaveProjectInput{Dir: root}
	if len(args) == 1 {
		in.Name = args[0]
	}
	saved, err := c.SaveProject.Execute(in)
	if err != nil {
		return err
	}
	if saved.Refusal != "" {
		return errors.New(saved.Refusal)
	}
	_, err = fmt.Fprintf(stdout, "Saved in Forgejo as %s: %s\n", shared.Printable(saved.Repository.Name), shared.Printable(saved.Repository.Address))
	return err
}
