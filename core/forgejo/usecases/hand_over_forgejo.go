package usecases

import "github.com/apourman/qbs/core/forgejo/domain"

// HandOverForgejoUseCase leaves the Forgejo that comes with qbs to the qbs that an update
// installed, which goes on in the place of this one.
type HandOverForgejoUseCase struct{ server domain.Server }

// NewHandOverForgejoUseCase returns the use case over server.
func NewHandOverForgejoUseCase(server domain.Server) HandOverForgejoUseCase {
	return HandOverForgejoUseCase{server}
}

// Execute leaves it running. Were this qbs still one that uses it, the other could never end it.
func (u HandOverForgejoUseCase) Execute() { u.server.HandOver() }
