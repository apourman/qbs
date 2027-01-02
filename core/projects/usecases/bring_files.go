package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// BringFilesInput names files and folders that Git leaves out of a project.
type BringFilesInput struct {
	Source projects.Source
	Name   string
	// Paths are what the user picked.
	Paths []string
	// Report hears how many files are here.
	Report func(done int)
}

// BroughtFiles is what came of it.
type BroughtFiles struct {
	Files int
	// Left are links that were not made here.
	Left []string
}

// BringFilesUseCase copies what the user picked of what Git leaves out of a project, once its code
// is here.
type BringFilesUseCase struct{ copies projects.Copies }

// NewBringFilesUseCase returns the use case over copies.
func NewBringFilesUseCase(copies projects.Copies) BringFilesUseCase { return BringFilesUseCase{copies} }

// Execute compares names, sizes and dates once all are here.
func (u BringFilesUseCase) Execute(in BringFilesInput) (BroughtFiles, error) {
	dir, _ := u.copies.CodeHere(in.Name)
	files, left, err := u.copies.Files(in.Source.Place, dir, in.Paths, in.Report)
	return BroughtFiles{files, left}, err
}
