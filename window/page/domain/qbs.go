package domain

// Qbs is the qbs in the user's distribution.
type Qbs interface {
	// Address returns an address that lets one browser in, once. It starts qbs when none
	// runs for the place's folder.
	Address(Place) (string, error)
}
