package usecases

import (
	"net"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// CheckConnectionUseCase checks whose program a connection comes from.
type CheckConnectionUseCase struct{ connections overview.Connections }

// NewCheckConnectionUseCase returns the use case over connections.
func NewCheckConnectionUseCase(connections overview.Connections) CheckConnectionUseCase {
	return CheckConnectionUseCase{connections}
}

// Execute reports whether conn counts as this user's own.
func (u CheckConnectionUseCase) Execute(conn net.Conn) bool { return u.connections.SameUser(conn) }
