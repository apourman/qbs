package usecases

import (
	"context"

	"github.com/apourman/qbs/core/sandboxes/domain"
)

// RemoveSandboxesUseCase takes everything about sandboxes off this computer.
type RemoveSandboxesUseCase struct{ maker domain.Maker }

// NewRemoveSandboxesUseCase returns the use case over maker.
func NewRemoveSandboxesUseCase(maker domain.Maker) RemoveSandboxesUseCase {
	return RemoveSandboxesUseCase{maker}
}

// Execute ends those that run. What the user chose for new ones stays.
func (u RemoveSandboxesUseCase) Execute(ctx context.Context) error { return u.maker.Remove(ctx) }
