package usecases

import backlog "github.com/apourman/qbs/core/backlog/domain"

// ListSpecsUseCase names the areas whose items can link to a spec.
type ListSpecsUseCase struct{ specs backlog.Specs }

// NewListSpecsUseCase returns the use case over specs.
func NewListSpecsUseCase(specs backlog.Specs) ListSpecsUseCase {
	return ListSpecsUseCase{specs}
}

// Execute returns the areas that have a spec.
func (u ListSpecsUseCase) Execute() []string { return u.specs.List() }
