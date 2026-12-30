package usecases

import (
	"net"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// TakePlaceUseCase finds out whether this qbs took the place of an older one after an update.
type TakePlaceUseCase struct{ successor overview.Successor }

// NewTakePlaceUseCase returns the use case over successor.
func NewTakePlaceUseCase(successor overview.Successor) TakePlaceUseCase {
	return TakePlaceUseCase{successor}
}

// Execute returns the listeners that the older one handed over, and whether there was one.
func (u TakePlaceUseCase) Execute() (listeners []net.Listener, restarted bool) {
	return u.successor.Handed()
}
