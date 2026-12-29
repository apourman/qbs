package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// MakeCodeUseCase makes a project's code folder.
type MakeCodeUseCase struct{ disk projects.Disk }

// NewMakeCodeUseCase returns the use case over disk.
func NewMakeCodeUseCase(disk projects.Disk) MakeCodeUseCase { return MakeCodeUseCase{disk} }

// Execute returns where the code folder is.
func (u MakeCodeUseCase) Execute(p projects.NewProject) (dir string, err error) {
	return u.disk.MakeCode(p.Slug(), p.Name, p.About)
}
