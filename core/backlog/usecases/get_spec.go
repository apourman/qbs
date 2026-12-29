package usecases

import (
	"io/fs"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// GetSpecUseCase opens the spec an item links to.
type GetSpecUseCase struct{ specs backlog.Specs }

// NewGetSpecUseCase returns the use case over specs.
func NewGetSpecUseCase(specs backlog.Specs) GetSpecUseCase {
	return GetSpecUseCase{specs}
}

// Execute returns the spec of area, or an error matching fs.ErrNotExist.
func (u GetSpecUseCase) Execute(area string) (fs.File, error) { return u.specs.Open(area) }
