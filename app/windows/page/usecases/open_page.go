// Package usecases holds what the user does with the page.
package usecases

import "github.com/apourman/qbs/app/windows/page/domain"

// OpenPageInput is where the qbs to show runs, and when the qbs of the page already shown
// started, "" when none is shown.
type OpenPageInput struct {
	Place domain.Place
	Shown string
}

// OpenPageUseCase: a user opens the page of the qbs at a place.
type OpenPageUseCase struct{ qbs domain.Qbs }

func NewOpenPageUseCase(qbs domain.Qbs) *OpenPageUseCase { return &OpenPageUseCase{qbs: qbs} }

// Execute asks qbs, every time, and returns what to show: a failure too is a sentence.
func (u *OpenPageUseCase) Execute(in OpenPageInput) domain.Page {
	if reason := in.Place.Refusal(); reason != "" {
		return domain.Page{Says: reason}
	}
	answer, err := u.qbs.Ask(in.Place)
	if err != nil {
		return domain.Page{Says: err.Error()}
	}
	return answer.Page(in.Shown)
}
