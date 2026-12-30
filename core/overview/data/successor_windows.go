package data

import (
	"errors"
	"net"
)

// Successor cannot be started on Windows, where no program takes the place of another in its
// process and qbs does not replace itself.
type Successor struct{}

// NewSuccessor finds nothing to take.
func NewSuccessor() Successor { return Successor{} }

// Start always fails.
func (Successor) Start([]net.Listener) error { return errors.ErrUnsupported }

// Handed finds nothing.
func (Successor) Handed() (listeners []net.Listener, restarted bool) { return nil, false }
