package domain

// Way is how the user updates the qbs that runs.
type Way int

const (
	// ByButton says that qbs can do it when the user asks for it on the page.
	ByButton Way = iota
	// WithSudo says that qbs may not replace its own file.
	WithSudo
	// ByHand says that qbs replaces no such qbs: one built from source, or on Windows one in
	// a folder that is not the user's.
	ByHand
)

// WayOf is how the user updates a qbs that was built for platform. One who runs it with sudo
// gets no button, since the other parts are then not theirs to update.
func WayOf(platform Platform, released, bySudo, replaceable bool) Way {
	switch {
	case !released || !replaceable && !platform.HasSudo():
		return ByHand
	case bySudo || !replaceable:
		return WithSudo
	}
	return ByButton
}
