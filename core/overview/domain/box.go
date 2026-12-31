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

// Progress is a box that stays on the screen while qbs works.
type Progress struct {
	Title, Says string
	// Endless says that nothing tells how far the work is, so the bar only moves.
	Endless bool
}

// ProgressBoxes shows them.
type ProgressBoxes interface {
	// Open puts the box on the screen until close is called.
	Open(Progress) (close func())
}

// Boxes shows questions and messages.
type Boxes interface {
	// Show returns once the box is closed, with whether the answer was yes.
	Show(Box) (yes bool, err error)
}
