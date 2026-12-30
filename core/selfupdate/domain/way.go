package domain

// Way is how the user updates the qbs that runs.
type Way int

const (
	// ByButton says that qbs can do it when the user asks for it on the page.
	ByButton Way = iota
	// WithSudo says that qbs may not replace its own file.
	WithSudo
	// ByHand says that qbs replaces no such qbs: one built from source, or on Windows.
	ByHand
)
