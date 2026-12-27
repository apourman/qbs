package usecases

import projects "github.com/apourman/qbs/qbs/projects/domain"

// MadeHome is where a new project's notes are.
type MadeHome struct {
	// Dir is "" when the notes stay with the code, as without a vault.
	Dir string
	// Refusal says why the project cannot be made. Nothing was.
	Refusal string
}

// MakeHomeUseCase starts a project with a home for its notes.
type MakeHomeUseCase struct{ disk projects.Disk }

// NewMakeHomeUseCase returns the use case over disk.
func NewMakeHomeUseCase(disk projects.Disk) MakeHomeUseCase { return MakeHomeUseCase{disk} }

// Execute refuses a name in use before it makes anything.
func (u MakeHomeUseCase) Execute(p projects.NewProject) (MadeHome, error) {
	var found projects.Found
	if slug := p.Slug(); slug != "" {
		var err error
		if found, err = u.disk.Find(slug); err != nil {
			return MadeHome{}, err
		}
	}
	if refusal := p.Refusal(found); refusal != "" {
		return MadeHome{Refusal: refusal}, nil
	}
	dir, err := u.disk.MakeHome(projects.Card{Slug: p.Slug(), Name: p.Name, SaveOnline: p.SaveOnline})
	return MadeHome{Dir: dir}, err
}
