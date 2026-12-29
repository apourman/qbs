package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// MadeHome is where a new project's notes are.
type MadeHome struct {
	Dir string
	// Refusal says why the project cannot be made. Nothing was.
	Refusal string
}

// MakeHomeUseCase starts a project with a home for its notes.
type MakeHomeUseCase struct {
	disk            projects.Disk
	forgejo, github projects.Host
}

// NewMakeHomeUseCase returns the use case over disk and the two hosts.
func NewMakeHomeUseCase(disk projects.Disk, forgejo, github projects.Host) MakeHomeUseCase {
	return MakeHomeUseCase{disk, forgejo, github}
}

// Execute refuses a name in use, here or where the code will live, before it makes
// anything.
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
	// What an earlier run made there is this project's own.
	if found.Folder == "" {
		if refusal := u.taken(p); refusal != "" {
			return MadeHome{Refusal: refusal}, nil
		}
	}
	dir, err := u.disk.MakeHome(projects.Card{Slug: p.Slug(), Name: p.Name, SaveOnline: p.SaveOnline, SaveOnlineNotOffered: p.SaveOnlineNotOffered})
	return MadeHome{Dir: dir}, err
}

// taken says why p cannot have its name where its code will live, or "". A host that does
// not answer says so when it is its turn.
func (u MakeHomeUseCase) taken(p projects.NewProject) string {
	onForgejo, onGitHub := p.Hosts()
	for _, at := range []struct {
		name string
		host projects.Host
		used bool
	}{{"Forgejo", u.forgejo, onForgejo}, {"GitHub", u.github, onGitHub}} {
		if !at.used {
			continue
		}
		if there, err := at.host.Repository(p.Slug()); err == nil {
			if refusal := there.Refusal(at.name, false); refusal != "" {
				return refusal
			}
		}
	}
	return ""
}
