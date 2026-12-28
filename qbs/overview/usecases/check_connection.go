package usecases

import (
	"net"

	overview "github.com/apourman/qbs/qbs/overview/domain"
)

// CheckConnectionUseCase checks whose program a connection comes from.
type CheckConnectionUseCase struct{ connections overview.Connections }

// NewCheckConnectionUseCase returns the use case over connections.
func NewCheckConnectionUseCase(connections overview.Connections) CheckConnectionUseCase {
	return CheckConnectionUseCase{connections}
}

// Execute reports whether conn comes from a program of this user.
func (u CheckConnectionUseCase) Execute(conn net.Conn) bool { return u.connections.SameUser(conn) }
