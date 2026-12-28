// Package usecases holds what the user does with the page.
package usecases

import (
	"errors"

	"github.com/apourman/qbs/window/page/domain"
)

// OpenPageUseCase: a user opens the page of the qbs at a place.
type OpenPageUseCase struct{ qbs domain.Qbs }

func NewOpenPageUseCase(qbs domain.Qbs) *OpenPageUseCase { return &OpenPageUseCase{qbs: qbs} }

// Execute returns the address to show.
func (u *OpenPageUseCase) Execute(place domain.Place) (string, error) {
	if reason := place.Refusal(); reason != "" {
		return "", errors.New(reason)
	}
	return u.qbs.Address(place)
}
