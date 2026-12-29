package domain

// Browser is the one the user normally uses.
type Browser interface {
	Open(Link) error
}
