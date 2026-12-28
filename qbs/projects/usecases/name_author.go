package usecases

import projects "github.com/apourman/qbs/qbs/projects/domain"

// NameAuthorUseCase tells Git the name and email to write on the user's changes.
type NameAuthorUseCase struct {
	disk projects.Disk
	git  projects.Git
}

// NewNameAuthorUseCase returns the use case over disk and git.
func NewNameAuthorUseCase(disk projects.Disk, git projects.Git) NameAuthorUseCase {
	return NameAuthorUseCase{disk, git}
}

// Execute returns why author was refused, or "". It saves nothing that a new project
// takes from a setting made for the code folder alone.
func (u NameAuthorUseCase) Execute(author projects.Author) (refusal string, err error) {
	author = author.Tidy()
	if refusal := author.Refusal(); refusal != "" {
		return refusal, nil
	}
	places, _ := u.disk.Places() // the code folder is known whatever fails
	here, err := u.git.Author(places.Folder)
	if err != nil {
		return "", err
	}
	elsewhere, err := u.git.Author("")
	if err != nil {
		return "", err
	}
	save, refusal := author.ToSave(here, elsewhere)
	if refusal != "" {
		return refusal, nil
	}
	return "", u.git.SetAuthor(save)
}
