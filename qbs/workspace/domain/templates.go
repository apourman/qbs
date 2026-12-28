package domain

// Templates holds the files qbs ships.
type Templates interface {
	// Read returns the template at name.
	Read(name string) ([]byte, error)
}
