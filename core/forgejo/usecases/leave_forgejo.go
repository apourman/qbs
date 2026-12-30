package usecases

import (
	"context"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// LeaveForgejoUseCase ends the Forgejo that comes with qbs when this qbs ends.
type LeaveForgejoUseCase struct{ server domain.Server }

// NewLeaveForgejoUseCase returns the use case over server.
func NewLeaveForgejoUseCase(server domain.Server) LeaveForgejoUseCase {
	return LeaveForgejoUseCase{server}
}

// Execute leaves it running for another qbs that uses it.
func (u LeaveForgejoUseCase) Execute(ctx context.Context) error { return u.server.Leave(ctx) }
