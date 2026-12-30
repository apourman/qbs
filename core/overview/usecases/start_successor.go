package usecases

import (
	"net"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// StartSuccessorUseCase has the qbs that an update installed take the place of this one.
type StartSuccessorUseCase struct{ successor overview.Successor }

// NewStartSuccessorUseCase returns the use case over successor.
func NewStartSuccessorUseCase(successor overview.Successor) StartSuccessorUseCase {
	return StartSuccessorUseCase{successor}
}

// Execute hands it the ports of listeners, and returns only when it could not be started.
func (u StartSuccessorUseCase) Execute(listeners []net.Listener) error {
	return u.successor.Start(listeners)
}
