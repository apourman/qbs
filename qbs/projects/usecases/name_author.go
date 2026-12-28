package usecases

import projects "github.com/apourman/qbs/qbs/projects/domain"

// NameAuthorUseCase tells Git the name and email to write on the user's changes.
type NameAuthorUseCase struct{ git projects.Git }

// NewNameAuthorUseCase returns the use case over git.
func NewNameAuthorUseCase(git projects.Git) NameAuthorUseCase { return NameAuthorUseCase{git} }

// Execute returns why author was refused, or "".
func (u NameAuthorUseCase) Execute(author projects.Author) (refusal string, err error) {
	author = author.Tidy()
	if refusal := author.Refusal(); refusal != "" {
		return refusal, nil
	}
	return "", u.git.SetAuthor(author)
}
