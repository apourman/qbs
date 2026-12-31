package domain

// Box is a question or a message on the screen.
type Box struct {
	Says string
	Kind BoxKind
}

// BoxKind says which answers a box has.
type BoxKind int

const (
	// Notice has only OK.
	Notice BoxKind = iota
	// Question has Yes and No, and Enter is Yes.
	Question
	// CarefulQuestion has them too, and Enter is No.
	CarefulQuestion
)

// Boxes shows them.
type Boxes interface {
	// Show returns once the box is closed, with whether the answer was yes.
	Show(Box) (yes bool, err error)
}
